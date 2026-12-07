package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/gofrs/flock"
	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/logs"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
)

// RunInput starts a run: one scenario, a weighted mix, or (CLI) a request given by flags.
type RunInput struct {
	Scenario  string          `json:"scenario"`
	Scenarios []plan.Weighted `json:"scenarios"`
	Request   *engine.Request `json:"-"`
	Inline    *plan.Inline    `json:"-"`
	Notes     string          `json:"notes"`
	Group     string          `json:"-"`
	PlanName  string          `json:"-"`
	EntryName string          `json:"-"`
	plan.Settings
}

// ScenarioSnap is a scenario as it was used by a run, without secret values.
type ScenarioSnap struct {
	Name         string             `json:"name"`
	Type         string             `json:"type"`
	Method       string             `json:"method"`
	URL          string             `json:"url"`
	Weight       int                `json:"weight"`
	AuthType     string             `json:"auth_type"`
	Headers      []engine.Header    `json:"headers"`
	Variants     []VariantInfo      `json:"variants"`
	VariantMode  string             `json:"variant_mode"`
	Expect       string             `json:"expect"`
	BodyContains string             `json:"body_contains,omitempty"`
	Assertions   []engine.Assertion `json:"assertions,omitempty"`
	Outcomes     []string           `json:"outcomes,omitempty"`
	Correlate    string             `json:"correlate,omitempty"`
	TimeoutMS    int64              `json:"timeout_ms"`
}

// RunConfig is the snapshot of what a run used.
type RunConfig struct {
	Mode           string             `json:"mode"`
	Levels         []int              `json:"levels"`
	Duration       engine.Dur         `json:"duration"`
	Requests       int64              `json:"requests"`
	RampUp         engine.Dur         `json:"ramp_up"`
	Think          engine.Dur         `json:"think"`
	Interval       engine.Dur         `json:"interval"`
	AbortErrorRate float64            `json:"abort_error_rate"`
	KeepAlive      bool               `json:"keep_alive"`
	MaxAgents      int                `json:"max_agents,omitempty"` // rate mode: agent pool cap
	SLO            *engine.Thresholds `json:"slo,omitempty"`
	LogConnection  string             `json:"log_connection"`
	LogQuery       string             `json:"log_query"`
	Scenarios      []ScenarioSnap     `json:"scenarios"`
}

const masked = "••••"

func snap(r *engine.Request) ScenarioSnap {
	sn := ScenarioSnap{Name: r.Name, Type: r.Type, Method: r.Method, URL: r.URL, Weight: r.Weight, VariantMode: r.VariantMode,
		Expect: r.Expect, BodyContains: r.BodyContains, Assertions: r.Assertions, Outcomes: r.Outcomes, Correlate: r.Correlate,
		TimeoutMS: r.Timeout.Milliseconds(), AuthType: ScAuthNone}
	for _, h := range r.Headers {
		v := h.Value
		switch strings.ToLower(h.Name) {
		case "authorization":
			kind, _, _ := strings.Cut(v, " ")
			sn.AuthType = strings.ToLower(kind)
			v = kind + " " + masked
		case "cookie":
			var ns []string
			for _, part := range strings.Split(v, ";") {
				k, _, _ := strings.Cut(strings.TrimSpace(part), "=")
				ns = append(ns, k+"="+masked)
			}
			v = strings.Join(ns, "; ")
			if sn.AuthType == ScAuthNone {
				sn.AuthType = ScAuthCookie
			}
		default:
			if looksSecret(h.Name) {
				v = masked
			}
		}
		sn.Headers = append(sn.Headers, engine.Header{Name: h.Name, Value: v})
	}
	for _, v := range r.Variants {
		sn.Variants = append(sn.Variants, VariantInfo{Name: v.Name, Bytes: len(v.Body), SHA256: sha(v.Body)})
	}
	return sn
}

func looksSecret(name string) bool {
	n := strings.ToLower(name)
	for _, k := range []string{"token", "secret", "key", "auth", "password", "session"} {
		if strings.Contains(n, k) {
			return true
		}
	}
	return false
}

