package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/jobs"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/secret"
	"github.com/jniltinho/reqfire/internal/service"
)

type env struct {
	t      *testing.T
	srv    *Server
	s      *service.Service
	opened []string // what the desktop window asked the system's browser to open
}

func newEnv(t *testing.T) *env {
	dir := t.TempDir()
	cfg, _ := config.Load("")
	cfg.DataDir = dir
	db, err := database.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows does not delete an open file: close the database before the temporary folder goes
	t.Cleanup(func() {
		if c, err := db.DB(); err == nil {
			c.Close()
		}
	})
	box, _ := secret.Load(filepath.Join(dir, "k"), true)
	s := service.New(db, box, cfg, "web")
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	s.Queue = jobs.NewInline(ctx, s, 1)
	for _, u := range []service.UserInput{{Username: "adm", Role: model.RoleAdmin}, {Username: "op", Role: model.RoleOperator}, {Username: "view", Role: model.RoleViewer}} {
		u.Enabled, u.Password = true, "password-0123"
		if _, err := s.SaveUser(0, u); err != nil {
			t.Fatal(err)
		}
	}
	return &env{t: t, srv: New(s, cfg), s: s}
}

func (e *env) login(user string) string {
	rec := e.do("", "POST", "/api/auth/login", `{"username":"`+user+`","password":"password-0123"}`)
	if rec.Code != 200 {
		e.t.Fatalf("login %s: %d %s", user, rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	e.t.Fatal("no cookie")
	return ""
}

func (e *env) do(session, method, path, body string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i+1] == "" {
			req.Header.Del(hdr[i])
		} else {
			req.Header.Set(hdr[i], hdr[i+1])
		}
	}
	if session != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
	}
	rec := httptest.NewRecorder()
	e.srv.E.ServeHTTP(rec, req)
	return rec
}

func TestRolesAndCSRF(t *testing.T) {
	e := newEnv(t)
	view, op, adm := e.login("view"), e.login("op"), e.login("adm")
	if r := e.do("", "GET", "/api/runs", ""); r.Code != 401 {
		t.Fatalf("anonymous %d", r.Code)
	}
	if r := e.do(view, "GET", "/api/runs", ""); r.Code != 200 {
		t.Fatalf("viewer read %d", r.Code)
	}
	if r := e.do(view, "POST", "/api/runs", `{"scenario":"x"}`); r.Code != 403 {
		t.Fatalf("viewer start %d", r.Code)
	}
	if r := e.do(op, "PUT", "/api/settings", `{}`); r.Code != 403 {
		t.Fatalf("operator settings %d", r.Code)
	}
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`, "X-Requested-With", ""); r.Code != 403 {
		t.Fatalf("missing csrf header %d", r.Code)
	}
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`, "Origin", "https://evil.example"); r.Code != 403 {
		t.Fatalf("cross origin %d", r.Code)
	}
	if r := e.do(adm, "GET", "/api/nope", ""); r.Code != 404 || !strings.Contains(r.Header().Get("Content-Type"), "problem") {
		t.Fatalf("unknown route %d", r.Code)
	}
}

