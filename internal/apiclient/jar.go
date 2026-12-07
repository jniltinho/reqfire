package apiclient

import (
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// JarCookie is one cookie of a session, as stored.
type JarCookie struct {
	Name     string    `json:"name"`
	Value    string    `json:"value"`
	Domain   string    `json:"domain"`
	HostOnly bool      `json:"host_only"`
	Path     string    `json:"path"`
	Secure   bool      `json:"secure"`
	HTTPOnly bool      `json:"http_only"`
	Expires  time.Time `json:"expires,omitzero"`
}

// Jar is a cookie session that can be listed, edited and stored (net/http/cookiejar cannot). It follows the usual
// browser rules: a cookie goes back to its host (or domain and subdomains), under its path, over HTTPS when Secure,
// until it expires.
type Jar struct {
	mu      sync.Mutex
	cookies []JarCookie
	now     func() time.Time
}

// NewJar is a session holding cookies (nil for an empty one).
func NewJar(cookies []JarCookie) *Jar {
	return &Jar{cookies: append([]JarCookie(nil), cookies...), now: time.Now}
}

// List returns the live cookies.
func (j *Jar) List() []JarCookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.expire()
	return append([]JarCookie{}, j.cookies...)
}

// Replace sets the whole content (an edit in the console).
func (j *Jar) Replace(cs []JarCookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.cookies = nil
	for _, c := range cs {
		c.Domain = strings.ToLower(strings.TrimPrefix(c.Domain, "."))
		if c.Path == "" {
			c.Path = "/"
		}
		if c.Name != "" && c.Domain != "" {
			j.cookies = append(j.cookies, c)
		}
	}
}

func (j *Jar) expire() {
	now := j.now()
	keep := j.cookies[:0]
	for _, c := range j.cookies {
		if c.Expires.IsZero() || c.Expires.After(now) {
			keep = append(keep, c)
		}
	}
	j.cookies = keep
}

func defaultPath(p string) string {
	if p == "" || p[0] != '/' {
		return "/"
	}
	i := strings.LastIndex(p, "/")
	if i == 0 {
		return "/"
	}
	return p[:i]
}

// SetCookies keeps the cookies a response set.
func (j *Jar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	host := strings.ToLower(u.Hostname())
	now := j.now()
	for _, ck := range cookies {
		c := JarCookie{Name: ck.Name, Value: ck.Value, Path: ck.Path, Secure: ck.Secure, HTTPOnly: ck.HttpOnly}
		if c.Path == "" || c.Path[0] != '/' {
			c.Path = defaultPath(u.Path)
		}
		d := strings.ToLower(strings.TrimPrefix(ck.Domain, "."))
		switch {
		case d == "" || net.ParseIP(host) != nil:
			c.Domain, c.HostOnly = host, true
		case host == d || strings.HasSuffix(host, "."+d):
			c.Domain = d
		default:
			continue // a domain the host does not belong to
		}
		switch {
		case ck.MaxAge < 0:
			c.Expires = now.Add(-time.Second)
		case ck.MaxAge > 0:
			c.Expires = now.Add(time.Duration(ck.MaxAge) * time.Second)
		case !ck.Expires.IsZero():
			c.Expires = ck.Expires
		}
		replaced := false
		for i := range j.cookies {
			o := j.cookies[i]
			if o.Name == c.Name && o.Domain == c.Domain && o.Path == c.Path {
				j.cookies[i], replaced = c, true
			}
		}
		if !replaced {
			j.cookies = append(j.cookies, c)
		}
	}
	j.expire()
}

// Cookies returns the cookies to send to u.
func (j *Jar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.expire()
	host := strings.ToLower(u.Hostname())
	path := u.Path
	if path == "" {
		path = "/"
	}
	secure := u.Scheme == "https" || u.Scheme == "wss"
	var out []*http.Cookie
	for _, c := range j.cookies {
		if c.HostOnly && host != c.Domain || !c.HostOnly && host != c.Domain && !strings.HasSuffix(host, "."+c.Domain) {
			continue
		}
		if c.Path != "/" && path != c.Path && !strings.HasPrefix(path, strings.TrimSuffix(c.Path, "/")+"/") {
			continue
		}
		if c.Secure && !secure {
			continue
		}
		out = append(out, &http.Cookie{Name: c.Name, Value: c.Value})
	}
	return out
}