func newGroup() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// prepare resolves an input into the engine requests and the snapshot.
func (s *Service) prepare(origin string, in RunInput) (*RunConfig, []*engine.Request, error) {
	st := s.Settings()
	d := st.Defaults
	cfg := &RunConfig{Mode: in.Mode, Levels: in.Levels, Duration: in.Duration, Requests: in.Requests, Think: in.Think,
		Interval: in.Interval, SLO: in.SLO, LogConnection: in.LogConnection, LogQuery: in.LogQuery}
	if cfg.Mode == "" {
		cfg.Mode = d.Mode
	}
	if len(cfg.Levels) == 0 {
		cfg.Levels = d.Levels
	}
	if cfg.Duration == 0 && cfg.Requests == 0 {
		cfg.Duration, cfg.Requests = d.Duration, d.Requests
	}
	// an explicit 0 means no ramp-up (a spike); only an absent ramp-up takes the default
	if in.RampUp != nil {
		cfg.RampUp = *in.RampUp
	} else if in.Requests == 0 {
		cfg.RampUp = d.RampUp
	}
	if cfg.Interval == 0 {
		cfg.Interval = d.Interval
	}
	cfg.AbortErrorRate = d.AbortErrorRate
	if in.AbortErrorRate != nil {
		cfg.AbortErrorRate = *in.AbortErrorRate
	}
	cfg.KeepAlive = d.KeepAlive
	if in.KeepAlive != nil {
		cfg.KeepAlive = *in.KeepAlive
	}
	if cfg.Mode == engine.ModeRate {
		cfg.MaxAgents = in.MaxAgents
		if cfg.MaxAgents == 0 {
			cfg.MaxAgents = st.Limits.MaxAgents
		}
	}
	timeout := in.Timeout.D()
	if timeout == 0 {
		timeout = d.Timeout.D()
	}
	// limits
	f := map[string]string{}
	for _, l := range cfg.Levels {
		if cfg.Mode == engine.ModeRate {
			if l < 1 || l > engine.MaxRate {
				f["levels"] = fmt.Sprintf("the rate must be from 1 to %d requests per second", engine.MaxRate)
			}
		} else if l < 1 || l > st.Limits.MaxAgents {
			f["levels"] = fmt.Sprintf("agents must be from 1 to %d", st.Limits.MaxAgents)
		}
	}
	if cfg.MaxAgents < 0 || cfg.MaxAgents > st.Limits.MaxAgents {
		f["maxAgents"] = fmt.Sprintf("the maximum of agents must be from 1 to %d", st.Limits.MaxAgents)
	}
	if cfg.Duration < 0 || cfg.RampUp < 0 || cfg.Think < 0 || cfg.Interval < 0 || cfg.Requests < 0 {
		f["duration"] = "durations and counts cannot be negative"
	}
	if t := cfg.SLO; t != nil && t.MaxDropped != nil && *t.MaxDropped < 0 {
		f["slo"] = "the dropped requests allowed cannot be negative"
	}
	if cfg.Duration.D() > st.Limits.MaxDuration.D() {
		f["duration"] = "the maximum duration is " + st.Limits.MaxDuration.D().String()
	}
	if cfg.Requests > st.Limits.MaxRequests {
		f["requests"] = fmt.Sprintf("the maximum is %d requests per level", st.Limits.MaxRequests)
	}
	if len(f) > 0 {
		return nil, nil, Invalid(f)
	}
	// requests
	var reqs []*engine.Request
	var queries []string
	addSc := func(name string, w int) error {
		sc, err := s.ScenarioByName(name)
		if err != nil {
			return err
		}
		r, _ := s.Resolve(sc)
		r.Weight = w
		reqs = append(reqs, r)
		if q := logs.Normalize(sc.LogQuery); q != "" {
			queries = append(queries, q) // each API's filter in the search syntax before they are joined
		}
		if cfg.LogConnection == "" && sc.LogConnection != "" {
			cfg.LogConnection = sc.LogConnection
		}
		return nil
	}
	switch {
	case in.Request != nil:
		reqs = append(reqs, in.Request)
	case in.Inline != nil:
		r, err := inlineRequest(origin, in.Inline)
		if err != nil {
			return nil, nil, err
		}
		reqs = append(reqs, r)
	case in.Scenario != "":
		if err := addSc(in.Scenario, 1); err != nil {
			return nil, nil, err
		}
	case len(in.Scenarios) > 0:
		seen := map[string]bool{}
		for _, w := range in.Scenarios {
			if seen[w.Scenario] {
				return nil, nil, Bad("the scenario " + w.Scenario + " is in the mix twice")
			}
			seen[w.Scenario] = true
			if w.Weight < 1 {
				return nil, nil, Invalid(map[string]string{"scenarios": "every weight must be at least 1"})
			}
			if err := addSc(w.Scenario, w.Weight); err != nil {
				return nil, nil, err
			}
		}
	default:
		return nil, nil, Bad("choose a scenario or a mix of scenarios")
	}
	for _, r := range reqs {
		if r.Timeout == 0 {
			r.Timeout = timeout
		}
	}
	if cfg.LogQuery == "" && len(queries) > 0 {
		if len(queries) == 1 {
			cfg.LogQuery = queries[0]
		} else {
			cfg.LogQuery = "(" + strings.Join(queries, ") OR (") + ")"
		}
	}
	if cfg.LogConnection == "" {
		cfg.LogConnection = d.LogConnection
	}
	if cfg.LogConnection != "" {
		if _, err := s.ConnectionByName(cfg.LogConnection); err != nil {
			return nil, nil, err
		}
	}
	ec := s.engineConfig(cfg, reqs, 0)
	if err := ec.Validate(); err != nil {
		var se *Error
		if e, ok := err.(*Error); ok {
			se = e
			return nil, nil, se
		}
		return nil, nil, Bad(err.Error())
	}
	for _, r := range reqs {
		cfg.Scenarios = append(cfg.Scenarios, snap(r))
	}
	return cfg, reqs, nil
}

