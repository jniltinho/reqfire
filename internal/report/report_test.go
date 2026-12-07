package report

import (
	"bytes"
	"encoding/xml"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/logs"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

func sample() *service.RunDetail {
	now := time.Now()
	start := now.Add(-3 * time.Minute)
	d := &service.RunDetail{Run: model.Run{ID: 7, EntryName: "auth", Label: "Sandbox — ação", Status: model.StatusDone,
		Verdict: model.VerdictFailed, Origin: "web", StartedBy: "admin", StartedAt: &start, EndedAt: &now, Requests: 900, Errors: 12},
		Config: service.RunConfig{Mode: "load", Levels: []int{10, 20, 50}, Duration: engine.Dur(time.Minute), KeepAlive: true,
			Scenarios: []service.ScenarioSnap{{Name: "auth", Type: "auth", Method: "POST", URL: "https://x.example.org/auth/v1", AuthType: "cookie"}}},
		Checks:   []engine.Check{{Agents: 50, Metric: "p95", Threshold: "≤ 800ms", Measured: "1.2s", Passed: false}},
		Warnings: []string{"the generator was saturated"}}
	sec := 0
	for i, a := range []int{10, 20, 50} {
		st := engine.Stats{Requests: int64(300 * (i + 1)), Errors: 4, ErrorRate: 0.01, RPS: float64(5 * (i + 1)), P50: int64(200000 * (i + 1)),
			P90: int64(400000 * (i + 1)), P95: int64(500000 * (i + 1)), P99: int64(800000 * (i + 1)), Max: 2_000_000, Jitter: 30000,
			Statuses: map[string]int64{"200": 296, "500": 4}, ErrorsBy: map[string]int64{"status": 4},
			TopErrors: []engine.ErrorCount{{Class: "status", Detail: "=HYPERLINK(500)", Count: 4}},
			Outcomes:  map[string]map[string]int64{"result.status": {"approved": 200, "denied": 96}},
			Histogram: []engine.Bucket{{LE: 100000, Count: 20}, {LE: 500000, Count: 200}, {LE: 1000000, Count: 80}}}
		d.Levels = append(d.Levels, service.LevelView{Level: i, Agents: a, Stats: st})
		for j := 0; j < 60; j++ {
			d.Seconds = append(d.Seconds, model.RunSecond{Second: sec, Level: i, Agents: a, Count: int64(5 + i*5), Errors: int64(j % 7 / 6),
				P50: int64(200000*(i+1) + j*1000), P95: int64(500000*(i+1) + j*3000), P99: int64(800000*(i+1) + j*5000)})
			sec++
		}
	}
	d.LogData = &logs.Result{Total: 1200, Index: "logs-*", Query: "operation:CHECKOUT",
		Buckets: []logs.Bucket{{T: 0, Count: 100, SrvN: 10, SrvMean: 18000}, {T: 60000, Count: 300, SrvN: 30, SrvMean: 22000}, {T: 120000, Count: 800, SrvN: 80, SrvMean: 40000}},
		Server:  &logs.Timing{Count: 120, Mean: 25000, P50: 18000, P95: 88000, P99: 90000, Max: 91000},
		Matched: &logs.Matched{Requests: 900, Found: 850, ClientP50: 19000, ClientP95: 90000, ServerP50: 18000, ServerP95: 88000, OverheadMean: 900, OverheadP95: 2100}}
	return d
}

func TestPDFAndCSV(t *testing.T) {
	d := sample()
	for _, lang := range []string{"en", "pt-BR"} {
		var b bytes.Buffer
		if err := PDF(&b, d, Options{Lang: lang, AppName: "Reqfire", Branding: service.Branding{Company: "ACME"}}); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(b.Bytes(), []byte("%PDF")) || b.Len() < 5000 {
			t.Fatalf("pdf %d bytes", b.Len())
		}
		if dir := os.Getenv("REPORT_OUT"); dir != "" {
			os.WriteFile(dir+"/run-"+lang+".pdf", b.Bytes(), 0o644)
		}
	}
	var c bytes.Buffer
	if err := SummaryCSV(&c, d); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.String(), "p95_ms") || strings.Count(c.String(), "\n") != 4 {
		t.Fatal(c.String())
	}
	if safe("=1+1") != "'=1+1" || safe("abc") != "abc" {
		t.Fatal("formula guard")
	}
	cmp := &service.Comparison{Runs: []model.Run{{ID: 1}, {ID: 2}}}
	p1, p2 := d.Levels[0].Stats, d.Levels[1].Stats
	delta := 12.5
	cmp.Rows = []service.CompareRow{{Agents: 10, Stats: []*engine.Stats{&p1, &p2}, DeltaP95: []*float64{nil, &delta}}}
	var b bytes.Buffer
	if err := ComparePDF(&b, cmp, Options{Lang: "pt-BR"}); err != nil {
		t.Fatal(err)
	}
	if err := CompareCSV(&b, cmp); err != nil {
		t.Fatal(err)
	}
}

