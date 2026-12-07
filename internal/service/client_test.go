package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

var operator = &Principal{UserID: 7, Username: "op", Role: model.RoleOperator}
var other = &Principal{UserID: 8, Username: "other", Role: model.RoleOperator}

func clientSvc(t *testing.T) *Service {
	t.Helper()
	s := newSvc(t)
	if _, err := s.AuthorizeTarget(admin, "127.0.0.1", "", true); err != nil {
		t.Fatal(err)
	}
	s.EnsureGlobalEnv()
	return s
}

func mustJSON(t *testing.T, v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestItemsSecretsAndInheritance(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gotAuth = r.Header.Get("Authorization") }))
	defer srv.Close()
	s := clientSvc(t)
	coll, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemCollection, Name: "Shop",
		Auth: &apiclient.Auth{Type: apiclient.AuthBearer, Token: "coll-token"}, Hosts: map[string][]string{apiclient.SlotToken: {"127.0.0.1"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(t, coll), "coll-token") || !coll.Auth.Stored || coll.Secrets[apiclient.SlotToken][0] != "127.0.0.1" {
		t.Fatalf("sealed value leaked or not stored: %s", mustJSON(t, coll))
	}
	folder, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemFolder, Name: "Orders", ParentID: &coll.ID})
	if err != nil {
		t.Fatal(err)
	}
	req, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemREST, Name: "Get", ParentID: &folder.ID,
		Request: &apiclient.Draft{Method: "GET", URL: srv.URL + "/x", Auth: apiclient.Auth{Type: apiclient.AuthInherit}}})
	if err != nil {
		t.Fatal(err)
	}
	if req.CollectionID != coll.ID {
		t.Fatal("collection id")
	}
	r, err := s.ClientSend(context.Background(), operator, SendInput{Request: *req.Request, ItemID: req.ID})
	if err != nil || r.Status != 200 || gotAuth != "Bearer coll-token" {
		t.Fatalf("%v %+v %q", err, r, gotAuth)
	}
	// a stored secret without hosts cannot be saved when the URL names none
	_, err = s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemREST, Name: "V", ParentID: &coll.ID,
		Request: &apiclient.Draft{URL: "{{base_url}}/x", Auth: apiclient.Auth{Type: apiclient.AuthBearer, Token: "t"}}})
	if se, ok := err.(*Error); !ok || se.Errors["auth.token"] == "" {
		t.Fatalf("hosts must be named: %v", err)
	}
	// updating with the stored mark keeps the token; a stale edit is refused
	coll.Auth.Token = ""
	time.Sleep(5 * time.Millisecond)
	upd, err := s.SaveClientItem(operator, coll.ID, ItemInput{Name: "Shop 2", Auth: coll.Auth, UpdatedAt: &coll.UpdatedAt})
	if err != nil || !upd.Auth.Stored {
		t.Fatalf("%v %+v", err, upd.Auth)
	}
	if _, err := s.SaveClientItem(operator, coll.ID, ItemInput{Name: "Shop 3", Auth: coll.Auth, UpdatedAt: &coll.UpdatedAt}); err == nil {
		t.Fatal("stale update must be refused")
	} else if se, ok := err.(*Error); !ok || se.Status != 409 {
		t.Fatalf("stale update: %v", err)
	}
	tree, err := s.CollectionTree(coll.ID)
	if err != nil || len(tree) != 3 || tree[0].Requests != 1 {
		t.Fatalf("%v %d", err, len(tree))
	}
	_, n, err := s.DeleteClientItem(folder.ID)
	if err != nil || n != 1 {
		t.Fatalf("%v %d", err, n)
	}
}

