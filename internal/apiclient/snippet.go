package apiclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// Snippet languages.
var SnippetLangs = []string{"curl", "httpie", "go", "fetch", "python"}

// SnippetSource replaces the sealed values of a source with placeholders ("<token>"), and, unless includeTyped,
// the secrets typed in the draft too, so a snippet never holds a stored secret.
func SnippetSource(src *Source, includeTyped bool) *Source {
	out := *src
	out.Placeholders = true
	ph := func(slot string) string {
		switch slot {
		case SlotToken:
			return "<token>"
		case SlotPassword:
			return "<password>"
		case SlotAPIKey:
			return "<api-key>"
		}
		return "<" + strings.TrimPrefix(slot, "header.") + ">"
	}
	mask := func(m map[string]SecretValue) map[string]SecretValue {
		o := map[string]SecretValue{}
		for k, v := range m {
			v.Value = ph(k)
			o[k] = v
		}
		return o
	}
	out.Saved = mask(src.Saved)
	out.Chain = nil
	for _, l := range src.Chain {
		l.Secrets = mask(l.Secrets)
		out.Chain = append(out.Chain, l)
	}
	vars := func(m map[string]Var) map[string]Var {
		o := map[string]Var{}
		for k, v := range m {
			if v.Secret {
				v.Value = "<" + k + ">"
			}
			o[k] = v
		}
		return o
	}
	out.Env, out.Global = vars(src.Env), vars(src.Global)
	if !includeTyped {
		d := src.Draft
		typed := func(v string) bool { return v != "" && !strings.Contains(v, "{{") }
		a := d.Auth
		if !a.Stored {
			if typed(a.Token) {
				a.Token = "<token>"
			}
			if typed(a.Password) {
				a.Password = "<password>"
			}
			if typed(a.Value) {
				a.Value = "<api-key>"
			}
		}
		d.Auth = a
		var hs []KV
		for _, h := range d.Headers {
			if h.Secret && !h.Stored && typed(h.Value) {
				h.Value = "<" + lower(h.Name) + ">"
			}
			hs = append(hs, h)
		}
		d.Headers = hs
		out.Draft = d
	}
	return &out
}

func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func headerList(h http.Header) [][2]string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out [][2]string
	for _, k := range keys {
		for _, v := range h[k] {
			out = append(out, [2]string{k, v})
		}
	}
	return out
}