func TestJUnit(t *testing.T) {
	failed := sample()
	clean := sample()
	clean.Run.ID, clean.Checks = 8, nil
	interrupted := sample()
	interrupted.Run.ID, interrupted.Run.Status, interrupted.Run.Reason, interrupted.Checks = 9, model.StatusInterrupted, "the worker stopped", nil
	spike := sample()
	spike.Run.ID = 10
	spike.Checks = []engine.Check{{Level: 0, Agents: 20, Metric: "p95", Passed: true}, {Level: 2, Agents: 20, Metric: "p95", Passed: true}}
	var b bytes.Buffer
	if err := JUnit(&b, []*service.RunDetail{failed, clean, interrupted, spike}); err != nil {
		t.Fatal(err)
	}
	var doc junitSuites
	if err := xml.Unmarshal(b.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, b.String())
	}
	if len(doc.Suites) != 4 || doc.Tests != 2+1+1+3 || doc.Failures != 2 {
		t.Fatalf("tests %d failures %d", doc.Tests, doc.Failures)
	}
	f := doc.Suites[0].Cases[1].Failure
	if f == nil || !strings.Contains(f.Message, "measured 1.2s") || !strings.Contains(f.Message, "limit ≤ 800ms") {
		t.Fatalf("failed check %+v", doc.Suites[0].Cases[1])
	}
	if c := doc.Suites[1].Cases; len(c) != 1 || c[0].Name != "status" || c[0].Failure != nil {
		t.Fatalf("clean run %+v", c)
	}
	if f := doc.Suites[2].Cases[0].Failure; f == nil || !strings.Contains(f.Message, "the worker stopped") {
		t.Fatal("interrupted run passed")
	}
	if a, z := doc.Suites[3].Cases[1].Name, doc.Suites[3].Cases[2].Name; a == z {
		t.Fatalf("repeated levels share the name %q", a)
	}
}

func TestRateReports(t *testing.T) {
	d := sample()
	d.Config.Mode, d.Config.MaxAgents, d.Run.Mode = engine.ModeRate, 200, engine.ModeRate
	for i := range d.Levels {
		d.Levels[i].Stats.TargetRPS, d.Levels[i].Stats.Dropped, d.Levels[i].Stats.PeakAgents = float64(d.Levels[i].Agents), 3, 12
	}
	d.Checks = append(d.Checks, engine.Check{Agents: 50, Metric: "dropped", Threshold: "≤ 0", Measured: "3"})
	var b bytes.Buffer
	if err := SummaryCSV(&b, d); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(b.String()), "\n")
	if !strings.HasSuffix(lines[0], "target_rps,dropped,peak_agents") || !strings.HasSuffix(lines[1], ",10,3,12") {
		t.Fatalf("csv %s\n%s", lines[0], lines[1])
	}
	for _, lang := range []string{"en", "pt-BR"} {
		b.Reset()
		if err := PDF(&b, d, Options{Lang: lang}); err != nil {
			t.Fatal(err)
		}
		if dir := os.Getenv("REPORT_OUT"); dir != "" {
			os.WriteFile(dir+"/rate-"+lang+".pdf", b.Bytes(), 0o644)
		}
	}
}

func TestPDFKinds(t *testing.T) {
	d := sample()
	d.Warmup = 254
	size := map[string]int{}
	for _, kind := range []string{"", KindFull, KindSummary} {
		for _, lang := range []string{"en", "pt-BR"} {
			var b bytes.Buffer
			if err := PDF(&b, d, Options{Kind: kind, Lang: lang}); err != nil {
				t.Fatal(kind, lang, err)
			}
			if !bytes.HasPrefix(b.Bytes(), []byte("%PDF")) {
				t.Fatal(kind, "not a pdf")
			}
			size[kind] = b.Len()
			if dir := os.Getenv("REPORT_OUT"); dir != "" {
				os.WriteFile(dir+"/run-"+kind+"-"+lang+".pdf", b.Bytes(), 0o644)
			}
		}
	}
	if size[KindSummary] >= size[KindFull] || size[""] != size[KindFull] {
		t.Fatalf("summary should be the smaller one and full the default: %v", size)
	}
	for _, k := range []string{"%d requests measured, %d errors (%s).", "Key findings", "Load test summary", "Appendix: latency detail",
		"The server received %d: %d more were sent during the ramp-up and are not measured."} {
		if T("pt-BR", k) == k {
			t.Errorf("untranslated: %q", k)
		}
	}
	if !ValidKind("summary") || ValidKind("short") {
		t.Fatal("ValidKind")
	}
}
