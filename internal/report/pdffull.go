package report

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/service"
)

// The full report is organised in parts, from the decision down to the wire:
//
//	1 executive view (overview, criteria, key findings, warnings)
//	2 performance analysis (capacity and saturation, levels, charts, stability and generator health)
//	3 low level (where the time goes, latency distribution, histogram, payload, variants, errors, logs)
//	4 appendix (full configuration, environment, glossary)

// part starts a part of the full report on a new page, with a numbered title and one line saying what it holds.
func (d *doc) part(n int, title, sub string) {
	d.AddPage()
	d.font("B", 15)
	d.color(navy)
	d.CellFormat(0, 8, d.raw(fmt.Sprintf("%d. %s", n, T(d.lang, title))), "", 1, "L", false, 0, "")
	d.font("", 8.5)
	d.color(muted)
	d.MultiCell(0, 4.2, d.t(sub), "", "L", false)
	d.draw(teal)
	d.SetLineWidth(0.6)
	d.Line(marginX, d.GetY()+1.5, d.pw-marginX, d.GetY()+1.5)
	d.SetLineWidth(0.2)
	d.Ln(4)
	d.color(ink)
}

// note writes a small italic paragraph under a table.
func (d *doc) note(s string) {
	d.font("I", 6.5)
	d.color(muted)
	d.Ln(1)
	d.MultiCell(0, 3.5, d.t(s), "", "L", false)
	d.color(ink)
}

func pctChange(a, b float64) string {
	if a <= 0 {
		return "—"
	}
	v := math.Round((b/a - 1) * 100)
	if v == 0 {
		return "0%"
	}
	s := strconv.FormatFloat(v, 'f', 0, 64) + "%"
	if v > 0 {
		s = "+" + s
	}
	return s
}