func inlineRequest(origin string, in *plan.Inline) (*engine.Request, error) {
	r := &engine.Request{Name: in.Name, Type: in.Type, Method: strings.ToUpper(in.Method), URL: in.URL, Expect: in.Expect}
	if r.Method == "" {
		r.Method = "GET"
		if len(in.Body) > 0 {
			r.Method = "POST"
		}
	}
	resolve := func(v string) (string, error) {
		if !strings.Contains(v, "${env:") {
			return v, nil
		}
		if origin != "cli" {
			return "", Bad("${env:…} values are only resolved by the command line")
		}
		return plan.ResolveEnv(v)
	}
	var err error
	if r.URL, err = resolve(r.URL); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(in.Headers))
	for k := range in.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, err := resolve(in.Headers[k])
		if err != nil {
			return nil, err
		}
		r.Headers = append(r.Headers, engine.Header{Name: k, Value: v})
	}
	if len(in.Body) > 0 {
		body := string(in.Body)
		var str string
		if json.Unmarshal(in.Body, &str) == nil {
			body = str
		}
		if body, err = resolve(body); err != nil {
			return nil, err
		}
		r.Variants = []engine.Variant{{Name: "v1", Body: body}}
		if !hasHeader(r.Headers, "Content-Type") {
			r.Headers = append(r.Headers, engine.Header{Name: "Content-Type", Value: "application/json"})
		}
	}
	return r, nil
}

func hasHeader(hs []engine.Header, name string) bool {
	for _, h := range hs {
		if strings.EqualFold(h.Name, name) {
			return true
		}
	}
	return false
}

func (s *Service) engineConfig(cfg *RunConfig, reqs []*engine.Request, seed uint64) engine.Config {
	return engine.Config{Mode: cfg.Mode, Levels: cfg.Levels, Duration: cfg.Duration.D(), Requests: cfg.Requests, RampUp: cfg.RampUp.D(),
		Think: cfg.Think.D(), Interval: cfg.Interval.D(), AbortErrorRate: cfg.AbortErrorRate, KeepAlive: cfg.KeepAlive,
		MaxAgents: cfg.MaxAgents, Scenarios: reqs, Check: s.TargetCheck(), Seed: seed}
}

// StartRun validates, stores and queues a run. Without a queue (CLI local mode) the caller executes it.
func (s *Service) StartRun(p *Principal, origin string, in RunInput) (*model.Run, error) {
	cfg, reqs, err := s.prepare(origin, in)
	if err != nil {
		return nil, err
	}
	cb, _ := json.Marshal(cfg)
	rb, _ := json.Marshal(reqs)
	var types []string
	for _, r := range reqs {
		if r.Type != "" && !oneOf(r.Type, types...) {
			types = append(types, r.Type)
		}
	}
	run := &model.Run{Group: in.Group, PlanName: in.PlanName, EntryName: in.EntryName, Label: strings.TrimSpace(in.Label),
		Notes: strings.TrimSpace(in.Notes), Origin: origin, Status: model.StatusQueued, Mode: cfg.Mode, Types: "," + strings.Join(types, ",") + ",",
		Config: string(cb), Secret: s.Box.Seal(string(rb)), LogConnection: cfg.LogConnection}
	if p != nil {
		run.StartedBy = p.Username
	}
	if run.EntryName == "" {
		names := make([]string, len(reqs))
		for i, r := range reqs {
			names[i] = r.Name
		}
		run.EntryName = strings.Join(names, " + ")
	}
	if err := s.DB.Create(run).Error; err != nil {
		return nil, err
	}
	if s.Queue != nil {
		if err := s.Queue.Enqueue(run.ID); err != nil {
			s.DB.Model(run).Updates(map[string]any{"status": model.StatusFailed, "reason": "could not queue: " + err.Error()})
			return nil, Failed("could not queue the run: " + err.Error())
		}
	}
	return run, nil
}

