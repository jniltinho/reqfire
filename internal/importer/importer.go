// Package importer reads the request files of base/ (a URL line followed by a JSON body, repeated) and browser
// cookie exports (a JSON array of cookies).
package importer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Block is one request of a request file.
type Block struct {
	Line   int    `json:"line"`
	URL    string `json:"url"`
	Body   string `json:"body"`
	Name   string `json:"name"`
	Error  string `json:"error,omitempty"`
	Method string `json:"method"`
}

// ParseRequests reads blocks: a line starting with http(s):// then everything up to the next URL line is the body.
// Each body must be valid JSON (an empty body means a GET).
func ParseRequests(data []byte) []Block {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var out []Block
	var cur *Block
	var body []string
	flush := func() {
		if cur == nil {
			return
		}
		b := strings.TrimSpace(strings.Join(body, "\n"))
		cur.Body = b
		cur.Method = "POST"
		if b == "" {
			cur.Method = "GET"
		} else if err := validJSON(b); err != nil {
			cur.Error = err.Error()
		}
		out = append(out, *cur)
		cur, body = nil, nil
	}
	for i, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") {
			flush()
			cur = &Block{Line: i + 1, URL: t, Name: nameOf(t)}
			continue
		}
		if cur != nil {
			body = append(body, ln)
		}
	}
	flush()
	return out
}

func nameOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	p := strings.Trim(u.Path, "/")
	if p == "" {
		return u.Host
	}
	return strings.ReplaceAll(p, "/", "-")
}

// validJSON reports the error with its line and column.
func validJSON(s string) error {
	d := json.NewDecoder(strings.NewReader(s))
	var v any
	if err := d.Decode(&v); err != nil {
		if se, ok := err.(*json.SyntaxError); ok {
			line, col := position(s, se.Offset)
			return fmt.Errorf("invalid JSON at line %d, column %d: %s", line, col, se.Error())
		}
		return fmt.Errorf("invalid JSON: %s", err.Error())
	}
	if d.More() {
		return fmt.Errorf("invalid JSON: more than one document")
	}
	return nil
}

func position(s string, off int64) (int, int) {
	line, col := 1, 1
	for i, r := range s {
		if int64(i) >= off {
			break
		}
		if r == '\n' {
			line, col = line+1, 1
		} else {
			col++
		}
	}
	return line, col
}

// Cookie is one cookie of a browser export.
type Cookie struct {
	Name           string   `json:"name"`
	Value          string   `json:"value"`
	Domain         string   `json:"domain"`
	Path           string   `json:"path"`
	Secure         bool     `json:"secure"`
	HostOnly       bool     `json:"hostOnly"`
	ExpirationDate *float64 `json:"expirationDate"`
}

// Expired tells whether the cookie has an expiration in the past.
func (c Cookie) Expired(now time.Time) bool {
	return c.ExpirationDate != nil && *c.ExpirationDate > 0 && time.Unix(int64(*c.ExpirationDate), 0).Before(now)
}

// ParseCookies reads a JSON array of cookies as exported by browser extensions.
func ParseCookies(data []byte) ([]Cookie, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '[' {
		return nil, fmt.Errorf("not a cookie export (a JSON array is expected)")
	}
	var cs []Cookie
	if err := json.Unmarshal(data, &cs); err != nil {
		return nil, fmt.Errorf("cookie export: %w", err)
	}
	for _, c := range cs {
		if c.Name == "" || c.Domain == "" {
			return nil, fmt.Errorf("cookie export: every cookie needs a name and a domain")
		}
	}
	return cs, nil
}

// Matches tells whether the cookie would be sent to the URL.
func (c Cookie) Matches(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	d := strings.ToLower(strings.TrimPrefix(c.Domain, "."))
	if c.HostOnly && !strings.HasPrefix(c.Domain, ".") {
		if host != d {
			return false
		}
	} else if host != d && !strings.HasSuffix(host, "."+d) {
		return false
	}
	p := c.Path
	if p == "" {
		p = "/"
	}
	up := u.Path
	if up == "" {
		up = "/"
	}
	return strings.HasPrefix(up, p) || strings.HasPrefix(up+"/", p)
}

// Header builds a Cookie header value.
func Header(cs []Cookie) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// Domain is the most common cookie domain of an export, without the leading dot.
func Domain(cs []Cookie) string {
	count := map[string]int{}
	best := ""
	for _, c := range cs {
		d := strings.TrimPrefix(c.Domain, ".")
		count[d]++
		if count[d] > count[best] {
			best = d
		}
	}
	return best
}
