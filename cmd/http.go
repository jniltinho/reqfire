package cmd

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/apiclient/convert"
	"github.com/jniltinho/reqfire/internal/client"
	"github.com/jniltinho/reqfire/internal/service"
)

// Exit codes of the http command.
const (
	exitHTTPError   = 1 // transport error or refusal
	exitHTTPTimeout = 2
)

type httpFlags struct {
	form, multipart, offline, timing, checkStatus, follow, verbose, ignoreStdin bool
	print, auth, authType, env, session, pretty                                 string
	timeout                                                                     time.Duration
}

func init() {
	var f httpFlags
	c := &cobra.Command{
		Use:   "http [METHOD] URL [ITEM ...]",
		Short: "Send one request written HTTPie style (Header:Value, name=value, name:=json, param==value, field@file)",
		Long: `Send one request through the API client, written the way HTTPie writes it:

  Header:Value      a request header           (X-Trace:7)
  name==value       a query parameter          (page==2)
  name=value        a JSON string field        (name=ana)
  name:=json        a raw JSON field           (age:=30, tags:='["a"]')
  name=@file        a string field read from a file
  name:=@file.json  a JSON field read from a file
  field@file        a file part (multipart; --form for text fields as a form)
  @file             the whole body from a file (or pipe it on stdin)

The method is GET, or POST when data is given; a URL with no scheme uses http:// (":3000/x" is localhost).
The host must be an authorized target. Locally the request is sent from this machine and audited under the OS user;
with --server it is sent by the console as the token's user and kept in that user's history.

Exit codes: 0 any answer, 1 transport error or refusal, 2 timeout; with --check-status 3 (3xx not followed),
4 (4xx) and 5 (5xx).`,
		Example: `  reqfire http POST api.example.org/users name=ana age:=30 X-Trace:7
  reqfire http api.example.org/items page==2
  reqfire http --env staging GET '{{base_url}}/health'
  reqfire http --offline POST api.example.org/a x=1
  reqfire http -A bearer -a "$TOKEN" --check-status api.example.org/me`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runHTTP(cmd, f, args) },
	}
	fl := c.Flags()
	fl.BoolVarP(&f.form, "form", "f", false, "send data fields as a URL-encoded form (multipart when a file is attached)")
	fl.BoolVar(&f.multipart, "multipart", false, "send data fields as a multipart form")
	fl.BoolVar(&f.offline, "offline", false, "print the request that would be sent, and send nothing")
	fl.StringVarP(&f.print, "print", "p", "", "what to print: H request headers, B request body, h response headers, b response body (default hb; b when the output is not a terminal)")
	fl.BoolVarP(&f.verbose, "verbose", "v", false, "print the request too (--print HBhb)")
	fl.BoolVar(&f.timing, "timing", false, "add the time of each phase (DNS, connect, TLS, server, download)")
	fl.BoolVar(&f.checkStatus, "check-status", false, "exit 3, 4 or 5 on a 3xx, 4xx or 5xx answer")
	fl.BoolVarP(&f.follow, "follow", "F", false, "follow redirects (to the same host only)")
	fl.StringVarP(&f.auth, "auth", "a", "", "user:password (basic) or the token (with --auth-type bearer)")
	fl.StringVarP(&f.authType, "auth-type", "A", "basic", "basic or bearer")
	fl.StringVarP(&f.env, "env", "e", "", "resolve {{variables}} from this API client environment")
	fl.StringVar(&f.session, "session", "", "keep the cookies the answers set under this name, between invocations")
	fl.DurationVar(&f.timeout, "timeout", 0, "longest wait for the answer (default and maximum: Settings)")
	fl.StringVar(&f.pretty, "pretty", "auto", "format JSON bodies: all, format, colors, none (auto: all on a terminal, format otherwise)")
	fl.BoolVar(&f.ignoreStdin, "ignore-stdin", false, "do not read the body from stdin")
	root.AddCommand(c)
}

var methodWord = regexp.MustCompile(`^[A-Za-z]+$`)

// splitHTTPArgs separates the method (optional), the URL and the request items.
func splitHTTPArgs(args []string) (method, rawURL string, items []string, err error) {
	if len(args) >= 2 && methodWord.MatchString(args[0]) {
		known := map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true}
		if known[strings.ToUpper(args[0])] || args[0] == strings.ToUpper(args[0]) {
			method, args = strings.ToUpper(args[0]), args[1:]
		}
	}
	if len(args) == 0 {
		return "", "", nil, fmt.Errorf("the URL is missing")
	}
	return method, args[0], args[1:], nil
}

