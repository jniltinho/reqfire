package logs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fake console: /auth/login gives a cookie; the first proxied call after a login is refused once (expired).
func fakeConsole(t *testing.T, logins *atomic.Int64) *httptest.Server {
	var expired atomic.Bool
	expired.Store(true)
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("osd-xsrf") != "true" {
			w.WriteHeader(400)
			return
		}
		switch {
		case r.URL.Path == "/auth/login":
			var in map[string]string
			json.NewDecoder(r.Body).Decode(&in)
			if in["password"] != "pw" {
				w.WriteHeader(401)
				return
			}
			logins.Add(1)
			http.SetCookie(w, &http.Cookie{Name: "security_authentication", Value: "s" + in["username"]})
			expired.Store(false)
		case r.URL.Path == "/api/console/proxy":
			if !strings.Contains(r.Header.Get("Cookie"), "security_authentication=suser") || expired.Load() {
				w.WriteHeader(401)
				return
			}
			p := r.URL.Query().Get("path")
			b, _ := io.ReadAll(r.Body)
			switch {
			case strings.Contains(p, "_field_caps"):
				w.Write([]byte(`{"fields":{"loglevel.keyword":{"keyword":{"type":"keyword","aggregatable":true}},
					"message.keyword":{"keyword":{"type":"keyword","aggregatable":true}},
					"duration_seconds":{"text":{"type":"text","aggregatable":false}},
					"duration_seconds.keyword":{"keyword":{"type":"keyword","aggregatable":true}},
					"requestId.keyword":{"keyword":{"type":"keyword","aggregatable":true}}}}`))
			case strings.Contains(p, "_count"):
				w.Write([]byte(`{"count":42}`))
			case strings.Contains(string(b), "docvalue_fields"):
				w.Write([]byte(`{"hits":{"total":{"value":2},"hits":[
					{"fields":{"@timestamp":["2026-12-03T10:00:00.500Z"],"duration_seconds.keyword":["2"],"requestId.keyword":["91"]}},
					{"fields":{"@timestamp":["2026-12-03T10:00:01.200Z"],"duration_seconds.keyword":["4"],"requestId.keyword":["92"]}}]}}`))
			default:
				if !strings.Contains(string(b), `"loglevel.keyword"`) {
					t.Errorf("level aggregation should use the keyword field: %s", b)
				}
				w.Write([]byte(`{"hits":{"total":{"value":3},"hits":[{"_source":{"@timestamp":"2026-12-03T10:00:00Z","loglevel":"ERROR","message":"boom","duration_seconds":"3"}}]},
					"aggregations":{"hist":{"buckets":[{"key":1796292000000,"doc_count":2,"lvl":{"buckets":[{"key":"ERROR","doc_count":1}]}},{"key":1796292001000,"doc_count":1,"lvl":{"buckets":[]}}]},
					"levels":{"buckets":[{"key":"ERROR","doc_count":1},{"key":"INFO","doc_count":2}]},
					"top":{"buckets":[{"key":"boom","doc_count":1}]},"errors":{"top":{"buckets":[{"key":"boom","doc_count":1}]}}}}`))
			}
		default:
			w.WriteHeader(404)
		}
	}))
}

