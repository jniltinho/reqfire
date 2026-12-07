package apiclient

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
)

// Builtins are the placeholders the engine resolves by itself; they cannot be variable names.
var Builtins = map[string]bool{"uuid": true, "seq": true, "agent": true, "now": true, "randInt": true}

var (
	methodRe = regexp.MustCompile(`^[A-Z][A-Z0-9_-]{0,19}$`)
	varRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)
)

// ValidVarName checks a variable name (letters, digits, "_", "-", ".", not a built-in placeholder).
func ValidVarName(n string) error {
	if !varRe.MatchString(n) {
		return fmt.Errorf("%q is not a valid variable name", n)
	}
	if Builtins[n] {
		return fmt.Errorf("%q is a built-in placeholder", n)
	}
	return nil
}

// sensitive headers are always masked in previews and in the history.
var sensitive = map[string]bool{"authorization": true, "proxy-authorization": true, "cookie": true, "set-cookie": true,
	"x-api-key": true, "api-key": true, "x-auth-token": true}

// Sensitive tells whether a header's value is masked wherever it is shown or kept.
func Sensitive(name string) bool { return sensitive[lower(name)] }

func lower(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// View is a prepared request as it may be shown: secrets masked.
type View struct {
	Method  string `json:"method"`
	URL     string `json:"url"`
	Headers []KV   `json:"headers"`
	Body    string `json:"body"`
	// BodyNote replaces a body that is not text (multipart with files).
	BodyNote string `json:"body_note,omitempty"`
}

// Prepared is a request ready to send, kept on the server.
type Prepared struct {
	Method      string
	URL         *url.URL
	Header      http.Header
	Body        []byte
	Timeout     time.Duration
	Follow      bool
	Checks      []Check
	Captures    []Capture
	View        View
	Unresolved  []string
	Warnings    []string
	Host        string
	AuthType    string // the authorization that applied (after inheritance) and where an API key went
	AuthIn      string
	RawURL      string // the URL as resolved, before parsing (keeps the built-in placeholders when the source does)
	TypedPath   string // the URL path as typed when it holds variables (for the audit)
	Typed       Draft  // the draft as typed, sensitive values masked (for the history)
	GraphQLBody bool
	Session     string // the cookie session of the tab that prepared it (the Probe page sends its cookies)
	EnvID       uint   // the environment it was resolved in (captures of its send write there)
	Kind        string // rest | graphql (the history of its send)
}

// Request builds a fresh *http.Request of the prepared one.
func (p *Prepared) Request(ctx context.Context) (*http.Request, error) {
	var rd io.Reader
	if len(p.Body) > 0 {
		rd = bytes.NewReader(p.Body)
	}
	req, err := http.NewRequestWithContext(ctx, p.Method, p.URL.String(), rd)
	if err != nil {
		return nil, err
	}
	for k, vs := range p.Header {
		req.Header[k] = append([]string(nil), vs...)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "reqfire")
	}
	return req, nil
}

type resolver struct {
	src        *Source
	used       []SecretValue
	unresolved map[string]bool
}

func (r *resolver) lookup(name string) (Var, bool) {
	if v, ok := r.src.Env[name]; ok {
		return v, true
	}
	v, ok := r.src.Global[name]
	return v, ok
}

// expand replaces the user variables of s (built-ins were already resolved) and returns the real and the masked text.
func (r *resolver) expand(s string) (string, string) {
	if !strings.Contains(s, "{{") {
		return s, s
	}
	var real, masked strings.Builder
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			break
		}
		j := strings.Index(s[i:], "}}")
		if j < 0 {
			break
		}
		real.WriteString(s[:i])
		masked.WriteString(s[:i])
		raw := s[i : i+j+2]
		name := strings.TrimSpace(s[i+2 : i+j])
		if v, ok := r.lookup(name); ok {
			real.WriteString(v.Value)
			if v.Secret {
				masked.WriteString(Mask)
				r.used = append(r.used, SecretValue{Value: v.Value, Hosts: v.Hosts, Label: "variable " + name})
			} else {
				masked.WriteString(v.Value)
			}
		} else {
			if f := strings.Fields(name); len(f) > 0 && !Builtins[f[0]] {
				r.unresolved[name] = true
			}
			real.WriteString(raw)
			masked.WriteString(raw)
		}
		s = s[i+j+2:]
	}
	real.WriteString(s)
	masked.WriteString(s)
	return real.String(), masked.String()
}

