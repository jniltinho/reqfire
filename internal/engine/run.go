package engine

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
)

// Modes.
const (
	ModeLoad    = "load"
	ModeLatency = "latency"
	// ModeRate is the open model: each level is a target rate in requests per second.
	ModeRate = "rate"
)

// MaxAgents is the hard ceiling of concurrent agents.
const MaxAgents = 500

// MaxRate is the hard ceiling of a rate level, in requests per second.
const MaxRate = 5000

// RatePresets are the rate levels offered by the console.
var RatePresets = []int{1, 5, 10, 20, 50, 100, 200, 500, 1000}

// Presets are the levels offered by the console.
var Presets = []int{10, 20, 30, 40, 50, 100, 200, 300, 400, 500}

// Config is one run.
type Config struct {
	Mode           string
	Levels         []int
	Duration       time.Duration
	Requests       int64 // per level; 0 = duration only
	RampUp         time.Duration
	Think          time.Duration
	Interval       time.Duration // latency mode
	AbortErrorRate float64       // 0 = never abort
	KeepAlive      bool
	MaxAgents      int // rate mode: agent pool cap (0 = MaxAgents)
	Scenarios      []*Request
	Check          HostCheck
	Seed           uint64
}

// Validate refuses a run that cannot start.
func (c *Config) Validate() error {
	if c.Mode == "" {
		c.Mode = ModeLoad
	}
	if c.Mode != ModeLoad && c.Mode != ModeLatency && c.Mode != ModeRate {
		return fmt.Errorf("mode %q is not load, latency or rate", c.Mode)
	}
	if len(c.Levels) == 0 {
		return errors.New("at least one level is required")
	}
	for _, l := range c.Levels {
		if c.Mode == ModeRate {
			if l < 1 || l > MaxRate {
				return fmt.Errorf("the rate must be between 1 and %d requests per second (got %d)", MaxRate, l)
			}
		} else if l < 1 || l > MaxAgents {
			return fmt.Errorf("agents must be between 1 and %d (got %d)", MaxAgents, l)
		}
	}
	if c.Duration < 0 || c.RampUp < 0 || c.Think < 0 || c.Interval < 0 || c.Requests < 0 {
		return errors.New("durations and counts cannot be negative")
	}
	if c.Mode == ModeRate {
		if c.MaxAgents == 0 {
			c.MaxAgents = MaxAgents
		}
		if c.MaxAgents < 1 || c.MaxAgents > MaxAgents {
			return fmt.Errorf("the maximum of agents must be between 1 and %d (got %d)", MaxAgents, c.MaxAgents)
		}
	}
	if c.Duration <= 0 && c.Requests <= 0 {
		return errors.New("set a duration or a request count")
	}
	if c.Mode == ModeLatency && c.Interval <= 0 {
		c.Interval = time.Second
	}
	if len(c.Scenarios) == 0 {
		return errors.New("at least one scenario is required")
	}
	for _, r := range c.Scenarios {
		if err := r.prepare(); err != nil {
			return fmt.Errorf("%s: %w", r.Name, err)
		}
		u, err := url.Parse(r.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s: the URL must be http(s)://host/…", r.Name)
		}
		if c.Check != nil {
			if err := c.Check(u.Hostname()); err != nil {
				return err
			}
		}
		if r.Weight <= 0 {
			r.Weight = 1
		}
	}
	return nil
}

// SecondRow is one second of the run for one scenario ("" = all).
type SecondRow struct {
	Second, Level, Agents  int
	Scenario               string
	Count, Errors          int64
	P50, P90, P95, P99     int64
	Min, Max, Mean, Jitter int64
	TTFB                   int64
	Lag                    int64
	CPU                    float64
	Dropped                int64 // rate mode: requests not sent this second
}

// SampleRow is one request as stored.
type SampleRow struct {
	Seq      int64
	AtMS     int64
	Level    int
	Agents   int
	Scenario string
	Agent    int
	Variant  string
	Result   *Result
	Warmup   bool
}