// RunFilter selects runs of the history.
type RunFilter struct {
	Status, Origin, Type, Scenario, Plan, Group, Text string
	From, To                                          time.Time
	Limit, Offset                                     int
}

// Runs lists runs newest first.
func (s *Service) Runs(f RunFilter) ([]model.Run, int64) {
	q := s.DB.Model(&model.Run{})
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.Origin != "" {
		q = q.Where("origin = ?", f.Origin)
	}
	if f.Type != "" {
		q = q.Where("types LIKE ?", "%,"+f.Type+",%")
	}
	if f.Scenario != "" {
		q = q.Where("entry_name LIKE ?", "%"+f.Scenario+"%")
	}
	if f.Plan != "" {
		q = q.Where("plan_name = ?", f.Plan)
	}
	if f.Group != "" {
		q = q.Where("batch = ?", f.Group)
	}
	if f.Text != "" {
		l := "%" + f.Text + "%"
		q = q.Where("label LIKE ? OR notes LIKE ? OR entry_name LIKE ? OR started_by LIKE ?", l, l, l, l)
	}
	if !f.From.IsZero() {
		q = q.Where("created_at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("created_at < ?", f.To)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 50
	}
	var out []model.Run
	q.Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

// LevelView is one stored level summary.
type LevelView struct {
	Level    int          `json:"level"`
	Agents   int          `json:"agents"`
	Scenario string       `json:"scenario"`
	Type     string       `json:"type"`
	Stats    engine.Stats `json:"stats"`
}

// RunDetail is everything the run page and the reports show.
type RunDetail struct {
	Run      model.Run         `json:"run"`
	Config   RunConfig         `json:"config"`
	Levels   []LevelView       `json:"levels"`
	Checks   []engine.Check    `json:"checks"`
	Warnings []string          `json:"warnings"`
	Seconds  []model.RunSecond `json:"seconds"`
	Logs     *model.RunLogs    `json:"logs_meta,omitempty"`
	LogData  *logs.Result      `json:"logs,omitempty"`
	Position int               `json:"queue_position,omitempty"`
	// Warmup counts the requests sent during the ramp-ups: the server received and logged them, but they are left
	// out of Run.Requests and of every statistic. Run.Requests + Warmup is what the server saw.
	Warmup int64 `json:"warmup"`
}

// Run reads a run with its results.
func (s *Service) Run(id uint) (*RunDetail, error) {
	var r model.Run
	if err := s.DB.First(&r, id).Error; err != nil {
		return nil, NotFound("run")
	}
	d := &RunDetail{Run: r, Levels: []LevelView{}, Checks: []engine.Check{}, Warnings: []string{}}
	_ = json.Unmarshal([]byte(r.Config), &d.Config)
	_ = json.Unmarshal([]byte(r.Checks), &d.Checks)
	_ = json.Unmarshal([]byte(r.Warnings), &d.Warnings)
	if d.Warnings == nil {
		d.Warnings = []string{}
	}
	var lv []model.RunLevel
	s.DB.Where("run_id = ?", id).Order("level, scenario").Find(&lv)
	for _, l := range lv {
		v := LevelView{Level: l.Level, Agents: l.Agents, Scenario: l.Scenario, Type: l.Type}
		_ = json.Unmarshal([]byte(l.Stats), &v.Stats)
		if l.Scenario == "" {
			d.Warmup += v.Stats.Warmup
		}
		d.Levels = append(d.Levels, v)
	}
	s.DB.Where("run_id = ?", id).Order("second, scenario").Find(&d.Seconds)
	var rl model.RunLogs
	if s.DB.First(&rl, "run_id = ?", id).Error == nil {
		d.Logs = &rl
		if rl.Data != "" {
			d.LogData = &logs.Result{}
			_ = json.Unmarshal([]byte(rl.Data), d.LogData)
		}
	}
	if r.Status == model.StatusQueued {
		var n int64
		s.DB.Model(&model.Run{}).Where("status = ? AND id < ?", model.StatusQueued, id).Count(&n)
		d.Position = int(n) + 1
	}
	return d, nil
}

// Live is what a page following a run polls every second.
type Live struct {
	Run      model.Run         `json:"run"`
	Seconds  []model.RunSecond `json:"seconds"`
	Levels   []LevelView       `json:"levels"`
	Position int               `json:"queue_position,omitempty"`
}

// LiveRun returns the run and the seconds after the given one.
func (s *Service) LiveRun(id uint, after int) (*Live, error) {
	var r model.Run
	if err := s.DB.First(&r, id).Error; err != nil {
		return nil, NotFound("run")
	}
	l := &Live{Run: r, Seconds: []model.RunSecond{}, Levels: []LevelView{}}
	s.DB.Where("run_id = ? AND second > ?", id, after).Order("second, scenario").Find(&l.Seconds)
	var lv []model.RunLevel
	s.DB.Where("run_id = ? AND scenario = ''", id).Order("level").Find(&lv)
	for _, x := range lv {
		v := LevelView{Level: x.Level, Agents: x.Agents}
		_ = json.Unmarshal([]byte(x.Stats), &v.Stats)
		l.Levels = append(l.Levels, v)
	}
	if r.Status == model.StatusQueued {
		var n int64
		s.DB.Model(&model.Run{}).Where("status = ? AND id < ?", model.StatusQueued, id).Count(&n)
		l.Position = int(n) + 1
	}
	return l, nil
}

// CancelRun stops a queued run at once, and asks a running one to stop (it stops within 5 s).
func (s *Service) CancelRun(id uint) (*model.Run, error) {
	var r model.Run
	if err := s.DB.First(&r, id).Error; err != nil {
		return nil, NotFound("run")
	}
	switch r.Status {
	case model.StatusQueued:
		now := time.Now()
		res := s.DB.Model(&model.Run{}).Where("id = ? AND status = ?", id, model.StatusQueued).
			Updates(map[string]any{"status": model.StatusCancelled, "reason": "cancelled before it started", "ended_at": now, "verdict": model.VerdictNotEvaluated})
		if res.RowsAffected == 0 {
			return s.CancelRun(id)
		}
	case model.StatusRunning:
		s.DB.Model(&r).Update("cancel_requested", true)
	default:
		return &r, Conflict("the run is not queued or running")
	}
	return &r, nil
}

// DeleteRun removes a finished run and its results.
func (s *Service) DeleteRun(id uint) (*model.Run, error) {
	var r model.Run
	if err := s.DB.First(&r, id).Error; err != nil {
		return nil, NotFound("run")
	}
	if r.Status == model.StatusQueued || r.Status == model.StatusRunning {
		return nil, Conflict("cancel the run first")
	}
	return &r, s.deleteRuns([]uint{id})
}

func (s *Service) deleteRuns(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		for _, m := range []any{&model.Sample{}, &model.RunSecond{}, &model.RunLevel{}} {
			if err := tx.Where("run_id IN ?", ids).Delete(m).Error; err != nil {
				return err
			}
		}
		tx.Where("run_id IN ?", ids).Delete(&model.RunLogs{})
		return tx.Delete(&model.Run{}, ids).Error
	})
}