func TestMoveAndDuplicate(t *testing.T) {
	s := clientSvc(t)
	a, _ := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemCollection, Name: "A"})
	b, _ := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemCollection, Name: "B"})
	var ids []uint
	for _, n := range []string{"r1", "r2", "r3"} {
		it, err := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemREST, Name: n, ParentID: &a.ID, Request: &apiclient.Draft{URL: "http://127.0.0.1/"}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, it.ID)
	}
	f, _ := s.SaveClientItem(operator, 0, ItemInput{Kind: model.ItemFolder, Name: "F", ParentID: &a.ID})
	// r3 to the top of A
	if _, err := s.MoveClientItem(operator, ids[2], MoveInput{ParentID: &a.ID, Position: 0}); err != nil {
		t.Fatal(err)
	}
	tree, _ := s.CollectionTree(a.ID)
	var order []string
	for _, v := range tree[1:] {
		order = append(order, v.Name)
	}
	if strings.Join(order, ",") != "r3,r1,r2,F" {
		t.Fatalf("order %v", order)
	}
	// the folder (with r1 inside) to collection B
	s.MoveClientItem(operator, ids[0], MoveInput{ParentID: &f.ID})
	if _, err := s.MoveClientItem(operator, f.ID, MoveInput{ParentID: &b.ID}); err != nil {
		t.Fatal(err)
	}
	tb, _ := s.CollectionTree(b.ID)
	if len(tb) != 3 || tb[2].CollectionID != b.ID || tb[0].Requests != 1 {
		t.Fatalf("moved subtree: %d", len(tb))
	}
	if _, err := s.MoveClientItem(operator, f.ID, MoveInput{ParentID: &f.ID}); err == nil {
		t.Fatal("into itself")
	}
	d, err := s.DuplicateClientItem(operator, f.ID)
	if err != nil || d.Name != "F (copy)" {
		t.Fatal(err)
	}
	tb, _ = s.CollectionTree(b.ID)
	if len(tb) != 5 {
		t.Fatalf("duplicate subtree: %d", len(tb))
	}
}

