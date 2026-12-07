package plan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

const good = `{
  "name": "sandbox", "version": 1,
  "defaults": { "levels": [10, 20, 30, 40, 50, 100], "duration": "60s", "rampUp": "10s", "abortErrorRate": 0.5,
                "slo": { "p95": "2s", "errorRate": 0.01 }, "logConnection": "logs" },
  "entries": [
    { "name": "mix", "scenarios": [ { "scenario": "orders", "weight": 10 }, { "scenario": "search", "weight": 40 },
                                     { "scenario": "auth", "weight": 30 }, { "scenario": "extension", "weight": 20 } ],
      "slo": { "p95": "2s", "byScenario": { "search": { "p95": "500ms" } } } },
    { "scenario": "search", "mode": "latency", "levels": [1], "interval": "1s", "duration": "10m" },
    { "scenario": "auth", "duration": "120s" }
  ]
}`

func TestGoodPlanAndDefaults(t *testing.T) {
	p, errs := Parse([]byte(good))
	if errs != nil {
		t.Fatal(errs)
	}
	e := p.Effective(p.Entries[2])
	if e.Duration.D() != 120*time.Second || len(e.Levels) != 6 || e.RampUp.D() != 10*time.Second || e.LogConnection != "logs" {
		t.Fatalf("%+v", e)
	}
	if p.Entries[0].Name != "mix" || p.Entries[2].Name != "auth" {
		t.Fatal(p.Entries[2].Name)
	}
	if p.Entries[0].SLO.ByScenario["search"].P95.D() != 500*time.Millisecond {
		t.Fatal("byScenario")
	}
	var schema map[string]any
	if json.Unmarshal(Schema, &schema) != nil {
		t.Fatal("schema is not JSON")
	}
}

func TestAllErrorsWithPaths(t *testing.T) {
	_, errs := Parse([]byte(`{"name":"x","bogus":1,"entries":[{"scenario":"a","levels":[600]},{"scenarios":[{"scenario":"a","weight":0}],"scenario":"b"},{"scenario":"c","slo":{"p95":"fast"}}]}`))
	got := errs.Error()
	for _, want := range []string{"$.bogus: unknown key", "$.entries[0].levels[0]", "$.entries[1]: give exactly one", "$.entries[1].scenarios[0].weight", "$.entries[2].slo.p95"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestResolveEnv(t *testing.T) {
	t.Setenv("API_TOKEN", "abc")
	if s, err := ResolveEnv("Bearer ${env:API_TOKEN}"); err != nil || s != "Bearer abc" {
		t.Fatal(s, err)
	}
	if _, err := ResolveEnv("${env:NOPE_X}"); err == nil {
		t.Fatal("missing variable accepted")
	}
}

func TestRateLevelsByMode(t *testing.T) {
	_, errs := Parse([]byte(`{"name":"x","entries":[{"scenario":"a","mode":"rate","levels":[10,9000]}]}`))
	if errs == nil || !strings.Contains(errs.Error(), "$.entries[0].levels[1]") {
		t.Fatalf("9000 req/s: %v", errs)
	}
	_, errs = Parse([]byte(`{"name":"x","entries":[{"scenario":"a","levels":[600]}]}`))
	if errs == nil || !strings.Contains(errs.Error(), "$.entries[0].levels[0]") || !strings.Contains(errs.Error(), "need mode rate") {
		t.Fatalf("600 without a mode: %v", errs)
	}
	p, errs := Parse([]byte(`{"name":"x","defaults":{"mode":"rate","maxAgents":200,"slo":{"maxDropped":0}},"entries":[{"scenario":"a","levels":[1000]}]}`))
	if errs != nil {
		t.Fatalf("rate from the defaults: %v", errs)
	}
	if e := p.Effective(p.Entries[0]); e.MaxAgents != 200 || *e.SLO.MaxDropped != 0 {
		t.Fatalf("%+v", e)
	}
	_, errs = Parse([]byte(`{"name":"x","defaults":{"mode":"rate","levels":[600]},"entries":[{"scenario":"a","mode":"load"}]}`))
	if errs == nil || !strings.Contains(errs.Error(), "$.defaults.levels[0]") {
		t.Fatalf("load entry over rate defaults: %v", errs)
	}
	_, errs = Parse([]byte(`{"name":"x","entries":[{"scenario":"a","mode":"rate","levels":[10],"maxAgents":600,"rampUp":"-1s",
		"slo":{"maxDropped":-1,"byScenario":{"a":{"maxDropped":0}}}}]}`))
	got := errs.Error()
	for _, want := range []string{"$.entries[0].maxAgents", "$.entries[0].rampUp", "$.entries[0].slo.maxDropped", "$.entries[0].slo.byScenario.a.maxDropped"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestProfiles(t *testing.T) {
	cases := []struct {
		name, mode string
		base, max  int
		levels     []int
		dur, ramp  time.Duration
	}{
		{"smoke", "load", 50, 0, []int{1}, 30 * time.Second, 0},
		{"load", "load", 30, 0, []int{30}, 5 * time.Minute, 30 * time.Second},
		{"stress", "load", 20, 0, []int{10, 20, 40, 60, 80}, 2 * time.Minute, 15 * time.Second},
		{"spike", "load", 20, 0, []int{20, 100, 20}, time.Minute, 0},
		{"spike", "load", 200, 500, []int{200, 500, 200}, time.Minute, 0},
		{"soak", "rate", 50, 0, []int{50}, 30 * time.Minute, time.Minute},
		{"stress", "load", 1, 0, []int{1, 1, 2, 3, 4}, 2 * time.Minute, 15 * time.Second},
		{"spike", "rate", 2000, 0, []int{2000, 5000, 2000}, time.Minute, 0},
	}
	for _, c := range cases {
		s, err := ExpandProfile(c.name, c.base, c.mode, c.max)
		if err != nil || fmt.Sprint(s.Levels) != fmt.Sprint(c.levels) || s.Duration.D() != c.dur || s.RampUp.D() != c.ramp {
			t.Errorf("%s base %d: %+v %v", c.name, c.base, s, err)
		}
	}
	if _, err := ExpandProfile("burst", 10, "load", 0); err == nil || !strings.Contains(err.Error(), "smoke, load, stress, spike, soak") {
		t.Fatal(err)
	}
}
