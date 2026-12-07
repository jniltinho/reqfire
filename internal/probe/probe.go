// Package probe measures single requests on demand and says where their time went.
package probe

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
)

// MaxCount is the most repetitions of one probe.
const MaxCount = 50

// PreviewBytes is how much of the response body is returned.
const PreviewBytes = 64 << 10

// One is one probed request (times in ms).
type One struct {
	Cold       bool              `json:"cold"`
	DNS        float64           `json:"dns_ms"`
	Connect    float64           `json:"connect_ms"`
	TLS        float64           `json:"tls_ms"`
	TTFB       float64           `json:"ttfb_ms"`
	Transfer   float64           `json:"transfer_ms"`
	Total      float64           `json:"total_ms"`
	Status     int               `json:"status"`
	Bytes      int64             `json:"bytes"`
	Error      string            `json:"error,omitempty"`
	ErrClass   string            `json:"error_class,omitempty"`
	RemoteAddr string            `json:"remote_addr"`
	Proto      string            `json:"proto"`
	TLSVersion string            `json:"tls_version"`
	TLSInfo    *TLSInfo          `json:"tls,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       string            `json:"body,omitempty"`
	Truncated  bool              `json:"truncated"`
	Outcomes   map[string]string `json:"outcomes,omitempty"`
}

// Phase is min/mean/max of one timing phase over the repetitions.
type Phase struct {
	Min  float64 `json:"min"`
	Mean float64 `json:"mean"`
	Max  float64 `json:"max"`
}

// Result of a probe. Cancelled: it was stopped before every repetition was sent (Results holds the finished ones).
type Result struct {
	Results   []One            `json:"results"`
	Phases    map[string]Phase `json:"phases"`
	Count     int              `json:"count"`
	Cancelled bool             `json:"cancelled,omitempty"`
}

// Progress is told about each finished repetition, as soon as it ends (i counts from 0).
type Progress func(i int, o One)

func ms(us int64) float64 { return float64(us) / 1000 }

// Run sends the request count times, one after another on one connection pool (the first is the cold one).
func Run(ctx context.Context, r *engine.Request, count int, check engine.HostCheck) (*Result, error) {
	return RunEach(ctx, r, count, check, nil)
}

// RunEach is Run that reports each repetition as it ends. A cancelled context stops it: the request in flight is cut
// and left out (it measured the cancel, not the server), and the result says Cancelled.
func RunEach(ctx context.Context, r *engine.Request, count int, check engine.HostCheck, each Progress) (*Result, error) {
	return RunWith(ctx, r, count, check, each, nil)
}

// RunWith is RunEach over a given transport (nil: the engine's own). The API client passes its destination policy's
// transport, so a request prepared there keeps its address checks and goes through no proxy.
func RunWith(ctx context.Context, r *engine.Request, count int, check engine.HostCheck, each Progress, tr *http.Transport) (*Result, error) {
	if count < 1 {
		count = 1
	}
	if count > MaxCount {
		return nil, errors.New("at most 50 repetitions")
	}
	cfg := engine.Config{Levels: []int{1}, Requests: 1, Scenarios: []*engine.Request{r}, Check: check}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if tr == nil {
		tr = engine.NewTransport(true)
	}
	defer tr.CloseIdleConnections()
	c := engine.NewClient(tr, r.FollowRedirects, check)
	out := &Result{Count: count}
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			out.Cancelled = true
			break
		}
		v := &r.Variants[i%len(r.Variants)]
		// every response keeps its headers and the start of its body (at most 50 x 64 KiB), so each one can be opened
		res := engine.Do(ctx, c, r, v, int64(i+1), 0, PreviewBytes)
		o := One{Cold: !res.Reused, DNS: ms(res.DNS), Connect: ms(res.Connect), TLS: ms(res.TLS), TTFB: ms(res.TTFB),
			Transfer: ms(res.Transfer), Total: ms(res.Total), Status: res.Status, Bytes: res.Bytes, ErrClass: res.ErrClass,
			RemoteAddr: res.RemoteAddr, Proto: res.Proto, TLSVersion: res.TLSVersion, Truncated: res.Truncated, Outcomes: res.Outcomes}
		if res.ErrClass != "" {
			o.Error = res.Detail
		}
		if ctx.Err() != nil {
			out.Cancelled = true
			break
		}
		o.Body = string(res.Body)
		o.Headers = flat(res.Header)
		o.TLSInfo = TLSOf(res.TLSState)
		out.Results = append(out.Results, o)
		if each != nil {
			each(i, o)
		}
	}
	out.Phases = Summary(out.Results)
	return out, nil
}

// Summary is min, mean and max of each phase over the repetitions (zeros when there are none).
func Summary(results []One) map[string]Phase {
	phases := map[string]Phase{}
	for name, get := range map[string]func(One) float64{
		"dns": func(o One) float64 { return o.DNS }, "connect": func(o One) float64 { return o.Connect },
		"tls": func(o One) float64 { return o.TLS }, "ttfb": func(o One) float64 { return o.TTFB },
		"transfer": func(o One) float64 { return o.Transfer }, "total": func(o One) float64 { return o.Total },
	} {
		var p Phase
		for i, o := range results {
			v := get(o)
			if i == 0 || v < p.Min {
				p.Min = v
			}
			if v > p.Max {
				p.Max = v
			}
			p.Mean += v / float64(len(results))
		}
		phases[name] = p
	}
	return phases
}

func flat(h http.Header) map[string]string {
	if h == nil {
		return nil
	}
	m := map[string]string{}
	for k, v := range h {
		if len(v) > 0 && k != "Set-Cookie" {
			m[k] = v[0]
		}
	}
	return m
}

// Timeout default for an ad-hoc probe.
const Timeout = 30 * time.Second