func TestRunThroughAPIWithToken(t *testing.T) {
	e := newEnv(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"success":true}`))
	}))
	defer up.Close()
	adm := e.login("adm")
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`); r.Code != 200 {
		t.Fatalf("target %d %s", r.Code, r.Body)
	}
	body := `{"name":"api","method":"GET","url":"` + up.URL + `/x","auth_type":"bearer","token":"s3cret","expect":"2xx",
		"assertions":[{"path":"success","op":"equals","value":true}]}`
	if r := e.do(adm, "POST", "/api/scenarios", body); r.Code != 200 {
		t.Fatalf("scenario %d %s", r.Code, r.Body)
	}
	r := e.do(adm, "POST", "/api/tokens", `{"name":"ci","days":1}`)
	var tok struct{ Token string }
	json.Unmarshal(r.Body.Bytes(), &tok)
	// a token call needs no cookie nor X-Requested-With
	r = e.do("", "POST", "/api/runs", `{"scenario":"api","levels":[2],"requests":10}`, "Authorization", "Bearer "+tok.Token, "X-Requested-With", "")
	if r.Code != 201 {
		t.Fatalf("start %d %s", r.Code, r.Body)
	}
	var run model.Run
	json.Unmarshal(r.Body.Bytes(), &run)
	deadline := time.Now().Add(20 * time.Second)
	var d service.RunDetail
	for time.Now().Before(deadline) {
		r = e.do(adm, "GET", "/api/runs/"+itoa(run.ID), "")
		json.Unmarshal(r.Body.Bytes(), &d)
		if d.Run.Status != model.StatusQueued && d.Run.Status != model.StatusRunning {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if d.Run.Status != model.StatusDone || d.Run.Requests != 10 || d.Run.Errors != 0 {
		t.Fatalf("run %+v", d.Run)
	}
	if strings.Contains(r.Body.String(), "s3cret") {
		t.Fatal("token value in the run detail")
	}
	if r := e.do(adm, "GET", "/api/runs/"+itoa(run.ID)+"/report.pdf", ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "%PDF") {
		t.Fatalf("pdf %d", r.Code)
	}
	if r := e.do(adm, "GET", "/api/runs/"+itoa(run.ID)+"/report.pdf?kind=summary", ""); r.Code != 200 || !strings.HasPrefix(r.Body.String(), "%PDF") ||
		!strings.Contains(r.Header().Get("Content-Disposition"), "summary") {
		t.Fatalf("summary pdf: %d %s", r.Code, r.Header().Get("Content-Disposition"))
	}
	if r := e.do(adm, "GET", "/api/runs/"+itoa(run.ID)+"/report.pdf?kind=short", ""); r.Code != 422 {
		t.Fatalf("bad kind: %d", r.Code)
	}
	if r := e.do(adm, "GET", "/api/runs/"+itoa(run.ID)+"/report.csv?part=samples", ""); r.Code != 200 || strings.Count(r.Body.String(), "\n") != 11 {
		t.Fatalf("samples csv %d %q", r.Code, r.Body.String()[:80])
	}
	if r := e.do(adm, "GET", "/api/scenarios", ""); strings.Contains(r.Body.String(), "s3cret") {
		t.Fatal("token in scenario list")
	}
	var n int64
	e.s.DB.Model(&model.Event{}).Where("action = ? AND detail LIKE ?", "run.start", "%token ci%").Count(&n)
	if n != 1 {
		t.Fatal("token call not audited with its name")
	}
}

func itoa(n uint) string { b, _ := json.Marshal(n); return string(b) }

func TestMetricsProfilesAndJUnit(t *testing.T) {
	e := newEnv(t)
	view, adm := e.login("view"), e.login("adm")
	if r := e.do("", "GET", "/api/metrics", ""); r.Code != 401 {
		t.Fatalf("anonymous metrics %d", r.Code)
	}
	r := e.do(view, "POST", "/api/tokens", `{"name":"prom","days":1}`)
	var tok struct {
		Token string
		Info  struct{ ID uint }
	}
	json.Unmarshal(r.Body.Bytes(), &tok)
	running := model.Run{EntryName: "auth", Status: model.StatusRunning, Mode: "rate"}
	e.s.DB.Create(&running)
	r = e.do("", "GET", "/api/metrics", "", "Authorization", "Bearer "+tok.Token, "X-Requested-With", "")
	if r.Code != 200 || r.Header().Get("Content-Type") != "text/plain; version=0.0.4; charset=utf-8" ||
		r.Header().Get("Cache-Control") != "no-store" || !strings.Contains(r.Body.String(), `reqfire_runs{status="running"} 1`) {
		t.Fatalf("metrics %d %v %s", r.Code, r.Header(), r.Body)
	}
	if r := e.do(view, "DELETE", "/api/tokens/"+itoa(tok.Info.ID), ""); r.Code != 204 {
		t.Fatalf("revoke %d %s", r.Code, r.Body)
	}
	if r := e.do("", "GET", "/api/metrics", "", "Authorization", "Bearer "+tok.Token, "X-Requested-With", ""); r.Code != 401 {
		t.Fatalf("revoked token %d", r.Code)
	}
	var n int64
	e.s.DB.Model(&model.Event{}).Where("action = ?", "metrics").Count(&n)
	if n != 0 {
		t.Fatal("scrapes are audited")
	}
	// profiles
	r = e.do(view, "GET", "/api/profiles?base=50&mode=rate", "")
	var ps []struct {
		Name   string
		Levels []int
	}
	json.Unmarshal(r.Body.Bytes(), &ps)
	if r.Code != 200 || len(ps) != 5 || ps[3].Name != "spike" || len(ps[3].Levels) != 3 || ps[3].Levels[1] != 250 {
		t.Fatalf("profiles %d %s", r.Code, r.Body)
	}
	if r := e.do(view, "GET", "/api/profiles?mode=burst", ""); r.Code != 422 {
		t.Fatalf("bad mode %d", r.Code)
	}
	// JUnit: refused while running, served once ended
	if r := e.do(adm, "GET", "/api/runs/"+itoa(running.ID)+"/report.xml", ""); r.Code != 409 {
		t.Fatalf("junit of a running run %d", r.Code)
	}
	now := time.Now()
	e.s.DB.Model(&running).Updates(map[string]any{"status": model.StatusAborted, "reason": "errors", "started_at": now, "ended_at": now})
	r = e.do(adm, "GET", "/api/runs/"+itoa(running.ID)+"/report.xml", "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `<failure message="run ended aborted: errors"`) {
		t.Fatalf("junit %d %s", r.Code, r.Body)
	}
}

// The console's probe streams each repetition as NDJSON; a refused host is a normal problem answer, before the stream.
func TestProbeStream(t *testing.T) {
	e := newEnv(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"ok":true}`)) }))
	defer up.Close()
	adm := e.login("adm")
	body := `{"url":"` + up.URL + `/x","method":"GET","count":3}`
	if r := e.do(adm, "POST", "/api/probe?stream=1", body); r.Code != 403 || !strings.Contains(r.Header().Get("Content-Type"), "problem") {
		t.Fatalf("unauthorized host: %d %s", r.Code, r.Header().Get("Content-Type"))
	}
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`); r.Code >= 300 {
		t.Fatalf("target: %d %s", r.Code, r.Body)
	}
	r := e.do(adm, "POST", "/api/probe?stream=1", body)
	if r.Code != 200 || r.Header().Get("Content-Type") != "application/x-ndjson" {
		t.Fatalf("stream: %d %s", r.Code, r.Header().Get("Content-Type"))
	}
	var types []string
	for _, line := range strings.Split(strings.TrimSpace(r.Body.String()), "\n") {
		var ev struct {
			Type   string          `json:"type"`
			Count  int             `json:"count"`
			Result json.RawMessage `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("%v: %s", err, line)
		}
		types = append(types, ev.Type)
		if ev.Type == "start" && ev.Count != 3 {
			t.Fatalf("start count %d", ev.Count)
		}
	}
	if strings.Join(types, ",") != "start,result,result,result,done" {
		t.Fatalf("events %v", types)
	}
}

// The console previews a log filter as it will be searched.
func TestLogFilterPreview(t *testing.T) {
	e := newEnv(t)
	r := e.do(e.login("view"), "GET", "/api/log-filter?q="+url.QueryEscape("provider_display = Fake Provider; partner:ACME"), "")
	if r.Code != 200 || !strings.Contains(r.Body.String(), `(provider_display:\"Fake Provider\") AND (partner:ACME)`) {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	r = e.do(e.login("view"), "GET", "/api/log-filter?base="+url.QueryEscape("partner = ACME")+"&q="+url.QueryEscape("operation:REFUND,CANCEL"), "")
	if !strings.Contains(r.Body.String(), `"combined":"(partner:ACME) AND (operation:(REFUND OR CANCEL))"`) {
		t.Fatalf("%s", r.Body)
	}
}

// Checking log filters searches the connection with the form's base filter and the API filter, converted.
func TestLogFilterCheck(t *testing.T) {
	e := newEnv(t)
	var searched atomic.Value
	kb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		switch p := r.URL.Query().Get("path"); {
		case strings.Contains(p, "_field_caps"):
			w.Write([]byte(`{"fields":{}}`))
		case strings.Contains(p, "_search"):
			searched.Store(string(b))
			w.Write([]byte(`{"hits":{"total":{"value":7},"hits":[{"_source":{"@timestamp":"2026-12-04T10:00:00Z","message":"ok"}}]},"aggregations":{}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer kb.Close()
	adm := e.login("adm")
	conn := `{"name":"kb","kind":"kibana","base_url":"` + kb.URL + `","auth_type":"none","index":"logs-*","time_field":"@timestamp","base_query":"partner = ACME","enabled":true}`
	if r := e.do(adm, "POST", "/api/connections", conn); r.Code >= 300 {
		t.Fatalf("connection: %d %s", r.Code, r.Body)
	}
	r := e.do(e.login("op"), "POST", "/api/log-filter/check", `{"connection":"kb","base_query":"partner = Other One","query":"operation:REFUND,CANCEL","hours":1}`)
	if r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	var res struct {
		Total int64  `json:"total"`
		Query string `json:"query"`
	}
	json.Unmarshal(r.Body.Bytes(), &res)
	want := `(partner:"Other One") AND (operation:(REFUND OR CANCEL))`
	if res.Total != 7 || res.Query != want {
		t.Fatalf("%+v", res)
	}
	if s, _ := searched.Load().(string); !strings.Contains(s, `operation:(REFUND OR CANCEL)`) {
		t.Fatal(s)
	}
	if r := e.do(e.login("view"), "POST", "/api/log-filter/check", `{"connection":"kb"}`); r.Code != 403 {
		t.Fatalf("viewer: %d", r.Code)
	}
}