// runLock is the file a process holds locked while it executes a run, so another process starting on the same
// data can tell a live run from one left behind by a dead process.
func (s *Service) runLock(id uint) *flock.Flock {
	return flock.New(filepath.Join(s.Cfg.DataDir, fmt.Sprintf("run-%d.lock", id)))
}

// Recover marks runs left running by a dead process as interrupted; it returns the queued ones. A run another
// live process is executing (the CLI beside the console) holds its lock and is left alone.
func (s *Service) Recover() []uint {
	var running []uint
	s.DB.Model(&model.Run{}).Where("status = ?", model.StatusRunning).Pluck("id", &running)
	for _, id := range running {
		l := s.runLock(id)
		ok, err := l.TryLock()
		if err != nil {
			slog.Error("run lock: the run is left as it is", "run", id, "err", err)
			continue
		}
		if !ok {
			continue
		}
		s.DB.Model(&model.Run{}).Where("id = ? AND status = ?", id, model.StatusRunning).Updates(map[string]any{"status": model.StatusInterrupted,
			"reason": "the process executing it stopped; it was not restarted", "ended_at": time.Now(), "verdict": model.VerdictNotEvaluated})
		_ = l.Unlock()
		_ = os.Remove(l.Path())
	}
	var ids []uint
	s.DB.Model(&model.Run{}).Where("status = ?", model.StatusQueued).Order("id").Pluck("id", &ids)
	return ids
}

