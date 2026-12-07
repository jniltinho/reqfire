package jobs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/database"
	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
	"github.com/jniltinho/reqfire/internal/secret"
	"github.com/jniltinho/reqfire/internal/service"
)

var admin = &service.Principal{Username: "tester", Role: model.RoleAdmin}

// newSvc opens a service on dir: two of them on one dir are two processes sharing the data.
func newSvc(t *testing.T, dir string) *service.Service {
	t.Helper()
	cfg, _ := config.Load("")
	cfg.DataDir = dir
	db, err := database.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secret.Load(filepath.Join(dir, "k"), true)
	if err != nil {
		t.Fatal(err)
	}
	return service.New(db, box, cfg, "web")
}

// api answers after delay; the scenario "api" calls it.
func api(t *testing.T, s *service.Service, delay time.Duration) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(delay)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	if _, err := s.AuthorizeTarget(admin, u.Hostname(), "", true); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SaveScenario(0, service.ScenarioInput{Name: "api", URL: srv.URL}); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T, s *service.Service, st plan.Settings) uint {
	t.Helper()
	zero := engine.Dur(0)
	st.RampUp = &zero
	r, err := s.StartRun(admin, "web", service.RunInput{Scenario: "api", Settings: st})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func run(s *service.Service, id uint) model.Run {
	var r model.Run
	s.DB.First(&r, id)
	return r
}

// until waits for cond, at most 20 s.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// A restart finds two queued runs and one that was running: the two execute in order, the third is interrupted
// and not executed again.
func TestRestartWithQueuedRuns(t *testing.T) {
	s := newSvc(t, t.TempDir())
	api(t, s, 0)
	one := plan.Settings{Levels: []int{1}, Requests: 3}
	dead, a, b := start(t, s, one), start(t, s, one), start(t, s, one)
	s.DB.Model(&model.Run{}).Where("id = ?", dead).Update("status", model.StatusRunning)

	ctx, cancel := context.WithCancel(context.Background())
	q := NewInline(ctx, s, 1)
	defer func() { cancel(); q.Wait() }()
	until(t, "the queued runs", func() bool { return run(s, a).Status == model.StatusDone && run(s, b).Status == model.StatusDone })
	ra, rb, rd := run(s, a), run(s, b), run(s, dead)
	if rb.StartedAt.Before(*ra.EndedAt) {
		t.Fatalf("run %d started at %v, before run %d ended at %v", b, rb.StartedAt, a, ra.EndedAt)
	}
	if rd.Status != model.StatusInterrupted || rd.Requests != 0 {
		t.Fatalf("the run left running is %s with %d requests", rd.Status, rd.Requests)
	}
}

// A backlog larger than the queue's channel does not hold the start.
func TestLargeBacklogDoesNotBlockStart(t *testing.T) {
	s := newSvc(t, t.TempDir())
	rows := make([]model.Run, 10001)
	for i := range rows {
		rows[i].Status = model.StatusQueued
	}
	if err := s.DB.CreateInBatches(rows, 500).Error; err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // nothing executes: only the start is measured
	began := time.Now()
	q := NewInline(ctx, s, 1)
	if d := time.Since(began); d > 2*time.Second {
		t.Fatalf("NewInline took %v with 10001 queued runs", d)
	}
	q.Wait()
}

// Stopping in the middle of a run: Wait returns with the run stored as cancelled, with what it measured, and the
// queued runs still queued.
func TestStopStoresTheRunningRun(t *testing.T) {
	s := newSvc(t, t.TempDir())
	api(t, s, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	q := NewInline(ctx, s, 1)
	s.Queue = q
	long := plan.Settings{Levels: []int{2}, Duration: engine.Dur(time.Minute)}
	first, second := start(t, s, long), start(t, s, long)
	until(t, "the first run to send requests", func() bool {
		var n int64
		s.DB.Model(&model.Sample{}).Where("run_id = ?", first).Count(&n)
		return n > 20
	})
	cancel()
	done := make(chan struct{})
	go func() { q.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Wait did not return within 10 s of the stop")
	}
	r1, r2 := run(s, first), run(s, second)
	if r1.Status != model.StatusCancelled || r1.Requests == 0 || r1.EndedAt == nil {
		t.Fatalf("the running run is %s with %d requests, ended %v", r1.Status, r1.Requests, r1.EndedAt)
	}
	if r2.Status != model.StatusQueued {
		t.Fatalf("the queued run is %s", r2.Status)
	}
}

// A second process starting on the same data leaves alone the run a live process is executing.
func TestRecoverLeavesLiveRunsAlone(t *testing.T) {
	dir := t.TempDir()
	s := newSvc(t, dir)
	api(t, s, 5*time.Millisecond)
	id := start(t, s, plan.Settings{Levels: []int{1}, Duration: engine.Dur(time.Minute)})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.ExecuteRun(ctx, id) }()
	until(t, "the run to be running", func() bool { return run(s, id).Status == model.StatusRunning })

	other := newSvc(t, dir)
	if queued := other.Recover(); len(queued) != 0 {
		t.Fatalf("queued = %v", queued)
	}
	if st := run(s, id).Status; st != model.StatusRunning {
		t.Fatalf("the live run became %s", st)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if st := run(s, id).Status; st != model.StatusCancelled {
		t.Fatalf("the run ended as %s", st)
	}
	// its lock is free again: a run left "running" now is a dead one
	s.DB.Model(&model.Run{}).Where("id = ?", id).Update("status", model.StatusRunning)
	other.Recover()
	if st := run(s, id).Status; st != model.StatusInterrupted {
		t.Fatalf("the dead run is %s", st)
	}
}
