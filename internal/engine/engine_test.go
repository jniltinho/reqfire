package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type memSink struct {
	mu      sync.Mutex
	seconds [][]SecondRow
	levels  []map[string]Stats
	samples int
}

func (m *memSink) Second(r []SecondRow) { m.mu.Lock(); m.seconds = append(m.seconds, r); m.mu.Unlock() }
func (m *memSink) Level(_, _ int, s map[string]Stats) {
	m.mu.Lock()
	m.levels = append(m.levels, s)
	m.mu.Unlock()
}
func (m *memSink) Sample(SampleRow) { m.mu.Lock(); m.samples++; m.mu.Unlock() }

func TestExactRequestCount(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Cookie") != "a=b" || string(b) != `{"x":1}` {
			w.WriteHeader(400)
		}
	}))
	defer srv.Close()
	sink := &memSink{}
	out, err := Run(context.Background(), Config{Levels: []int{10, 20}, Requests: 200, Scenarios: []*Request{{
		Name: "s", Method: "POST", URL: srv.URL, Headers: []Header{{"Cookie", "a=b"}},
		Variants: []Variant{{Name: "v", Body: `{"x":1}`}}}}}, sink)
	if err != nil || out.Status != "done" {
		t.Fatal(err, out)
	}
	if len(sink.levels) != 2 {
		t.Fatalf("levels %d", len(sink.levels))
	}
	for _, l := range sink.levels {
		if l[""].Requests != 200 || l[""].Errors != 0 {
			t.Fatalf("level stats %+v", l[""])
		}
	}
	if hits.Load() != 400 {
		t.Fatalf("hits %d", hits.Load())
	}
}

func TestDurationAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(10 * time.Millisecond) }))
	defer srv.Close()
	start := time.Now()
	_, err := Run(context.Background(), Config{Levels: []int{5}, Duration: 1200 * time.Millisecond, Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, &memSink{})
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < time.Second || d > 3*time.Second {
		t.Fatalf("duration %v", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(20 * time.Second):
		case <-r.Context().Done():
		}
	}))
	defer slow.Close()
	start = time.Now()
	out, _ := Run(ctx, Config{Levels: []int{5, 10}, Duration: time.Minute, Scenarios: []*Request{{Name: "s", URL: slow.URL}}}, &memSink{})
	if out.Status != "cancelled" || time.Since(start) > 5*time.Second {
		t.Fatalf("cancel: %+v after %v", out, time.Since(start))
	}
	srv.CloseClientConnections()
	slow.CloseClientConnections()
}

func TestJitterAlternating(t *testing.T) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1)%2 == 0 {
			time.Sleep(90 * time.Millisecond)
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}))
	defer srv.Close()
	sink := &memSink{}
	if _, err := Run(context.Background(), Config{Levels: []int{1}, Requests: 20, Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink); err != nil {
		t.Fatal(err)
	}
	s := sink.levels[0][""]
	if s.Jitter < 60_000 || s.Jitter > 120_000 {
		t.Fatalf("jitter %d µs, want about 80 ms", s.Jitter)
	}
	if s.Spread < 60_000 {
		t.Fatalf("spread %d", s.Spread)
	}
}