// stored returns a sealed slot of the request (level -1) or of a level, recording that it is sent.
func (r *resolver) stored(level int, slot string) (string, bool) {
	var m map[string]SecretValue
	if level < 0 {
		m = r.src.Saved
	} else if level < len(r.src.Chain) {
		m = r.src.Chain[level].Secrets
	}
	v, ok := m[slot]
	if ok {
		r.used = append(r.used, v)
	}
	return v.Value, ok
}

// builtins resolves the engine's placeholders once, so the preview and the request carry the same values.
func builtins(s string) string { return engine.Expand(s, 1, 1) }

// bi resolves the built-ins, unless the source keeps them (a request saved as a scenario resolves them per request).
func (r *resolver) bi(s string) string {
	if r.src.KeepBuiltins {
		return s
	}
	return builtins(s)
}

// HostAllowed tells whether host matches one of the patterns (exact or "*.domain").
func HostAllowed(host string, patterns []string) bool {
	h := lower(strings.Trim(host, "[]"))
	for _, p := range patterns {
		p = lower(p)
		if p == h || (strings.HasPrefix(p, "*.") && strings.HasSuffix(h, p[1:])) {
			return true
		}
	}
	return false
}

// Prepare turns a source into a request ready to send: nothing is sent.
func Prepare(src *Source, lim Limits, pol Policy) (*Prepared, error) {
	d := src.Draft
	r := &resolver{src: src, unresolved: map[string]bool{}}
	p := &Prepared{Header: http.Header{}, Follow: d.Follow, Checks: d.Checks, Captures: d.Captures}

	p.Method = strings.ToUpper(strings.TrimSpace(d.Method))
	if p.Method == "" {
		p.Method = "GET"
		if d.Kind == "graphql" {
			p.Method = "POST"
		}
	}
	if !methodRe.MatchString(p.Method) {
		return nil, refuse(RefusedInput, "%q is not a valid HTTP method", d.Method)
	}

	// URL: variables in the scheme or the host block the send
	tmpl := r.bi(strings.TrimSpace(d.URL))
	if tmpl == "" {
		return nil, refuse(RefusedInput, "the URL is empty")
	}
	if !strings.Contains(tmpl, "://") && !strings.HasPrefix(tmpl, "{{") {
		tmpl = "http://" + tmpl
	}
	realURL, maskedURL := r.expand(tmpl)
	if !strings.Contains(realURL, "://") && !strings.HasPrefix(realURL, "{{") {
		realURL, maskedURL = "http://"+realURL, "http://"+maskedURL
	}
	scheme, rest, _ := strings.Cut(realURL, "://")
	authority, _, _ := strings.Cut(rest, "/")
	authority, _, _ = strings.Cut(authority, "?")
	if strings.Contains(scheme, "{{") || strings.Contains(authority, "{{") || !strings.Contains(realURL, "://") {
		names := undefinedIn(realURL)
		return nil, refuse(RefusedInput, "the URL's host is not resolved: %s not defined", strings.Join(names, ", "))
	}
	u, err := url.Parse(realURL)
	if err != nil {
		return nil, refuse(RefusedInput, "the URL does not parse: %v", err)
	}
	if err := pol.CheckURL(u); err != nil {
		return nil, err
	}
	if path := typedPath(tmpl); strings.Contains(path, "{{") {
		p.TypedPath = path
	} else if lead := leadingVar(tmpl); lead != "" && u.EscapedPath() != path {
		// the leading variable brought part of the path (or all of the URL): the audit names the variable, never
		// what it expanded to
		p.TypedPath = "/{{" + lead + "}}" + path
	}
	p.Host = u.Hostname()
	p.URL = u
	p.RawURL = realURL
	view := View{Method: p.Method}

	// headers: collection, then folders from the outermost, then the request (a later one replaces an earlier one)
	type hdr struct {
		name, real, masked string
	}
	var merged []hdr
	set := func(h hdr) {
		for i := range merged {
			if strings.EqualFold(merged[i].name, h.name) {
				merged[i] = h
				return
			}
		}
		merged = append(merged, h)
	}
	addRows := func(level int, rows []KV) error {
		for _, h := range rows {
			if h.Disabled || strings.TrimSpace(h.Name) == "" {
				continue
			}
			name := textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(h.Name))
			var real, masked string
			if h.Stored {
				v, ok := r.stored(level, HeaderSlot(name))
				if !ok {
					return refuse(RefusedInput, "the stored value of the header %s is missing: type it again", name)
				}
				real, masked = v, Mask
			} else {
				real, masked = r.expand(r.bi(h.Value))
				if h.Secret || Sensitive(name) {
					masked = Mask
				}
			}
			if strings.ContainsAny(real, "\r\n") {
				return refuse(RefusedInput, "the header %s holds a line break", name)
			}
			if err := CheckHostHeader(u, name, real); err != nil {
				return err
			}
			set(hdr{name, real, masked})
		}
		return nil
	}
	for i := len(src.Chain) - 1; i >= 0; i-- {
		if err := addRows(i, src.Chain[i].Headers); err != nil {
			return nil, err
		}
	}
	if err := addRows(-1, d.Headers); err != nil {
		return nil, err
	}

	// authorization (inherit: the nearest folder or the collection that sets one)
	auth, level := d.Auth, -1
	if auth.Type == AuthInherit {
		auth, level = Auth{Type: AuthNone}, -1
		for i, l := range src.Chain {
			if l.Auth.Type != "" && l.Auth.Type != AuthInherit {
				auth, level = l.Auth, i
				break
			}
		}
	}
	secretOf := func(typed, slot string) (string, error) {
		if auth.Stored {
			v, ok := r.stored(level, slot)
			if !ok {
				return "", refuse(RefusedInput, "the stored authorization is missing: type it again")
			}
			return v, nil
		}
		real, _ := r.expand(r.bi(typed))
		return real, nil
	}
	p.AuthType, p.AuthIn = auth.Type, auth.In
	switch auth.Type {
	case "", AuthNone:
	case AuthBearer:
		tok, err := secretOf(auth.Token, SlotToken)
		if err != nil {
			return nil, err
		}
		set(hdr{"Authorization", "Bearer " + tok, "Bearer " + Mask})
	case AuthBasic:
		user, _ := r.expand(r.bi(auth.User))
		pw, err := secretOf(auth.Password, SlotPassword)
		if err != nil {
			return nil, err
		}
		set(hdr{"Authorization", "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pw)), "Basic " + Mask})
	case AuthAPIKey:
		key, _ := r.expand(r.bi(auth.Key))
		if strings.TrimSpace(key) == "" {
			return nil, refuse(RefusedInput, "the API key has no name")
		}
		val, err := secretOf(auth.Value, SlotAPIKey)
		if err != nil {
			return nil, err
		}
		if auth.In == "query" {
			q := u.Query()
			q.Set(key, val)
			u.RawQuery = q.Encode()
			if mu, err := url.Parse(maskedURL); err == nil {
				mq := mu.Query()
				mq.Set(key, Mask)
				mu.RawQuery = mq.Encode()
				maskedURL = mu.String()
			}
		} else {
			set(hdr{textproto.CanonicalMIMEHeaderKey(key), val, Mask})
		}
	default:
		return nil, refuse(RefusedInput, "%q is not an authorization type", auth.Type)
	}
	view.URL = maskedURL

	// body
	body, masked, note, ctype, err := encodeBody(d, r, p)
	if err != nil {
		return nil, err
	}
	if lim.RequestBytes > 0 && int64(len(body)) > lim.RequestBytes {
		return nil, refuse(RefusedLimit, "the request body is %d bytes, above the limit of %d bytes", len(body), lim.RequestBytes)
	}
	p.Body = body
	if ctype != "" {
		has := false
		for _, h := range merged {
			if strings.EqualFold(h.name, "Content-Type") {
				has = true
			}
		}
		if !has || d.Body.Type == BodyMultipart {
			set(hdr{"Content-Type", ctype, ctype})
		}
	}
	for _, h := range merged {
		p.Header.Add(h.name, h.real)
		view.Headers = append(view.Headers, KV{Name: h.name, Value: h.masked})
	}
	if len(body) > 0 {
		view.Headers = append(view.Headers, KV{Name: "Content-Length", Value: fmt.Sprint(len(body))})
	}
	view.Body, view.BodyNote = masked, note

	// every sealed value sent must be allowed to go to this host
	for _, s := range r.used {
		if !src.Placeholders && !HostAllowed(p.Host, s.Hosts) {
			return nil, refuse(RefusedSecret, "%s may not be sent to %s", s.Label, p.Host)
		}
	}

	// timeout
	ms := d.TimeoutMS
	if ms <= 0 {
		ms = lim.DefaultMS
	}
	if lim.MaxTimeoutMS > 0 && ms > lim.MaxTimeoutMS {
		ms = lim.MaxTimeoutMS
	}
	if ms <= 0 {
		ms = 30000
	}
	p.Timeout = time.Duration(ms) * time.Millisecond

	for n := range r.unresolved {
		p.Unresolved = append(p.Unresolved, n)
	}
	sort.Strings(p.Unresolved)
	p.View = view
	p.Typed = MaskDraft(d)
	return p, nil
}

// typedPath is the path of a URL as typed: after "scheme://authority", or after a leading {{variable}} that holds them.
// leadingVar is the variable a URL starts with ("base_url" of "{{base_url}}/x"), or "".
func leadingVar(tmpl string) string {
	t := strings.TrimSpace(tmpl)
	if !strings.HasPrefix(t, "{{") {
		return ""
	}
	j := strings.Index(t, "}}")
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(t[2:j])
}

func typedPath(tmpl string) string {
	rest := tmpl
	if _, after, ok := strings.Cut(tmpl, "://"); ok {
		rest = after
	} else if strings.HasPrefix(tmpl, "{{") {
		if j := strings.Index(tmpl, "}}"); j >= 0 {
			rest = tmpl[j+2:]
			path, _, _ := strings.Cut(rest, "?")
			return path
		}
	}
	i := strings.Index(rest, "/")
	if i < 0 {
		return ""
	}
	path, _, _ := strings.Cut(rest[i:], "?")
	return path
}

func undefinedIn(s string) []string {
	var out []string
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			return out
		}
		j := strings.Index(s[i:], "}}")
		if j < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(s[i+2:i+j]))
		s = s[i+j+2:]
	}
}

