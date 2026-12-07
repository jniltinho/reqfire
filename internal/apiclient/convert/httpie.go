package convert

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

// FileRef is an HTTPie item that names a local file: an upload (name@path), a field read from a file (name=@path)
// or JSON read from a file (name:=@path). An import cannot read them; the command line does.
type FileRef struct {
	Field string `json:"field"`
	Path  string `json:"path"`
	Kind  string `json:"kind"` // upload | data | json
}

// HTTPieItem is one parsed request item.
type HTTPieItem struct {
	Sep   string // ":" header, ";" empty header, "==" query, "=" data, ":=" raw JSON, "@" file, "=@" data file, ":=@" JSON file
	Key   string
	Value string
}

var itemSeps = []string{":=@", "==", "=@", ":=", "@", "=", ":", ";"}

// ParseItem reads one HTTPie request item: the first separator (not escaped with "\") wins; at one position the
// longest separator wins.
func ParseItem(s string) (HTTPieItem, error) {
	var key strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte(`\:=@;`, s[i+1]) >= 0 {
			key.WriteByte(s[i+1])
			i++
			continue
		}
		for _, sep := range itemSeps {
			if strings.HasPrefix(s[i:], sep) {
				k := key.String()
				if k == "" && sep != "=" {
					return HTTPieItem{}, fmt.Errorf("%q: the item has no name", s)
				}
				return HTTPieItem{Sep: sep, Key: k, Value: s[i+len(sep):]}, nil
			}
		}
		key.WriteByte(s[i])
	}
	return HTTPieItem{}, fmt.Errorf("%q is not a request item (Header:Value, name=value, name:=json, param==value, field@file)", s)
}

// IsItem tells whether an argument looks like a request item (used to tell a method/URL from items).
func IsItem(s string) bool {
	_, err := ParseItem(s)
	return err == nil && !strings.Contains(strings.SplitN(s, "/", 2)[0], "://")
}

// HTTPieURL completes a URL the way HTTPie does: ":3000/x" is localhost, a missing scheme is http (or https).
func HTTPieURL(raw, scheme string) string {
	if scheme == "" {
		scheme = "http"
	}
	switch {
	case strings.HasPrefix(raw, "{{"):
		return raw
	case strings.Contains(raw, "://"):
		return raw
	case strings.HasPrefix(raw, ":/"):
		return scheme + "://localhost" + raw[1:]
	case strings.HasPrefix(raw, ":"):
		return scheme + "://localhost" + raw
	}
	return scheme + "://" + raw
}

// BuildHTTPie turns a method (may be empty), a URL and HTTPie request items into a request. JSON is the default body;
// form makes data fields a URL-encoded form, and a file item (or multipart) a multipart body.
func BuildHTTPie(method, rawURL string, items []string, form, multipart bool, scheme string) (apiclient.Draft, []FileRef, error) {
	d := apiclient.Draft{Kind: "rest", Method: strings.ToUpper(method), URL: HTTPieURL(rawURL, scheme), Follow: false,
		Auth: apiclient.Auth{Type: apiclient.AuthNone}, Body: apiclient.Body{Type: apiclient.BodyNone}}
	var files []FileRef
	var query []apiclient.KV
	type field struct {
		key string
		raw json.RawMessage
		str string
		js  bool
	}
	var fields []field
	var formFields []apiclient.KV
	hasData := false
	for _, s := range items {
		it, err := ParseItem(s)
		if err != nil {
			return d, nil, err
		}
		switch it.Sep {
		case ":":
			d.Headers = append(d.Headers, apiclient.KV{Name: it.Key, Value: it.Value})
		case ";":
			d.Headers = append(d.Headers, apiclient.KV{Name: it.Key, Value: ""})
		case "==":
			query = append(query, apiclient.KV{Name: it.Key, Value: it.Value})
		case "=":
			hasData = true
			fields = append(fields, field{key: it.Key, str: it.Value})
			formFields = append(formFields, apiclient.KV{Name: it.Key, Value: it.Value})
		case ":=":
			hasData = true
			if form || multipart {
				return d, nil, fmt.Errorf("%q: raw JSON fields (:=) cannot be sent as a form", s)
			}
			if !json.Valid([]byte(it.Value)) {
				return d, nil, fmt.Errorf("%q: the value is not valid JSON", s)
			}
			fields = append(fields, field{key: it.Key, raw: json.RawMessage(it.Value), js: true})
		case "@":
			hasData = true
			multipart = true
			files = append(files, FileRef{Field: it.Key, Path: it.Value, Kind: "upload"})
			formFields = append(formFields, apiclient.KV{Name: it.Key, File: it.Value})
		case "=@":
			hasData = true
			files = append(files, FileRef{Field: it.Key, Path: it.Value, Kind: "data"})
			fields = append(fields, field{key: it.Key, str: ""})
			formFields = append(formFields, apiclient.KV{Name: it.Key})
		case ":=@":
			hasData = true
			files = append(files, FileRef{Field: it.Key, Path: it.Value, Kind: "json"})
			fields = append(fields, field{key: it.Key, raw: json.RawMessage("null"), js: true})
		}
	}
	if d.Method == "" {
		d.Method = "GET"
		if hasData {
			d.Method = "POST"
		}
	}
	if len(query) > 0 {
		u := d.URL
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		var parts []string
		for _, q := range query {
			parts = append(parts, url.QueryEscape(q.Name)+"="+url.QueryEscape(q.Value))
		}
		d.URL = u + sep + strings.Join(parts, "&")
	}
	d.Params = paramsOf(d.URL)
	switch {
	case !hasData:
	case multipart:
		d.Body = apiclient.Body{Type: apiclient.BodyMultipart, Fields: formFields}
	case form:
		d.Body = apiclient.Body{Type: apiclient.BodyForm, Fields: formFields}
	default:
		var b strings.Builder
		b.WriteByte('{')
		for i, f := range fields {
			if i > 0 {
				b.WriteByte(',')
			}
			k, _ := json.Marshal(f.key)
			b.Write(k)
			b.WriteByte(':')
			if f.js {
				b.Write(f.raw)
			} else {
				v, _ := json.Marshal(f.str)
				b.Write(v)
			}
		}
		b.WriteByte('}')
		d.Body = apiclient.Body{Type: apiclient.BodyJSON, Raw: b.String()}
	}
	return d, files, nil
}