func TestAssertionsAndOutcomes(t *testing.T) {
	var n atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := n.Add(1)%2 == 0
		json.NewEncoder(w).Encode(map[string]any{"success": ok,
			"result": map[string]any{"eligible": false}})
	}))
	defer srv.Close()
	sink := &memSink{}
	_, err := Run(context.Background(), Config{Levels: []int{1}, Requests: 10, Scenarios: []*Request{{Name: "search", URL: srv.URL,
		Assertions: []Assertion{{Path: "success", Op: "equals", Value: true}},
		Outcomes:   []string{"result.eligible"}}}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	s := sink.levels[0][""]
	if s.Errors != 5 || s.ErrorsBy[ErrAssertion] != 5 {
		t.Fatalf("errors %+v", s.ErrorsBy)
	}
	if s.Outcomes["result.eligible"]["false"] != 10 {
		t.Fatalf("outcomes %+v", s.Outcomes)
	}
	if !strings.Contains(s.TopErrors[0].Detail, "success") {
		t.Fatal(s.TopErrors)
	}
}

func TestMixedWeights(t *testing.T) {
	var counts [4]atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var i int
		fmt.Sscanf(r.URL.Path, "/%d", &i)
		counts[i].Add(1)
	}))
	defer srv.Close()
	var sc []*Request
	for i, w := range []int{10, 40, 30, 20} {
		sc = append(sc, &Request{Name: fmt.Sprint("t", i), URL: fmt.Sprintf("%s/%d", srv.URL, i), Weight: w})
	}
	sink := &memSink{}
	if _, err := Run(context.Background(), Config{Levels: []int{20}, Requests: 4000, Scenarios: sc, Seed: 1}, sink); err != nil {
		t.Fatal(err)
	}
	for i, w := range []int{10, 40, 30, 20} {
		share := float64(counts[i].Load()) / 4000 * 100
		if share < float64(w)-3 || share > float64(w)+3 {
			t.Fatalf("type %d got %.1f%%, want %d%%", i, share, w)
		}
		if sink.levels[0][fmt.Sprint("t", i)].Requests != counts[i].Load() {
			t.Fatal("per-scenario stats do not match")
		}
	}
}

func TestErrorClassesAndAbort(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	sink := &memSink{}
	start := time.Now()
	out, err := Run(context.Background(), Config{Levels: []int{5}, Duration: 30 * time.Second, AbortErrorRate: 0.5,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	if out.Status != "aborted" || time.Since(start) > 5*time.Second {
		t.Fatalf("%+v", out)
	}
	if sink.levels[0][""].ErrorsBy[ErrStatus] == 0 {
		t.Fatal("status errors not counted")
	}
	r := &Request{Name: "dns", URL: "http://no-such-host.invalid/"}
	r.prepare()
	res := Do(context.Background(), NewClient(NewTransport(true), false, nil), r, &r.Variants[0], 1, 0, 0)
	if res.ErrClass != ErrDNS {
		t.Fatalf("dns class %q %s", res.ErrClass, res.Detail)
	}
	r2 := &Request{Name: "c", URL: "http://127.0.0.1:1/"}
	r2.prepare()
	if res := Do(context.Background(), NewClient(NewTransport(true), false, nil), r2, &r2.Variants[0], 1, 0, 0); res.ErrClass != ErrConnect {
		t.Fatalf("connect class %q", res.ErrClass)
	}
}

func TestLatencyModeMissed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(250 * time.Millisecond) }))
	defer srv.Close()
	sink := &memSink{}
	if _, err := Run(context.Background(), Config{Mode: ModeLatency, Levels: []int{1}, Interval: 100 * time.Millisecond, Requests: 4,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink); err != nil {
		t.Fatal(err)
	}
	if sink.levels[0][""].Missed == 0 {
		t.Fatal("missed intervals not counted")
	}
}

func TestValidate(t *testing.T) {
	for _, c := range []Config{
		{Levels: []int{0}, Requests: 1, Scenarios: []*Request{{URL: "http://x"}}},
		{Levels: []int{501}, Requests: 1, Scenarios: []*Request{{URL: "http://x"}}},
		{Levels: []int{1}, Scenarios: []*Request{{URL: "http://x"}}},
		{Levels: []int{1}, Requests: 1, Scenarios: []*Request{{URL: "ftp://x"}}},
	} {
		if err := c.Validate(); err == nil {
			t.Fatalf("accepted %+v", c)
		}
	}
}

