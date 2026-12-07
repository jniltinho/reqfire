package engine

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"
)

// lateLimit is how overdue a slot may be and still be sent: a pacer stalled longer than this (GC, CPU starvation)
// drops the slot instead of bursting it out.
var lateLimit = time.Second

// rateEnd is what a rate level reports to the collector when it ends. Every field is final: the pacer has stopped
// and every worker has returned.
type rateEnd struct {
	target  int
	dropped int64 // measured phase, busy pool and late together
	late    int64 // measured phase, dropped for being overdue
	peak    int
}

// dueTime is when slot n (from 0) of a level starts, from the level start. Without ramp-up the slots are 1/rate
// apart; with a ramp of T the rate grows linearly from 0 to the target, so the cumulative count is rate·t²/(2T)
// until T, then grows at the full rate.
func dueTime(n int64, rate float64, ramp time.Duration) time.Duration {
	T := ramp.Seconds()
	var sec float64
	if T <= 0 {
		sec = float64(n) / rate
	} else if half := rate * T / 2; float64(n) < half {
		sec = math.Sqrt(2 * T * float64(n) / rate)
	} else {
		sec = T + (float64(n)-half)/rate
	}
	return time.Duration(math.Round(sec * float64(time.Second)))
}

// runRateLevel sends requests at fixed instants (open model). A pool of agents grows on demand up to the cap; a slot
// that finds every agent busy at the cap is dropped, never queued. It returns the measured schedule window.
func runRateLevel(ctx context.Context, cfg Config, li, rate int, col *collector, seq *atomic.Int64) (time.Duration, rateEnd) {
	re := rateEnd{target: rate}
	levelStart := time.Now()
	measuredStart := levelStart.Add(cfg.RampUp)
	end := time.Duration(-1) // no time cutoff: a request count ends the level
	if cfg.Duration > 0 {
		end = cfg.RampUp + cfg.Duration
	}
	total := 0
	for _, r := range cfg.Scenarios {
		total += r.Weight
	}
	stop := make(chan struct{}) // never closed: rate workers stop when jobs closes
	jobs := make(chan bool)     // true = warm-up slot
	var wg sync.WaitGroup
	workers := 0
	startWorker := func(first bool) {
		id := workers
		workers++
		wg.Add(1)
		go func() {
			defer wg.Done()
			a := &agentState{id: id, cfg: &cfg, col: col, stop: stop, ctx: ctx, li: li, measuredStart: measuredStart, total: total, seq: seq,
				rnd: rand.New(rand.NewPCG(cfg.Seed+uint64(li)*1000+uint64(id), uint64(id)+7))}
			tr := a.setup()
			defer tr.CloseIdleConnections()
			warm := first
			for {
				e, ok := a.request(warm)
				if !ok {
					return
				}
				col.events <- e
				var more bool
				if warm, more = <-jobs; !more {
					return
				}
			}
		}()
	}
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	var started int64
	stopAt := time.Time{}
	for n := int64(0); ; n++ {
		due := dueTime(n, float64(rate), cfg.RampUp)
		if end >= 0 && due >= end {
			stopAt = levelStart.Add(end)
			break
		}
		if cfg.Requests > 0 && started >= cfg.Requests {
			stopAt = time.Now()
			break
		}
		at := levelStart.Add(due)
		if wait := time.Until(at); wait > 0 {
			timer.Reset(wait)
			select {
			case <-ctx.Done():
			case <-timer.C:
			}
		}
		if ctx.Err() != nil {
			stopAt = time.Now()
			break
		}
		warm := due < cfg.RampUp
		dropped := false
		switch {
		case time.Since(at) > lateLimit:
			dropped = true
			if !warm {
				re.late++
			}
		default:
			select {
			case jobs <- warm:
			default:
				if workers < cfg.MaxAgents {
					startWorker(warm)
				} else {
					dropped = true
				}
			}
		}
		if dropped {
			col.secDropped.Add(1)
			if !warm {
				re.dropped++
			}
			continue
		}
		if !warm {
			started++
		}
	}
	close(jobs)
	wg.Wait()
	re.peak = workers
	if stopAt.Before(measuredStart) {
		return 0, re
	}
	return stopAt.Sub(measuredStart), re
}
