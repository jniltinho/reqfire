package apiclient

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

var local = Policy{Targets: []string{"127.0.0.1"}}

func prepLocal(t *testing.T, d Draft) *Prepared {
	t.Helper()
	p, err := Prepare(&Source{Draft: d}, Limits{RequestBytes: 1 << 20}, local)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSendRecordsWhatWasSent(t *testing.T) {
	var gotMethod, gotHeader, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotMethod, gotHeader, gotBody = r.Method, r.Header.Get("X-Trace"), string(b)
		w.Header().Set("Content-Type", "application/json")
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		w.WriteHeader(201)
		w.Write([]byte(`{"data":{"status":"pending","token":"t1"}}`))
	}))
	defer srv.Close()
	p := prepLocal(t, Draft{Method: "POST", URL: srv.URL + "/orders", Headers: []KV{{Name: "X-Trace", Value: "7"}},
		Body: Body{Type: BodyJSON, Raw: `{"a":1}`},
		Checks: []Check{{Kind: "json", Path: "data.status", Value: "approved"}, {Kind: "status", Value: "2xx"},
			{Kind: "header", Path: "content-type", Op: "exists"}, {Kind: "time", Value: "0"}},
		Captures: []Capture{{Var: "token", Path: "data.token"}, {Var: "x", Path: "data.missing"}}})
	r := Send(context.Background(), local, p, 1<<20, nil)
	if r.ErrorClass != "" || r.Status != 201 || r.StatusLine() != "201 Created" {
		t.Fatalf("%+v", r)
	}
	if gotMethod != "POST" || gotHeader != "7" || gotBody != `{"a":1}` {
		t.Fatalf("server saw %s %s %s", gotMethod, gotHeader, gotBody)
	}
	if len(r.Cookies) != 1 || r.Cookies[0].Name != "sid" || r.Body == "" || r.Timing.Total <= 0 {
		t.Fatalf("%+v", r)
	}
	Evaluate(p, r)
	if r.Checks[0].Passed || r.Checks[0].Reason != "data.status is pending, expected approved" {
		t.Fatalf("%+v", r.Checks[0])
	}
	if !r.Checks[1].Passed || !r.Checks[2].Passed || r.Checks[3].Passed || !strings.Contains(r.Checks[3].Reason, "expected below 0 ms") {
		t.Fatalf("%+v", r.Checks)
	}
	if !r.Captures[0].Found || r.Captures[0].Value != "t1" || r.Captures[1].Found || !strings.Contains(r.Captures[1].Note, "not found") {
		t.Fatalf("%+v", r.Captures)
	}
}

func TestSendTruncates(t *testing.T) {
	big := strings.Repeat("a", 12<<10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("chunked") == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(big)))
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(big))
	}))
	defer srv.Close()
	p := prepLocal(t, Draft{URL: srv.URL, Checks: []Check{{Kind: "json", Path: "a", Op: "exists"}}})
	r := Send(context.Background(), local, p, 5<<10, nil)
	if !r.Truncated || len(r.Raw()) != 5<<10 || r.Size != 12<<10 || !r.SizeKnown {
		t.Fatalf("truncated=%v len=%d size=%d known=%v", r.Truncated, len(r.Raw()), r.Size, r.SizeKnown)
	}
	Evaluate(p, r)
	if r.Checks[0].Reason != "response truncated" {
		t.Fatalf("%+v", r.Checks)
	}
	p = prepLocal(t, Draft{URL: srv.URL + "?chunked=1"})
	r = Send(context.Background(), local, p, 5<<10, nil)
	if !r.Truncated || r.SizeKnown || r.Size != 5<<10 {
		t.Fatalf("chunked: %+v", r.Size)
	}
}

func TestSendCancelAndRefusedRedirect(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redir" {
			http.Redirect(w, r, "http://localhost:1/x", http.StatusFound)
			return
		}
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(100 * time.Millisecond); cancel() }()
	r := Send(ctx, local, prepLocal(t, Draft{URL: srv.URL + "/slow"}), 1<<20, nil)
	if r.ErrorClass != "cancelled" {
		t.Fatalf("%+v", r)
	}
	r = Send(context.Background(), local, prepLocal(t, Draft{URL: srv.URL + "/redir", Follow: true}), 1<<20, nil)
	if r.ErrorClass != RefusedHost || !strings.Contains(r.Error, "localhost") {
		t.Fatalf("%+v", r)
	}
}

func TestSendTLSDetails(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	p := prepLocal(t, Draft{URL: srv.URL})
	// the test server's certificate is self-signed: trust it for this test only
	pol := local
	pol.TLS = srv.Client().Transport.(*http.Transport).TLSClientConfig
	r := Send(context.Background(), pol, p, 1<<20, nil)
	if r.TLS == nil || r.TLS.Version == "" || r.Timing.TLS <= 0 {
		t.Fatalf("%+v", r)
	}
}