func TestExpandAndSLO(t *testing.T) {
	s := Expand(`{"id":"{{uuid}}","n":{{seq}},"a":{{agent}},"r":{{randInt 5 5}}}`, 7, 3)
	if !strings.Contains(s, `"n":7`) || !strings.Contains(s, `"a":3`) || !strings.Contains(s, `"r":5`) || strings.Contains(s, "{{") {
		t.Fatal(s)
	}
	var th Thresholds
	json.Unmarshal([]byte(`{"p95":"800ms","jitter":"50ms","byScenario":{"search":{"p95":"500ms"}}}`), &th)
	v, checks := Evaluate(&th, []LevelResult{{0, 50, map[string]Stats{"": {Requests: 1, P95: 950_000, Jitter: 10_000}, "search": {Requests: 1, P95: 400_000}}}})
	if v != "failed" || len(checks) != 4 || checks[0].Passed || !checks[2].Passed {
		t.Fatalf("%s %+v", v, checks)
	}
	if v, _ := Evaluate(&Thresholds{}, nil); v != "not evaluated" {
		t.Fatal(v)
	}
}

func TestDueTime(t *testing.T) {
	cases := []struct {
		n    int64
		rate float64
		ramp time.Duration
		want time.Duration
	}{
		{0, 10, 0, 0},
		{5, 10, 0, 500 * time.Millisecond},
		{500, 100, 10 * time.Second, 10 * time.Second},           // first slot after a 10 s ramp to 100 req/s
		{600, 100, 10 * time.Second, 11 * time.Second},           // then 1/rate apart
		{125, 100, 10 * time.Second, 5 * time.Second},            // a quarter of the ramp count at half its length
		{3, 4, 1500 * time.Millisecond, 1500 * time.Millisecond}, // fractional boundary: 4·1.5/2 = 3
	}
	for _, c := range cases {
		if got := dueTime(c.n, c.rate, c.ramp); got != c.want {
			t.Errorf("dueTime(%d, %v, %v) = %v, want %v", c.n, c.rate, c.ramp, got, c.want)
		}
	}
	// warm-up slots of a 10 s ramp to 100 req/s: 0..499
	if dueTime(499, 100, 10*time.Second) >= 10*time.Second {
		t.Fatal("slot 499 should be warm-up")
	}
}

func TestValidateRate(t *testing.T) {
	sc := func() []*Request { return []*Request{{Name: "s", URL: "http://x"}} }
	for _, c := range []struct {
		cfg Config
		ok  bool
	}{
		{Config{Mode: ModeRate, Levels: []int{5000}, Duration: time.Second}, true},
		{Config{Mode: ModeRate, Levels: []int{0}, Duration: time.Second}, false},
		{Config{Mode: ModeRate, Levels: []int{6000}, Duration: time.Second}, false},
		{Config{Mode: ModeLoad, Levels: []int{600}, Duration: time.Second}, false},
		{Config{Mode: ModeRate, Levels: []int{10}, Duration: time.Second, MaxAgents: 501}, false},
		{Config{Mode: ModeRate, Levels: []int{10}, Duration: -time.Second}, false},
	} {
		c.cfg.Scenarios = sc()
		err := c.cfg.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%+v: err %v", c.cfg.Levels, err)
		}
		if err == nil && c.cfg.MaxAgents != MaxAgents {
			t.Errorf("default max agents %d", c.cfg.MaxAgents)
		}
	}
}

func TestRateNoDrop(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		time.Sleep(10 * time.Millisecond)
	}))
	defer srv.Close()
	sink := &memSink{}
	out, err := Run(context.Background(), Config{Mode: ModeRate, Levels: []int{50}, Duration: 2 * time.Second, MaxAgents: 50,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink)
	if err != nil || out.Status != "done" {
		t.Fatal(err, out)
	}
	s := sink.levels[0][""]
	if s.Requests < 95 || s.Requests > 105 || s.Dropped != 0 || s.TargetRPS != 50 {
		t.Fatalf("stats %+v", s)
	}
	if s.PeakAgents < 1 || s.PeakAgents > 10 {
		t.Fatalf("peak agents %d", s.PeakAgents)
	}
	if s.RPS < 45 || s.RPS > 55 {
		t.Fatalf("rps %v", s.RPS)
	}
	if len(out.Warnings) != 0 {
		t.Fatalf("warnings %v", out.Warnings)
	}
}

