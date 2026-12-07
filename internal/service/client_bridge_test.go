package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

func TestSaveAsScenario(t *testing.T) {
	s := clientSvc(t)
	d := apiclient.Draft{Method: "POST", URL: "http://127.0.0.1:9/orders/{{uuid}}", Body: apiclient.Body{Type: apiclient.BodyJSON, Raw: `{"a":1}`},
		Auth:   apiclient.Auth{Type: apiclient.AuthBearer, Token: "tok-123"},
		Checks: []apiclient.Check{{Kind: "status", Op: "range", Value: "200-299"}, {Kind: "json", Path: "a", Op: "equals", Value: "1"}}}
	v, _, err := s.ClientSaveScenario(AsScenarioInput{SendInput: SendInput{Request: d}, Name: "create-order"})
	if err != nil {
		t.Fatal(err)
	}
	if v.Method != "POST" || v.URL != "http://127.0.0.1:9/orders/{{uuid}}" || !v.HasToken || v.Expect != "2xx" || len(v.Assertions) != 1 {
		t.Fatalf("scenario: %+v", v)
	}
	r, _ := s.Resolve(&v.Scenario)
	if r.Headers == nil && len(r.Variants) != 1 || r.Variants[0].Body != `{"a":1}` {
		t.Fatalf("body: %+v", r.Variants)
	}
	sc, _ := s.ScenarioByName("create-order")
	if s.openSecret(sc).Token != "tok-123" {
		t.Fatal("token not sealed into the scenario")
	}

	// a query API key and a time check: two reasons
	d2 := apiclient.Draft{Method: "GET", URL: "http://127.0.0.1:9/x", Auth: apiclient.Auth{Type: apiclient.AuthAPIKey, Key: "k", Value: "v", In: "query"},
		Checks: []apiclient.Check{{Kind: "time", Op: "below", Value: "100"}}}
	_, _, err = s.ClientSaveScenario(AsScenarioInput{SendInput: SendInput{Request: d2}, Name: "bad"})
	e, ok := err.(*Error)
	if !ok || e.Errors["auth"] == "" || e.Errors["checks.0"] == "" {
		t.Fatalf("want two reasons, got %v", err)
	}
}

func TestScenarioTabUsesStoredToken(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Get("Authorization") }))
	defer srv.Close()
	s := clientSvc(t)
	tok := "scenario-secret"
	v, _, err := s.SaveScenario(0, ScenarioInput{Name: "Authorization", Method: "POST", URL: srv.URL + "/auth", AuthType: ScAuthBearer,
		Token: tok, Expect: "2xx", Variants: []VariantInput{{Name: "v1", Body: `{"u":1}`}}})
	if err != nil {
		t.Fatal(err)
	}
	tab, err := s.ScenarioRequest(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(t, tab), tok) || !tab.Request.Auth.Stored || tab.Request.Body.Raw != `{"u":1}` {
		t.Fatalf("tab: %s", mustJSON(t, tab))
	}
	if _, err := s.ClientSend(context.Background(), operator, SendInput{Request: tab.Request, ScenarioID: tab.ScenarioID}); err != nil {
		t.Fatal(err)
	}
	if got != "Bearer "+tok {
		t.Fatalf("sent %q", got)
	}
}

