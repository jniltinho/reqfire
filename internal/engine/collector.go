package engine

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// collector owns every accumulator: agents send events, a ticker closes each second.
type collector struct {
	cfg    Config
	start  time.Time
	sink   Sink
	abort  func(string)
	events chan event
	ctl    chan levelEnd
	done   chan struct{}
	wg     sync.WaitGroup

	level, agents atomic.Int64
	seq           int64

	secTotal *acc
	secScen  []*acc
	lvlTotal *acc
	lvlScen  []*acc
	second   int

	window  [10][2]int64 // requests, errors of the last 10 seconds
	aborted bool

	// secDropped counts the rate-mode slots dropped since the last second was closed (written by the pacer).
	secDropped atomic.Int64

	lagMax     atomic.Int64
	lagSeconds int
	cpuPrev    time.Duration
	warn       []string
	warnMu     sync.Mutex
}

func newCollector(cfg Config, start time.Time, sink Sink, abort func(string)) *collector {
	c := &collector{cfg: cfg, start: start, sink: sink, abort: abort, events: make(chan event, 8192),
		ctl: make(chan levelEnd), done: make(chan struct{}),
		secTotal: newAcc(false), lvlTotal: newAcc(true)}
	for range cfg.Scenarios {
		c.secScen = append(c.secScen, newAcc(false))
		c.lvlScen = append(c.lvlScen, newAcc(true))
	}
	c.cpuPrev = cpuTime()
	return c
}

func (c *collector) setLevel(li, agents int) {
	c.level.Store(int64(li))
	c.agents.Store(int64(agents))
}

func (c *collector) stop() {
	close(c.done)
	c.wg.Wait()
}

func (c *collector) warnings() []string {
	c.warnMu.Lock()
	defer c.warnMu.Unlock()
	return append([]string(nil), c.warn...)
}

// lagProbe measures how late a 50 ms timer fires: a busy generator distorts its own measurements.
func (c *collector) lagProbe() {
	defer c.wg.Done()
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-c.done:
			return
		case now := <-t.C:
			lag := now.Sub(last) - 50*time.Millisecond
			last = now
			if us := lag.Microseconds(); us > c.lagMax.Load() {
				c.lagMax.Store(us)
			}
		}
	}
}

func (c *collector) loop() {
	c.wg.Add(2)
	go c.lagProbe()
	defer c.wg.Done()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case e := <-c.events:
			c.add(e)
		case le := <-c.ctl:
			c.drain()
			c.flushSecond()
			out := map[string]Stats{"": c.lvlTotal.stats(le.durMS)}
			if le.rate != nil {
				t := out[""]
				t.TargetRPS, t.Dropped, t.PeakAgents = float64(le.rate.target), le.rate.dropped, le.rate.peak
				out[""] = t
			}
			if len(c.cfg.Scenarios) > 1 {
				for i, r := range c.cfg.Scenarios {
					out[r.Name] = c.lvlScen[i].stats(le.durMS)
				}
			}
			c.lvlTotal.reset()
			for _, a := range c.lvlScen {
				a.reset()
			}
			le.reply <- out
		case <-tick.C:
			c.flushSecond()
		case <-c.done:
			return
		}
	}
}

func (c *collector) drain() {
	for {
		select {
		case e := <-c.events:
			c.add(e)
		default:
			return
		}
	}
}

func (c *collector) add(e event) {
	c.seq++
	li, ag := int(c.level.Load()), int(c.agents.Load())
	c.sink.Sample(SampleRow{Seq: c.seq, AtMS: time.Since(c.start).Milliseconds(), Level: li, Agents: ag,
		Scenario: c.cfg.Scenarios[e.scen].Name, Agent: e.agent, Variant: e.variant, Result: &e.res, Warmup: e.warmup})
	c.secTotal.add(&e)
	c.secScen[e.scen].add(&e)
	if e.warmup {
		c.lvlTotal.warmup++
		c.lvlScen[e.scen].warmup++
		return
	}
	c.lvlTotal.add(&e)
	c.lvlScen[e.scen].add(&e)
}

func row(a *acc, sec, li, ag int, name string) SecondRow {
	s := a.stats(0)
	return SecondRow{Second: sec, Level: li, Agents: ag, Scenario: name, Count: s.Requests, Errors: s.Errors,
		P50: s.P50, P90: s.P90, P95: s.P95, P99: s.P99, Min: s.Min, Max: s.Max, Mean: s.Mean, Jitter: s.Jitter, TTFB: s.TTFBP50}
}

func (c *collector) flushSecond() {
	li, ag := int(c.level.Load()), int(c.agents.Load())
	r := row(c.secTotal, c.second, li, ag, "")
	r.Lag = c.lagMax.Swap(0)
	r.Dropped = c.secDropped.Swap(0)
	cpu := cpuTime()
	if cpu >= 0 && c.cpuPrev >= 0 {
		r.CPU = float64(cpu-c.cpuPrev) / float64(time.Second) * 100
	}
	c.cpuPrev = cpu
	rows := []SecondRow{r}
	if len(c.cfg.Scenarios) > 1 {
		for i, sc := range c.cfg.Scenarios {
			if c.secScen[i].n > 0 {
				rows = append(rows, row(c.secScen[i], c.second, li, ag, sc.Name))
			}
		}
	}
	// abort rule over the last 10 seconds
	c.window[c.second%10] = [2]int64{r.Count, r.Errors}
	if c.cfg.AbortErrorRate > 0 && !c.aborted {
		var n, e int64
		for _, w := range c.window {
			n, e = n+w[0], e+w[1]
		}
		if n >= 10 && float64(e)/float64(n) > c.cfg.AbortErrorRate {
			c.aborted = true
			c.abort(fmt.Sprintf("error rate %.0f%% over the last 10 s is above the abort threshold of %.0f%%",
				float64(e)/float64(n)*100, c.cfg.AbortErrorRate*100))
		}
	}
	if r.Lag > 100_000 {
		c.lagSeconds++
		if c.lagSeconds == 3 {
			c.warnMu.Lock()
			c.warn = append(c.warn, "the load generator was saturated (scheduling delay above 100 ms): latencies may include client-side delay")
			c.warnMu.Unlock()
		}
	}
	if r.Count > 0 || r.Errors > 0 || r.Dropped > 0 || c.second == 0 {
		c.sink.Second(rows)
	} else {
		c.sink.Second(rows[:1])
	}
	c.secTotal.reset()
	for _, a := range c.secScen {
		a.reset()
	}
	c.second++
}