func TestRateDropsWhenSaturated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(500 * time.Millisecond) }))
	defer srv.Close()
	sink := &memSink{}
	zero := int64(0)
	out, err := Run(context.Background(), Config{Mode: ModeRate, Levels: []int{100}, Duration: 2 * time.Second, MaxAgents: 2,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	s := sink.levels[0][""]
	if s.Dropped < 150 || s.Errors != 0 || s.ErrorRate != 0 || s.PeakAgents != 2 {
		t.Fatalf("stats %+v", s)
	}
	var perSecond int64
	for _, rows := range sink.seconds {
		perSecond += rows[0].Dropped
	}
	if perSecond != s.Dropped {
		t.Fatalf("per-second drops %d, level %d", perSecond, s.Dropped)
	}
	if len(out.Warnings) == 0 || !strings.Contains(out.Warnings[0], "target rate was not reached") {
		t.Fatalf("warnings %v", out.Warnings)
	}
	v, checks := Evaluate(&Thresholds{MaxDropped: &zero}, []LevelResult{{0, 100, sink.levels[0]}})
	if v != "failed" || len(checks) != 1 || checks[0].Metric != "dropped" {
		t.Fatalf("verdict %s %+v", v, checks)
	}
}

func TestRateRequestCountAndCancel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	sink := &memSink{}
	start := time.Now()
	if _, err := Run(context.Background(), Config{Mode: ModeRate, Levels: []int{10}, Requests: 20,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink); err != nil {
		t.Fatal(err)
	}
	if n := sink.levels[0][""].Requests; n != 20 {
		t.Fatalf("requests %d", n)
	}
	if d := time.Since(start); d < 1800*time.Millisecond || d > 3*time.Second {
		t.Fatalf("20 requests at 10 req/s took %v", d)
	}
	var hits atomic.Int64
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv2.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)
	out, _ := Run(ctx, Config{Mode: ModeRate, Levels: []int{20}, Duration: 10 * time.Second, Scenarios: []*Request{{Name: "s", URL: srv2.URL}}}, &memSink{})
	n := hits.Load()
	time.Sleep(300 * time.Millisecond)
	if out.Status != "cancelled" || hits.Load() != n || n > 13 {
		t.Fatalf("status %s hits %d → %d", out.Status, n, hits.Load())
	}
}

func TestDroppedCriterion(t *testing.T) {
	zero, three := int64(0), int64(3)
	all := map[string]Stats{"": {TargetRPS: 10, Dropped: 50}} // every slot dropped, no request completed
	v, c := Evaluate(&Thresholds{MaxDropped: &zero}, []LevelResult{{0, 10, all}})
	if v != "failed" || len(c) != 1 {
		t.Fatalf("all dropped: %s %+v", v, c)
	}
	ok := map[string]Stats{"": {Requests: 10, TargetRPS: 10, Dropped: 3}}
	if v, _ := Evaluate(&Thresholds{MaxDropped: &three}, []LevelResult{{0, 10, ok}}); v != "passed" {
		t.Fatal(v)
	}
	load := map[string]Stats{"": {Requests: 10}}
	if v, c := Evaluate(&Thresholds{MaxDropped: &zero}, []LevelResult{{0, 10, load}}); v != "passed" || len(c) != 0 {
		t.Fatalf("load mode: %s %+v", v, c)
	}
	if (&Thresholds{MaxDropped: &zero}).Empty() {
		t.Fatal("a drop-only SLO is not empty")
	}
	m := Thresholds{MaxDropped: &zero}.merge(Thresholds{})
	if m.MaxDropped != nil {
		t.Fatal("maxDropped must not be inherited per scenario")
	}
}