func TestSnippetsHideStoredSecrets(t *testing.T) {
	s := clientSvc(t)
	g := s.EnsureGlobalEnv()
	if _, err := s.SaveEnvironment(g.ID, EnvInput{Name: g.Name, Variables: []VarView{{Name: "token", Value: "very-secret", Secret: true, Hosts: []string{"127.0.0.1"}}}}); err != nil {
		t.Fatal(err)
	}
	d := apiclient.Draft{Kind: model.ItemREST, Method: "POST", URL: "http://127.0.0.1:9/items", Auth: apiclient.Auth{Type: apiclient.AuthBearer, Token: "{{token}}"},
		Body: apiclient.Body{Type: apiclient.BodyJSON, Raw: `{"name":"a b","n":2}`}}
	for _, lang := range apiclient.SnippetLangs {
		code, err := s.ClientSnippet(SnippetInput{SendInput: SendInput{Request: d}, Lang: lang})
		if err != nil {
			t.Fatal(lang, err)
		}
		if strings.Contains(code, "very-secret") || !strings.Contains(code, "<token>") {
			t.Fatalf("%s leaked or missing placeholder:\n%s", lang, code)
		}
	}
	code, _ := s.ClientSnippet(SnippetInput{SendInput: SendInput{Request: d}, Lang: "httpie"})
	if !strings.Contains(code, "'name=a b'") || !strings.Contains(code, "n:=2") {
		t.Fatalf("httpie items: %s", code)
	}
}

// The Probe page repeats a prepared request with the cookies of the tab's session, as the preview showed them.
func TestProbeFromPreparedSendsSessionCookies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
	}))
	defer srv.Close()
	s := clientSvc(t)
	in := SendInput{Request: apiclient.Draft{URL: srv.URL + "/a"}, SessionID: "tab1"}
	if _, err := s.ClientSend(context.Background(), operator, in); err != nil {
		t.Fatal(err)
	}
	pr, err := s.ClientPrepare(operator, in)
	if err != nil {
		t.Fatal(err)
	}
	r, _, err := s.probeFromPrepared(Owner(operator), pr.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ck string
	for _, h := range r.Headers {
		if h.Name == "Cookie" {
			ck = h.Value
		}
	}
	if ck != "sid=abc" {
		t.Fatalf("cookie %q in %+v", ck, r.Headers)
	}
	// another user cannot use the prepared request
	if _, _, err := s.probeFromPrepared(Owner(other), pr.ID); err == nil {
		t.Fatal("another owner used it")
	}
}

// A sealed value may become the scenario's sealed authorization or a secret header, never its URL or body.
func TestSaveAsScenarioKeepsSecretsSealed(t *testing.T) {
	s := clientSvc(t)
	env, err := s.SaveEnvironment(0, EnvInput{Name: "staging", Variables: []VarView{{Name: "base_url", Value: "http://127.0.0.1:9"},
		{Name: "key", Value: "sk-live-1", Secret: true}}})
	if err != nil {
		t.Fatal(err)
	}
	save := func(name string, d apiclient.Draft) (*ScenarioView, error) {
		v, _, err := s.ClientSaveScenario(AsScenarioInput{SendInput: SendInput{Request: d, EnvID: env.ID}, Name: name})
		return v, err
	}
	_, err = save("in-url", apiclient.Draft{Method: "GET", URL: "{{base_url}}/x?api_key={{key}}"})
	if e, ok := err.(*Error); !ok || e.Errors["url"] == "" {
		t.Fatalf("secret in the URL: %v", err)
	}
	_, err = save("in-body", apiclient.Draft{Method: "POST", URL: "{{base_url}}/x", Body: apiclient.Body{Type: apiclient.BodyJSON, Raw: `{"k":"{{key}}"}`}})
	if e, ok := err.(*Error); !ok || e.Errors["body"] == "" {
		t.Fatalf("secret in the body: %v", err)
	}
	v, err := save("in-header", apiclient.Draft{Method: "GET", URL: "{{base_url}}/x", Headers: []apiclient.KV{{Name: "X-Api-Key", Value: "{{key}}"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(t, v), "sk-live-1") {
		t.Fatalf("the secret is readable in the scenario: %s", mustJSON(t, v))
	}
	sc, _ := s.ScenarioByName("in-header")
	r, _ := s.Resolve(sc)
	found := false
	for _, h := range r.Headers {
		found = found || (h.Name == "X-Api-Key" && h.Value == "sk-live-1")
	}
	if !found {
		t.Fatalf("the header was not kept sealed: %+v", r.Headers)
	}
}
