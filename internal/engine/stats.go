package engine

import (
	"math"
	"sort"

	"github.com/HdrHistogram/hdrhistogram-go"
)

// Stats summarises a set of requests (a level, a level of one scenario). Times are in microseconds.
type Stats struct {
	Requests   int64   `json:"requests"`
	Errors     int64   `json:"errors"`
	ErrorRate  float64 `json:"error_rate"`
	RPS        float64 `json:"rps"`
	DurationMS int64   `json:"duration_ms"`
	Bytes      int64   `json:"bytes"`
	Warmup     int64   `json:"warmup"`
	Missed     int64   `json:"missed_intervals"`

	// rate mode, total of a level only
	TargetRPS  float64 `json:"target_rps,omitempty"`
	Dropped    int64   `json:"dropped,omitempty"`
	PeakAgents int     `json:"peak_agents,omitempty"`

	Min    int64   `json:"min"`
	Max    int64   `json:"max"`
	Mean   int64   `json:"mean"`
	P50    int64   `json:"p50"`
	P90    int64   `json:"p90"`
	P95    int64   `json:"p95"`
	P99    int64   `json:"p99"`
	StdDev int64   `json:"stddev"`
	CV     float64 `json:"cv"`
	IQR    int64   `json:"iqr"`
	Spread int64   `json:"spread"` // p99 − p50
	Jitter int64   `json:"jitter"` // mean |Δ| of consecutive latencies of one agent

	TTFBP50    int64 `json:"ttfb_p50"`
	TTFBP95    int64 `json:"ttfb_p95"`
	TTFBP99    int64 `json:"ttfb_p99"`
	TTFBJitter int64 `json:"ttfb_jitter"`

	DNSMean      int64 `json:"dns_mean"`
	ConnectMean  int64 `json:"connect_mean"`
	TLSMean      int64 `json:"tls_mean"`
	TTFBMean     int64 `json:"ttfb_mean"`
	TransferMean int64 `json:"transfer_mean"`

	Statuses  map[string]int64            `json:"statuses"`
	ErrorsBy  map[string]int64            `json:"errors_by"`
	TopErrors []ErrorCount                `json:"top_errors"`
	Outcomes  map[string]map[string]int64 `json:"outcomes,omitempty"`
	Variants  map[string]int64            `json:"variants,omitempty"`
	Histogram []Bucket                    `json:"histogram"`
}

// ErrorCount is one error message and how often it happened.
type ErrorCount struct {
	Class  string `json:"class"`
	Detail string `json:"detail"`
	Count  int64  `json:"count"`
}

// Bucket of the latency histogram: requests with latency ≤ LE (µs) and above the previous bucket.
type Bucket struct {
	LE    int64 `json:"le"`
	Count int64 `json:"count"`
}

// acc accumulates requests; it is owned by the collector goroutine.
type acc struct {
	h, ttfb                        *hdrhistogram.Histogram
	n, errs, bytes, warmup, missed int64
	sum, sumSq                     float64
	dns, conn, tls, ttfbSum, xfer  int64
	jit, jitN, tjit, tjitN         int64
	statuses, errorsBy, variants   map[string]int64
	errDetail                      map[[2]string]int64
	outcomes                       map[string]map[string]int64
	full                           bool // keep the maps (level summaries), not for per-second rows
}

func newAcc(full bool) *acc {
	a := &acc{h: hdrhistogram.New(1, 120_000_000, 3), ttfb: hdrhistogram.New(1, 120_000_000, 3), full: full}
	a.reset()
	return a
}

func (a *acc) reset() {
	a.h.Reset()
	a.ttfb.Reset()
	a.n, a.errs, a.bytes, a.warmup, a.missed = 0, 0, 0, 0, 0
	a.sum, a.sumSq = 0, 0
	a.dns, a.conn, a.tls, a.ttfbSum, a.xfer = 0, 0, 0, 0, 0
	a.jit, a.jitN, a.tjit, a.tjitN = 0, 0, 0, 0
	if a.full {
		a.statuses, a.errorsBy, a.variants = map[string]int64{}, map[string]int64{}, map[string]int64{}
		a.errDetail, a.outcomes = map[[2]string]int64{}, map[string]map[string]int64{}
	}
}

func clamp(v int64) int64 {
	if v < 1 {
		return 1
	}
	if v > 120_000_000 {
		return 120_000_000
	}
	return v
}

