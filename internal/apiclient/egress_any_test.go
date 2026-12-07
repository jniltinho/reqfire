package apiclient

import (
	"context"
	"net/http/httptrace"
	"net/url"
	"testing"
)

// With AnyHost the hostname layer lets every host through; the address layer still refuses loopback and
// link-local (cloud metadata) unless that address is itself authorized.
func TestPolicyAnyHost(t *testing.T) {
	p := Policy{AnyHost: true}
	for _, raw := range []string{"https://api.example.org/x", "wss://stream.example.net/"} {
		u, _ := url.Parse(raw)
		if err := p.CheckURL(u); err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
	}
	u, _ := url.Parse("ftp://files.example.org/")
	if err := p.CheckURL(u); err == nil {
		t.Fatal("ftp allowed")
	}
	for _, addr := range []string{"127.0.0.1:80", "169.254.169.254:80", "[::1]:80"} {
		_, err := p.DialContext(context.Background(), "tcp", addr)
		if r, ok := AsRefusal(err); !ok || r.Class != RefusedAddr {
			t.Fatalf("%s: want an address refusal, got %v", addr, err)
		}
	}
	// off: the hostname layer refuses an unlisted host and names both ways out
	u2, _ := url.Parse("https://api.example.org/x")
	err := Policy{}.CheckURL(u2)
	if r, ok := AsRefusal(err); !ok || r.Class != RefusedHost {
		t.Fatalf("off: %v", err)
	}
}

// The policy dialer resolves names itself and reports the lookup to the request's trace (the DNS timing).
func TestDialReportsDNS(t *testing.T) {
	var started, done bool
	ctx := httptrace.WithClientTrace(context.Background(), &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { started = true },
		DNSDone:  func(httptrace.DNSDoneInfo) { done = true },
	})
	_, _ = Policy{AnyHost: true}.DialContext(ctx, "tcp", "localhost:1")
	if !started || !done {
		t.Fatalf("dns trace: start=%v done=%v", started, done)
	}
}