// capacity shows how the load turns into throughput level after level: the scaling between levels, the requests in
// flight by Little's law (throughput × mean latency) and the first level where adding load stopped paying off.
func (d *doc) capacity(det *service.RunDetail) {
	lv := totals(det)
	if len(lv) == 0 {
		return
	}
	d.section("Capacity and saturation", 20+float64(len(lv))*5.5)
	var rows [][]string
	knee := -1
	for i, l := range lv {
		s := l.Stats
		inflight := s.RPS * float64(s.Mean) / 1e6
		use := "—"
		if !d.rate && l.Agents > 0 {
			use = strconv.FormatFloat(inflight/float64(l.Agents)*100, 'f', 0, 64) + "%"
		} else if d.rate && s.TargetRPS > 0 {
			use = strconv.FormatFloat(s.RPS/s.TargetRPS*100, 'f', 0, 64) + "%"
		}
		dRPS, dP95, scaling := "—", "—", "—"
		if i > 0 {
			p := lv[i-1]
			dRPS = pctChange(p.Stats.RPS, s.RPS)
			dP95 = pctChange(float64(p.Stats.P95), float64(s.P95))
			load := float64(l.Agents)/float64(p.Agents) - 1
			if load > 0 && p.Stats.RPS > 0 {
				eff := (s.RPS/p.Stats.RPS - 1) / load
				scaling = strconv.FormatFloat(eff*100, 'f', 0, 64) + "%"
				if knee < 0 && eff < 0.5 && float64(s.P95) > 1.2*float64(p.Stats.P95) {
					knee = i
				}
			}
		}
		rows = append(rows, []string{strconv.Itoa(l.Agents), strconv.FormatFloat(s.RPS, 'f', 2, 64), dRPS, scaling,
			d.tv(s.P95), dP95, strconv.FormatFloat(inflight, 'f', 1, 64), use, pct(s.ErrorRate)})
	}
	useHead := "Agent use"
	if d.rate {
		useHead = "Achieved"
	}
	d.table([]string{d.lvl(), "req/s", "req/s change", "Scaling", "p95 " + d.unit(), "p95 change", "In flight", useHead, "Errors"}, rows,
		[]float64{18, 20, 19, 19, 20, 19, 22, 22, 23}, "RRRRRRRRR")
	d.note("Scaling: throughput gained ÷ load added since the previous level (100% = linear). In flight: requests being served at once, by Little's law (req/s × mean latency). Agent use: in flight ÷ agents; well below 100% means time spent outside the server (think time, client). Achieved: req/s reached ÷ target.")
	d.Ln(1)
	d.font("B", 8.5)
	if knee >= 0 {
		d.color(amber)
		d.MultiCell(0, 4.5, d.raw(fmt.Sprintf(T(d.lang, "Saturation from %d %s: throughput grew %s for %s more load while p95 grew %s."),
			lv[knee].Agents, d.lvlUnit(), pctChange(lv[knee-1].Stats.RPS, lv[knee].Stats.RPS),
			pctChange(float64(lv[knee-1].Agents), float64(lv[knee].Agents)), pctChange(float64(lv[knee-1].Stats.P95), float64(lv[knee].Stats.P95)))), "", "L", false)
	} else if len(lv) > 1 {
		d.color(green)
		d.MultiCell(0, 4.5, d.t("No saturation point in the levels tested: throughput kept up with the load."), "", "L", false)
	}
	d.color(ink)
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func meanSD(v []float64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	var m float64
	for _, x := range v {
		m += x
	}
	m /= float64(len(v))
	var q float64
	for _, x := range v {
		q += (x - m) * (x - m)
	}
	return m, math.Sqrt(q / float64(len(v)))
}

// stability reads the per-second rows of each level (ramp-up seconds left out): how steady throughput and p95 were,
// how many seconds had errors, and whether the load generator itself kept up (scheduling lag and CPU).
func (d *doc) stability(det *service.RunDetail) {
	type agg struct {
		agents   int
		rps, p95 []float64
		errSecs  int
		lagMax   int64
		cpu      []float64
		cpuMax   float64
		dropped  int64
		first    int
		seen     bool
	}
	var order []int
	by := map[int]*agg{}
	ramp := int(math.Ceil(time.Duration(det.Config.RampUp).Seconds()))
	for _, s := range det.Seconds {
		if s.Scenario != "" {
			continue
		}
		a := by[s.Level]
		if a == nil {
			a = &agg{agents: s.Agents, first: s.Second}
			by[s.Level] = a
			order = append(order, s.Level)
		}
		if s.Second-a.first < ramp {
			continue
		}
		a.seen = true
		a.rps = append(a.rps, float64(s.Count))
		if s.Count > 0 {
			a.p95 = append(a.p95, d.tf(s.P95))
		}
		if s.Errors > 0 {
			a.errSecs++
		}
		if s.Lag > a.lagMax {
			a.lagMax = s.Lag
		}
		if s.CPU > 0 {
			a.cpu = append(a.cpu, s.CPU)
			a.cpuMax = math.Max(a.cpuMax, s.CPU)
		}
		a.dropped += s.Dropped
	}
	var rows [][]string
	var lagWorst int64
	var cpuWorst float64
	for _, li := range order {
		a := by[li]
		if !a.seen {
			continue
		}
		m, sd := meanSD(a.rps)
		cv := "—"
		if m > 0 {
			cv = strconv.FormatFloat(sd/m, 'f', 2, 64)
		}
		minR, maxR := math.Inf(1), 0.0
		for _, x := range a.rps {
			minR, maxR = math.Min(minR, x), math.Max(maxR, x)
		}
		p95min, p95max := 0.0, 0.0
		if len(a.p95) > 0 {
			p95min, p95max = a.p95[0], a.p95[0]
			for _, x := range a.p95 {
				p95min, p95max = math.Min(p95min, x), math.Max(p95max, x)
			}
		}
		cpuM, _ := meanSD(a.cpu)
		lagWorst = max(lagWorst, a.lagMax)
		cpuWorst = math.Max(cpuWorst, a.cpuMax)
		rows = append(rows, []string{strconv.Itoa(a.agents), strconv.Itoa(len(a.rps)), num(m), num(minR) + " – " + num(maxR), cv,
			num(p95min) + " / " + num(median(a.p95)) + " / " + num(p95max), fmt.Sprintf("%d", a.errSecs),
			strconv.FormatFloat(float64(a.lagMax)/1000, 'f', 1, 64), num(cpuM) + " / " + num(a.cpuMax)})
	}
	if len(rows) == 0 {
		return
	}
	d.section("Stability and load generator health", 22+float64(len(rows))*5.5)
	d.table([]string{d.lvl(), "Seconds", "req/s mean", "req/s min–max", "req/s CV", T(d.lang, "p95 min/med/max") + " " + d.unit(), "Error s",
		"Lag ms", "CPU %"}, rows, []float64{16, 16, 19, 24, 16, 37, 18, 16, 20}, "RRRRRRRRR")
	d.note("Per second, ramp-up seconds left out. req/s CV: variation of the throughput from second to second (below 0.2 is steady). Lag: how late the generator started its work (scheduling delay). CPU: the generator process, mean / max.")
	d.Ln(1)
	d.font("B", 8.5)
	switch {
	case lagWorst > 200_000 || cpuWorst > 85:
		d.color(red)
		d.MultiCell(0, 4.5, d.raw(fmt.Sprintf(T(d.lang, "The load generator was under pressure (lag up to %s ms, CPU up to %s%%): part of the latency may be on the client side. Use fewer agents per generator or a bigger machine."),
			strconv.FormatFloat(float64(lagWorst)/1000, 'f', 0, 64), num(cpuWorst))), "", "L", false)
	default:
		d.color(green)
		d.MultiCell(0, 4.5, d.raw(fmt.Sprintf(T(d.lang, "The load generator kept up (lag up to %s ms, CPU up to %s%%): the latencies measured are the server's."),
			strconv.FormatFloat(float64(lagWorst)/1000, 'f', 1, 64), num(cpuWorst))), "", "L", false)
	}
	d.color(ink)
}

// timeBreakdown splits the mean time of a request into its phases, per level and scenario.
func (d *doc) timeBreakdown(det *service.RunDetail) {
	var rows [][]string
	var labels []string
	var dns, conn, tlsT, wait, xfer []float64
	for _, l := range det.Levels {
		if l.Scenario != "" && len(det.Config.Scenarios) == 1 {
			continue
		}
		s := l.Stats
		sc := l.Scenario
		if sc == "" {
			sc = "∑"
		}
		share := "—"
		if s.Mean > 0 {
			share = strconv.FormatFloat(float64(s.TTFBMean)/float64(s.Mean)*100, 'f', 0, 64) + "%"
		}
		rows = append(rows, []string{strconv.Itoa(l.Agents), sc, d.tv(s.DNSMean), d.tv(s.ConnectMean), d.tv(s.TLSMean), d.tv(s.TTFBMean),
			d.tv(s.TransferMean), d.tv(s.Mean), share, d.tv(s.TTFBP50), d.tv(s.TTFBP95), d.tv(s.TTFBP99)})
		if l.Scenario == "" {
			labels = append(labels, fmt.Sprintf("%d %s", l.Agents, d.lvlUnit()))
			dns = append(dns, d.tf(s.DNSMean))
			conn = append(conn, d.tf(s.ConnectMean))
			tlsT = append(tlsT, d.tf(s.TLSMean))
			wait = append(wait, d.tf(s.TTFBMean))
			xfer = append(xfer, d.tf(s.TransferMean))
		}
	}
	if len(rows) == 0 {
		return
	}
	d.section("Where the time goes", 22+float64(len(rows))*5.5)
	d.table([]string{d.lvl(), "Scenario", "DNS", "Connect", "TLS", "TTFB", "Transfer", "Total", "TTFB %", "TTFB p50", "TTFB p95",
		"TTFB p99"}, rows, []float64{13, 24, 13, 15, 13, 15, 16, 15, 14, 15, 15, 14}, "RLRRRRRRRRRR")
	d.note(fmt.Sprintf(T(d.lang, "Times in %s."), d.unitName()) + " " + T(d.lang, "Means of each phase. DNS, connect and TLS are paid only on new connections (keep-alive reuses them). TTFB: from sending the request to the first byte of the answer, i.e. the server's work plus the network; its share of the total shows how much of the time is the server."))
	// one conclusion instead of a chart: where most of the time of the busiest level went
	if n := len(wait); n > 0 {
		total := dns[n-1] + conn[n-1] + tlsT[n-1] + wait[n-1] + xfer[n-1]
		if total > 0 {
			d.Ln(1)
			d.font("B", 8.5)
			d.color(navy)
			d.MultiCell(0, 4.5, d.raw(fmt.Sprintf(T(d.lang, "At %s, %s%% of the time is waiting for the server (TTFB), %s%% opening connections (DNS, connect, TLS) and %s%% receiving the answer."),
				labels[n-1], num(wait[n-1]/total*100), num((dns[n-1]+conn[n-1]+tlsT[n-1])/total*100), num(xfer[n-1]/total*100))), "", "L", false)
			d.color(ink)
		}
	}

}

// distribution is the whole latency distribution of every level and scenario.
func (d *doc) distribution(det *service.RunDetail) {
	var rows [][]string
	for _, l := range det.Levels {
		if l.Scenario != "" && len(det.Config.Scenarios) == 1 {
			continue
		}
		s := l.Stats
		sc := l.Scenario
		if sc == "" {
			sc = "∑"
		}
		rows = append(rows, []string{strconv.Itoa(l.Agents), sc, strconv.FormatInt(s.Requests, 10), d.tv(s.Min), d.tv(s.P50), d.tv(s.P90), d.tv(s.P95),
			d.tv(s.P99), d.tv(s.Max), d.tv(s.Mean), d.tv(s.StdDev), strconv.FormatFloat(s.CV, 'f', 2, 64), d.tv(s.IQR), d.tv(s.Spread), d.tv(s.Jitter)})
	}
	if len(rows) == 0 {
		return
	}
	d.section("Latency distribution per level", 22+float64(len(rows))*5.5)
	d.table([]string{d.lvl(), "Scenario", "Requests", "min", "p50", "p90", "p95", "p99", "max", "mean", "stddev", "CV", "IQR", "p99−p50", "jitter"},
		rows, []float64{11, 22, 14, 11, 11, 11, 11, 11, 11, 11, 12, 10, 11, 13, 12}, "RLRRRRRRRRRRRRR")
	d.note(fmt.Sprintf(T(d.lang, "Times in %s. CV = stddev ÷ mean (above 1: very irregular). IQR = p75 − p25. p99−p50: the tail. Jitter: mean difference between consecutive latencies of one agent."), d.unitName()))
}

func (d *doc) unitName() string {
	if d.secs {
		return T(d.lang, "seconds")
	}
	return T(d.lang, "milliseconds")
}

// histogramTable lists the latency buckets of each level with the cumulative share: how many answers came within
// each time.
func (d *doc) histogramTable(det *service.RunDetail) {
	lv := totals(det)
	if len(lv) == 0 || len(lv[len(lv)-1].Stats.Histogram) == 0 {
		return
	}
	// one column per level, one row per bucket: the cumulative % of answers within the time
	edges := map[int64]bool{}
	for _, l := range lv {
		for _, b := range l.Stats.Histogram {
			edges[b.LE] = true
		}
	}
	var le []int64
	for e := range edges {
		le = append(le, e)
	}
	sort.Slice(le, func(a, b int) bool { return le[a] < le[b] })
	if len(lv) > 8 {
		lv = lv[len(lv)-8:]
	}
	head := []string{"≤ " + d.unit()}
	widths := []float64{22}
	align := "R"
	colW := (d.pw - 2*marginX - 22) / float64(len(lv))
	for _, l := range lv {
		head = append(head, fmt.Sprintf("%d %s", l.Agents, d.lvlUnit()))
		widths = append(widths, colW)
		align += "R"
	}
	// keep only the buckets where the last level crosses a milestone: the table stays one screen long
	topH := lv[len(lv)-1].Stats.Histogram
	var topTot int64
	for _, b := range topH {
		topTot += b.Count
	}
	var picked []int64
	if topTot > 0 {
		for _, m := range []float64{5, 10, 25, 50, 75, 90, 95, 99, 99.9, 100} {
			var cum int64
			for _, e := range le {
				cum = 0
				for _, b := range topH {
					if b.LE <= e {
						cum += b.Count
					}
				}
				if float64(cum)/float64(topTot)*100 >= m {
					if len(picked) == 0 || picked[len(picked)-1] != e {
						picked = append(picked, e)
					}
					break
				}
			}
		}
		le = picked
	}
	var rows [][]string
	for _, e := range le {
		row := []string{num(d.tf(e))}
		for _, l := range lv {
			var cum, tot int64
			for _, b := range l.Stats.Histogram {
				tot += b.Count
				if b.LE <= e {
					cum += b.Count
				}
			}
			if tot == 0 {
				row = append(row, "—")
				continue
			}
			row = append(row, strconv.FormatFloat(float64(cum)/float64(tot)*100, 'f', 1, 64)+"%")
		}
		rows = append(rows, row)
	}
	d.section("Cumulative distribution (share of answers within each time)", 16+float64(len(rows))*5.5)
	d.table(head, rows, widths, align)
}

// payload: bytes received, per answer and per second.
func (d *doc) payload(det *service.RunDetail) {
	var rows [][]string
	for _, l := range det.Levels {
		if l.Scenario != "" && len(det.Config.Scenarios) == 1 {
			continue
		}
		s := l.Stats
		sc := l.Scenario
		if sc == "" {
			sc = "∑"
		}
		per, rate := "—", "—"
		if s.Requests > 0 {
			per = strconv.FormatFloat(float64(s.Bytes)/float64(s.Requests)/1024, 'f', 2, 64)
		}
		if s.DurationMS > 0 {
			rate = strconv.FormatFloat(float64(s.Bytes)/1024/(float64(s.DurationMS)/1000), 'f', 1, 64)
		}
		rows = append(rows, []string{strconv.Itoa(l.Agents), sc, strconv.FormatFloat(float64(s.Bytes)/1024/1024, 'f', 2, 64), per, rate,
			strconv.FormatFloat(float64(s.DurationMS)/1000, 'f', 1, 64), strconv.FormatInt(s.Warmup, 10)})
	}
	if len(rows) == 0 {
		return
	}
	d.section("Payload and volume", 16+float64(len(rows))*5.5)
	d.table([]string{d.lvl(), "Scenario", "MiB received", "KiB per answer", "KiB/s", "Measured s", "Warm-up"}, rows,
		[]float64{16, 34, 26, 28, 24, 26, 28}, "RLRRRRR")
}

// variants shows how often each request body was used.
func (d *doc) variants(det *service.RunDetail) {
	var rows [][]string
	for _, l := range det.Levels {
		if l.Scenario == "" && len(det.Config.Scenarios) > 1 {
			continue
		}
		var names []string
		for n := range l.Stats.Variants {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			sc := l.Scenario
			if sc == "" {
				sc = det.Config.Scenarios[0].Name
			}
			rows = append(rows, []string{strconv.Itoa(l.Agents), sc, n, strconv.FormatInt(l.Stats.Variants[n], 10)})
		}
	}
	if len(rows) == 0 {
		return
	}
	d.section("Request bodies used", 16+float64(len(rows))*5.5)
	d.table([]string{d.lvl(), "Scenario", "Body", "Requests"}, rows, []float64{18, 40, 100, 24}, "RLLR")
}

// configuration is the appendix: everything the run used, the secrets already masked in the snapshot.
func (d *doc) configuration(det *service.RunDetail, version string) {
	r, cfg := det.Run, det.Config
	d.section("Run parameters", 40)
	wall := "—"
	if r.StartedAt != nil && r.EndedAt != nil {
		wall = r.EndedAt.Sub(*r.StartedAt).Round(time.Second).String()
	}
	yes := map[bool]string{true: T(d.lang, "yes"), false: T(d.lang, "no")}
	kvs := [][2]string{
		{"Run", "#" + strconv.Itoa(int(r.ID))}, {"Origin", r.Origin}, {"Started by", r.StartedBy},
		{"Started", tm(r.StartedAt)}, {"Ended", tm(r.EndedAt)}, {"Wall time", wall},
		{"Mode", T(d.lang, cfg.Mode)}, {d.lvl(), joinInts(cfg.Levels)}, {"Duration", dur(cfg.Duration)},
		{"Requests per level", map[bool]string{true: strconv.FormatInt(cfg.Requests, 10), false: "—"}[cfg.Requests > 0]},
		{"Ramp-up", dur(cfg.RampUp)}, {"Think time", dur(cfg.Think)},
		{"Interval", map[bool]string{true: dur(cfg.Interval), false: "—"}[cfg.Mode == engine.ModeLatency]},
		{"Abort above error rate", map[bool]string{true: pct(cfg.AbortErrorRate), false: "—"}[cfg.AbortErrorRate > 0]},
		{"Keep-alive", yes[cfg.KeepAlive]},
		{"Max agents", map[bool]string{true: strconv.Itoa(cfg.MaxAgents), false: "—"}[cfg.MaxAgents > 0]},
		{"Log connection", or(cfg.LogConnection)}, {"Version", or(version)},
	}
	var rows [][]string
	for i := 0; i < len(kvs); i += 2 {
		row := []string{T(d.lang, kvs[i][0]), kvs[i][1], "", ""}
		if i+1 < len(kvs) {
			row[2], row[3] = T(d.lang, kvs[i+1][0]), kvs[i+1][1]
		}
		rows = append(rows, row)
	}
	d.table([]string{"Parameter", "Value", "Parameter", "Value"}, rows, []float64{47, 44, 47, 44}, "LLLL")
	if cfg.LogQuery != "" {
		d.font("", 7.5)
		d.Ln(1)
		d.MultiCell(0, 4, d.raw(T(d.lang, "Log query")+": "+cfg.LogQuery), "", "L", false)
	}
	if t := cfg.SLO; t != nil && !t.Empty() {
		d.section("Pass criteria configured", 20)
		rows = sloRows(d.lang, "∑", *t)
		var names []string
		for n := range t.ByScenario {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			rows = append(rows, sloRows(d.lang, n, t.ByScenario[n])...)
		}
		d.table([]string{"Scope", "Criterion", "Limit"}, rows, []float64{40, 90, 52}, "LLL")
	}
	for _, s := range cfg.Scenarios {
		d.section(T(d.lang, "Scenario")+": "+s.Name, 40)
		timeout := "—"
		if s.TimeoutMS > 0 {
			timeout = (time.Duration(s.TimeoutMS) * time.Millisecond).String()
		}
		props := [][]string{
			{T(d.lang, "Request"), s.Method + " " + s.URL},
			{T(d.lang, "Type") + " · " + T(d.lang, "Auth") + " · " + T(d.lang, "Weight"), or(s.Type) + " · " + or(s.AuthType) + " · " + strconv.Itoa(s.Weight)},
			{T(d.lang, "Timeout"), timeout},
			{T(d.lang, "Expected status"), or(s.Expect)},
			{T(d.lang, "Body must contain"), or(s.BodyContains)},
			{T(d.lang, "Correlation id"), or(s.Correlate)},
			{T(d.lang, "Outcome fields"), or(strings.Join(s.Outcomes, ", "))},
		}
		var hs []string
		for _, h := range s.Headers {
			hs = append(hs, h.Name+": "+h.Value)
		}
		props = append(props, []string{T(d.lang, "Headers (secrets masked)"), or(strings.Join(hs, " | "))})
		var as []string
		for _, a := range s.Assertions {
			v := ""
			if a.Value != nil {
				v = " " + fmt.Sprint(a.Value)
			}
			as = append(as, a.Path+" "+a.Op+v)
		}
		props = append(props, []string{T(d.lang, "Assertions"), or(strings.Join(as, "; "))})
		var vs []string
		for _, v := range s.Variants {
			h := v.SHA256
			if len(h) > 10 {
				h = h[:10]
			}
			vs = append(vs, fmt.Sprintf("%s (%d B, %s)", v.Name, v.Bytes, h))
		}
		props = append(props, []string{T(d.lang, "Bodies") + " (" + or(s.VariantMode) + ")", or(strings.Join(vs, ", "))})
		d.kvBlock(props)
	}
}

// latin1 keeps the runes the core fonts can measure, so SplitText never indexes past them.
func latin1(s string) string {
	s = strings.NewReplacer("–", "-", "—", "-", "’", "'", "“", "\"", "”", "\"", "…", "...", "•", "*").Replace(s)
	return strings.Map(func(r rune) rune {
		if r > 255 {
			return '?'
		}
		return r
	}, s)
}

func or(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

// kvBlock writes label / value rows where the value may wrap over several lines.
func (d *doc) kvBlock(rows [][]string) {
	lw := 54.0
	vw := d.pw - 2*marginX - lw
	_, ph := d.GetPageSize()
	for i, r := range rows {
		d.font("", 7.5)
		// split before translating to the PDF encoding: SplitText measures runes
		var lines []string
		for _, ln := range d.SplitText(latin1(ascii.Replace(r[1])), vw-2) {
			lines = append(lines, d.tr(ln))
		}
		h := float64(len(lines))*4 + 1.5
		if d.GetY()+h > ph-18 {
			d.AddPage()
		}
		y := d.GetY()
		if i%2 == 1 {
			d.fill(soft)
			d.Rect(marginX, y, lw+vw, h, "F")
		}
		d.SetXY(marginX+1, y+0.75)
		d.font("B", 7.5)
		d.color(muted)
		d.CellFormat(lw-2, 4, d.raw(r[0]), "", 0, "L", false, 0, "")
		d.font("", 7.5)
		d.color(ink)
		for j, ln := range lines {
			d.SetXY(marginX+lw, y+0.75+float64(j)*4)
			d.CellFormat(vw-2, 4, ln, "", 0, "L", false, 0, "")
		}
		d.SetY(y + h)
	}
	d.draw(line)
	d.Line(marginX, d.GetY(), d.pw-marginX, d.GetY())
}

func sloRows(lang, scope string, t engine.Thresholds) [][]string {
	var rows [][]string
	add := func(name, limit string) { rows = append(rows, []string{scope, T(lang, name), limit}) }
	if t.P50 > 0 {
		add("Typical time (p50)", "≤ "+time.Duration(t.P50).String())
	}
	if t.P95 > 0 {
		add("p95", "≤ "+time.Duration(t.P95).String())
	}
	if t.P99 > 0 {
		add("p99", "≤ "+time.Duration(t.P99).String())
	}
	if t.Jitter > 0 {
		add("Jitter", "≤ "+time.Duration(t.Jitter).String())
	}
	if t.ErrorRate != nil {
		add("Error rate", "≤ "+pct(*t.ErrorRate))
	}
	if t.MinRPS > 0 {
		add("Minimum throughput", "≥ "+strconv.FormatFloat(t.MinRPS, 'f', 2, 64)+" req/s")
	}
	if t.MaxDropped != nil {
		add("Dropped requests", "≤ "+strconv.FormatInt(*t.MaxDropped, 10))
	}
	return rows
}

// glossary explains the measures of the report in one line each.
func (d *doc) glossary() {
	terms := [][2]string{
		{"p50 / p90 / p95 / p99", "The time within which 50%, 90%, 95% or 99% of the answers came. p95 is the usual service goal."},
		{"Jitter", "Mean difference between consecutive latencies of one agent: how irregular the answers are."},
		{"CV", "Coefficient of variation, stddev ÷ mean. Below 0.5 is regular; above 1 very irregular."},
		{"IQR", "Interquartile range, p75 − p25: the spread of the typical answers."},
		{"TTFB", "Time to first byte: from the request sent to the first byte of the answer (server work + network)."},
		{"Throughput (req/s)", "Measured requests divided by the measured time of the level."},
		{"Warm-up", "Requests sent during the ramp-up: they reach the server but are left out of every statistic."},
		{"Little's law", "Requests in flight = throughput × mean latency."},
		{"Scaling", "Throughput gained ÷ load added between two levels; 100% is linear, under 50% is saturation."},
		{"Dropped (rate mode)", "Requests not sent because every agent was busy at the cap, or the generator was over 1 s late."},
		{"Generator lag", "How late the load generator started scheduled work; high lag means the client, not the server, limited the test."},
	}
	d.section("Glossary", 16+float64(len(terms))*5.5)
	var rows [][]string
	for _, t := range terms {
		rows = append(rows, []string{T(d.lang, t[0]), T(d.lang, t[1])})
	}
	d.kvBlock(rows)
}

// warnings lists what the engine warned about during the run.
func (d *doc) warnings(det *service.RunDetail) {
	if len(det.Warnings) == 0 {
		return
	}
	d.section("Warnings", 12)
	d.font("", 8)
	d.color(amber)
	for _, w := range det.Warnings {
		d.MultiCell(0, 4.5, d.raw("• "+w), "", "L", false)
	}
	d.color(ink)
}

// errorsDetail: the status codes of each level as aligned columns with their share, the errors by class and the
// most frequent error messages.
func (d *doc) errorsDetail(det *service.RunDetail) {
	lv := totals(det)
	if len(lv) == 0 {
		return
	}
	codes := map[string]bool{}
	classes := map[string]bool{}
	for _, l := range lv {
		for c := range l.Stats.Statuses {
			codes[c] = true
		}
		for c := range l.Stats.ErrorsBy {
			classes[c] = true
		}
	}
	keys := func(m map[string]bool) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	pivot := func(title string, cols []string, get func(engine.Stats) map[string]int64, withTotal bool) {
		if len(cols) == 0 {
			return
		}
		if len(cols) > 7 {
			cols = cols[:7]
		}
		head := append([]string{d.lvl()}, cols...)
		colW := (d.pw - 2*marginX - 20) / float64(len(cols))
		if colW > 32 {
			colW = 32
		}
		widths := []float64{20}
		align := "R"
		for range cols {
			widths = append(widths, colW)
			align += "R"
		}
		var rows [][]string
		for _, l := range lv {
			m := get(l.Stats)
			row := []string{strconv.Itoa(l.Agents)}
			for _, c := range cols {
				n := m[c]
				cell := strconv.FormatInt(n, 10)
				if withTotal && l.Stats.Requests > 0 && n > 0 {
					cell += " (" + strconv.FormatFloat(float64(n)/float64(l.Stats.Requests)*100, 'f', 1, 64) + "%)"
				}
				row = append(row, cell)
			}
			rows = append(rows, row)
		}
		d.section(title, 16+float64(len(rows))*5.5)
		d.table(head, rows, widths, align)
	}
	pivot("Status codes", keys(codes), func(s engine.Stats) map[string]int64 { return s.Statuses }, true)
	pivot("Errors by class", keys(classes), func(s engine.Stats) map[string]int64 { return s.ErrorsBy }, true)
	var er [][]string
	for _, l := range lv {
		for _, e := range l.Stats.TopErrors {
			er = append(er, []string{strconv.Itoa(l.Agents), e.Class, e.Detail, strconv.FormatInt(e.Count, 10)})
		}
	}
	if len(er) > 0 {
		d.section("Top errors", 20)
		d.table([]string{d.lvl(), "Class", "Detail", "Count"}, er, []float64{14, 20, 130, 18}, "RLLR")
	}
}