// paramsOf lists a URL's query as rows (what the REST page shows under Params).
func paramsOf(raw string) []apiclient.KV {
	i := strings.Index(raw, "?")
	if i < 0 {
		return nil
	}
	q := raw[i+1:]
	if j := strings.Index(q, "#"); j >= 0 {
		q = q[:j]
	}
	var out []apiclient.KV
	for _, p := range strings.Split(q, "&") {
		if p == "" {
			continue
		}
		k, v, _ := strings.Cut(p, "=")
		if uk, err := url.QueryUnescape(k); err == nil {
			k = uk
		}
		if uv, err := url.QueryUnescape(v); err == nil {
			v = uv
		}
		out = append(out, apiclient.KV{Name: k, Value: v})
	}
	return out
}

var httpieMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "HEAD": true, "OPTIONS": true}

// fromHTTPie reads one "http …" command.
func fromHTTPie(args []string, res *Result) (*Item, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	scheme := "http"
	if args[0] == "https" {
		scheme = "https"
	}
	args = args[1:]
	var form, multipart, follow bool
	var authUser, authType, raw string
	var pos []string
	valueFlags := map[string]bool{"--print": true, "-p": true, "--pretty": true, "--style": true, "-s": true, "--session": true,
		"--session-read-only": true, "--timeout": true, "--verify": true, "--cert": true, "--cert-key": true, "--proxy": true,
		"--output": true, "-o": true, "--format-options": true, "--max-redirects": true, "--ssl": true, "--ciphers": true,
		"--boundary": true, "--default-scheme": true, "--unsorted": false}
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, val, hasVal := strings.Cut(a, "=")
		if !strings.HasPrefix(a, "-") || a == "-" {
			pos = append(pos, a)
			continue
		}
		next := func() string {
			if hasVal {
				return val
			}
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch name {
		case "--form", "-f":
			form = true
		case "--multipart":
			multipart = true
		case "--json", "-j":
		case "--follow", "-F":
			follow = true
		case "--auth", "-a":
			authUser = next()
		case "--auth-type", "-A":
			authType = next()
		case "--raw":
			raw = next()
		case "--default-scheme":
			scheme = next()
		default:
			if valueFlags[name] {
				next()
			} else if !strings.HasPrefix(name, "--") && len(name) > 2 {
				// combined short flags such as -vF
				for _, c := range name[1:] {
					switch c {
					case 'f':
						form = true
					case 'F':
						follow = true
					}
				}
			}
		}
	}
	if len(pos) == 0 {
		return nil, fmt.Errorf("no URL")
	}
	method := ""
	if len(pos) > 1 && httpieMethods[strings.ToUpper(pos[0])] && !IsItem(pos[0]) {
		method, pos = pos[0], pos[1:]
	}
	d, files, err := BuildHTTPie(method, pos[0], pos[1:], form, multipart, scheme)
	if err != nil {
		return nil, err
	}
	d.Follow = follow
	if raw != "" {
		if d.Method == "GET" && method == "" {
			d.Method = "POST"
		}
		d.Body = bodyFor(raw, headerValue(d.Headers, "Content-Type"))
	}
	for _, f := range files {
		res.note("%s: the file %s of the field %s was not read (attach it again)", requestName(d.Method, d.URL), f.Path, f.Field)
	}
	applyAuth(&d, authUser, authType)
	return &Item{Kind: "rest", Name: requestName(d.Method, d.URL), Request: &d}, nil
}

func headerValue(hs []apiclient.KV, name string) string {
	for _, h := range hs {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// applyAuth sets basic ("user:pass") or bearer (the token) authorization from a command's --auth.
func applyAuth(d *apiclient.Draft, auth, typ string) {
	if auth == "" {
		return
	}
	switch strings.ToLower(typ) {
	case "bearer":
		d.Auth = apiclient.Auth{Type: apiclient.AuthBearer, Token: auth}
	default:
		u, p, _ := strings.Cut(auth, ":")
		d.Auth = apiclient.Auth{Type: apiclient.AuthBasic, User: u, Password: p}
	}
}