func TestEnvironmentsAndCaptures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/login" {
			w.Write([]byte(`{"access_token":"tok-1","order_id":42}`))
			return
		}
		w.Write([]byte(r.Header.Get("Authorization")))
	}))
	defer srv.Close()
	s := clientSvc(t)
	g := s.EnsureGlobalEnv()
	if _, err := s.DeleteEnvironment(g.ID); err == nil {
		t.Fatal("global deleted")
	}
	if _, err := s.SaveEnvironment(0, EnvInput{Name: "x", Variables: []VarView{{Name: "uuid"}}}); err == nil {
		t.Fatal("reserved name")
	}
	env, err := s.SaveEnvironment(0, EnvInput{Name: "staging", Variables: []VarView{{Name: "base_url", Value: srv.URL},
		{Name: "password", Value: "pw", Secret: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(mustJSON(t, env), `"pw"`) || !env.Variables[1].Stored || env.Variables[1].Hosts[0] != "127.0.0.1" {
		t.Fatalf("%s", mustJSON(t, env))
	}
	// no active environment: captures are skipped
	login := apiclient.Draft{Method: "POST", URL: "{{base_url}}/login", Captures: []apiclient.Capture{{Var: "token", Path: "access_token"},
		{Var: "order_id", Path: "order_id", NotSecret: true}}}
	if _, err := s.ClientSend(context.Background(), operator, SendInput{Request: login}); err == nil {
		t.Fatal("base_url is in staging only: the host is unresolved")
	}
	g2, _ := s.Environment(g.ID)
	s.SaveEnvironment(g.ID, EnvInput{Name: g2.Name, Variables: []VarView{{Name: "base_url", Value: srv.URL}}})
	r, err := s.ClientSend(context.Background(), operator, SendInput{Request: login})
	if err != nil || r.Captures[0].Note != "skipped: no environment is active" {
		t.Fatalf("%v %+v", err, r)
	}
	r, err = s.ClientSend(context.Background(), operator, SendInput{Request: login, EnvID: env.ID})
	if err != nil || !r.Captures[0].Saved || r.Captures[0].Shown != apiclient.Mask || r.Captures[1].Shown != "42" {
		t.Fatalf("%v %+v", err, r.Captures)
	}
	env, _ = s.Environment(env.ID)
	byName := map[string]VarView{}
	for _, v := range env.Variables {
		byName[v.Name] = v
	}
	if !byName["token"].Secret || byName["token"].Hosts[0] != "127.0.0.1" || byName["order_id"].Secret || byName["order_id"].Value != "42" {
		t.Fatalf("%+v", byName)
	}
	r, err = s.ClientSend(context.Background(), operator, SendInput{Request: apiclient.Draft{URL: "{{base_url}}/me",
		Auth: apiclient.Auth{Type: apiclient.AuthBearer, Token: "{{token}}"}}, EnvID: env.ID})
	if err != nil || r.Body != "Bearer tok-1" {
		t.Fatalf("%v %q", err, r.Body)
	}
}

func TestSecretBindingRefusalAudited(t *testing.T) {
	s := clientSvc(t)
	s.AuthorizeTarget(admin, "localhost", "", true)
	env, err := s.SaveEnvironment(0, EnvInput{Name: "e", Variables: []VarView{{Name: "token", Value: "s", Secret: true, Hosts: []string{"127.0.0.1"}}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ClientSend(context.Background(), operator, SendInput{EnvID: env.ID, Request: apiclient.Draft{URL: "http://localhost:1/x",
		Headers: []apiclient.KV{{Name: "X-T", Value: "{{token}}"}}}})
	if se, ok := err.(*Error); !ok || se.Status != 403 || !strings.Contains(se.Detail, "variable token may not be sent to localhost") {
		t.Fatalf("%v", err)
	}
	var e model.Event
	s.DB.Where("action = ?", "client.send").Last(&e)
	if e.Result != "denied" || e.Detail != apiclient.RefusedSecret || e.Target != "GET http://localhost:1/x" {
		t.Fatalf("%+v", e)
	}
}

func TestPreviewSendAndHistory(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
	}))
	defer srv.Close()
	s := clientSvc(t)
	d := apiclient.Draft{Method: "POST", URL: srv.URL + "/orders?key=abc", Body: apiclient.Body{Type: apiclient.BodyJSON, Raw: `{"id":"{{uuid}}"}`},
		Auth:    apiclient.Auth{Type: apiclient.AuthAPIKey, Key: "key", Value: "abc", In: "query"},
		Headers: []apiclient.KV{{Name: "X-T", Value: "{{token}}"}}}
	pr, err := s.ClientPrepare(operator, SendInput{Request: d})
	if err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 0 {
		t.Fatal("preview sent something")
	}
	var n int64
	s.DB.Model(&model.ClientHistory{}).Count(&n)
	if n != 0 {
		t.Fatal("preview wrote history")
	}
	if _, err := s.ClientSend(context.Background(), other, SendInput{Request: d, PreparedID: pr.ID}); err == nil {
		t.Fatal("another user's preview")
	}
	pr, _ = s.ClientPrepare(operator, SendInput{Request: d})
	if _, err := s.ClientSend(context.Background(), operator, SendInput{Request: d, PreparedID: pr.ID}); err != nil {
		t.Fatal(err)
	}
	if bodies[0] != pr.View.Body {
		t.Fatalf("sent %s, previewed %s", bodies[0], pr.View.Body)
	}
	hs, total := s.History(operator, HistoryFilter{})
	if total != 1 || strings.Contains(hs[0].URL, "abc") {
		t.Fatalf("%d %+v", total, hs)
	}
	e, _ := s.HistoryItem(operator, hs[0].ID)
	if strings.Contains(mustJSON(t, e), "abc") || e.Request.Headers[0].Value != "{{token}}" {
		t.Fatalf("%s", mustJSON(t, e))
	}
	if h, _ := s.History(other, HistoryFilter{}); len(h) != 0 {
		t.Fatal("other user's history")
	}
	// the second POST cannot change what the preview owns: its kind (history), session and environment
	gq := d
	gq.Kind = model.ItemGraphQL
	pr, _ = s.ClientPrepare(operator, SendInput{Request: d})
	if _, err := s.ClientSend(context.Background(), operator, SendInput{Request: gq, PreparedID: pr.ID, SessionID: "other", EnvID: 999}); err != nil {
		t.Fatal(err)
	}
	var last model.ClientHistory
	s.DB.Last(&last)
	if last.Kind != model.ItemREST {
		t.Fatalf("history kind %q", last.Kind)
	}
	if _, err := s.HistoryItem(other, hs[0].ID); err == nil {
		t.Fatal("other user's entry")
	}
	// retention
	s.DB.Model(&model.ClientHistory{}).Where("1 = 1").Update("created_at", time.Now().AddDate(0, 0, -100))
	s.Prune()
	if _, total := s.History(operator, HistoryFilter{}); total != 0 {
		t.Fatal("old entry kept")
	}
}

func TestInFlightLimit(t *testing.T) {
	release := make(chan struct{})
	var arrived sync.WaitGroup
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived.Done()
		<-release
	}))
	defer srv.Close()
	s := clientSvc(t)
	st := s.Settings()
	st.Client.InFlight = 2
	s.SaveSettings(st)
	d := apiclient.Draft{URL: srv.URL}
	arrived.Add(2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s.ClientSend(context.Background(), operator, SendInput{Request: d}) }()
	}
	arrived.Wait()
	_, err := s.ClientSend(context.Background(), operator, SendInput{Request: d})
	if se, ok := err.(*Error); !ok || se.Status != 429 {
		t.Fatalf("third must be refused: %v", err)
	}
	// another user is not limited by this one
	arrived.Add(1)
	go func() { s.ClientSend(context.Background(), other, SendInput{Request: d}) }()
	arrived.Wait()
	close(release)
	wg.Wait()
}