// Sink receives the results while the run goes on. Calls come from one goroutine.
type Sink interface {
	Second(rows []SecondRow)
	Level(level, agents int, stats map[string]Stats) // key "" is all scenarios
	Sample(s SampleRow)
}

// Outcome of a run.
type Outcome struct {
	Status   string // done | aborted | cancelled
	Reason   string
	Warnings []string
}

type event struct {
	res               Result
	scen, agent       int
	variant           string
	warmup, hasJitter bool
	jitter            int64
	ttfbJitter        int64
	missed            int
}

type levelEnd struct {
	durMS int64
	rate  *rateEnd // rate mode only
	reply chan map[string]Stats
}

// Run executes every level in order. Cancelling ctx stops it within the request timeout at most (in-flight
// requests are interrupted and not counted).
func Run(ctx context.Context, cfg Config, sink Sink) (Outcome, error) {
	if err := cfg.Validate(); err != nil {
		return Outcome{}, err
	}
	runCtx, cancelRun := context.WithCancelCause(ctx)
	defer cancelRun(nil)
	start := time.Now()
	col := newCollector(cfg, start, sink, func(reason string) { cancelRun(errAbort{reason}) })
	go col.loop()
	defer col.stop()

	var seq atomic.Int64
	var dropped, late int64
	for li, agents := range cfg.Levels {
		if runCtx.Err() != nil {
			break
		}
		col.setLevel(li, agents)
		le := levelEnd{reply: make(chan map[string]Stats)}
		if cfg.Mode == ModeRate {
			measured, re := runRateLevel(runCtx, cfg, li, agents, col, &seq)
			le.durMS, le.rate = measured.Milliseconds(), &re
			dropped += re.dropped
			late += re.late
		} else {
			le.durMS = runLevel(runCtx, cfg, li, agents, col, &seq).Milliseconds()
		}
		// the level's agents have all returned: every count is final when the collector closes the level
		col.ctl <- le
		sink.Level(li, agents, <-le.reply)
	}
	out := Outcome{Status: "done", Warnings: col.warnings()}
	if dropped-late > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"the target rate was not reached: %d requests were dropped because all %d agents were busy", dropped-late, cfg.MaxAgents))
	}
	if late > 0 {
		out.Warnings = append(out.Warnings, fmt.Sprintf(
			"the generator could not keep the schedule: %d requests were dropped late", late))
	}
	if cause := context.Cause(runCtx); cause != nil {
		var ab errAbort
		if errors.As(cause, &ab) {
			out.Status, out.Reason = "aborted", ab.reason
		} else if ctx.Err() != nil {
			out.Status, out.Reason = "cancelled", "cancelled by a user"
		}
	}
	return out, nil
}

type errAbort struct{ reason string }

func (e errAbort) Error() string { return e.reason }

// runLevel runs one level and returns the length of its measured phase.
func runLevel(ctx context.Context, cfg Config, li, agents int, col *collector, seq *atomic.Int64) time.Duration {
	levelStart := time.Now()
	measuredStart := levelStart.Add(cfg.RampUp)
	stop := make(chan struct{})
	var once sync.Once
	closeStop := func() { once.Do(func() { close(stop) }) }
	if cfg.Duration > 0 {
		t := time.AfterFunc(cfg.RampUp+cfg.Duration, closeStop)
		defer t.Stop()
	}
	go func() {
		select {
		case <-ctx.Done():
			closeStop()
		case <-stop:
		}
	}()
	var counter atomic.Int64
	total := 0
	for _, r := range cfg.Scenarios {
		total += r.Weight
	}
	var wg sync.WaitGroup
	for a := 0; a < agents; a++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			ag := &agentState{id: id, cfg: &cfg, col: col, stop: stop, ctx: ctx, li: li, measuredStart: measuredStart,
				counter: &counter, seq: seq, total: total,
				rnd: rand.New(rand.NewPCG(cfg.Seed+uint64(li)*1000+uint64(id), uint64(id)+7))}
			ag.run(levelStart, agents)
		}(a)
	}
	wg.Wait()
	closeStop()
	end := time.Now()
	if end.Before(measuredStart) {
		return 0
	}
	return end.Sub(measuredStart)
}

