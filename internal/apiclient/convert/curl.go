package convert

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"

	"github.com/jniltinho/reqfire/internal/apiclient"
)

// importCommands reads one or more cURL or HTTPie commands into a collection with one request each.
func importCommands(b []byte, format string) (*Result, error) {
	res := &Result{}
	coll := &Item{Kind: "collection", Name: "Imported commands"}
	for i, cmd := range splitCommands(string(b)) {
		args, err := shellWords(cmd)
		if err != nil {
			res.note("command %d skipped: %v", i+1, err)
			continue
		}
		if len(args) == 0 {
			continue
		}
		var it *Item
		switch strings.ToLower(args[0]) {
		case "curl":
			it, err = fromCurl(args, res)
		case "http", "https", "xh":
			it, err = fromHTTPie(args, res)
		default:
			err = fmt.Errorf("not a curl or http command")
		}
		if err != nil {
			res.note("command %d skipped: %v", i+1, err)
			continue
		}
		inheritAuth(it)
		coll.Children = append(coll.Children, it)
	}
	if len(coll.Children) == 0 {
		return nil, fmt.Errorf("no command could be read: %s", strings.Join(res.Report, "; "))
	}
	res.Collection = coll
	_ = format
	return res, nil
}

// inheritAuth makes an imported command with no authorization of its own take the one of its folder or collection
// (a command typed alone has nothing to inherit, so the parsers start from "none").
func inheritAuth(it *Item) {
	if it.Request == nil || it.Request.Auth.Type != apiclient.AuthNone {
		return
	}
	for _, h := range it.Request.Headers {
		if strings.EqualFold(h.Name, "Authorization") {
			return
		}
	}
	it.Request.Auth.Type = apiclient.AuthInherit
}

