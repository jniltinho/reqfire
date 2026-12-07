package probe

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/engine"
)

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", 100<<10)))
	}))
	defer srv.Close()
	res, err := Run(context.Background(), &engine.Request{Name: "p", URL: srv.URL}, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Results) != 3 || !res.Results[0].Cold || res.Results[1].Cold {
		t.Fatalf("%+v", res.Results)
	}
	// every repetition keeps its headers and the start of its body, not only the last one
	for i, o := range res.Results {
		if len(o.Headers) == 0 || len(o.Body) != PreviewBytes {
			t.Fatalf("request %d: %d headers, %d body bytes", i+1, len(o.Headers), len(o.Body))
		}
	}
	last := res.Results[2]
	if !last.Truncated || len(last.Body) != PreviewBytes || last.Bytes != 100<<10 || last.Status != 200 {
		t.Fatal(last.Truncated, len(last.Body), last.Bytes)
	}
	if res.Phases["total"].Max < res.Phases["total"].Min {
		t.Fatal(res.Phases)
	}
	bad, err := Run(context.Background(), &engine.Request{Name: "p", URL: "http://no-such-host.invalid/"}, 1, nil)
	if err != nil || bad.Results[0].ErrClass != engine.ErrDNS {
		t.Fatal(err, bad.Results[0])
	}
	if _, err := Run(context.Background(), &engine.Request{Name: "p", URL: srv.URL}, 51, nil); err == nil {
		t.Fatal("51 accepted")
	}
}

// Each repetition is reported as it ends, and cancelling stops the probe with the finished ones kept.
func TestRunEachAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var seen []int
	res, err := RunEach(ctx, &engine.Request{Name: "p", URL: srv.URL}, 10, nil, func(i int, o One) {
		seen = append(seen, i)
		if i == 1 {
			cancel()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Cancelled || len(res.Results) != 2 || len(seen) != 2 || res.Count != 10 {
		t.Fatalf("cancelled %v, %d results, seen %v, count %d", res.Cancelled, len(res.Results), seen, res.Count)
	}
	if res.Phases["total"].Mean <= 0 {
		t.Fatal(res.Phases)
	}
}

// The TLS details come from the negotiated connection and the server's certificate.
func TestTLSOf(t *testing.T) {
	if TLSOf(nil) != nil {
		t.Fatal("plain HTTP has no TLS")
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	in := TLSOf(resp.TLS)
	if in.Version == "" || in.Cipher == "" || in.KeyExchange == "" || in.Subject == "" || in.Issuer == "" || in.PublicKey == "" ||
		in.Chain < 1 || !in.NotAfter.After(in.NotBefore) {
		t.Fatalf("%+v", in)
	}
}