// Snippet renders a prepared request as code. d is the draft it came from (multipart fields are written as fields).
func Snippet(lang string, p *Prepared, d Draft) (string, error) {
	multipart := d.Body.Type == BodyMultipart && !p.GraphQLBody
	form := d.Body.Type == BodyForm && !p.GraphQLBody
	hs := headerList(p.Header)
	if multipart {
		var keep [][2]string
		for _, h := range hs {
			if !strings.EqualFold(h[0], "Content-Type") {
				keep = append(keep, h)
			}
		}
		hs = keep
	}
	body := string(p.Body)
	url := p.URL.String()
	var b strings.Builder
	switch lang {
	case "curl":
		fmt.Fprintf(&b, "curl -X %s %s", p.Method, shq(url))
		for _, h := range hs {
			fmt.Fprintf(&b, " \\\n  -H %s", shq(h[0]+": "+h[1]))
		}
		switch {
		case multipart:
			for _, f := range d.Body.Fields {
				if f.Disabled || f.Name == "" {
					continue
				}
				if f.File != "" {
					fmt.Fprintf(&b, " \\\n  -F %s", shq(f.Name+"=@"+f.File))
				} else {
					fmt.Fprintf(&b, " \\\n  -F %s", shq(f.Name+"="+f.Value))
				}
			}
		case body != "":
			fmt.Fprintf(&b, " \\\n  --data-raw %s", shq(body))
		}
		if p.Follow {
			b.WriteString(" \\\n  -L")
		}
	case "httpie":
		fmt.Fprintf(&b, "http")
		if multipart || form {
			b.WriteString(" --form")
		}
		if p.Follow {
			b.WriteString(" --follow")
		}
		fmt.Fprintf(&b, " %s %s", p.Method, shq(url))
		items, raw := httpieBody(p, d, multipart, form, body)
		for _, h := range hs {
			if strings.EqualFold(h[0], "Content-Type") && (items != nil || multipart || form) && !raw {
				continue
			}
			fmt.Fprintf(&b, " %s", shq(h[0]+":"+h[1]))
		}
		for _, it := range items {
			fmt.Fprintf(&b, " %s", it)
		}
		if raw {
			fmt.Fprintf(&b, " --raw %s", shq(body))
		}
	case "go":
		b.WriteString("package main\n\nimport (\n\t\"fmt\"\n\t\"io\"\n\t\"net/http\"\n")
		if body != "" && !multipart {
			b.WriteString("\t\"strings\"\n")
		}
		b.WriteString(")\n\nfunc main() {\n")
		if body != "" && !multipart {
			fmt.Fprintf(&b, "\tbody := strings.NewReader(%s)\n", strconv.Quote(body))
			fmt.Fprintf(&b, "\treq, err := http.NewRequest(%q, %q, body)\n", p.Method, url)
		} else {
			fmt.Fprintf(&b, "\treq, err := http.NewRequest(%q, %q, nil)\n", p.Method, url)
		}
		b.WriteString("\tif err != nil {\n\t\tpanic(err)\n\t}\n")
		for _, h := range hs {
			fmt.Fprintf(&b, "\treq.Header.Add(%q, %q)\n", h[0], h[1])
		}
		b.WriteString("\tresp, err := http.DefaultClient.Do(req)\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\tdefer resp.Body.Close()\n")
		b.WriteString("\tb, _ := io.ReadAll(resp.Body)\n\tfmt.Println(resp.Status)\n\tfmt.Println(string(b))\n}\n")
	case "fetch":
		fmt.Fprintf(&b, "const res = await fetch(%s, {\n  method: %s,\n", jsq(url), jsq(p.Method))
		if len(hs) > 0 {
			b.WriteString("  headers: {\n")
			for _, h := range hs {
				fmt.Fprintf(&b, "    %s: %s,\n", jsq(h[0]), jsq(h[1]))
			}
			b.WriteString("  },\n")
		}
		if multipart {
			b.WriteString("  body: (() => {\n    const f = new FormData()\n")
			for _, f := range d.Body.Fields {
				if f.Disabled || f.Name == "" {
					continue
				}
				if f.File != "" {
					fmt.Fprintf(&b, "    f.append(%s, fileInput.files[0]) // %s\n", jsq(f.Name), f.File)
				} else {
					fmt.Fprintf(&b, "    f.append(%s, %s)\n", jsq(f.Name), jsq(f.Value))
				}
			}
			b.WriteString("    return f\n  })(),\n")
		} else if body != "" {
			fmt.Fprintf(&b, "  body: %s,\n", jsq(body))
		}
		if !p.Follow {
			b.WriteString("  redirect: 'manual',\n")
		}
		b.WriteString("})\nconsole.log(res.status, await res.text())\n")
	case "python":
		b.WriteString("import requests\n\n")
		if len(hs) > 0 {
			b.WriteString("headers = {\n")
			for _, h := range hs {
				fmt.Fprintf(&b, "    %s: %s,\n", pyq(h[0]), pyq(h[1]))
			}
			b.WriteString("}\n")
		}
		args := []string{pyq(p.Method), pyq(url)}
		if len(hs) > 0 {
			args = append(args, "headers=headers")
		}
		if multipart {
			var data, files []string
			for _, f := range d.Body.Fields {
				if f.Disabled || f.Name == "" {
					continue
				}
				if f.File != "" {
					files = append(files, fmt.Sprintf("%s: open(%s, 'rb')", pyq(f.Name), pyq(f.File)))
				} else {
					data = append(data, fmt.Sprintf("%s: %s", pyq(f.Name), pyq(f.Value)))
				}
			}
			args = append(args, "data={"+strings.Join(data, ", ")+"}", "files={"+strings.Join(files, ", ")+"}")
		} else if body != "" {
			fmt.Fprintf(&b, "data = %s\n", pyq(body))
			args = append(args, "data=data.encode()")
		}
		args = append(args, "allow_redirects="+map[bool]string{true: "True", false: "False"}[p.Follow])
		fmt.Fprintf(&b, "\nresp = requests.request(%s)\nprint(resp.status_code)\nprint(resp.text)\n", strings.Join(args, ", "))
	default:
		return "", refuse(RefusedInput, "%q is not a snippet language (%s)", lang, strings.Join(SnippetLangs, ", "))
	}
	return b.String(), nil
}

func jsq(s string) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func pyq(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`, "\n", `\n`, "\r", `\r`).Replace(s) + "'"
}

// httpieBody turns a body into HTTPie request items: a flat JSON object becomes name=value (strings) and name:=json
// (anything else); form fields become name=value and files name@path; other bodies are sent raw.
func httpieBody(p *Prepared, d Draft, multipart, form bool, body string) ([]string, bool) {
	if body == "" && !multipart {
		return nil, false
	}
	var items []string
	if multipart || form {
		for _, f := range d.Body.Fields {
			if f.Disabled || f.Name == "" {
				continue
			}
			if f.File != "" {
				items = append(items, shq(escapeItem(f.Name)+"@"+f.File))
			} else {
				items = append(items, shq(escapeItem(f.Name)+"="+f.Value))
			}
		}
		return items, false
	}
	if !strings.Contains(strings.ToLower(p.Header.Get("Content-Type")), "json") {
		return nil, true
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal([]byte(body), &obj) != nil || len(obj) == 0 {
		return nil, true
	}
	keys := orderedKeys(body)
	for _, k := range keys {
		v := obj[k]
		var s string
		if json.Unmarshal(v, &s) == nil {
			items = append(items, shqIfNeeded(escapeItem(k)+"="+s))
		} else {
			items = append(items, shqIfNeeded(escapeItem(k)+":="+string(v)))
		}
	}
	return items, false
}

// orderedKeys lists a JSON object's keys in the order they appear.
func orderedKeys(body string) []string {
	dec := json.NewDecoder(strings.NewReader(body))
	var keys []string
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return keys
		}
		k, _ := t.(string)
		keys = append(keys, k)
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return keys
		}
	}
	return keys
}

func escapeItem(name string) string {
	return strings.NewReplacer(`\`, `\\`, ":", `\:`, "=", `\=`, "@", `\@`).Replace(name)
}

func shqIfNeeded(s string) string {
	if strings.ContainsAny(s, " \t'\"$`\\!*?[]{}()<>|&;#~") {
		return shq(s)
	}
	return s
}