// fromCurl reads one curl command (the options a request needs; the others are ignored or reported).
func fromCurl(args []string, res *Result) (*Item, error) {
	d := apiclient.Draft{Kind: "rest", Auth: apiclient.Auth{Type: apiclient.AuthNone}, Body: apiclient.Body{Type: apiclient.BodyNone}}
	var data []string
	var forms []apiclient.KV
	var rawURL, user string
	get, urlencode := false, false
	ignoredValue := map[string]bool{"-o": true, "--output": true, "-m": true, "--max-time": true, "--connect-timeout": true,
		"-w": true, "--write-out": true, "-x": true, "--proxy": true, "-A": false, "--retry": true, "--cacert": true,
		"--cert": true, "--key": true, "-e": false, "--resolve": true, "--limit-rate": true, "-c": true, "--cookie-jar": true}
	for i := 1; i < len(args); i++ {
		a := args[i]
		next := func() string {
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		// --opt=value
		if strings.HasPrefix(a, "--") && strings.Contains(a, "=") {
			k, v, _ := strings.Cut(a, "=")
			args = append(args[:i+1], append([]string{v}, args[i+1:]...)...)
			a = k
		}
		switch a {
		case "-X", "--request":
			d.Method = strings.ToUpper(next())
		case "-H", "--header":
			h := next()
			k, v, ok := strings.Cut(h, ":")
			if !ok {
				k, _, _ = strings.Cut(h, ";")
			}
			d.Headers = append(d.Headers, apiclient.KV{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
		case "-d", "--data", "--data-ascii", "--data-binary", "--data-raw", "--json":
			v := next()
			if a == "--json" {
				d.Headers = append(d.Headers, apiclient.KV{Name: "Content-Type", Value: "application/json"})
			}
			if strings.HasPrefix(v, "@") && a != "--data-raw" {
				res.note("the body file %s was not read (paste its content)", v[1:])
				continue
			}
			data = append(data, v)
		case "--data-urlencode":
			v := next()
			k, val, ok := strings.Cut(v, "=")
			if ok {
				v = k + "=" + url.QueryEscape(val)
			} else {
				v = url.QueryEscape(v)
			}
			data = append(data, v)
			urlencode = true
		case "-F", "--form", "--form-string":
			v := next()
			k, val, _ := strings.Cut(v, "=")
			if a != "--form-string" && strings.HasPrefix(val, "@") {
				path, _, _ := strings.Cut(val[1:], ";")
				forms = append(forms, apiclient.KV{Name: k, File: path})
				res.note("the file %s of the field %s was not read (attach it again)", path, k)
			} else {
				forms = append(forms, apiclient.KV{Name: k, Value: val})
			}
		case "-u", "--user":
			user = next()
		case "-b", "--cookie":
			v := next()
			if strings.Contains(v, "=") {
				d.Headers = append(d.Headers, apiclient.KV{Name: "Cookie", Value: v, Secret: true})
			}
		case "-A", "--user-agent":
			d.Headers = append(d.Headers, apiclient.KV{Name: "User-Agent", Value: next()})
		case "-e", "--referer":
			d.Headers = append(d.Headers, apiclient.KV{Name: "Referer", Value: next()})
		case "-G", "--get":
			get = true
		case "-L", "--location":
			d.Follow = true
		case "-I", "--head":
			d.Method = "HEAD"
		case "--url":
			rawURL = next()
		case "--oauth2-bearer":
			d.Auth = apiclient.Auth{Type: apiclient.AuthBearer, Token: next()}
		default:
			if ignoredValue[a] {
				next()
			} else if !strings.HasPrefix(a, "-") && rawURL == "" {
				rawURL = a
			}
		}
	}
	if rawURL == "" {
		return nil, fmt.Errorf("no URL")
	}
	if !strings.Contains(rawURL, "://") && !strings.HasPrefix(rawURL, "{{") {
		rawURL = "http://" + rawURL
	}
	d.URL = rawURL
	body := strings.Join(data, "&")
	switch {
	case get && body != "":
		sep := "?"
		if strings.Contains(d.URL, "?") {
			sep = "&"
		}
		d.URL += sep + body
		body = ""
	case len(forms) > 0:
		d.Body = apiclient.Body{Type: apiclient.BodyMultipart, Fields: forms}
	case body != "":
		ct := headerValue(d.Headers, "Content-Type")
		if ct == "" && (urlencode || !strings.HasPrefix(strings.TrimSpace(body), "{") && !strings.HasPrefix(strings.TrimSpace(body), "[")) {
			if q, err := url.ParseQuery(body); err == nil && len(q) > 0 && !strings.ContainsAny(body, "{}[]\n") {
				var fs []apiclient.KV
				for _, p := range strings.Split(body, "&") {
					k, v, _ := strings.Cut(p, "=")
					uk, _ := url.QueryUnescape(k)
					uv, _ := url.QueryUnescape(v)
					fs = append(fs, apiclient.KV{Name: uk, Value: uv})
				}
				d.Body = apiclient.Body{Type: apiclient.BodyForm, Fields: fs}
				break
			}
		}
		d.Body = bodyFor(body, ct)
	}
	if d.Method == "" {
		d.Method = "GET"
		if d.Body.Type != apiclient.BodyNone {
			d.Method = "POST"
		}
	}
	d.Params = paramsOf(d.URL)
	// a Basic or Bearer Authorization header becomes the authorization (so it is stored as a secret)
	var keep []apiclient.KV
	for _, h := range d.Headers {
		if strings.EqualFold(h.Name, "Authorization") {
			v := strings.TrimSpace(h.Value)
			if t, ok := strings.CutPrefix(v, "Bearer "); ok {
				d.Auth = apiclient.Auth{Type: apiclient.AuthBearer, Token: strings.TrimSpace(t)}
				continue
			}
			if b, ok := strings.CutPrefix(v, "Basic "); ok {
				if raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b)); err == nil {
					u, p, _ := strings.Cut(string(raw), ":")
					d.Auth = apiclient.Auth{Type: apiclient.AuthBasic, User: u, Password: p}
					continue
				}
			}
			h.Secret = true
		}
		keep = append(keep, h)
	}
	d.Headers = keep
	if user != "" {
		applyAuth(&d, user, "basic")
	}
	return &Item{Kind: "rest", Name: requestName(d.Method, d.URL), Request: &d}, nil
}