func TestCookieSessions(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("Cookie"))
		if r.URL.Path == "/login" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc", Path: "/"})
		}
	}))
	defer srv.Close()
	s := clientSvc(t)
	now := time.Now()
	s.Now = func() time.Time { return now }
	send := func(p *Principal, path, session string) {
		if _, err := s.ClientSend(context.Background(), p, SendInput{Request: apiclient.Draft{URL: srv.URL + path}, SessionID: session}); err != nil {
			t.Fatal(err)
		}
	}
	send(operator, "/login", "tab1")
	send(operator, "/next", "tab1")
	send(other, "/next", "tab1") // same id, another user: not the same session
	send(operator, "/next", "")  // session off
	if got[1] != "sid=abc" || got[2] != "" || got[3] != "" {
		t.Fatalf("%q", got)
	}
	// it survives a restart of the process
	s.client = clientState{}
	send(operator, "/next", "tab1")
	if got[4] != "sid=abc" {
		t.Fatalf("after restart %q", got[4])
	}
	if cs := s.CookieSession(operator, "tab1"); len(cs) != 1 || cs[0].Name != "sid" {
		t.Fatalf("%+v", cs)
	}
	s.SetCookieSession(operator, "tab1", nil)
	send(operator, "/next", "tab1")
	if got[5] != "" {
		t.Fatal("cleared")
	}
	send(operator, "/login", "tab1")
	now = now.Add(25 * time.Hour)
	send(operator, "/next", "tab1")
	if got[7] != "" {
		t.Fatalf("expired session still sent %q", got[7])
	}
}

// Settings → API client → any host: off by default, and it reaches the API client's policy (not the load targets).
func TestClientAnyHostSetting(t *testing.T) {
	s := clientSvc(t)
	if s.Settings().Client.AnyHost || s.ClientPolicy().HostCheck("api.example.org") == nil {
		t.Fatal("any host is on by default")
	}
	st := s.Settings()
	st.Client.AnyHost = true
	if err := s.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if err := s.ClientPolicy().HostCheck("api.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := s.TargetCheck()("api.example.org"); err == nil {
		t.Fatal("load runs reach an unlisted host")
	}
	// the request is prepared for an unlisted host now; loopback stays behind the address layer
	if _, err := s.ClientPrepare(operator, SendInput{Request: apiclient.Draft{URL: "https://api.example.org/x"}}); err != nil {
		t.Fatal(err)
	}
}
