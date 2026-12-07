package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
	"github.com/jniltinho/reqfire/internal/secret"
)

func newSvc(t *testing.T) *Service {
	t.Helper()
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
	box, err := secret.Load(filepath.Join(dir, "k"), true)
	if err != nil {
		t.Fatal(err)
	}
	return New(db, box, cfg, "cli")
}

var admin = &Principal{Username: "tester", Role: model.RoleAdmin}

// fake API: success false every 4th call.
func fakeAPI(t *testing.T) (*httptest.Server, *atomic.Int64) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := n.Add(1)
		if r.Header.Get("Cookie") != "sid=abc" && r.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		status := []string{"approved", "denied", "pending", "review"}[i%4]
		json.NewEncoder(w).Encode(map[string]any{"success": i%4 != 0,
			"result": map[string]any{"status": status, "id": fmt.Sprint(1000 + i)}})
	}))
	return srv, &n
}

func TestSeedRunAndSecrets(t *testing.T) {
	s := newSvc(t)
	srv, hits := fakeAPI(t)
	defer srv.Close()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "requests.txt"), []byte(srv.URL+"/auth\n{\"order\":{\"name\":\"John SecretName\"}}\n\n"+
		srv.URL+"/search\n{\"query\":{}}\n"), 0o600)
	os.WriteFile(filepath.Join(dir, "cookie-logs.txt"), []byte(`[{"name":"security_authentication","value":"TOPSECRETCOOKIE","domain":"logs.example.org","path":"/_dashboards","hostOnly":true}]`), 0o600)
	rep, err := s.Seed(admin, dir, SeedOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(rep.Scenarios, ",") != "auth,search" || strings.Join(rep.Connections, ",") != "logs" || len(rep.Plans) != 1 {
		t.Fatalf("%+v", rep)
	}
	auth, _ := s.ScenarioByName("auth")
	v := s.view(auth)
	if v.LogConnection != "logs" {
		t.Fatalf("defaults %+v", v)
	}
	// cookie, check, outcome and correlation for the scenario
	ck := "sid=abc"
	in := s.inputOf(&v, s.openSecret(auth))
	in.Assertions = []engine.Assertion{{Path: "success", Op: "equals", Value: true}}
	in.Outcomes, in.Correlate = []string{"result.status"}, "result.id"
	in.AuthType, in.Cookies = ScAuthCookie, &ck
	if _, _, err := s.SaveScenario(auth.ID, in); err != nil {
		t.Fatal(err)
	}
	// re-import adds nothing
	b, _ := os.ReadFile(filepath.Join(dir, "requests.txt"))
	if res, _ := s.ImportRequests(b, ""); len(res.Created) != 0 || len(res.Skipped) != 2 {
		t.Fatalf("reimport %+v", res)
	}
	// no secret or body in clear text anywhere in the database file
	raw, _ := os.ReadFile(filepath.Join(s.Cfg.DataDir, "t.db"))
	wal, _ := os.ReadFile(filepath.Join(s.Cfg.DataDir, "t.db-wal"))
	for _, secret := range []string{"TOPSECRETCOOKIE", "SecretName", "sid=abc"} {
		if bytes.Contains(raw, []byte(secret)) || bytes.Contains(wal, []byte(secret)) {
			t.Fatalf("%s stored in clear text", secret)
		}
	}
	// a run with an SLO
	er := 0.1
	run, err := s.StartRun(admin, "cli", RunInput{Scenario: "auth", Settings: plan.Settings{Levels: []int{2, 4}, Requests: 40,
		SLO: &engine.Thresholds{ErrorRate: &er}, LogConnection: ""}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ExecuteRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Run(run.ID)
	if d.Run.Status != model.StatusDone || d.Run.Requests != 80 || hits.Load() != 80 {
		t.Fatalf("run %+v hits %d", d.Run, hits.Load())
	}
	if d.Run.Verdict != model.VerdictFailed || len(d.Checks) != 2 {
		t.Fatalf("verdict %s %+v", d.Run.Verdict, d.Checks)
	}
	st := d.Levels[0].Stats
	if st.ErrorsBy[engine.ErrAssertion] == 0 || len(st.Outcomes["result.status"]) != 4 {
		t.Fatalf("stats %+v", st)
	}
	var corr int64
	s.DB.Model(&model.Sample{}).Where("run_id = ? AND corr <> ''", run.ID).Count(&corr)
	if corr == 0 {
		t.Fatal("correlation ids not stored")
	}
	for _, h := range d.Config.Scenarios[0].Headers {
		if h.Name == "Cookie" && strings.Contains(h.Value, "abc") {
			t.Fatal("cookie value in the snapshot")
		}
	}
	if len(d.Seconds) == 0 {
		t.Fatal("no seconds stored")
	}
}

func TestTargetsAndLimits(t *testing.T) {
	s := newSvc(t)
	if _, _, err := s.SaveScenario(0, ScenarioInput{Name: "x", URL: "https://not-authorized.example.org/"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartRun(admin, "web", RunInput{Scenario: "x", Settings: plan.Settings{Levels: []int{1}, Requests: 1}}); err == nil ||
		!strings.Contains(err.Error(), "not an authorized target") {
		t.Fatalf("unlisted host: %v", err)
	}
	if _, err := s.AuthorizeTarget(admin, "*.example.org", "", false); err == nil {
		t.Fatal("authorized without confirmation")
	}
	s.AuthorizeTarget(admin, "*.example.org", "", true)
	if _, err := s.StartRun(admin, "web", RunInput{Scenario: "x", Settings: plan.Settings{Levels: []int{501}, Requests: 1}}); err == nil {
		t.Fatal("501 agents accepted")
	}
	st := s.Settings()
	st.Limits.MaxDuration = engine.Dur(15 * time.Minute)
	if err := s.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartRun(admin, "web", RunInput{Scenario: "x", Settings: plan.Settings{Levels: []int{1}, Duration: engine.Dur(20 * time.Minute)}}); err == nil {
		t.Fatal("duration above the limit accepted")
	}
}

func TestCancelQueuedAndRecover(t *testing.T) {
	s := newSvc(t)
	s.AuthorizeTarget(admin, "127.0.0.1", "", true)
	s.SaveScenario(0, ScenarioInput{Name: "local", URL: "http://127.0.0.1:1/"})
	r1, _ := s.StartRun(admin, "web", RunInput{Scenario: "local", Settings: plan.Settings{Levels: []int{1}, Requests: 1}})
	r2, _ := s.StartRun(admin, "web", RunInput{Scenario: "local", Settings: plan.Settings{Levels: []int{1}, Requests: 1}})
	if _, err := s.CancelRun(r1.ID); err != nil {
		t.Fatal(err)
	}
	s.DB.Model(r2).Update("status", model.StatusRunning)
	queued := s.Recover()
	var a, b model.Run
	s.DB.First(&a, r1.ID)
	s.DB.First(&b, r2.ID)
	if a.Status != model.StatusCancelled || b.Status != model.StatusInterrupted || len(queued) != 0 {
		t.Fatalf("%s %s %v", a.Status, b.Status, queued)
	}
}

func TestPlanValidationAgainstDB(t *testing.T) {
	s := newSvc(t)
	_, errs := s.ValidatePlan(`{"name":"p","entries":[{"scenario":"nope"}],"defaults":{"logConnection":"missing"}}`)
	if errs == nil || !strings.Contains(errs.Error(), "no scenario named nope") || !strings.Contains(errs.Error(), "no log connection named missing") {
		t.Fatal(errs)
	}
}

func TestTokens(t *testing.T) {
	s := newSvc(t)
	u, err := s.SaveUser(0, UserInput{Username: "ana", Role: model.RoleOperator, Enabled: true, Password: "0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	tok, row, err := s.CreateToken(u, "ci", 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.TokenUser(tok); err != nil || got.ID != u.ID {
		t.Fatal(err)
	}
	s.RevokeToken(&Principal{UserID: u.ID, Role: u.Role}, row.ID)
	if _, _, err := s.TokenUser(tok); err == nil {
		t.Fatal("revoked token accepted")
	}
}

func TestRateRunEndToEnd(t *testing.T) {
	s := newSvc(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(5 * time.Millisecond) }))
	defer srv.Close()
	s.AuthorizeTarget(admin, "127.0.0.1", "", true)
	if _, _, err := s.SaveScenario(0, ScenarioInput{Name: "h", URL: srv.URL + "/h"}); err != nil {
		t.Fatal(err)
	}
	// rate levels above the agent limit are fine, a cap above it is not
	if _, err := s.StartRun(admin, "cli", RunInput{Scenario: "h", Settings: plan.Settings{Mode: engine.ModeRate, Levels: []int{10}, Requests: 1, MaxAgents: 501}}); err == nil {
		t.Fatal("max agents above the limit accepted")
	}
	if _, err := s.StartRun(admin, "cli", RunInput{Scenario: "h", Settings: plan.Settings{Mode: engine.ModeRate, Levels: []int{6000}, Requests: 1}}); err == nil {
		t.Fatal("6000 req/s accepted")
	}
	zero := int64(0)
	r, err := s.StartRun(admin, "cli", RunInput{Scenario: "h", Settings: plan.Settings{Mode: engine.ModeRate, Levels: []int{20, 40},
		Duration: engine.Dur(time.Second), MaxAgents: 50, SLO: &engine.Thresholds{MaxDropped: &zero}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ExecuteRun(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Run(r.ID)
	if d.Run.Status != model.StatusDone || d.Run.Verdict != model.VerdictPassed || d.Config.MaxAgents != 50 || d.Config.Mode != engine.ModeRate {
		t.Fatalf("%+v %+v", d.Run, d.Config)
	}
	if len(d.Levels) != 2 || d.Levels[1].Agents != 40 || d.Levels[1].Stats.TargetRPS != 40 || d.Levels[1].Stats.Requests < 35 {
		t.Fatalf("levels %+v", d.Levels)
	}
	if len(d.Checks) != 2 || d.Checks[0].Metric != "dropped" {
		t.Fatalf("checks %+v", d.Checks)
	}
	// settings: a rate default above the agent limit
	st := s.Settings()
	st.Defaults.Mode, st.Defaults.Levels = engine.ModeRate, []int{1000}
	if err := s.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	st.Defaults.Levels = []int{6000}
	if err := s.SaveSettings(st); err == nil {
		t.Fatal("rate default above 5000 accepted")
	}
}

func TestMetrics(t *testing.T) {
	s := newSvc(t)
	now := time.Now()
	ago := func(m int) *time.Time { x := now.Add(-time.Duration(m) * time.Minute); return &x }
	hostile := "evil\"name\\with\nbreak"
	long := strings.Repeat("x", 70)
	runs := []model.Run{
		{EntryName: "auth", Status: model.StatusDone, Verdict: model.VerdictPassed, Mode: "load", P95US: 1_200_000, RPS: 12, Requests: 100, Errors: 1, EndedAt: ago(10)},
		{EntryName: "auth", Status: model.StatusRunning, Mode: "rate", Config: `{"scenarios":[{"url":"https://h/x?token=SECRETURL"}]}`},
		{EntryName: hostile, Status: model.StatusInterrupted, Verdict: model.VerdictNotEvaluated, Mode: "load", EndedAt: ago(5)},
		{EntryName: long + "a", Status: model.StatusFailed, Verdict: model.VerdictFailed, Mode: "load", EndedAt: ago(4)},
		{EntryName: long + "b", Status: model.StatusFailed, Verdict: model.VerdictFailed, Mode: "load", EndedAt: ago(3)},
	}
	for i := range runs {
		if err := s.DB.Create(&runs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	live := runs[1].ID
	for sec, n := range []int64{40, 48, 10} {
		s.DB.Create(&model.RunSecond{RunID: live, Second: sec, Agents: 50, Count: n, Errors: 1, P95: 220_000, Dropped: 2})
	}
	var b bytes.Buffer
	if err := s.Metrics(context.Background(), &b); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		`reqfire_runs{status="done"} 1`, `reqfire_runs{status="running"} 1`,
		fmt.Sprintf(`reqfire_live_rps{run="%d",plan="",entry="auth",mode="rate"} 48`, live), // the second before the newest
		`reqfire_live_p95_seconds{run="` + fmt.Sprint(live) + `",plan="",entry="auth",mode="rate"} 0.22`,
		`reqfire_last_passed{plan="",entry="auth",mode="load",status="done"} 1`,
		`reqfire_last_p95_seconds{plan="",entry="auth",mode="load",status="done"} 1.2`,
		`entry="evil\"name\\with\nbreak"`,
		`entry="` + long[:64] + `"`, `entry="` + long[:64-len(fmt.Sprint(runs[3].ID))-1] + `~` + fmt.Sprint(runs[3].ID) + `"`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in\n%s", want, out)
		}
	}
	if strings.Contains(out, "SECRETURL") || strings.Contains(out, `reqfire_last_passed{plan="",entry="evil`) {
		t.Fatalf("URL or not-evaluated verdict exported:\n%s", out)
	}
	// every non-comment line is name{labels} value
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "reqfire_") {
			t.Fatalf("bad line %q", l)
		}
	}
}

func TestCompareSpikeAndKinds(t *testing.T) {
	s := newSvc(t)
	mk := func(mode string, levels ...int) uint {
		r := model.Run{Status: model.StatusDone, Mode: mode}
		s.DB.Create(&r)
		for i, l := range levels {
			b, _ := json.Marshal(engine.Stats{Requests: int64(l), P95: int64(1000 * (i + 1))})
			s.DB.Create(&model.RunLevel{RunID: r.ID, Level: i, Agents: l, Stats: string(b)})
		}
		return r.ID
	}
	a, b := mk("load", 20, 100, 20), mk("load", 20, 100, 20)
	c, err := s.Compare([]uint{a, b})
	if err != nil || len(c.Rows) != 3 || c.Rate {
		t.Fatalf("%v %+v", err, c)
	}
	if c.Rows[0].Agents != 20 || c.Rows[1].Agents != 20 || c.Rows[1].Occurrence != 1 || c.Rows[1].Stats[0].P95 != 3000 {
		t.Fatalf("rows %+v", c.Rows)
	}
	if _, err := s.Compare([]uint{a, mk("rate", 20)}); err == nil || !strings.Contains(err.Error(), "same kind") {
		t.Fatalf("rate vs load: %v", err)
	}
	if c, err := s.Compare([]uint{mk("rate", 50), mk("rate", 50)}); err != nil || !c.Rate {
		t.Fatalf("rate vs rate: %v", err)
	}
}

func TestExplicitZeroRampUp(t *testing.T) {
	s := newSvc(t)
	s.AuthorizeTarget(admin, "127.0.0.1", "", true)
	s.SaveScenario(0, ScenarioInput{Name: "h", URL: "http://127.0.0.1:1/h"})
	zero := engine.Dur(0)
	cfg, _, err := s.prepare("web", RunInput{Scenario: "h", Settings: plan.Settings{Levels: []int{1}, Duration: engine.Dur(time.Second), RampUp: &zero}})
	if err != nil || cfg.RampUp != 0 {
		t.Fatalf("explicit 0: %v %v", err, cfg.RampUp)
	}
	cfg, _, _ = s.prepare("web", RunInput{Scenario: "h", Settings: plan.Settings{Levels: []int{1}, Duration: engine.Dur(time.Second)}})
	if cfg.RampUp != s.Settings().Defaults.RampUp || cfg.RampUp == 0 {
		t.Fatalf("absent ramp-up takes the default, got %v", cfg.RampUp)
	}
	var in RunInput
	json.Unmarshal([]byte(`{"scenario":"h","levels":[1],"duration":"1s","rampUp":"0s"}`), &in)
	if cfg, _, _ = s.prepare("web", in); cfg.RampUp != 0 {
		t.Fatalf("rampUp \"0s\" over the API: %v", cfg.RampUp)
	}
}

// The requests sent during the ramp-up reach the server too: Run.Requests + Warmup is what its logs show.
func TestWarmupTotal(t *testing.T) {
	s := newSvc(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	s.AuthorizeTarget(admin, "127.0.0.1", "", true)
	s.SaveScenario(0, ScenarioInput{Name: "h", URL: srv.URL + "/h"})
	ramp := engine.Dur(time.Second)
	r, err := s.StartRun(admin, "cli", RunInput{Scenario: "h", Settings: plan.Settings{Mode: engine.ModeRate, Levels: []int{20, 20},
		Duration: engine.Dur(time.Second), RampUp: &ramp}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ExecuteRun(context.Background(), r.ID); err != nil {
		t.Fatal(err)
	}
	d, _ := s.Run(r.ID)
	var sent int64
	s.DB.Model(&model.Sample{}).Where("run_id = ?", r.ID).Count(&sent)
	if d.Warmup != 20 || d.Run.Requests != 40 || d.Run.Requests+d.Warmup != sent {
		t.Fatalf("requests %d + warm-up %d, samples %d", d.Run.Requests, d.Warmup, sent)
	}
}

// A scenario stored without lists still shows them as empty, never null.
func TestScenarioListsNeverNull(t *testing.T) {
	s := newSvc(t)
	if err := s.DB.Create(&model.Scenario{Name: "bare", Method: "GET", URL: "http://127.0.0.1/x"}).Error; err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s.Scenarios(""))
	if strings.Contains(string(b), "null") {
		t.Fatal(string(b))
	}
}