func (a *acc) add(e *event) {
	r := &e.res
	a.missed += int64(e.missed)
	a.n++
	a.bytes += r.Bytes
	_ = a.h.RecordValue(clamp(r.Total))
	f := float64(r.Total)
	a.sum += f
	a.sumSq += f * f
	a.dns += r.DNS
	a.conn += r.Connect
	a.tls += r.TLS
	a.ttfbSum += r.TTFB
	a.xfer += r.Transfer
	if r.TTFB > 0 {
		_ = a.ttfb.RecordValue(clamp(r.TTFB))
	}
	if e.hasJitter {
		a.jit += e.jitter
		a.jitN++
		a.tjit += e.ttfbJitter
		a.tjitN++
	}
	if r.ErrClass != "" {
		a.errs++
	}
	if !a.full {
		return
	}
	if r.Status > 0 {
		a.statuses[itoa(r.Status)]++
	}
	if r.ErrClass != "" {
		a.errorsBy[r.ErrClass]++
		d := r.Detail
		if len(d) > 160 {
			d = d[:160]
		}
		if len(a.errDetail) < 200 {
			a.errDetail[[2]string{r.ErrClass, d}]++
		}
	}
	if e.variant != "" {
		a.variants[e.variant]++
	}
	for p, v := range r.Outcomes {
		m := a.outcomes[p]
		if m == nil {
			m = map[string]int64{}
			a.outcomes[p] = m
		}
		if len(m) < 50 {
			m[v]++
		} else {
			m["(other)"]++
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func q(h *hdrhistogram.Histogram, p float64) int64 {
	if h.TotalCount() == 0 {
		return 0
	}
	return h.ValueAtQuantile(p)
}

// stats computes the summary; durMS is the measured phase length (for throughput).
func (a *acc) stats(durMS int64) Stats {
	s := Stats{Requests: a.n, Errors: a.errs, Bytes: a.bytes, Warmup: a.warmup, Missed: a.missed, DurationMS: durMS}
	if a.n == 0 {
		return s
	}
	n := float64(a.n)
	s.ErrorRate = float64(a.errs) / n
	if durMS > 0 {
		s.RPS = n / (float64(durMS) / 1000)
	}
	s.Min, s.Max = a.h.Min(), a.h.Max()
	mean := a.sum / n
	s.Mean = int64(mean)
	if v := a.sumSq/n - mean*mean; v > 0 {
		s.StdDev = int64(math.Sqrt(v))
	}
	if mean > 0 {
		s.CV = float64(s.StdDev) / mean
	}
	s.P50, s.P90, s.P95, s.P99 = q(a.h, 50), q(a.h, 90), q(a.h, 95), q(a.h, 99)
	s.IQR = q(a.h, 75) - q(a.h, 25)
	s.Spread = s.P99 - s.P50
	if a.jitN > 0 {
		s.Jitter = a.jit / a.jitN
		s.TTFBJitter = a.tjit / a.tjitN
	}
	s.TTFBP50, s.TTFBP95, s.TTFBP99 = q(a.ttfb, 50), q(a.ttfb, 95), q(a.ttfb, 99)
	s.DNSMean, s.ConnectMean, s.TLSMean = a.dns/a.n, a.conn/a.n, a.tls/a.n
	s.TTFBMean, s.TransferMean = a.ttfbSum/a.n, a.xfer/a.n
	if a.full {
		s.Statuses, s.ErrorsBy, s.Variants = a.statuses, a.errorsBy, a.variants
		if len(a.outcomes) > 0 {
			s.Outcomes = a.outcomes
		}
		for k, c := range a.errDetail {
			s.TopErrors = append(s.TopErrors, ErrorCount{k[0], k[1], c})
		}
		sort.Slice(s.TopErrors, func(i, j int) bool { return s.TopErrors[i].Count > s.TopErrors[j].Count })
		if len(s.TopErrors) > 10 {
			s.TopErrors = s.TopErrors[:10]
		}
		s.Histogram = histogram(a.h)
	}
	return s
}

// histogram turns the HDR histogram into about 30 log-spaced buckets for the charts.
func histogram(h *hdrhistogram.Histogram) []Bucket {
	if h.TotalCount() == 0 {
		return nil
	}
	lo, hi := float64(max(h.Min(), 1)), float64(h.Max())
	if hi <= lo {
		return []Bucket{{LE: h.Max(), Count: h.TotalCount()}}
	}
	const n = 30
	step := math.Pow(hi/lo, 1.0/n)
	var out []Bucket
	edge := lo
	var prev int64
	for i := 0; i < n; i++ {
		edge *= step
		le := int64(math.Ceil(edge))
		if i == n-1 {
			le = h.Max()
		}
		cum := cumulative(h, le)
		out = append(out, Bucket{LE: le, Count: cum - prev})
		prev = cum
	}
	return out
}

func cumulative(h *hdrhistogram.Histogram, le int64) int64 {
	var c int64
	for _, b := range h.Distribution() {
		if b.To <= le {
			c += b.Count
		}
	}
	return c
}