func TestRateLateDrops(t *testing.T) {
	old := lateLimit
	lateLimit = time.Nanosecond // every slot is "overdue": the pacer path that drops late slots
	defer func() { lateLimit = old }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	sink := &memSink{}
	out, err := Run(context.Background(), Config{Mode: ModeRate, Levels: []int{20}, Duration: time.Second,
		Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink)
	if err != nil {
		t.Fatal(err)
	}
	s := sink.levels[0][""]
	if s.Requests != 0 || s.Dropped < 15 {
		t.Fatalf("stats %+v", s)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "dropped late") {
		t.Fatalf("warnings %v", out.Warnings)
	}
}

type slowSink struct{ memSink }

func (s *slowSink) Sample(x SampleRow) { time.Sleep(30 * time.Millisecond); s.memSink.Sample(x) }

func TestRateSlowSinkKeepsTheSchedule(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	sink := &slowSink{}
	start := time.Now()
	done := make(chan struct{})
	go func() {
		_, _ = Run(context.Background(), Config{Mode: ModeRate, Levels: []int{50}, Duration: 2 * time.Second,
			Scenarios: []*Request{{Name: "s", URL: srv.URL}}}, sink)
		close(done)
	}()
	// the sink absorbs ~33 samples/s; the server must still see the full 50 req/s while the level runs
	time.Sleep(2100*time.Millisecond - time.Since(start))
	if n := hits.Load(); n < 95 {
		t.Fatalf("server saw %d requests in 2 s at 50 req/s", n)
	}
	<-done
	if s := sink.levels[0][""]; s.Requests < 95 || s.Dropped != 0 {
		t.Fatalf("stats %+v", s)
	}
}

// A reused HTTPS connection has no handshake to trace: the TLS version still comes from the response.
func TestTLSVersionOnReusedConnection(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) }))
	defer srv.Close()
	tr := NewTransport(true)
	tr.TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	defer tr.CloseIdleConnections()
	c := NewClient(tr, false, nil)
	r := &Request{Name: "tls", URL: srv.URL}
	r.prepare()
	for i := int64(1); i <= 3; i++ {
		res := Do(context.Background(), c, r, &r.Variants[0], i, 0, 0)
		if res.ErrClass != "" || res.TLSVersion == "" || res.Reused != (i > 1) {
			t.Fatalf("request %d: err %q tls %q reused %v", i, res.ErrClass, res.TLSVersion, res.Reused)
		}
	}
}

func TestLookupTellsMissingNullEmpty(t *testing.T) {
	doc, err := DecodeJSON([]byte(`{"a":{"b":[{"c":""},{"c":null},{"c":7}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := Lookup(doc, "a.b.0.c"); !ok || v != "" {
		t.Fatalf("empty: %v %v", v, ok)
	}
	if v, ok := Lookup(doc, "a.b.1.c"); !ok || v != nil {
		t.Fatalf("null: %v %v", v, ok)
	}
	if _, ok := Lookup(doc, "a.b.3.c"); ok {
		t.Fatal("missing found")
	}
	if v, _ := Lookup(doc, "a.b.2.c"); Text(v) != "7" {
		t.Fatalf("number: %v", Text(v))
	}
}

func TestTripTraces(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hello world")) }))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL, nil)
	var got string
	res, resp := Trip(NewClient(NewTransport(true), false, nil), req, func(resp *http.Response) (int64, bool, error) {
		b, err := io.ReadAll(io.LimitReader(resp.Body, 5))
		got = string(b)
		m, _ := io.Copy(io.Discard, resp.Body)
		return int64(len(b)) + m, m > 0, err
	})
	if resp == nil || res.Status != 200 || got != "hello" || res.Bytes != 11 || !res.Truncated || res.TTFB <= 0 || res.RemoteAddr == "" {
		t.Fatalf("%+v %q", res, got)
	}
}