func encodeBody(d Draft, r *resolver, p *Prepared) (body []byte, masked, note, ctype string, err error) {
	if d.Kind == "graphql" && d.GraphQL != nil {
		q, mq := r.expand(r.bi(d.GraphQL.Query))
		doc := map[string]any{"query": q}
		mdoc := map[string]any{"query": mq}
		if v := strings.TrimSpace(d.GraphQL.Variables); v != "" {
			rv, mv := r.expand(r.bi(v))
			var vars, mvars any
			if err := json.Unmarshal([]byte(rv), &vars); err != nil {
				return nil, "", "", "", refuse(RefusedInput, "the GraphQL variables are not valid JSON: %v", err)
			}
			if json.Unmarshal([]byte(mv), &mvars) != nil {
				mvars = mv
			}
			doc["variables"], mdoc["variables"] = vars, mvars
		}
		if op := strings.TrimSpace(d.GraphQL.Operation); op != "" {
			doc["operationName"], mdoc["operationName"] = op, op
		}
		b, _ := json.Marshal(doc)
		mb, _ := json.Marshal(mdoc)
		p.GraphQLBody = true
		return b, string(mb), "", "application/json", nil
	}
	switch d.Body.Type {
	case "", BodyNone:
		return nil, "", "", "", nil
	case BodyJSON, BodyText, BodyXML:
		real, m := r.expand(r.bi(d.Body.Raw))
		ct := map[string]string{BodyJSON: "application/json", BodyText: "text/plain; charset=utf-8", BodyXML: "application/xml"}[d.Body.Type]
		if d.Body.Type == BodyJSON && strings.TrimSpace(real) != "" && !json.Valid([]byte(real)) {
			p.Warnings = append(p.Warnings, "the JSON body does not parse: "+JSONError(real))
		}
		return []byte(real), m, "", ct, nil
	case BodyForm:
		v, mv := url.Values{}, url.Values{}
		for _, f := range d.Body.Fields {
			if f.Disabled || f.Name == "" {
				continue
			}
			real, m := r.expand(r.bi(f.Value))
			if f.Secret {
				m = Mask
			}
			v.Add(f.Name, real)
			mv.Add(f.Name, m)
		}
		return []byte(v.Encode()), mv.Encode(), "", "application/x-www-form-urlencoded", nil
	case BodyMultipart:
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		var parts []string
		for _, f := range d.Body.Fields {
			if f.Disabled || f.Name == "" {
				continue
			}
			if f.File != "" {
				data, err := base64.StdEncoding.DecodeString(f.Data)
				if err != nil {
					return nil, "", "", "", refuse(RefusedInput, "the file of the field %s is not readable", f.Name)
				}
				h := textproto.MIMEHeader{}
				h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, quote(f.Name), quote(f.File)))
				ct := f.ContentType
				if ct == "" {
					ct = "application/octet-stream"
				}
				h.Set("Content-Type", ct)
				pw, _ := w.CreatePart(h)
				pw.Write(data)
				parts = append(parts, fmt.Sprintf("%s: file %s (%d bytes)", f.Name, f.File, len(data)))
				continue
			}
			real, m := r.expand(r.bi(f.Value))
			if f.Secret {
				m = Mask
			}
			w.WriteField(f.Name, real)
			parts = append(parts, f.Name+"="+m)
		}
		w.Close()
		return buf.Bytes(), "", "multipart/form-data: " + strings.Join(parts, "; "), w.FormDataContentType(), nil
	}
	return nil, "", "", "", refuse(RefusedInput, "%q is not a body type", d.Body.Type)
}

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "")

