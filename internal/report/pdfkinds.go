package report

import (
	"fmt"
	"strconv"

	"github.com/jniltinho/reqfire/internal/service"
)

// ValidKind reports whether k names a report kind.
func ValidKind(k string) bool { return k == KindFull || k == KindSummary }

// totals are the level rows of every scenario together (the only rows of a single-scenario run).
func totals(det *service.RunDetail) []service.LevelView {
	var out []service.LevelView
	for _, l := range det.Levels {
		if l.Scenario == "" {
			out = append(out, l)
		}
	}
	return out
}

// findings states, in a few plain lines, what a reader needs first: volume, errors, best throughput, worst latency,
// and how the requests sent compare with the server logs.
func (d *doc) findings(det *service.RunDetail) {
	lv := totals(det)
	if len(lv) == 0 {
		return
	}
	var lines []string
	r := det.Run
	if r.Requests > 0 {
		s := fmt.Sprintf(T(d.lang, "%d requests measured, %d errors (%s)."), r.Requests, r.Errors, pct(float64(r.Errors)/float64(r.Requests)))
		if det.Warmup > 0 {
			s += " " + fmt.Sprintf(T(d.lang, "The server received %d: %d more were sent during the ramp-up and are not measured."),
				r.Requests+det.Warmup, det.Warmup)
		}
		lines = append(lines, s)
	}
	best, worst := lv[0], lv[0]
	for _, l := range lv {
		if l.Stats.RPS > best.Stats.RPS {
			best = l
		}
		if l.Stats.P95 > worst.Stats.P95 {
			worst = l
		}
	}
	lines = append(lines, fmt.Sprintf(T(d.lang, "Highest throughput: %s req/s at %d %s."), strconv.FormatFloat(best.Stats.RPS, 'f', 1, 64),
		best.Agents, d.lvlUnit()))
	lines = append(lines, fmt.Sprintf(T(d.lang, "Worst p95: %s %s at %d %s."), d.tv(worst.Stats.P95), d.unit(), worst.Agents, d.lvlUnit()))
	if len(lv) > 1 {
		a, b := lv[0].Stats.P95, lv[len(lv)-1].Stats.P95
		if a > 0 {
			lines = append(lines, fmt.Sprintf(T(d.lang, "p95 from the first to the last level: %s → %s %s (×%s)."), d.tv(a), d.tv(b), d.unit(),
				strconv.FormatFloat(float64(b)/float64(a), 'f', 1, 64)))
		}
	}
	var dropped int64
	for _, l := range lv {
		dropped += l.Stats.Dropped
	}
	if dropped > 0 {
		lines = append(lines, fmt.Sprintf(T(d.lang, "%d requests were dropped: the target rate was not reached."), dropped))
	}
	if l := det.LogData; l != nil {
		lines = append(lines, fmt.Sprintf(T(d.lang, "Server logs: %d documents for %d requests sent (the log window has a margin of a few seconds)."),
			l.Total, r.Requests+det.Warmup))
	}
	d.section("Key findings", 8+float64(len(lines))*5)
	d.font("", 8.5)
	for _, s := range lines {
		d.MultiCell(0, 4.8, d.raw("• "+s), "", "L", false)
	}
}

// levelTable is the summary report's one table: every scenario together, one row per level.
func (d *doc) levelTable(det *service.RunDetail) {
	var rows [][]string
	for _, l := range totals(det) {
		s := l.Stats
		rows = append(rows, []string{strconv.Itoa(l.Agents), strconv.FormatInt(s.Requests, 10), pct(s.ErrorRate),
			strconv.FormatFloat(s.RPS, 'f', 1, 64), d.tv(s.P50), d.tv(s.P95), d.tv(s.P99), d.tv(s.Max)})
	}
	d.section("Summary per level", 12+float64(len(rows))*5.5)
	u := " " + d.unit()
	d.table([]string{d.lvl(), "Requests", "Errors", "req/s", "p50" + u, "p95" + u, "p99" + u, "max" + u}, rows,
		[]float64{20, 24, 22, 22, 23, 23, 24, 24}, "RRRRRRRR")
}

// summaryCharts: the percentiles of each level and p95 over time, the two charts that tell where latency breaks.
func (d *doc) summaryCharts(det *service.RunDetail) {
	var labels []string
	var p50, p95 []float64
	for _, l := range totals(det) {
		labels = append(labels, fmt.Sprintf("%d %s", l.Agents, d.lvlUnit()))
		p50 = append(p50, d.tf(l.Stats.P50))
		p95 = append(p95, d.tf(l.Stats.P95))
	}
	if len(labels) > 0 {
		d.section("Latency percentiles per level", 62)
		d.barChart(labels, []serie{{name: "p50", c: teal, ys: p50}, {name: "p95", c: navy, ys: p95}}, 45, d.unit())
	}
	var xs, ys, rps, bands []float64
	last := -1
	for _, s := range det.Seconds {
		if s.Scenario != "" {
			continue
		}
		if s.Level != last {
			bands = append(bands, float64(s.Second))
			last = s.Level
		}
		xs = append(xs, float64(s.Second))
		ys = append(ys, d.tf(s.P95))
		rps = append(rps, float64(s.Count))
	}
	if len(xs) > 1 {
		d.section("Latency over time", 62)
		d.lineChart(xs, []serie{{name: "p95", c: navy, ys: ys}}, 40, "s", d.unit(), bands)
		d.section("Throughput over time", 56)
		d.lineChart(xs, []serie{{name: T(d.lang, "requests/s"), c: teal, ys: rps}}, 34, "s", "", bands)
	}
}