// Prune applies the retention settings.
func (s *Service) Prune() {
	r := s.Settings().Retention
	if r.SamplesDays > 0 {
		var ids []uint
		s.DB.Model(&model.Run{}).Where("created_at < ? AND status NOT IN ?", time.Now().AddDate(0, 0, -r.SamplesDays),
			[]string{model.StatusQueued, model.StatusRunning}).Pluck("id", &ids)
		if len(ids) > 0 {
			s.DB.Where("run_id IN ?", ids).Delete(&model.Sample{})
		}
	}
	if r.LogsDays > 0 {
		var ids []uint
		s.DB.Model(&model.Run{}).Where("created_at < ?", time.Now().AddDate(0, 0, -r.LogsDays)).Pluck("id", &ids)
		if len(ids) > 0 {
			s.DB.Where("run_id IN ?", ids).Delete(&model.RunLogs{})
		}
	}
	if r.RunsDays > 0 {
		var ids []uint
		s.DB.Model(&model.Run{}).Where("created_at < ? AND status NOT IN ?", time.Now().AddDate(0, 0, -r.RunsDays),
			[]string{model.StatusQueued, model.StatusRunning}).Pluck("id", &ids)
		_ = s.deleteRuns(ids)
	}
	if r.AuditDays > 0 {
		s.DB.Where("at < ?", time.Now().AddDate(0, 0, -r.AuditDays)).Delete(&model.Event{})
	}
	if r.ClientHistoryDays > 0 {
		s.DB.Where("created_at < ?", s.now().AddDate(0, 0, -r.ClientHistoryDays)).Delete(&model.ClientHistory{})
	}
	s.pruneCookieSessions()
}

// SamplesRetained tells whether the raw samples of a run are still stored.
func (s *Service) SamplesRetained(id uint) bool {
	var n int64
	s.DB.Model(&model.Sample{}).Where("run_id = ?", id).Limit(1).Count(&n)
	return n > 0
}

// --- execution ---

type dbSink struct {
	s       *Service
	run     *model.Run
	max     int64
	n       int64
	batch   []model.Sample
	replace []model.Sample
	levels  []engine.LevelResult
	types   map[string]string
	err     error
}

func (k *dbSink) Second(rows []engine.SecondRow) {
	out := make([]model.RunSecond, len(rows))
	for i, r := range rows {
		out[i] = model.RunSecond{RunID: k.run.ID, Second: r.Second, Level: r.Level, Agents: r.Agents, Scenario: r.Scenario, Count: r.Count,
			Errors: r.Errors, P50: r.P50, P90: r.P90, P95: r.P95, P99: r.P99, Min: r.Min, Max: r.Max, Mean: r.Mean, Jitter: r.Jitter,
			TTFB: r.TTFB, Lag: r.Lag, CPU: r.CPU, Dropped: r.Dropped}
	}
	if err := k.s.DB.Create(&out).Error; err != nil {
		k.err = err
	}
	k.flush()
}

func (k *dbSink) Sample(x engine.SampleRow) {
	k.n++
	r := x.Result
	m := model.Sample{RunID: k.run.ID, At: x.AtMS, Level: x.Level, Agents: x.Agents, Scenario: x.Scenario, Agent: x.Agent, Variant: x.Variant,
		Status: r.Status, ErrClass: r.ErrClass, Detail: clip(r.Detail, 200), DNS: r.DNS, Connect: r.Connect, TLS: r.TLS, TTFB: r.TTFB,
		Total: r.Total, Bytes: r.Bytes, Warmup: x.Warmup, Corr: r.CorrID}
	if k.n <= k.max {
		m.Seq = k.n
		k.batch = append(k.batch, m)
	} else {
		// reservoir: keep an even selection of every request
		j, _ := rand.Int(rand.Reader, big.NewInt(k.n))
		if j.Int64() < k.max {
			m.Seq = j.Int64() + 1
			k.replace = append(k.replace, m)
		}
	}
	if len(k.batch)+len(k.replace) >= 1000 {
		k.flush()
	}
}