type agentState struct {
	id            int
	cfg           *Config
	col           *collector
	stop          chan struct{}
	ctx           context.Context
	li            int
	measuredStart time.Time
	counter       *atomic.Int64
	seq           *atomic.Int64
	total         int
	rnd           *rand.Rand
	clients       []*http.Client
	prev, prevT   []int64
}

func (a *agentState) pick() int {
	if len(a.cfg.Scenarios) == 1 {
		return 0
	}
	x := a.rnd.IntN(a.total)
	for i, r := range a.cfg.Scenarios {
		if x < r.Weight {
			return i
		}
		x -= r.Weight
	}
	return len(a.cfg.Scenarios) - 1
}

func (a *agentState) sleep(d time.Duration) bool {
	if d <= 0 {
		select {
		case <-a.stop:
			return false
		default:
			return true
		}
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-a.stop:
		return false
	case <-t.C:
		return true
	}
}

// setup gives the agent its own connection pool and one client per scenario.
func (a *agentState) setup() *http.Transport {
	cfg := a.cfg
	tr := NewTransport(cfg.KeepAlive)
	a.clients = make([]*http.Client, len(cfg.Scenarios))
	for i, r := range cfg.Scenarios {
		a.clients[i] = NewClient(tr, r.FollowRedirects, cfg.Check)
	}
	a.prev, a.prevT = make([]int64, len(cfg.Scenarios)), make([]int64, len(cfg.Scenarios))
	return tr
}

// request sends one request of a scenario picked by weight; false when the run was cancelled meanwhile.
func (a *agentState) request(warm bool) (event, bool) {
	i := a.pick()
	r := a.cfg.Scenarios[i]
	v := r.pickVariant(a.rnd.IntN)
	res := Do(a.ctx, a.clients[i], r, v, r.seq.Add(1), a.id, 0)
	if res.ErrClass == errCancelled {
		return event{}, false
	}
	e := event{res: res, scen: i, agent: a.id, variant: v.Name, warmup: warm}
	if a.prev[i] > 0 {
		e.hasJitter = true
		e.jitter = abs(res.Total - a.prev[i])
		e.ttfbJitter = abs(res.TTFB - a.prevT[i])
	}
	a.prev[i], a.prevT[i] = res.Total, res.TTFB
	return e, true
}

func (a *agentState) run(levelStart time.Time, agents int) {
	cfg := a.cfg
	tr := a.setup()
	defer tr.CloseIdleConnections()
	// agents start evenly over the ramp-up (load) or over one interval (latency)
	spread := cfg.RampUp
	if cfg.Mode == ModeLatency {
		spread = cfg.Interval
	}
	if spread > 0 && agents > 1 {
		if !a.sleep(time.Until(levelStart.Add(spread * time.Duration(a.id) / time.Duration(agents)))) {
			return
		}
	}
	next := time.Now()
	for {
		missed := 0
		if cfg.Mode == ModeLatency {
			if d := time.Until(next); d > 0 {
				if !a.sleep(d) {
					return
				}
			} else if !a.sleep(0) {
				return
			}
		} else if !a.sleep(0) {
			return
		}
		warm := time.Now().Before(a.measuredStart)
		if cfg.Requests > 0 && !warm && a.counter.Add(1) > cfg.Requests {
			return
		}
		e, ok := a.request(warm)
		if !ok {
			return
		}
		if cfg.Mode == ModeLatency {
			next = next.Add(cfg.Interval)
			if now := time.Now(); now.After(next) {
				missed = int(now.Sub(next)/cfg.Interval) + 1
				next = now
			}
			e.missed = missed
		}
		a.col.events <- e
		if cfg.Mode == ModeLoad && cfg.Think > 0 && !a.sleep(cfg.Think) {
			return
		}
	}
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