func TestLoginRenewAndFetch(t *testing.T) {
	var logins atomic.Int64
	srv := fakeConsole(t, &logins)
	defer srv.Close()
	var stored string
	cl := New(Conn{BaseURL: srv.URL, AuthType: AuthLogin, Username: "user", Secret: "pw", Session: "security_authentication=old",
		Index: "logs-*", LevelField: "loglevel", MessageField: "message",
		DurationField: "duration_seconds", IDField: "requestId"})
	cl.OnSession = func(c string) { stored = c }
	tr, err := cl.Test(context.Background())
	if err != nil || !tr.AuthOK || tr.DocsHour != 42 || !tr.DurationOK {
		t.Fatal(err, tr)
	}
	if logins.Load() != 1 || stored != "security_authentication=suser" {
		t.Fatalf("logins %d stored %q", logins.Load(), stored)
	}
	from := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	res, err := cl.Fetch(context.Background(), from, from.Add(2*time.Second), `operation:CHECKOUT`, map[string]float64{"91": 2500, "92": 4300, "99": 100})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 3 || len(res.Buckets) != 2 || res.Levels["ERROR"] != 1 || res.TopErrors[0].Message != "boom" {
		t.Fatalf("%+v", res)
	}
	if res.Server == nil || res.Server.Count != 2 || res.Server.Max != 4000 || res.Server.Mean != 3000 {
		t.Fatalf("server %+v", res.Server)
	}
	if *res.Entries[0].Duration != 3000 {
		t.Fatal("seconds → ms")
	}
	if m := res.Matched; m == nil || m.Found != 2 || m.Requests != 3 || m.OverheadMean != 400 {
		t.Fatalf("matched %+v", res.Matched)
	}
	if !strings.Contains(res.DiscoverURL, "/app/discover") {
		t.Fatal(res.DiscoverURL)
	}
}

func TestWrongPasswordAndSSO(t *testing.T) {
	var logins atomic.Int64
	srv := fakeConsole(t, &logins)
	defer srv.Close()
	cl := New(Conn{BaseURL: srv.URL, AuthType: AuthLogin, Username: "user", Secret: "bad", Index: "x"})
	if _, err := cl.Test(context.Background()); !errors.Is(err, ErrAuth) {
		t.Fatal(err)
	}
	sso := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(302)
		w.Write([]byte(`{"Message":"First time Access to Dashboards/Kibana, Please sign in using Cognito"}`))
	}))
	defer sso.Close()
	cl = New(Conn{BaseURL: sso.URL, AuthType: AuthLogin, Username: "u", Secret: "p", Index: "x"})
	if _, err := cl.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "single sign-on") {
		t.Fatal(err)
	}
}

func TestInterval(t *testing.T) {
	from := time.Now()
	if Interval(from, from.Add(time.Minute)) != 1 || Interval(from, from.Add(2*time.Hour)) != 5 {
		t.Fatal(Interval(from, from.Add(2*time.Hour)))
	}
}

// Plain filters become the search syntax; filters already in it are kept as written.
func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"provider_display = Fake Provider":                            `provider_display:"Fake Provider"`,
		"provider_display:Fake Provider":                              `provider_display:"Fake Provider"`,
		"operation:REFUND,CANCEL":                                     "operation:(REFUND OR CANCEL)",
		"operation = REFUND, CANCEL":                                  "operation:(REFUND OR CANCEL)",
		"operation:CHECKOUT; partner:ACME":                            "(operation:CHECKOUT) AND (partner:ACME)",
		"partner = ACME; provider_display = Fake Provider, Other One": `(partner:ACME) AND (provider_display:("Fake Provider" OR "Other One"))`,
		"operation:CHECKOUT":                                          "operation:CHECKOUT",
		"operation:(REFUND OR CANCEL)":                                "operation:(REFUND OR CANCEL)",
		`provider_display:"Fake Provider"`:                            `provider_display:"Fake Provider"`,
		"operation:CHECKOUT AND partner:ACME":                         "operation:CHECKOUT AND partner:ACME",
		"a:b c:d":                                                     "a:b c:d",
		"status:>=500":                                                "status:>=500",
		"path:/v1/search":                                             `path:"/v1/search"`,
		"name:Oper*":                                                  "name:Oper*",
		`message:"a; b, c"`:                                           `message:"a; b, c"`,
		"free text":                                                   "free text",
		"":                                                            "",
	} {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
		if got := Normalize(Normalize(in)); got != Normalize(in) {
			t.Errorf("not idempotent: %q -> %q", in, got)
		}
	}
}