func (k *dbSink) flush() {
	if len(k.batch) == 0 && len(k.replace) == 0 {
		return
	}
	err := k.s.DB.Transaction(func(tx *gorm.DB) error {
		if len(k.batch) > 0 {
			if err := tx.CreateInBatches(k.batch, 500).Error; err != nil {
				return err
			}
		}
		for _, m := range k.replace {
			if err := tx.Where("run_id = ? AND seq = ?", m.RunID, m.Seq).Delete(&model.Sample{}).Error; err != nil {
				return err
			}
			if err := tx.Create(&m).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		k.err = err
	}
	k.batch, k.replace = k.batch[:0], k.replace[:0]
}

func (k *dbSink) Level(level, agents int, stats map[string]engine.Stats) {
	k.flush()
	k.levels = append(k.levels, engine.LevelResult{Level: level, Agents: agents, Stats: stats})
	for name, st := range stats {
		b, _ := json.Marshal(st)
		row := model.RunLevel{RunID: k.run.ID, Level: level, Agents: agents, Scenario: name, Type: k.types[name], Stats: string(b)}
		if err := k.s.DB.Create(&row).Error; err != nil {
			k.err = err
		}
	}
}

// ExecuteRun runs a queued run to its end. It is called by the in-process queue or the CLI. When ctx ends (the
// process is stopping) the run is stopped and stored, and its server logs are not read.
func (s *Service) ExecuteRun(ctx context.Context, id uint) error {
	stopping := ctx
	l := s.runLock(id)
	// held before the run shows as running: see Recover
	ok, err := l.TryLock()
	if err != nil {
		return fmt.Errorf("run %d: lock: %w", id, err) // without the lock a second process could take it too
	}
	if !ok {
		return nil // another process is executing it
	}
	defer func() {
		_ = l.Unlock()
		_ = os.Remove(l.Path())
	}()
	now := time.Now()
	res := s.DB.Model(&model.Run{}).Where("id = ? AND status = ?", id, model.StatusQueued).
		Updates(map[string]any{"status": model.StatusRunning, "started_at": now})
	if res.RowsAffected == 0 {
		return nil // cancelled while queued, or taken by another process
	}
	var run model.Run
	s.DB.First(&run, id)
	var cfg RunConfig
	_ = json.Unmarshal([]byte(run.Config), &cfg)
	var reqs []*engine.Request
	txt, err := s.Box.Open(run.Secret)
	if err == nil {
		err = json.Unmarshal([]byte(txt), &reqs)
	}
	if err != nil {
		s.finish(&run, model.StatusFailed, "the stored requests cannot be opened: "+err.Error(), nil, nil)
		return err
	}
	types := map[string]string{"": ""}
	for _, r := range reqs {
		types[r.Name] = r.Type
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				var c model.Run
				if s.DB.Select("cancel_requested").First(&c, id).Error == nil && c.CancelRequested {
					cancel()
					return
				}
			}
		}
	}()
	sink := &dbSink{s: s, run: &run, max: int64(s.Settings().Retention.MaxSamples), types: types}
	s.System("info", "run.start", fmt.Sprintf("run #%d", id), run.EntryName)
	out, err := engine.Run(ctx, s.engineConfig(&cfg, reqs, uint64(id)), sink)
	sink.flush()
	if err != nil {
		s.finish(&run, model.StatusFailed, err.Error(), sink.levels, nil)
		return nil
	}
	status := model.StatusDone
	switch out.Status {
	case "aborted":
		status = model.StatusAborted
	case "cancelled":
		status = model.StatusCancelled
	}
	if sink.err != nil {
		out.Warnings = append(out.Warnings, "some results could not be stored: "+sink.err.Error())
	}
	s.finish(&run, status, out.Reason, sink.levels, out.Warnings)
	if run.LogConnection != "" && status != model.StatusFailed && stopping.Err() == nil {
		lctx, lcancel := context.WithTimeout(stopping, 2*time.Minute) // a stop does not wait for the log console
		_ = s.FetchRunLogs(lctx, id)
		lcancel()
	}
	s.Prune()
	return nil
}

func (s *Service) finish(run *model.Run, status, reason string, levels []engine.LevelResult, warnings []string) {
	var cfg RunConfig
	_ = json.Unmarshal([]byte(run.Config), &cfg)
	verdict, checks := model.VerdictNotEvaluated, []engine.Check(nil)
	if len(levels) > 0 && status != model.StatusFailed {
		verdict, checks = engine.Evaluate(cfg.SLO, levels)
		if status != model.StatusDone && verdict == model.VerdictPassed {
			verdict = model.VerdictNotEvaluated // a stopped run did not prove anything
		}
	}
	var reqs, errs, p95 int64
	var rps float64
	for _, l := range levels {
		t := l.Stats[""]
		reqs += t.Requests
		errs += t.Errors
		if t.P95 > p95 {
			p95 = t.P95
		}
		if t.RPS > rps {
			rps = t.RPS
		}
	}
	cb, _ := json.Marshal(checks)
	wb, _ := json.Marshal(warnings)
	now := time.Now()
	s.DB.Model(run).Updates(map[string]any{"status": status, "reason": reason, "verdict": verdict, "checks": string(cb), "warnings": string(wb),
		"requests": reqs, "errors": errs, "p95_us": p95, "rps": rps, "ended_at": now})
	lvl := "info"
	if status != model.StatusDone {
		lvl = "warn"
	}
	s.System(lvl, "run.end", fmt.Sprintf("run #%d", run.ID), status+" "+verdict+" "+reason)
}