func quote(s string) string { return quoter.Replace(s) }

// JSONError describes where a JSON text stops parsing ("line 3, column 7: …").
func JSONError(s string) string {
	var v any
	err := json.Unmarshal([]byte(s), &v)
	if err == nil {
		return ""
	}
	var off int64 = -1
	if se, ok := err.(*json.SyntaxError); ok {
		off = se.Offset
	}
	if off < 0 {
		return err.Error()
	}
	line, col := 1, 1
	for i, c := range s {
		if int64(i) >= off-1 {
			break
		}
		if c == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return fmt.Sprintf("line %d, column %d: %v", line, col, err)
}

// maskQuery replaces the values of the named query parameters, leaving the rest of the URL as typed ({{variables}}
// included).
func maskQuery(raw string, names map[string]bool) string {
	if len(names) == 0 {
		return raw
	}
	base, query, ok := strings.Cut(raw, "?")
	if !ok {
		return raw
	}
	query, frag, hasFrag := strings.Cut(query, "#")
	parts := strings.Split(query, "&")
	for i, p := range parts {
		k, _, _ := strings.Cut(p, "=")
		name := k
		if u, err := url.QueryUnescape(k); err == nil {
			name = u
		}
		if names[name] {
			parts[i] = k + "=" + url.QueryEscape(Mask)
		}
	}
	out := base + "?" + strings.Join(parts, "&")
	if hasFrag {
		out += "#" + frag
	}
	return out
}

// MaskDraft is a draft as it may be kept (history) or shown: secret and sensitive values masked, file contents and
// bodies above 64 KiB left out, stored values kept as marks.
func MaskDraft(d Draft) Draft {
	out := d
	maskRows := func(rows []KV, headers bool) []KV {
		var o []KV
		for _, h := range rows {
			if h.Stored || h.Secret || (headers && Sensitive(h.Name)) {
				if !h.Stored {
					h.Value = Mask
				}
			}
			h.Data = ""
			o = append(o, h)
		}
		return o
	}
	out.Headers = maskRows(d.Headers, true)
	out.Params = maskRows(d.Params, false)
	out.Body.Fields = maskRows(d.Body.Fields, false)
	a := d.Auth
	if !a.Stored {
		if a.Token != "" {
			a.Token = Mask
		}
		if a.Password != "" {
			a.Password = Mask
		}
		if a.Value != "" {
			a.Value = Mask
		}
	} else {
		a.Token, a.Password, a.Value = "", "", ""
	}
	out.Auth = a
	// the URL holds the query too: the values of secret parameters and of a query API key are masked there as well
	hide := map[string]bool{}
	for _, p := range d.Params {
		if p.Secret || p.Stored {
			hide[p.Name] = true
		}
	}
	if a.Type == AuthAPIKey && a.In == "query" && a.Key != "" {
		hide[a.Key] = true
	}
	out.URL = maskQuery(d.URL, hide)
	if len(out.Body.Raw) > 64<<10 {
		out.Body.Raw = out.Body.Raw[:64<<10]
	}
	return out
}

// NewID is a random identifier (prepared requests, runs, sessions).
func NewID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}
