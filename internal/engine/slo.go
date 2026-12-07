package engine

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"
)

// Dur is a duration written as "800ms", "2s" in JSON (a bare number is milliseconds).
type Dur time.Duration

// UnmarshalJSON reads "800ms" or 800.
func (d *Dur) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		var n float64
		if err2 := json.Unmarshal(b, &n); err2 != nil {
			return fmt.Errorf("duration must be a string like \"800ms\"")
		}
		*d = Dur(time.Duration(n * float64(time.Millisecond)))
		return nil
	}
	if s == "" {
		*d = 0
		return nil
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("%q is not a duration (e.g. 800ms, 2s)", s)
	}
	*d = Dur(v)
	return nil
}

// MarshalJSON writes the duration as text.
func (d Dur) MarshalJSON() ([]byte, error) {
	if d == 0 {
		return []byte(`""`), nil
	}
	return json.Marshal(time.Duration(d).String())
}

// D is the time.Duration.
func (d Dur) D() time.Duration { return time.Duration(d) }

// Thresholds is the SLO of a run. Zero values are not checked. ByScenario overrides them per scenario.
type Thresholds struct {
	P50        Dur                   `json:"p50,omitempty"`
	P95        Dur                   `json:"p95,omitempty"`
	P99        Dur                   `json:"p99,omitempty"`
	Jitter     Dur                   `json:"jitter,omitempty"`
	ErrorRate  *float64              `json:"errorRate,omitempty"`
	MinRPS     float64               `json:"minRps,omitempty"`
	MaxDropped *int64                `json:"maxDropped,omitempty"` // rate mode, level total only
	ByScenario map[string]Thresholds `json:"byScenario,omitempty"`
}

// Empty tells whether nothing is checked.
func (t *Thresholds) Empty() bool {
	if t == nil {
		return true
	}
	return t.P50 == 0 && t.P95 == 0 && t.P99 == 0 && t.Jitter == 0 && t.ErrorRate == nil && t.MinRPS == 0 && t.MaxDropped == nil && len(t.ByScenario) == 0
}

func (t Thresholds) merge(o Thresholds) Thresholds {
	if o.P50 != 0 {
		t.P50 = o.P50
	}
	if o.P95 != 0 {
		t.P95 = o.P95
	}
	if o.P99 != 0 {
		t.P99 = o.P99
	}
	if o.Jitter != 0 {
		t.Jitter = o.Jitter
	}
	if o.ErrorRate != nil {
		t.ErrorRate = o.ErrorRate
	}
	if o.MinRPS != 0 {
		t.MinRPS = o.MinRPS
	}
	t.ByScenario = nil
	t.MaxDropped = nil // a dropped slot has no scenario: the criterion is global only
	return t
}

// Check is one threshold applied to one level.
type Check struct {
	Level     int    `json:"level"`
	Agents    int    `json:"agents"`
	Scenario  string `json:"scenario"`
	Metric    string `json:"metric"`
	Threshold string `json:"threshold"`
	Measured  string `json:"measured"`
	Passed    bool   `json:"passed"`
}

// LevelResult is what the SLO is evaluated on.
type LevelResult struct {
	Level, Agents int
	Stats         map[string]Stats // "" = all scenarios
}

func ms(us int64) string { return strconv.FormatFloat(float64(us)/1000, 'f', 1, 64) + " ms" }

// Evaluate returns the verdict ("passed", "failed", "not evaluated") and every check. The global thresholds
// apply to the total; each scenario named in ByScenario is checked with the global values overridden by its own.
func Evaluate(t *Thresholds, levels []LevelResult) (string, []Check) {
	if t.Empty() {
		return "not evaluated", nil
	}
	var checks []Check
	verdict := "passed"
	add := func(lr LevelResult, sc string, th Thresholds, s Stats) {
		c := func(metric, limit, got string, ok bool) {
			checks = append(checks, Check{lr.Level, lr.Agents, sc, metric, limit, got, ok})
			if !ok {
				verdict = "failed"
			}
		}
		// before the zero-request guard: a rate level whose every slot was dropped must still fail
		if sc == "" && th.MaxDropped != nil && s.TargetRPS > 0 {
			c("dropped", fmt.Sprintf("≤ %d", *th.MaxDropped), strconv.FormatInt(s.Dropped, 10), s.Dropped <= *th.MaxDropped)
		}
		if s.Requests == 0 {
			return
		}
		if th.P50 > 0 {
			c("p50", "≤ "+ms(th.P50.D().Microseconds()), ms(s.P50), s.P50 <= th.P50.D().Microseconds())
		}
		if th.P95 > 0 {
			c("p95", "≤ "+ms(th.P95.D().Microseconds()), ms(s.P95), s.P95 <= th.P95.D().Microseconds())
		}
		if th.P99 > 0 {
			c("p99", "≤ "+ms(th.P99.D().Microseconds()), ms(s.P99), s.P99 <= th.P99.D().Microseconds())
		}
		if th.Jitter > 0 {
			c("jitter", "≤ "+ms(th.Jitter.D().Microseconds()), ms(s.Jitter), s.Jitter <= th.Jitter.D().Microseconds())
		}
		if th.ErrorRate != nil {
			c("error_rate", fmt.Sprintf("≤ %.2f%%", *th.ErrorRate*100), fmt.Sprintf("%.2f%%", s.ErrorRate*100), s.ErrorRate <= *th.ErrorRate)
		}
		if th.MinRPS > 0 {
			c("rps", fmt.Sprintf("≥ %.1f", th.MinRPS), fmt.Sprintf("%.1f", s.RPS), s.RPS >= th.MinRPS)
		}
	}
	for _, lr := range levels {
		add(lr, "", *t, lr.Stats[""])
		for name, o := range t.ByScenario {
			if s, ok := lr.Stats[name]; ok {
				add(lr, name, t.merge(o), s)
			}
		}
	}
	return verdict, checks
}