// FetchRunLogs reads the logs of a run's window and stores them with the run.
func (s *Service) FetchRunLogs(ctx context.Context, id uint) error {
	var run model.Run
	if err := s.DB.First(&run, id).Error; err != nil {
		return NotFound("run")
	}
	var cfg RunConfig
	_ = json.Unmarshal([]byte(run.Config), &cfg)
	name := run.LogConnection
	if name == "" {
		return Bad("this run has no log connection")
	}
	if run.StartedAt == nil {
		return Bad("the run never started")
	}
	end := time.Now()
	if run.EndedAt != nil {
		end = *run.EndedAt
	}
	rl := model.RunLogs{RunID: id, Connection: name, FetchedAt: time.Now()}
	c, err := s.ConnectionByName(name)
	if err != nil {
		rl.Status, rl.Detail = "error", err.Error()
		s.DB.Save(&rl)
		return err
	}
	// client latency of every correlated request (ms)
	client := map[string]float64{}
	var rows []model.Sample
	s.DB.Select("corr, total").Where("run_id = ? AND corr <> '' AND warmup = ?", id, false).Limit(logs.MaxIDs).Find(&rows)
	for _, r := range rows {
		client[r.Corr] = float64(r.Total) / 1000
	}
	res, err := s.LogClient(c).Fetch(ctx, *run.StartedAt, end, cfg.LogQuery, client)
	if err != nil {
		s.connState(c, err, "")
		rl.Status, rl.Detail = "error", err.Error()
		if strings.Contains(err.Error(), logs.ErrAuth.Error()) {
			rl.Status = "auth-expired"
		}
		s.DB.Save(&rl)
		s.DB.Model(&run).Update("logs_status", rl.Status)
		return Failed("the logs could not be fetched: " + err.Error())
	}
	b, _ := json.Marshal(res)
	rl.Status, rl.Data, rl.Detail = "ok", string(b), res.Note
	s.DB.Save(&rl)
	s.DB.Model(&run).Update("logs_status", "ok")
	s.connState(c, nil, fmt.Sprintf("logs of run #%d fetched", id))
	return nil
}

// Comparison of several runs, per level (by number of agents).
type Comparison struct {
	Runs []model.Run  `json:"runs"`
	Rows []CompareRow `json:"rows"`
	// Rate is true when the levels are requests per second (every compared run is in mode rate).
	Rate bool `json:"rate"`
}

// CompareRow is one level across the compared runs: its value (agents or req/s) and, when a run repeats a value
// (a spike: 20, 100, 20), which occurrence of it.
type CompareRow struct {
	Agents     int             `json:"agents"`
	Occurrence int             `json:"occurrence,omitempty"` // 0 = first time this value appears in a run
	Stats      []*engine.Stats `json:"stats"`                // one per run (nil when that run had no such level)
	DeltaP95   []*float64      `json:"delta_p95"`            // % against the first run
}

// Compare puts 2 to 5 runs side by side. Runs at a rate and runs with agents are not comparable.
func (s *Service) Compare(ids []uint) (*Comparison, error) {
	if len(ids) < 2 || len(ids) > 5 {
		return nil, Bad("compare 2 to 5 runs")
	}
	c := &Comparison{}
	type key struct{ value, occ int }
	byLevel := map[key][]*engine.Stats{}
	var keys []key
	for i, id := range ids {
		d, err := s.Run(id)
		if err != nil {
			return nil, err
		}
		rate := d.Run.Mode == engine.ModeRate
		if i == 0 {
			c.Rate = rate
		} else if rate != c.Rate {
			return nil, Bad("compare runs of the same kind: a run at a rate (requests per second) cannot be compared with a run with agents")
		}
		c.Runs = append(c.Runs, d.Run)
		seen := map[int]int{}
		for _, l := range d.Levels {
			if l.Scenario != "" {
				continue
			}
			k := key{l.Agents, seen[l.Agents]}
			seen[l.Agents]++
			if byLevel[k] == nil {
				byLevel[k] = make([]*engine.Stats, len(ids))
				keys = append(keys, k)
			}
			st := l.Stats
			byLevel[k][i] = &st
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].value != keys[j].value {
			return keys[i].value < keys[j].value
		}
		return keys[i].occ < keys[j].occ
	})
	for _, k := range keys {
		row := CompareRow{Agents: k.value, Occurrence: k.occ, Stats: byLevel[k], DeltaP95: make([]*float64, len(ids))}
		if base := row.Stats[0]; base != nil && base.P95 > 0 {
			for i, st := range row.Stats {
				if st != nil {
					d := (float64(st.P95) - float64(base.P95)) / float64(base.P95) * 100
					row.DeltaP95[i] = &d
				}
			}
		}
		c.Rows = append(c.Rows, row)
	}
	return c, nil
}

// LastSecond is the highest second stored for a run (-1 when none).
func (s *Service) LastSecond(id uint) int {
	var n *int
	s.DB.Model(&model.RunSecond{}).Where("run_id = ?", id).Select("max(second)").Scan(&n)
	if n == nil {
		return -1
	}
	return *n
}

var _ = slog.Info
