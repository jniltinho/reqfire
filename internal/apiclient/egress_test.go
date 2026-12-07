package apiclient

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type stubResolver map[string][]string

func (s stubResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips, ok := s[host]
	if !ok {
		return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
	}
	var out []net.IPAddr
	for _, ip := range ips {
		out = append(out, net.IPAddr{IP: net.ParseIP(ip)})
	}
	return out, nil
}

func refusedClass(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("expected a refusal")
	}
	r, ok := AsRefusal(err)
	if !ok {
		t.Fatalf("not a refusal: %v", err)
	}
	return r.Class
}

func TestPolicyAddressLayer(t *testing.T) {
	p := Policy{Targets: []string{"api.example.org", "*.corp.example"}, Resolver: stubResolver{
		"api.example.org":   {"169.254.169.254"},
		"loop.corp.example": {"127.0.0.1"},
	}}
	if _, err := p.DialContext(context.Background(), "tcp", "api.example.org:80"); refusedClass(t, err) != RefusedAddr {
		t.Fatal("metadata address must be refused")
	}
	if _, err := p.DialContext(context.Background(), "tcp", "loop.corp.example:80"); refusedClass(t, err) != RefusedAddr {
		t.Fatal("loopback must be refused")
	}
	// the loopback address authorized by itself is allowed
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	p.Targets = append(p.Targets, "127.0.0.1")
	c, err := p.DialContext(context.Background(), "tcp", u.Host)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestPolicyIgnoresProxyAndChecksURL(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits++ }))
	defer srv.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("http_proxy", "http://127.0.0.1:1")
	p := Policy{Targets: []string{"127.0.0.1"}}
	resp, err := p.Client(p.Transport(), false).Get(srv.URL)
	if err != nil {
		t.Fatalf("proxy setting must be ignored: %v", err)
	}
	resp.Body.Close()
	if hits != 1 {
		t.Fatal("request did not reach the server")
	}
	for raw, class := range map[string]string{"ftp://127.0.0.1/x": RefusedInput, "http://other.example/x": RefusedHost, "http:///x": RefusedInput} {
		u, _ := url.Parse(raw)
		if got := refusedClass(t, p.CheckURL(u)); got != class {
			t.Fatalf("%s: %s, want %s", raw, got, class)
		}
	}
}

func TestPolicyRedirectToAnotherAuthorizedHost(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1), http.StatusFound)
	}))
	defer srv.Close()
	p := Policy{Targets: []string{"127.0.0.1", "localhost"}}
	_, err := p.Client(p.Transport(), true).Get(srv.URL)
	if err == nil || !strings.Contains(err.Error(), "redirect to another host refused") {
		t.Fatalf("redirect to another (authorized) host must be refused: %v", err)
	}
}

func TestErrorClass(t *testing.T) {
	if ErrorClass(&net.DNSError{Err: "x", Name: "h"}) != "dns" || ErrorClass(context.Canceled) != "cancelled" || ErrorClass(refuse(RefusedSecret, "x")) != RefusedSecret {
		t.Fatal("classes")
	}
}

func TestHostHeaderOverride(t *testing.T) {
	u, _ := url.Parse("https://api.example.org/x")
	if refusedClass(t, CheckHostHeader(u, "Host", "internal.local")) != RefusedInput {
		t.Fatal("class")
	}
	if CheckHostHeader(u, "host", "API.example.org") != nil || CheckHostHeader(u, "X-Host", "internal.local") != nil {
		t.Fatal("same host or other header must pass")
	}
}
