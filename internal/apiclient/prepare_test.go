package apiclient

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"strings"
	"testing"
	"time"
)

var pol = Policy{Targets: []string{"api.example.org", "other.example.org", "*.corp.example"}}

func prep(t *testing.T, src *Source) *Prepared {
	t.Helper()
	p, err := Prepare(src, Limits{RequestBytes: 1 << 20}, pol)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func prepErr(t *testing.T, src *Source, lim Limits) *Refusal {
	t.Helper()
	_, err := Prepare(src, lim, pol)
	r, ok := AsRefusal(err)
	if !ok {
		t.Fatalf("expected a refusal, got %v", err)
	}
	return r
}

func TestResolutionAndFallback(t *testing.T) {
	src := &Source{
		Draft:  Draft{Method: "post", URL: "{{base_url}}/orders/{{tenant}}", Body: Body{Type: BodyJSON, Raw: `{"id":"{{uuid}}","user":"{{user}}"}`}},
		Env:    map[string]Var{"base_url": {Value: "https://api.example.org"}, "user": {Value: "ana"}},
		Global: map[string]Var{"user": {Value: "global"}, "api_key": {Value: "g"}},
	}
	p := prep(t, src)
	if p.URL.Host != "api.example.org" || p.Method != "POST" {
		t.Fatalf("%v %s", p.URL, p.Method)
	}
	if len(p.Unresolved) != 1 || p.Unresolved[0] != "tenant" {
		t.Fatalf("unresolved %v", p.Unresolved)
	}
	body := string(p.Body)
	if !strings.Contains(body, `"user":"ana"`) || strings.Contains(body, "{{uuid}}") {
		t.Fatalf("body %s", body)
	}
	// the preview shows the same UUID that will be sent
	if p.View.Body != body {
		t.Fatalf("preview %s != body %s", p.View.Body, body)
	}
	if p.TypedPath != "/orders/{{tenant}}" {
		t.Fatalf("typed path %q", p.TypedPath)
	}
	// global fallback
	src.Draft = Draft{URL: "https://api.example.org/x?k={{api_key}}"}
	if p := prep(t, src); p.URL.Query().Get("k") != "g" {
		t.Fatal("global fallback")
	}
}

func TestUnresolvedHostBlocks(t *testing.T) {
	r := prepErr(t, &Source{Draft: Draft{URL: "https://{{host}}/health"}}, Limits{})
	if r.Class != RefusedInput || !strings.Contains(r.Detail, "host") {
		t.Fatalf("%+v", r)
	}
	if r := prepErr(t, &Source{Draft: Draft{URL: "https://nope.example.net/"}}, Limits{}); r.Class != RefusedHost {
		t.Fatalf("%+v", r)
	}
}

func TestInheritancePrecedence(t *testing.T) {
	coll := Level{Name: "Shop", Auth: Auth{Type: AuthBasic, User: "u", Password: "p"}, Headers: []KV{{Name: "X-Env", Value: "coll"}, {Name: "X-Coll", Value: "1"}}}
	folder := Level{Name: "Admin", Auth: Auth{Type: AuthBearer, Stored: true}, Headers: []KV{{Name: "X-Env", Value: "folder"}},
		Secrets: map[string]SecretValue{SlotToken: {Value: "tok", Hosts: []string{"api.example.org"}, Label: "the folder's token"}}}
	src := &Source{Draft: Draft{URL: "https://api.example.org/a", Auth: Auth{Type: AuthInherit}, Headers: []KV{{Name: "x-env", Value: "req"}, {Name: "X-Off", Value: "1", Disabled: true}}},
		Chain: []Level{folder, coll}}
	p := prep(t, src)
	if got := p.Header.Get("Authorization"); got != "Bearer tok" {
		t.Fatalf("auth %q", got)
	}
	if p.Header.Get("X-Env") != "req" || p.Header.Get("X-Coll") != "1" || p.Header.Get("X-Off") != "" {
		t.Fatalf("headers %v", p.Header)
	}
	for _, h := range p.View.Headers {
		if strings.Contains(h.Value, "tok") {
			t.Fatalf("token in preview: %v", p.View.Headers)
		}
	}
	// the folder's token may not go to another authorized host
	src.Draft.URL = "https://other.example.org/a"
	if r := prepErr(t, src, Limits{}); r.Class != RefusedSecret || !strings.Contains(r.Detail, "other.example.org") {
		t.Fatalf("%+v", r)
	}
}

func TestSecretBindingEverywhere(t *testing.T) {
	env := map[string]Var{"token": {Value: "s3", Secret: true, Hosts: []string{"api.example.org"}}}
	for _, d := range []Draft{
		{URL: "https://other.example.org/?t={{token}}"},
		{URL: "https://other.example.org/", Headers: []KV{{Name: "X-T", Value: "{{token}}"}}},
		{URL: "https://other.example.org/", Auth: Auth{Type: AuthBearer, Token: "{{token}}"}},
		{URL: "https://other.example.org/", Body: Body{Type: BodyText, Raw: "t={{token}}"}},
	} {
		if r := prepErr(t, &Source{Draft: d, Env: env}, Limits{}); r.Class != RefusedSecret || !strings.Contains(r.Detail, "variable token") {
			t.Fatalf("%+v: %+v", d, r)
		}
		d.URL = strings.Replace(d.URL, "other", "api", 1)
		p := prep(t, &Source{Draft: d, Env: env})
		if strings.Contains(p.View.URL+p.View.Body, "s3") {
			t.Fatalf("secret in preview %+v", p.View)
		}
	}
}

func TestAuthTypes(t *testing.T) {
	p := prep(t, &Source{Draft: Draft{URL: "https://api.example.org/a", Auth: Auth{Type: AuthAPIKey, Key: "key", Value: "abc", In: "query"}}})
	if p.URL.Query().Get("key") != "abc" || p.Header.Get("key") != "" || !strings.Contains(p.View.URL, "key=%E2%80%A2") {
		t.Fatalf("%v %v %s", p.URL, p.Header, p.View.URL)
	}
	p = prep(t, &Source{Draft: Draft{URL: "https://api.example.org/a", Auth: Auth{Type: AuthBasic, User: "ana", Password: "pw"}}})
	if p.Header.Get("Authorization") != "Basic "+base64.StdEncoding.EncodeToString([]byte("ana:pw")) {
		t.Fatal("basic")
	}
	if r := prepErr(t, &Source{Draft: Draft{URL: "https://api.example.org/a", Headers: []KV{{Name: "Host", Value: "internal.local"}}}}, Limits{}); r.Class != RefusedInput {
		t.Fatalf("%+v", r)
	}
}

func TestMultipartAndLimit(t *testing.T) {
	file := strings.Repeat("x", 200<<10)
	d := Draft{Method: "POST", URL: "https://api.example.org/up", Body: Body{Type: BodyMultipart, Fields: []KV{
		{Name: "name", Value: "box"}, {Name: "doc", File: "a.txt", ContentType: "text/plain", Data: base64.StdEncoding.EncodeToString([]byte(file))}}}}
	p := prep(t, &Source{Draft: d})
	_, params, err := mime.ParseMediaType(p.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	mr := multipart.NewReader(strings.NewReader(string(p.Body)), params["boundary"])
	got := map[string]string{}
	for {
		part, err := mr.NextPart()
		if err != nil {
			break
		}
		b, _ := io.ReadAll(part)
		got[part.FormName()] = string(b)
	}
	if got["name"] != "box" || got["doc"] != file {
		t.Fatalf("parts %d", len(got))
	}
	if !strings.Contains(p.View.BodyNote, "a.txt") {
		t.Fatal(p.View.BodyNote)
	}
	if r := prepErr(t, &Source{Draft: d}, Limits{RequestBytes: 100 << 10}); r.Class != RefusedLimit {
		t.Fatalf("%+v", r)
	}
}

func TestJSONErrorAndHistoryMask(t *testing.T) {
	p := prep(t, &Source{Draft: Draft{URL: "https://api.example.org/", Body: Body{Type: BodyJSON, Raw: "{\n \"a\": 1,\n}"}}})
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "line 3") {
		t.Fatalf("%v", p.Warnings)
	}
	m := MaskDraft(Draft{URL: "https://api.example.org/?key=abc", Auth: Auth{Type: AuthAPIKey, Key: "key", Value: "abc", In: "query"},
		Headers: []KV{{Name: "Authorization", Value: "Bearer x"}, {Name: "X-S", Value: "v", Secret: true}, {Name: "X-P", Value: "{{token}}"}}})
	if strings.Contains(m.URL, "abc") || m.Auth.Value != Mask || m.Headers[0].Value != Mask || m.Headers[1].Value != Mask || m.Headers[2].Value != "{{token}}" {
		t.Fatalf("%+v", m)
	}
}

// A secret parameter row is masked in the URL too; the other values and {{variables}} stay as typed.
func TestMaskDraftURL(t *testing.T) {
	m := MaskDraft(Draft{URL: "https://api.example.org/a?page=2&token=s3cret&q={{term}}#top",
		Params: []KV{{Name: "page", Value: "2"}, {Name: "token", Value: "s3cret", Secret: true}, {Name: "q", Value: "{{term}}"}}})
	if strings.Contains(mustJSONT(t, m), "s3cret") || !strings.Contains(m.URL, "page=2") || !strings.Contains(m.URL, "q={{term}}") || !strings.HasSuffix(m.URL, "#top") {
		t.Fatalf("%s", m.URL)
	}
}

func TestVarNames(t *testing.T) {
	if ValidVarName("uuid") == nil || ValidVarName("1x") == nil || ValidVarName("base_url") != nil {
		t.Fatal("names")
	}
}

func TestStore(t *testing.T) {
	s := NewStore()
	now := time.Now()
	s.now = func() time.Time { return now }
	id := s.Put("u:1", &Prepared{Method: "GET"}, nil)
	if _, _, ok := s.Take("u:2", id); ok {
		t.Fatal("other owner")
	}
	if p, _, ok := s.Take("u:1", id); !ok || p.Method != "GET" {
		t.Fatal("owner")
	}
	if _, _, ok := s.Take("u:1", id); ok {
		t.Fatal("taken twice")
	}
	id = s.Put("u:1", &Prepared{}, nil)
	now = now.Add(61 * time.Second)
	if _, _, ok := s.Take("u:1", id); ok {
		t.Fatal("expired")
	}
}

func mustJSONT(t *testing.T, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A URL that is one variable (or whose leading variable holds part of the path) never puts the expanded path in the
// audit: the variable's name stands for it.
func TestTypedPathOfVariableLedURL(t *testing.T) {
	src := &Source{Draft: Draft{URL: "{{hook}}"}, Env: map[string]Var{"hook": {Value: "https://api.example.org/hooks/s3cr3t-path"},
		"base": {Value: "https://api.example.org/v2"}}}
	p := prep(t, src)
	if got := AuditTarget(p.URL.String(), p.TypedPath); strings.Contains(got, "s3cr3t") || got != "https://api.example.org/{{hook}}" {
		t.Fatalf("audit %q", got)
	}
	src.Draft = Draft{URL: "{{base}}/users"}
	p = prep(t, src)
	if got := AuditTarget(p.URL.String(), p.TypedPath); got != "https://api.example.org/{{base}}/users" {
		t.Fatalf("audit %q", got)
	}
	// a base with no path of its own: the path as typed
	src.Env["base"] = Var{Value: "https://api.example.org"}
	p = prep(t, src)
	if got := AuditTarget(p.URL.String(), p.TypedPath); got != "https://api.example.org/users" {
		t.Fatalf("audit %q", got)
	}
}
