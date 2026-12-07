package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jniltinho/reqfire/internal/model"
)

func TestClientSendRoutes(t *testing.T) {
	var hits int
	var lastBody string
	fx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		b, _ := io.ReadAll(r.Body)
		lastBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer fx.Close()
	e := newEnv(t)
	view, op, adm := e.login("view"), e.login("op"), e.login("adm")
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`); r.Code != 200 {
		t.Fatal(r.Body)
	}
	req := `{"request":{"method":"POST","url":"` + fx.URL + `/orders?key=abc","body":{"type":"json","raw":"{\"id\":\"{{uuid}}\"}"},` +
		`"auth":{"type":"apikey","key":"key","value":"abc","in":"query"},"headers":[{"name":"X-T","value":"{{token}}"}]}}`

	// a viewer cannot send, and the refusal is audited
	if r := e.do(view, "POST", "/api/client/send", req); r.Code != 403 {
		t.Fatalf("viewer send %d", r.Code)
	}
	var denied int64
	e.s.DB.Model(&model.Event{}).Where("action = ? AND result = ?", "client.send", "denied").Count(&denied)
	if denied != 1 {
		t.Fatalf("denied audits %d", denied)
	}

	// a preview reaches nothing and writes no history
	r := e.do(op, "POST", "/api/client/prepare", req)
	if r.Code != 200 || hits != 0 {
		t.Fatalf("prepare %d %s hits=%d", r.Code, r.Body, hits)
	}
	var pr struct {
		ID   string
		View struct{ Body, URL string }
	}
	json.Unmarshal(r.Body.Bytes(), &pr)
	if strings.Contains(pr.View.URL, "abc") {
		t.Fatalf("preview shows the key: %s", pr.View.URL)
	}
	var n int64
	e.s.DB.Model(&model.ClientHistory{}).Count(&n)
	if n != 0 {
		t.Fatal("preview wrote history")
	}

	// sending the preview carries the previewed UUID
	r = e.do(op, "POST", "/api/client/send", strings.Replace(req, `{"request"`, `{"prepared_id":"`+pr.ID+`","request"`, 1))
	if r.Code != 200 || lastBody != pr.View.Body {
		t.Fatalf("send %d %s | %s vs %s", r.Code, r.Body, lastBody, pr.View.Body)
	}
	// one sanitized audit entry, no raw text
	var ev []model.Event
	e.s.DB.Where("action = ?", "client.send").Order("id").Find(&ev)
	last := ev[len(ev)-1]
	if last.Result != "ok" || strings.Contains(last.Target+last.Detail, "abc") || !strings.HasPrefix(last.Target, "POST http://127.0.0.1") {
		t.Fatalf("%+v", last)
	}
	// history: masked key, typed variable
	r = e.do(op, "GET", "/api/client/history", "")
	if r.Code != 200 || strings.Contains(r.Body.String(), "abc") || !strings.Contains(r.Body.String(), `key=%E2%80%A2`) {
		t.Fatalf("history %s", r.Body)
	}
	var pg struct{ Items []model.ClientHistory }
	json.Unmarshal(r.Body.Bytes(), &pg)
	r = e.do(op, "GET", "/api/client/history/"+itoa(pg.Items[0].ID), "")
	if !strings.Contains(r.Body.String(), "{{token}}") || strings.Contains(r.Body.String(), "abc") {
		t.Fatalf("history entry %s", r.Body)
	}
	if r := e.do(view, "GET", "/api/client/history/"+itoa(pg.Items[0].ID), ""); r.Code != 404 {
		t.Fatalf("another user's entry %d", r.Code)
	}

	// too large a request is refused before anything is sent
	big := `{"request":{"method":"POST","url":"` + fx.URL + `","body":{"type":"text","raw":"` + strings.Repeat("x", 15<<20) + `"}}}`
	hits = 0
	if r := e.do(op, "POST", "/api/client/send", big); r.Code != 413 || hits != 0 {
		t.Fatalf("big %d hits=%d %s", r.Code, hits, r.Body.String()[:100])
	}
}

func TestClientCollectionRoutesRoles(t *testing.T) {
	e := newEnv(t)
	view, op := e.login("view"), e.login("op")
	r := e.do(op, "POST", "/api/client/items", `{"kind":"collection","name":"Shop","auth":{"type":"bearer","token":"tok-xyz"},"hosts":{"auth.token":["api.example.org"]}}`)
	if r.Code != 200 || strings.Contains(r.Body.String(), "tok-xyz") {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if r := e.do(view, "GET", "/api/client/collections", ""); r.Code != 200 || strings.Contains(r.Body.String(), "tok-xyz") || !strings.Contains(r.Body.String(), "Shop") {
		t.Fatalf("viewer list %d %s", r.Code, r.Body)
	}
	if r := e.do(view, "POST", "/api/client/items", `{"kind":"collection","name":"X"}`); r.Code != 403 {
		t.Fatalf("viewer write %d", r.Code)
	}
	if r := e.do(view, "GET", "/api/client/environments", ""); r.Code != 200 {
		t.Fatalf("viewer envs %d", r.Code)
	}
	if r := e.do(view, "POST", "/api/client/environments", `{"name":"x"}`); r.Code != 403 {
		t.Fatalf("viewer env write %d", r.Code)
	}
}