// escapeItemKey keeps a field name read back as one name when it holds a separator character.
func escapeItemKey(k string) string {
	var b strings.Builder
	for _, r := range k {
		if strings.ContainsRune(`\:=@;`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// buildHTTPDraft turns the arguments into a request: data fields read from files are inlined, file parts read and
// attached, and a body taken from @file or stdin.
func buildHTTPDraft(method, rawURL string, items []string, f httpFlags, stdin io.Reader) (apiclient.Draft, error) {
	var rest []string
	var bodyFile string
	for _, s := range items {
		if strings.HasPrefix(s, "@") && len(s) > 1 {
			bodyFile = s[1:]
			continue
		}
		it, err := convert.ParseItem(s)
		if err != nil {
			return apiclient.Draft{}, err
		}
		switch it.Sep {
		case "=@", ":=@":
			b, err := os.ReadFile(it.Value)
			if err != nil {
				return apiclient.Draft{}, fmt.Errorf("%s: %w", s, err)
			}
			v := string(b)
			if it.Sep == ":=@" {
				v = strings.TrimSpace(v)
				if !json.Valid([]byte(v)) {
					return apiclient.Draft{}, fmt.Errorf("%s: %s does not hold valid JSON", s, it.Value)
				}
				s = escapeItemKey(it.Key) + ":=" + v
			} else {
				s = escapeItemKey(it.Key) + "=" + v
			}
		}
		rest = append(rest, s)
	}
	d, files, err := convert.BuildHTTPie(method, rawURL, rest, f.form, f.multipart, "http")
	if err != nil {
		return d, err
	}
	for _, fr := range files {
		if fr.Kind != "upload" {
			continue
		}
		b, err := os.ReadFile(fr.Path)
		if err != nil {
			return d, fmt.Errorf("%s@%s: %w", fr.Field, fr.Path, err)
		}
		for i := range d.Body.Fields {
			kv := &d.Body.Fields[i]
			if kv.Name == fr.Field && kv.File == fr.Path && kv.Data == "" {
				kv.File = filepath.Base(fr.Path)
				kv.ContentType = mime.TypeByExtension(filepath.Ext(fr.Path))
				if kv.ContentType == "" {
					kv.ContentType = "application/octet-stream"
				}
				kv.Data = base64.StdEncoding.EncodeToString(b)
				break
			}
		}
	}
	var raw []byte
	switch {
	case bodyFile != "":
		if d.Body.Type != apiclient.BodyNone {
			return d, fmt.Errorf("@%s: a body file cannot be mixed with data fields", bodyFile)
		}
		if raw, err = os.ReadFile(bodyFile); err != nil {
			return d, err
		}
	case stdin != nil && d.Body.Type == apiclient.BodyNone:
		if raw, err = io.ReadAll(io.LimitReader(stdin, 100<<20)); err != nil {
			return d, err
		}
	}
	if len(raw) > 0 {
		ctype := ""
		for _, h := range d.Headers {
			if strings.EqualFold(h.Name, "Content-Type") {
				ctype = strings.ToLower(h.Value)
			}
		}
		switch {
		case strings.Contains(ctype, "json") || (ctype == "" && json.Valid(raw)):
			d.Body = apiclient.Body{Type: apiclient.BodyJSON, Raw: string(raw)}
		case strings.Contains(ctype, "xml"):
			d.Body = apiclient.Body{Type: apiclient.BodyXML, Raw: string(raw)}
		default:
			d.Body = apiclient.Body{Type: apiclient.BodyText, Raw: string(raw)}
		}
		if method == "" {
			d.Method = "POST"
		}
	}
	d.Follow = f.follow
	d.TimeoutMS = int(f.timeout / time.Millisecond)
	if f.auth != "" {
		switch strings.ToLower(f.authType) {
		case "bearer":
			d.Auth = apiclient.Auth{Type: apiclient.AuthBearer, Token: f.auth}
		case "basic", "":
			u, p, ok := strings.Cut(f.auth, ":")
			if !ok {
				return d, fmt.Errorf("--auth: write user:password (or use --auth-type bearer for a token)")
			}
			d.Auth = apiclient.Auth{Type: apiclient.AuthBasic, User: u, Password: p}
		default:
			return d, fmt.Errorf("--auth-type: %q is not basic or bearer", f.authType)
		}
	}
	return d, nil
}

// stdinBody is stdin when something is piped to it.
func stdinBody(ignore bool) io.Reader {
	if ignore {
		return nil
	}
	st, err := os.Stdin.Stat()
	if err != nil {
		return nil
	}
	// only a pipe (`echo … | reqfire http …`) or a redirected file is a body: a terminal, /dev/null or the socket
	// a job runner leaves open would otherwise be read (and waited on) for nothing
	if m := st.Mode(); m&os.ModeNamedPipe == 0 && !m.IsRegular() {
		return nil
	}
	return os.Stdin
}

func isTerminal(f *os.File) bool {
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

func runHTTP(cmd *cobra.Command, f httpFlags, args []string) error {
	method, rawURL, items, err := splitHTTPArgs(args)
	if err != nil {
		return err
	}
	d, err := buildHTTPDraft(method, rawURL, items, f, stdinBody(f.ignoreStdin))
	if err != nil {
		return err
	}
	api, err := openClientAPI()
	if err != nil {
		return err
	}
	in := service.SendInput{Request: d, SessionID: f.session}
	if f.env != "" {
		if in.EnvID, err = api.envID(f.env); err != nil {
			return err
		}
	}
	out := cmd.OutOrStdout()
	term := isTerminal(os.Stdout)
	pr := newHTTPPrinter(out, term, f.pretty)
	show := f.print
	switch {
	case f.verbose:
		show = "HBhb"
	case show == "" && f.offline:
		show = "HB"
	case show == "" && term:
		show = "hb"
	case show == "":
		show = "b"
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// the request is prepared first when it is to be shown: what is printed is exactly what is sent
	if f.offline || strings.ContainsAny(show, "HB") {
		prep, err := api.prepare(in)
		if err != nil {
			return httpFailure(err)
		}
		if jsonOut && f.offline {
			return printJSON(prep)
		}
		pr.request(prep, strings.Contains(show, "H"), strings.Contains(show, "B"))
		if f.offline {
			for _, w := range prep.Warnings {
				fmt.Fprintln(os.Stderr, "warning:", w)
			}
			return nil
		}
		in = service.SendInput{PreparedID: prep.ID, SessionID: f.session, EnvID: in.EnvID}
	}
	resp, err := api.send(ctx, in)
	if err != nil {
		return httpFailure(err)
	}
	if jsonOut {
		if err := printJSON(resp); err != nil {
			return err
		}
	} else {
		pr.response(resp, strings.Contains(show, "h"), strings.Contains(show, "b"))
		if f.timing {
			pr.timing(resp.Timing)
		}
	}
	for _, w := range resp.Warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	if resp.Truncated {
		fmt.Fprintln(os.Stderr, "note: the answer is larger than the response limit (Settings); only its start was read")
	}
	return httpExit(resp, f.checkStatus)
}

// httpFailure turns an error before or instead of an answer into exit code 1 (2 for a timeout).
func httpFailure(err error) error {
	var p *client.Problem
	msg := err.Error()
	if errors.As(err, &p) && p.Detail != "" {
		msg = p.Detail
	}
	if r, ok := apiclient.AsRefusal(err); ok {
		msg = r.Detail
	}
	var se *service.Error
	if errors.As(err, &se) && se.Detail != "" {
		msg = se.Detail
	}
	return exitCode{code: exitHTTPError, msg: "http: error: " + msg}
}

// httpExit is the exit code of an answer (or of the error that stood for one).
func httpExit(r *apiclient.Response, check bool) error {
	if r.Status == 0 {
		code := exitHTTPError
		if r.ErrorClass == "timeout" {
			code = exitHTTPTimeout
		}
		return exitCode{code: code, msg: "http: error: " + strings.TrimSpace(r.ErrorClass+": "+r.Error)}
	}
	if !check || r.Status < 300 {
		return nil
	}
	code := r.Status / 100
	if code > 5 {
		return nil
	}
	return exitCode{code: code, msg: fmt.Sprintf("http: warning: HTTP %d %s", r.Status, r.StatusText)}
}

// httpPrinter writes requests and answers the way HTTPie shows them.
type httpPrinter struct {
	w      io.Writer
	colors bool
	format bool
}

func newHTTPPrinter(w io.Writer, term bool, pretty string) *httpPrinter {
	p := &httpPrinter{w: w}
	switch pretty {
	case "all":
		p.colors, p.format = true, true
	case "colors":
		p.colors = true
	case "format":
		p.format = true
	case "none":
	default:
		p.colors, p.format = term, true
	}
	if os.Getenv("NO_COLOR") != "" {
		p.colors = false
	}
	return p
}

func (p *httpPrinter) paint(code, s string) string {
	if !p.colors {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (p *httpPrinter) headers(hs []apiclient.KV) {
	for _, h := range hs {
		fmt.Fprintf(p.w, "%s: %s\n", p.paint("36", h.Name), h.Value)
	}
}

func (p *httpPrinter) request(prep *service.PrepareResult, head, body bool) {
	v := prep.View
	if head {
		fmt.Fprintf(p.w, "%s %s\n", p.paint("1;34", v.Method), v.URL)
		p.headers(v.Headers)
		fmt.Fprintln(p.w)
	}
	if body {
		switch {
		case v.BodyNote != "":
			fmt.Fprintln(p.w, v.BodyNote)
			fmt.Fprintln(p.w)
		case v.Body != "":
			p.text([]byte(v.Body), contentTypeOf(v.Headers))
			fmt.Fprintln(p.w)
		}
	}
	if len(prep.Unresolved) > 0 {
		fmt.Fprintf(os.Stderr, "warning: not defined, sent as typed: %s\n", strings.Join(prep.Unresolved, ", "))
	}
}

func contentTypeOf(hs []apiclient.KV) string {
	for _, h := range hs {
		if strings.EqualFold(h.Name, "Content-Type") {
			return h.Value
		}
	}
	return ""
}

func (p *httpPrinter) response(r *apiclient.Response, head, body bool) {
	if head {
		proto := r.Proto
		if proto == "" {
			proto = "HTTP/1.1"
		}
		col := "32"
		switch {
		case r.Status >= 500:
			col = "31"
		case r.Status >= 400:
			col = "33"
		case r.Status >= 300:
			col = "36"
		}
		fmt.Fprintf(p.w, "%s %s\n", proto, p.paint("1;"+col, fmt.Sprintf("%d %s", r.Status, r.StatusText)))
		hs := append([]apiclient.KV{}, r.Headers...)
		sort.SliceStable(hs, func(i, j int) bool { return hs[i].Name < hs[j].Name })
		p.headers(hs)
		fmt.Fprintln(p.w)
	}
	if !body {
		return
	}
	switch {
	case r.Body != "":
		p.text([]byte(r.Body), r.ContentType)
	case r.BodyBase64 != "":
		b, err := base64.StdEncoding.DecodeString(r.BodyBase64)
		if err != nil {
			return
		}
		if p.colors { // a terminal: binary data would garble it
			fmt.Fprintf(p.w, "+-----------------------------------------+\n| NOTE: binary data not shown in terminal |\n+-----------------------------------------+\n")
			return
		}
		_, _ = p.w.Write(b)
	}
}

var jsonKey = regexp.MustCompile(`(?m)^(\s*)("(?:[^"\\]|\\.)*")(:)`)

func (p *httpPrinter) text(b []byte, ctype string) {
	if p.format && (strings.Contains(strings.ToLower(ctype), "json") || json.Valid(b)) {
		var buf bytes.Buffer
		if json.Indent(&buf, b, "", "    ") == nil {
			s := buf.String()
			if p.colors {
				s = jsonKey.ReplaceAllString(s, "$1\x1b[34m$2\x1b[0m$3")
			}
			fmt.Fprintln(p.w, s)
			return
		}
	}
	_, _ = p.w.Write(b)
	if len(b) > 0 && b[len(b)-1] != '\n' {
		fmt.Fprintln(p.w)
	}
}

func (p *httpPrinter) timing(t apiclient.Timing) {
	fmt.Fprintf(p.w, "\n%s DNS %.1f ms · connect %.1f ms · TLS %.1f ms · server %.1f ms · download %.1f ms · total %.1f ms\n",
		p.paint("2", "timing:"), t.DNS, t.Connect, t.TLS, t.TTFB, t.Transfer, t.Total)
}
