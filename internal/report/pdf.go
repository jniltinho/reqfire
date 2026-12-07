package report

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

type rgb struct{ r, g, b int }

// Report palette.
var (
	navy    = rgb{29, 60, 85}
	teal    = rgb{52, 205, 215}
	ink     = rgb{33, 41, 52}
	muted   = rgb{107, 119, 133}
	line    = rgb{221, 227, 233}
	soft    = rgb{244, 247, 249}
	green   = rgb{39, 174, 96}
	red     = rgb{214, 69, 65}
	amber   = rgb{230, 145, 56}
	series  = []rgb{teal, navy, amber, red, rgb{142, 68, 173}, rgb{127, 140, 141}}
	marginX = 14.0
)

// The kinds of run report.
const (
	KindFull    = "full"    // every section, the technical appendix included
	KindSummary = "summary" // verdict, criteria, key findings, one table and two charts
)

// Kinds lists the report kinds, the default first.
var Kinds = []string{KindFull, KindSummary}

// Options of the PDF.
type Options struct {
	Kind     string // KindFull (default) or KindSummary
	Lang     string
	Branding service.Branding
	AppName  string
	Logo     []byte
	LogoType string // "png" or "jpg"
	Version  string // of reqfire, for the appendix of the full report
}

type doc struct {
	*fpdf.Fpdf
	tr   func(string) string
	lang string
	pw   float64
	// secs: the times of this report are written in seconds (slow APIs); otherwise in milliseconds
	secs bool
	// rate: the levels are requests per second (mode rate), not agents
	rate bool
}

// lvl is the header of a level column: agents, or req/s in mode rate.
func (d *doc) lvl() string {
	if d.rate {
		return "req/s"
	}
	return "Agents"
}

// lvlUnit names the unit of a level in running text: "agentes"/"agents" or "req/s".
func (d *doc) lvlUnit() string {
	if d.rate {
		return "req/s"
	}
	return strings.ToLower(T(d.lang, "Agents"))
}

// tv writes a time (µs) in the report's unit, without the unit: "23.0" (s) or "850.2" (ms).
func (d *doc) tv(us int64) string {
	if d.secs {
		v := float64(us) / 1e6
		if v < 10 {
			return strconv.FormatFloat(v, 'f', 2, 64)
		}
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
	return ms(us)
}

// tf is a time (µs) as a chart value in the report's unit.
func (d *doc) tf(us int64) float64 {
	if d.secs {
		return float64(us) / 1e6
	}
	return float64(us) / 1000
}

// unit is "s" or "ms".
func (d *doc) unit() string {
	if d.secs {
		return "s"
	}
	return "ms"
}

// useSeconds: seconds when the slowest typical level reaches one second.
func useSeconds(p99s ...int64) bool {
	for _, v := range p99s {
		if v >= 1_000_000 {
			return true
		}
	}
	return false
}

func (d *doc) fill(c rgb)  { d.SetFillColor(c.r, c.g, c.b) }
func (d *doc) draw(c rgb)  { d.SetDrawColor(c.r, c.g, c.b) }
func (d *doc) color(c rgb) { d.SetTextColor(c.r, c.g, c.b) }

// cp1252 has no ≤, ≥, −, Δ or ∑: they are spelled out before the translation.
var ascii = strings.NewReplacer("→", "->", "≤", "<=", "≥", ">=", "−", "-", "Δ", "d", "∑", "Total", "µ", "u")

func (d *doc) t(s string) string   { return d.tr(ascii.Replace(T(d.lang, s))) }
func (d *doc) raw(s string) string { return d.tr(ascii.Replace(s)) }

func (d *doc) font(style string, size float64) { d.SetFont("Helvetica", style, size) }

// section starts a titled block, on a new page when less than need mm are left.
func (d *doc) section(title string, need float64) {
	_, h := d.GetPageSize()
	_, _, _, bottom := d.GetMargins()
	if d.GetY()+need+12 > h-bottom {
		d.AddPage()
	}
	d.Ln(3)
	d.font("B", 11)
	d.color(navy)
	d.CellFormat(0, 7, d.t(title), "", 1, "L", false, 0, "")
	d.fill(teal)
	d.Rect(marginX, d.GetY(), 18, 0.8, "F")
	d.Ln(3)
	d.color(ink)
}

// need starts a new page when h mm do not fit above the footer: a chart cut by an automatic page break would spill
// one label per page.
func (d *doc) need(h float64) {
	_, ph := d.GetPageSize()
	if d.GetY()+h > ph-18 {
		d.AddPage()
	}
}

// table draws a header row and rows with column widths (mm) and alignments.
func (d *doc) table(head []string, rows [][]string, widths []float64, align string) {
	d.font("B", 7.5)
	d.fill(navy)
	d.SetTextColor(255, 255, 255)
	d.draw(navy)
	for i, h := range head {
		d.CellFormat(widths[i], 6, d.raw(fit(T(d.lang, h), widths[i]*1.12)), "1", 0, "C", true, 0, "")
	}
	d.Ln(-1)
	d.font("", 7.5)
	d.color(ink)
	d.draw(line)
	_, ph := d.GetPageSize()
	for r, row := range rows {
		if d.GetY()+5.5 > ph-18 {
			d.AddPage()
		}
		if r%2 == 1 {
			d.fill(soft)
		} else {
			d.SetFillColor(255, 255, 255)
		}
		for i, c := range row {
			a := "R"
			if i < len(align) {
				a = string(align[i])
			}
			d.CellFormat(widths[i], 5.5, d.raw(fit(c, widths[i])), "1", 0, a, true, 0, "")
		}
		d.Ln(-1)
	}
}

func fit(s string, w float64) string {
	max := int(w / 1.45)
	if len([]rune(s)) > max && max > 1 {
		return string([]rune(s)[:max-1]) + "…"
	}
	return s
}

// PDF writes the report of a run.
func PDF(w io.Writer, det *service.RunDetail, opt Options) error {
	lang := Lang(opt.Lang)
	f := fpdf.New("P", "mm", "A4", "")
	d := &doc{Fpdf: f, tr: f.UnicodeTranslatorFromDescriptor(""), lang: lang, pw: 210, rate: det.Config.Mode == engine.ModeRate}
	for _, l := range det.Levels {
		if useSeconds(l.Stats.P95) {
			d.secs = true
		}
	}
	f.SetMargins(marginX, 30, marginX)
	f.SetAutoPageBreak(true, 18)
	f.AliasNbPages("{nb}")
	summary := opt.Kind == KindSummary
	docTitle := "Load test report"
	if summary {
		docTitle = "Load test summary"
	}
	f.SetTitle(T(lang, docTitle)+fmt.Sprintf(" #%d", det.Run.ID), true)
	f.SetCreator(opt.AppName, true)
	title := opt.Branding.Title
	if title == "" || title == "Load test report" {
		title = T(lang, docTitle)
	} else if summary { // a custom title: say it is the summary
		title += " · " + T(lang, "Summary")
	}
	logo := ""
	if len(opt.Logo) > 0 {
		tp := strings.ToUpper(opt.LogoType)
		if tp == "JPEG" {
			tp = "JPG"
		}
		f.RegisterImageOptionsReader("logo", fpdf.ImageOptions{ImageType: tp}, bytes.NewReader(opt.Logo))
		if f.Ok() {
			logo = "logo"
		} else {
			f.ClearError()
		}
	}
	f.SetHeaderFunc(func() {
		d.fill(navy)
		f.Rect(0, 0, d.pw, 22, "F")
		d.fill(teal)
		f.Rect(0, 22, d.pw, 1.2, "F")
		x := marginX
		if logo != "" {
			f.ImageOptions(logo, marginX, 4, 0, 14, false, fpdf.ImageOptions{}, 0, "")
			x = marginX + 40
		}
		f.SetXY(x, 5)
		d.font("B", 14)
		f.SetTextColor(255, 255, 255)
		f.CellFormat(0, 7, d.raw(title), "", 2, "L", false, 0, "")
		d.font("", 8.5)
		d.color(teal)
		sub := opt.Branding.Company
		if opt.AppName != "" {
			sub = strings.Trim(sub+" · "+opt.AppName, " ·")
		}
		f.CellFormat(0, 5, d.raw(sub), "", 0, "L", false, 0, "")
		f.SetXY(d.pw-marginX-50, 7)
		d.font("B", 10)
		f.SetTextColor(255, 255, 255)
		f.CellFormat(50, 6, d.raw(fmt.Sprintf("%s #%d", T(lang, "Run"), det.Run.ID)), "", 0, "R", false, 0, "")
		f.SetY(30)
	})
	f.SetFooterFunc(func() {
		f.SetY(-13)
		d.draw(line)
		f.Line(marginX, f.GetY(), d.pw-marginX, f.GetY())
		f.Ln(1.5)
		d.font("", 7)
		d.color(muted)
		left := opt.Branding.Footer
		if left == "" {
			left = T(lang, "Generated") + " " + time.Now().Format("2006-01-02 15:04")
		}
		f.CellFormat(120, 5, d.raw(left), "", 0, "L", false, 0, "")
		f.CellFormat(0, 5, d.raw(fmt.Sprintf("%s %d %s {nb}", T(lang, "Page"), f.PageNo(), T(lang, "of"))), "", 0, "R", false, 0, "")
	})
	f.AddPage()
	d.overview(det)
	d.criteria(det)
	d.findings(det)
	d.warnings(det)
	if summary {
		d.levelTable(det)
		d.summaryCharts(det)
	} else {
		d.part(2, "Performance analysis", "How the load turned into throughput and latency, where it saturated, and whether the test itself is reliable.")
		d.capacity(det)
		d.summary(det)
		d.charts(det)
		d.stability(det)
		d.checks(det)
		d.part(3, "Low level", "Inside each request: the phases of the time, the whole distribution, the bytes, the bodies, the answers and the server logs.")
		d.timeBreakdown(det)
		d.distribution(det)
		d.histogramTable(det)
		d.payload(det)
		d.variants(det)
		d.errorsDetail(det)
		d.outcomes(det)
		d.logs(det)
		d.part(4, "Appendix", "Everything the run used, so it can be reproduced, and what each measure means.")
		d.configuration(det, opt.Version)
		d.glossary()
	}
	if err := f.Error(); err != nil {
		return err
	}
	return f.Output(w)
}

func (d *doc) overview(det *service.RunDetail) {
	r := det.Run
	cfg := det.Config
	// verdict badge
	vc := muted
	switch r.Verdict {
	case model.VerdictPassed:
		vc = green
	case model.VerdictFailed:
		vc = red
	}
	y := d.GetY()
	d.fill(vc)
	d.RoundedRect(d.pw-marginX-52, y, 52, 16, 1.5, "1234", "F")
	d.SetXY(d.pw-marginX-52, y+2)
	d.font("", 7)
	d.SetTextColor(255, 255, 255)
	d.CellFormat(52, 4, d.t("Verdict"), "", 2, "C", false, 0, "")
	d.font("B", 12)
	d.CellFormat(52, 7, d.raw(strings.ToUpper(T(d.lang, r.Verdict))), "", 0, "C", false, 0, "")
	d.SetXY(marginX, y)
	name := r.EntryName
	if r.PlanName != "" {
		name = r.PlanName + " / " + name
	}
	d.font("B", 13)
	d.color(ink)
	d.CellFormat(d.pw-2*marginX-56, 7, d.raw(fit(name, 180)), "", 2, "L", false, 0, "")
	d.font("", 8)
	d.color(muted)
	if r.Label != "" {
		d.CellFormat(0, 4.5, d.raw(r.Label), "", 2, "L", false, 0, "")
	}
	d.SetY(y + 19)
	kvs := [][2]string{
		{"Status", T(d.lang, r.Status)}, {"Mode", T(d.lang, cfg.Mode)}, {d.lvl(), joinInts(cfg.Levels)},
		{"Started", tm(r.StartedAt)}, {"Ended", tm(r.EndedAt)}, {"Started by", r.StartedBy + " (" + r.Origin + ")"},
		{"Requests", strconv.FormatInt(r.Requests, 10)}, {"Errors", strconv.FormatInt(r.Errors, 10)},
		{"Duration", dur(cfg.Duration)}, {"Ramp-up", dur(cfg.RampUp)}, {"Think time", dur(cfg.Think)},
		{"Keep-alive", map[bool]string{true: T(d.lang, "yes"), false: T(d.lang, "no")}[cfg.KeepAlive]},
	}
	if cfg.Requests > 0 {
		kvs[8] = [2]string{"Requests", fmt.Sprintf("%d / level", cfg.Requests)}
	}
	if det.Warmup > 0 { // the server also received the warm-up requests: show what it saw, to match its logs
		kvs[6][1] = fmt.Sprintf("%d (%d %s)", r.Requests, r.Requests+det.Warmup, T(d.lang, "sent"))
	}
	if cfg.Mode == "latency" {
		kvs[10] = [2]string{"Interval", dur(cfg.Interval)}
	}
	if d.rate {
		kvs[10] = [2]string{"Max agents", strconv.Itoa(cfg.MaxAgents)}
	}
	colW := (d.pw - 2*marginX) / 3
	for i, kv := range kvs {
		if i%3 == 0 && i > 0 {
			d.Ln(9)
		}
		x := marginX + float64(i%3)*colW
		yy := d.GetY()
		d.SetXY(x, yy)
		d.font("", 6.8)
		d.color(muted)
		d.CellFormat(colW, 3.5, d.t(kv[0]), "", 2, "L", false, 0, "")
		d.SetX(x)
		d.font("B", 8.5)
		d.color(ink)
		d.CellFormat(colW, 4.5, d.raw(fit(kv[1], colW)), "", 0, "L", false, 0, "")
		d.SetY(yy)
	}
	d.Ln(10)
	if r.Reason != "" {
		d.font("I", 8)
		d.color(muted)
		d.MultiCell(0, 4.2, d.raw(T(d.lang, "Reason")+": "+r.Reason), "", "L", false)
	}
	// targets
	d.section("Target", 8+float64(len(cfg.Scenarios))*5.5)
	var rows [][]string
	for _, s := range cfg.Scenarios {
		w := ""
		if len(cfg.Scenarios) > 1 {
			w = strconv.Itoa(s.Weight)
		}
		rows = append(rows, []string{s.Name, s.Type, s.Method, s.URL, s.AuthType, w, strconv.Itoa(len(s.Variants))})
	}
	d.table([]string{"Scenario", "Type", "Method", "URL", "Auth", "Weight", "Bodies"}, rows, []float64{28, 16, 13, 88, 15, 11, 11}, "LLLLLRR")
	if r.Notes != "" {
		d.Ln(2)
		d.font("", 8)
		d.MultiCell(0, 4.2, d.raw(T(d.lang, "Notes")+": "+r.Notes), "", "L", false)
	}
}

func tm(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = strconv.Itoa(n)
	}
	return strings.Join(s, ", ")
}

func pct(f float64) string { return strconv.FormatFloat(f*100, 'f', 2, 64) + "%" }

func (d *doc) summary(det *service.RunDetail) {
	d.section("Summary per level", 30)
	var rows [][]string
	for _, l := range det.Levels {
		s := l.Stats
		sc := l.Scenario
		if sc == "" {
			sc = "∑"
			if len(det.Config.Scenarios) == 1 {
				sc = det.Config.Scenarios[0].Name
			}
		} else if len(det.Config.Scenarios) == 1 {
			continue
		}
		rows = append(rows, []string{strconv.Itoa(l.Agents), sc, strconv.FormatInt(s.Requests, 10), pct(s.ErrorRate),
			strconv.FormatFloat(s.RPS, 'f', 1, 64), d.tv(s.Mean), d.tv(s.P50), d.tv(s.P90), d.tv(s.P95), d.tv(s.P99), d.tv(s.Max), d.tv(s.Jitter),
			strconv.FormatFloat(s.CV, 'f', 2, 64)})
	}
	d.table([]string{d.lvl(), "Scenario", "Requests", "Errors", "req/s", "mean " + d.unit(), "p50", "p90", "p95", "p99", "max", "jitter", "CV"},
		rows, []float64{12, 26, 15, 15, 13, 14, 13, 13, 13, 13, 14, 12, 9}, "RLRRRRRRRRRRR")
	d.font("I", 6.5)
	d.color(muted)
	d.Ln(1)
	unitName := map[bool][2]string{true: {"seconds", "segundos"}, false: {"milliseconds", "milissegundos"}}[d.secs]
	d.MultiCell(0, 3.5, d.raw(map[string]string{
		"en":    "Times in " + unitName[0] + ". Jitter: mean difference between consecutive latencies of one agent. CV: standard deviation / mean. Warm-up requests are excluded.",
		"pt-BR": "Tempos em " + unitName[1] + ". Jitter: diferença média entre latências consecutivas de um agente. CV: desvio padrão / média. Requisições de aquecimento são excluídas.",
	}[d.lang]), "", "L", false)
	d.color(ink)
	if d.rate {
		d.rateTable(det)
	}
}

// rateTable shows, for a rate run, the target rate of each level against what was sent.
func (d *doc) rateTable(det *service.RunDetail) {
	var rows [][]string
	for _, l := range det.Levels {
		if l.Scenario != "" {
			continue
		}
		s := l.Stats
		rows = append(rows, []string{strconv.Itoa(l.Agents), strconv.FormatFloat(s.TargetRPS, 'f', 0, 64), strconv.FormatFloat(s.RPS, 'f', 1, 64),
			strconv.FormatInt(s.Dropped, 10), strconv.Itoa(s.PeakAgents)})
	}
	d.Ln(3)
	d.section("Rate per level", 10+6*float64(len(rows)+1))
	d.table([]string{"Level", "Target", "Achieved", "Dropped requests", "Peak agents"}, rows, []float64{20, 30, 30, 40, 30}, "RRRRR")
}

// chart frame

type serie struct {
	name string
	c    rgb
	ys   []float64
	dash bool
}

func niceMax(v float64) float64 {
	if v <= 0 {
		return 1
	}
	exp := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*exp >= v {
			return m * exp
		}
	}
	return 10 * exp
}

func num(v float64) string {
	switch {
	case v >= 10000:
		return strconv.FormatFloat(v/1000, 'f', 0, 64) + "k"
	case v >= 100 || v == math.Trunc(v):
		return strconv.FormatFloat(v, 'f', 0, 64)
	default:
		return strconv.FormatFloat(v, 'f', 1, 64)
	}
}

// lineChart draws xs/series in a box of height h at the current position.
func (d *doc) lineChart(xs []float64, ss []serie, h float64, xLabel, yLabel string, bands []float64) {
	d.need(h + 16)
	x0, y0 := marginX+12, d.GetY()+2
	w := d.pw - 2*marginX - 14
	var maxY float64
	for _, s := range ss {
		for _, y := range s.ys {
			maxY = math.Max(maxY, y)
		}
	}
	maxY = niceMax(maxY)
	minX, maxX := 0.0, 1.0
	if len(xs) > 0 {
		minX, maxX = xs[0], xs[len(xs)-1]
		if maxX == minX {
			maxX = minX + 1
		}
	}
	px := func(x float64) float64 { return x0 + (x-minX)/(maxX-minX)*w }
	py := func(y float64) float64 { return y0 + h - y/maxY*h }
	// level bands
	for i, b := range bands {
		if i%2 == 1 {
			end := maxX
			if i+1 < len(bands) {
				end = bands[i+1]
			}
			d.fill(soft)
			d.Rect(px(b), y0, px(end)-px(b), h, "F")
		}
	}
	d.font("", 6.3)
	d.color(muted)
	d.SetLineWidth(0.15)
	for i := 0; i <= 4; i++ {
		v := maxY * float64(i) / 4
		d.draw(line)
		d.Line(x0, py(v), x0+w, py(v))
		d.SetXY(marginX, py(v)-1.6)
		d.CellFormat(11, 3.2, num(v), "", 0, "R", false, 0, "")
	}
	for i := 0; i <= 6; i++ {
		v := minX + (maxX-minX)*float64(i)/6
		d.SetXY(px(v)-8, y0+h+0.8)
		d.CellFormat(16, 3.2, num(v), "", 0, "C", false, 0, "")
	}
	d.draw(muted)
	d.Line(x0, y0+h, x0+w, y0+h)
	d.SetLineWidth(0.45)
	for _, s := range ss {
		d.draw(s.c)
		if s.dash {
			d.SetDashPattern([]float64{1.2, 0.8}, 0)
		}
		for i := 1; i < len(s.ys) && i < len(xs); i++ {
			d.Line(px(xs[i-1]), py(s.ys[i-1]), px(xs[i]), py(s.ys[i]))
		}
		if len(s.ys) == 1 {
			d.fill(s.c)
			d.Circle(px(xs[0]), py(s.ys[0]), 0.6, "F")
		}
		d.SetDashPattern([]float64{}, 0)
	}
	d.SetLineWidth(0.2)
	// axis labels and legend
	d.SetXY(x0, y0+h+4.2)
	d.font("", 6.5)
	d.color(muted)
	d.CellFormat(40, 3.5, d.t(xLabel), "", 0, "L", false, 0, "")
	lx := x0 + w
	for i := len(ss) - 1; i >= 0; i-- {
		tw := d.GetStringWidth(ss[i].name) + 7
		lx -= tw
		d.fill(ss[i].c)
		d.Rect(lx, y0+h+5.2, 4, 1.4, "F")
		d.SetXY(lx+4.8, y0+h+4.2)
		d.CellFormat(tw-5, 3.5, d.raw(ss[i].name), "", 0, "L", false, 0, "")
	}
	d.SetXY(marginX, y0-3.5)
	d.CellFormat(40, 3, d.t(yLabel), "", 0, "L", false, 0, "")
	d.SetY(y0 + h + 9)
	d.color(ink)
}

// barChart draws groups (x labels) of bars (one per serie).
func (d *doc) barChart(labels []string, ss []serie, h float64, yLabel string) {
	d.need(h + 16)
	x0, y0 := marginX+12, d.GetY()+2
	w := d.pw - 2*marginX - 14
	var maxY float64
	for _, s := range ss {
		for _, y := range s.ys {
			maxY = math.Max(maxY, y)
		}
	}
	maxY = niceMax(maxY)
	py := func(y float64) float64 { return y0 + h - y/maxY*h }
	d.font("", 6.3)
	d.color(muted)
	d.SetLineWidth(0.15)
	for i := 0; i <= 4; i++ {
		v := maxY * float64(i) / 4
		d.draw(line)
		d.Line(x0, py(v), x0+w, py(v))
		d.SetXY(marginX, py(v)-1.6)
		d.CellFormat(11, 3.2, num(v), "", 0, "R", false, 0, "")
	}
	gw := w / float64(max(len(labels), 1))
	bw := math.Min(gw*0.8/float64(max(len(ss), 1)), 9)
	for g, lab := range labels {
		gx := x0 + float64(g)*gw + (gw-bw*float64(len(ss)))/2
		for i, s := range ss {
			if g >= len(s.ys) {
				continue
			}
			d.fill(s.c)
			d.Rect(gx+float64(i)*bw, py(s.ys[g]), bw*0.92, y0+h-py(s.ys[g]), "F")
		}
		d.SetXY(x0+float64(g)*gw, y0+h+0.8)
		d.CellFormat(gw, 3.2, d.raw(fit(lab, gw)), "", 0, "C", false, 0, "")
	}
	d.draw(muted)
	d.Line(x0, y0+h, x0+w, y0+h)
	lx := x0 + w
	d.font("", 6.5)
	for i := len(ss) - 1; i >= 0; i-- {
		tw := d.GetStringWidth(ss[i].name) + 7
		lx -= tw
		d.fill(ss[i].c)
		d.Rect(lx, y0+h+5.2, 4, 1.4, "F")
		d.SetXY(lx+4.8, y0+h+4.2)
		d.CellFormat(tw-5, 3.5, d.raw(ss[i].name), "", 0, "L", false, 0, "")
	}
	d.SetXY(marginX, y0-3.5)
	d.CellFormat(40, 3, d.t(yLabel), "", 0, "L", false, 0, "")
	d.SetY(y0 + h + 9)
	d.color(ink)
}

func (d *doc) charts(det *service.RunDetail) {
	// percentiles per level
	var labels []string
	p := [4][]float64{}
	for _, l := range det.Levels {
		if l.Scenario != "" {
			continue
		}
		labels = append(labels, fmt.Sprintf("%d %s", l.Agents, d.lvlUnit()))
		for i, v := range []int64{l.Stats.P50, l.Stats.P90, l.Stats.P95, l.Stats.P99} {
			p[i] = append(p[i], d.tf(v))
		}
	}
	if len(labels) > 0 {
		d.section("Latency percentiles per level", 62)
		d.barChart(labels, []serie{{name: "p50", c: teal, ys: p[0]}, {name: "p90", c: navy, ys: p[1]}, {name: "p95", c: amber, ys: p[2]},
			{name: "p99", c: red, ys: p[3]}}, 45, d.unit())
	}
	// time series (all scenarios)
	var xs, p50, p95, p99, rps, errs []float64
	var bands []float64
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
		p50 = append(p50, d.tf(s.P50))
		p95 = append(p95, d.tf(s.P95))
		p99 = append(p99, d.tf(s.P99))
		rps = append(rps, float64(s.Count))
		errs = append(errs, float64(s.Errors))
	}
	if len(xs) > 1 {
		d.section("Latency over time", 62)
		d.lineChart(xs, []serie{{name: "p50", c: teal, ys: p50}, {name: "p95", c: navy, ys: p95}, {name: "p99", c: red, ys: p99, dash: true}},
			45, "s", d.unit(), bands)
		d.section("Throughput over time", 62)
		d.lineChart(xs, []serie{{name: T(d.lang, "requests/s"), c: navy, ys: rps}, {name: T(d.lang, "Errors"), c: red, ys: errs}}, 40, "s", "", bands)
	}
	// histogram of the highest level
	var top *service.LevelView
	for i := range det.Levels {
		if det.Levels[i].Scenario == "" {
			top = &det.Levels[i]
		}
	}
	if top != nil && len(top.Stats.Histogram) > 0 {
		var hl []string
		var hv []float64
		for _, b := range top.Stats.Histogram {
			hl = append(hl, "≤"+num(d.tf(b.LE)))
			hv = append(hv, float64(b.Count))
		}
		d.section("Latency distribution", 62)
		d.barChart(hl, []serie{{name: fmt.Sprintf("%d %s (%s)", top.Agents, d.lvlUnit(), d.unit()), c: teal, ys: hv}}, 40, "Count")
	}
}

// criteria is the acceptance section near the top: one line per criterion over every level, in plain words, with
// the limit, the worst value measured, where it happened and the result.
func (d *doc) criteria(det *service.RunDetail) {
	d.section("Acceptance criteria", 26)
	if len(det.Checks) == 0 {
		d.font("I", 8.5)
		d.color(muted)
		d.MultiCell(0, 4.5, d.t("No acceptance criteria were set: the run is not judged."), "", "L", false)
		return
	}
	d.font("", 8)
	d.color(muted)
	d.MultiCell(0, 4.2, d.t("The test passes when every criterion is met at every level of users. The worst level is shown; the table at the end has each level."), "", "L", false)
	d.Ln(1.5)
	type group struct {
		c      engine.Check
		n      int
		failed int
	}
	var order []string
	groups := map[string]*group{}
	for _, c := range det.Checks {
		k := c.Metric + "|" + c.Scenario + "|" + c.Threshold
		g, ok := groups[k]
		if !ok {
			g = &group{c: c}
			groups[k] = g
			order = append(order, k)
		}
		g.n++
		if !c.Passed {
			g.failed++
		}
		// the worst: a failed one first, then the largest value (the smallest for a minimum throughput)
		low := c.Metric == "rps"
		worse := func(a, b engine.Check) bool {
			if a.Passed != b.Passed {
				return !a.Passed
			}
			va, vb := measuredNum(a.Measured), measuredNum(b.Measured)
			if low {
				return va < vb
			}
			return va > vb
		}
		if g.n > 1 && worse(c, g.c) {
			g.c = c
		}
	}
	w := []float64{66, 24, 28, 40, 24}
	head := []string{"Criterion", "Limit", "Worst measured", "Level", "Result"}
	d.font("B", 7.5)
	d.fill(navy)
	d.SetTextColor(255, 255, 255)
	d.draw(navy)
	for i, h := range head {
		d.CellFormat(w[i], 6.5, d.t(h), "1", 0, "C", true, 0, "")
	}
	d.Ln(-1)
	d.draw(line)
	for i, k := range order {
		g := groups[k]
		if i%2 == 1 {
			d.fill(soft)
		} else {
			d.SetFillColor(255, 255, 255)
		}
		name := T(d.lang, criterionName(g.c.Metric))
		if g.c.Scenario != "" {
			name += " · " + g.c.Scenario
		}
		level := fmt.Sprintf("%d %s", g.c.Agents, T(d.lang, "users"))
		if d.rate {
			level = fmt.Sprintf("%d req/s", g.c.Agents)
		}
		if g.n > 1 {
			level += fmt.Sprintf(" (%d %s)", g.n, T(d.lang, "levels"))
		}
		d.font("", 8)
		d.color(ink)
		d.CellFormat(w[0], 6, d.raw(fit(name, w[0])), "1", 0, "L", true, 0, "")
		d.CellFormat(w[1], 6, d.raw(humanVal(g.c.Threshold, d.lang)), "1", 0, "C", true, 0, "")
		d.font("B", 8)
		d.CellFormat(w[2], 6, d.raw(humanVal(g.c.Measured, d.lang)), "1", 0, "C", true, 0, "")
		d.font("", 8)
		d.CellFormat(w[3], 6, d.raw(fit(level, w[3])), "1", 0, "C", true, 0, "")
		res, rc := T(d.lang, "passed"), green
		if g.failed > 0 {
			res, rc = T(d.lang, "failed"), red
		}
		d.font("B", 8)
		d.color(rc)
		d.CellFormat(w[4], 6, d.raw(strings.ToUpper(res)), "1", 0, "C", true, 0, "")
		d.Ln(-1)
	}
	d.color(ink)
}

// criterionName is the plain-language name of a checked metric.
func criterionName(m string) string {
	switch m {
	case "p50":
		return "Typical time (p50), half of the answers"
	case "p90":
		return "Time of 90% of the answers (p90)"
	case "p95":
		return "Time of 95% of the answers (p95)"
	case "p99":
		return "Time of 99% of the answers (p99)"
	case "jitter":
		return "Variation between answers (jitter)"
	case "error_rate":
		return "Share of failed requests"
	case "rps":
		return "Minimum throughput (requests/s)"
	case "dropped":
		return "Dropped requests (rate not reached)"
	}
	return m
}

var numRe = regexp.MustCompile(`-?[0-9]+(?:\.[0-9]+)?`)

func measuredNum(s string) float64 {
	v, _ := strconv.ParseFloat(numRe.FindString(s), 64)
	return v
}

// humanVal turns "≤ 30000.0 ms" into "≤ 30 s" and "14327.8 ms" into "14.3 s" (a comma in Portuguese); other units stay.
func humanVal(s, lang string) string {
	s = strings.TrimSpace(s)
	m := numRe.FindStringIndex(s)
	if m == nil {
		return s
	}
	prefix, unit := strings.TrimSpace(s[:m[0]]), strings.TrimSpace(s[m[1]:])
	v, _ := strconv.ParseFloat(s[m[0]:m[1]], 64)
	out := ""
	switch {
	case unit == "ms" && v >= 1000:
		out = strconv.FormatFloat(v/1000, 'f', -1, 64)
		if f := strconv.FormatFloat(v/1000, 'f', 1, 64); len(out) > len(f) {
			out = f
		}
		out += " s"
	case unit == "ms":
		out = strconv.FormatFloat(v, 'f', 0, 64) + " ms"
	default:
		out = strconv.FormatFloat(v, 'f', -1, 64)
		if f := strconv.FormatFloat(v, 'f', 2, 64); len(out) > len(f) {
			out = f
		}
		if unit != "" {
			if unit == "%" {
				out += "%"
			} else {
				out += " " + unit
			}
		}
	}
	if lang == "pt-BR" {
		out = strings.Replace(out, ".", ",", 1)
	}
	if prefix != "" {
		out = prefix + " " + out
	}
	return out
}

func (d *doc) checks(det *service.RunDetail) {
	if len(det.Checks) == 0 {
		return
	}
	d.section("Acceptance criteria by level", 20)
	var rows [][]string
	for _, c := range det.Checks {
		res := T(d.lang, "passed")
		if !c.Passed {
			res = T(d.lang, "failed")
		}
		rows = append(rows, []string{strconv.Itoa(c.Agents), c.Scenario, T(d.lang, criterionShort(c.Metric)), humanVal(c.Threshold, d.lang), humanVal(c.Measured, d.lang), strings.ToUpper(res)})
	}
	d.table([]string{d.lvl(), "Scenario", "Metric", "Threshold", "Measured", "Result"}, rows, []float64{14, 34, 34, 34, 34, 32}, "RLLCCC")
}

func criterionShort(m string) string {
	switch m {
	case "p50":
		return "Typical time (p50)"
	case "error_rate":
		return "Error rate"
	case "rps":
		return "Minimum throughput"
	case "jitter":
		return "Jitter"
	case "dropped":
		return "Dropped requests"
	}
	return m
}

func (d *doc) outcomes(det *service.RunDetail) {
	// one table per scenario and field: a row per level, a right-aligned column per value, so the counts line up
	type key struct{ scen, field string }
	var keys []key
	byKey := map[key][]service.LevelView{}
	for _, l := range det.Levels {
		if l.Scenario == "" && len(det.Config.Scenarios) > 1 {
			continue
		}
		scen := l.Scenario
		if scen == "" && len(det.Config.Scenarios) == 1 {
			scen = det.Config.Scenarios[0].Name
		}
		for f := range l.Stats.Outcomes {
			k := key{scen, f}
			if _, ok := byKey[k]; !ok {
				keys = append(keys, k)
			}
			byKey[k] = append(byKey[k], l)
		}
	}
	if len(keys) == 0 {
		return
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a].scen != keys[b].scen {
			return keys[a].scen < keys[b].scen
		}
		return keys[a].field < keys[b].field
	})
	d.section("Outcomes", 30)
	const maxCols = 7 // values beyond the most frequent ones are summed in "others"
	width := d.pw - 2*marginX
	for _, k := range keys {
		lv := byKey[k]
		sum := map[string]int64{}
		for _, l := range lv {
			for v, n := range l.Stats.Outcomes[k.field] {
				sum[v] += n
			}
		}
		vals := make([]string, 0, len(sum))
		for v := range sum {
			vals = append(vals, v)
		}
		sort.Slice(vals, func(a, b int) bool {
			if sum[vals[a]] != sum[vals[b]] {
				return sum[vals[a]] > sum[vals[b]]
			}
			return vals[a] < vals[b]
		})
		others := len(vals) > maxCols
		if others {
			vals = vals[:maxCols-1]
		}
		sort.Strings(vals)
		head := append([]string{d.lvl()}, vals...)
		if others {
			head = append(head, T(d.lang, "others"))
		}
		head = append(head, "Total")
		lvW := 20.0
		colW := (width - lvW) / float64(len(head)-1)
		if colW > 30 {
			colW = 30
		}
		widths := []float64{lvW}
		align := "R"
		for range head[1:] {
			widths = append(widths, colW)
			align += "R"
		}
		var rows [][]string
		for _, l := range lv {
			m := l.Stats.Outcomes[k.field]
			var tot, shown int64
			row := []string{strconv.Itoa(l.Agents)}
			for _, v := range vals {
				row = append(row, strconv.FormatInt(m[v], 10))
				shown += m[v]
			}
			for _, n := range m {
				tot += n
			}
			if others {
				row = append(row, strconv.FormatInt(tot-shown, 10))
			}
			rows = append(rows, append(row, strconv.FormatInt(tot, 10)))
		}
		_, ph := d.GetPageSize()
		if d.GetY()+12+float64(len(rows)+1)*5.5 > ph-18 {
			d.AddPage()
		}
		d.Ln(1)
		d.font("B", 8)
		d.color(navy)
		d.CellFormat(0, 5, d.raw(fit(k.scen+" · "+k.field, width)), "", 1, "L", false, 0, "")
		d.color(ink)
		d.table(head, rows, widths, align)
		d.Ln(2)
	}
}

func (d *doc) logs(det *service.RunDetail) {
	if det.LogData == nil {
		if det.Logs != nil && det.Logs.Status != "ok" {
			d.section("Server logs", 12)
			d.font("I", 8)
			d.MultiCell(0, 4.2, d.raw(det.Logs.Connection+": "+det.Logs.Status+" — "+det.Logs.Detail), "", "L", false)
		}
		return
	}
	l := det.LogData
	d.section("Server logs", 70)
	d.font("", 8)
	d.MultiCell(0, 4.2, d.raw(fmt.Sprintf("%s: %d · %s: %d (%d + %d %s) · %s · %s", T(d.lang, "Log documents"), l.Total,
		T(d.lang, "Requests sent"), det.Run.Requests+det.Warmup, det.Run.Requests, det.Warmup, T(d.lang, "in warm-up"), l.Index, l.Query)), "", "L", false)
	if len(l.Buckets) > 1 {
		var xs, n, srv []float64
		t0 := l.Buckets[0].T
		hasSrv := false
		for _, b := range l.Buckets {
			xs = append(xs, float64(b.T-t0)/1000)
			n = append(n, float64(b.Count))
			srv = append(srv, b.SrvMean/1000)
			hasSrv = hasSrv || b.SrvN > 0
		}
		d.Ln(2)
		d.lineChart(xs, []serie{{name: T(d.lang, "Log documents"), c: navy, ys: n}}, 30, "s", "", nil)
		if hasSrv {
			d.lineChart(xs, []serie{{name: T(d.lang, "Server timing") + " (s)", c: teal, ys: srv}}, 30, "s", "s", nil)
		}
	}
	if s := l.Server; s != nil {
		d.section("Server timing", 14)
		d.table([]string{"Count", "mean s", "p50 s", "p95 s", "p99 s", "max s"}, [][]string{{strconv.FormatInt(s.Count, 10), sec(s.Mean),
			sec(s.P50), sec(s.P95), sec(s.P99), sec(s.Max)}}, []float64{30, 30, 30, 30, 30, 32}, "RRRRRR")
	}
	if m := l.Matched; m != nil {
		d.section("Client vs server", 14)
		d.table([]string{"Matched requests", "client p50 s", "client p95 s", "server p50 s", "server p95 s", "Overhead (client − server)"},
			[][]string{{fmt.Sprintf("%d / %d", m.Found, m.Requests), sec(m.ClientP50), sec(m.ClientP95), sec(m.ServerP50), sec(m.ServerP95),
				sec(m.OverheadMean) + " / p95 " + sec(m.OverheadP95)}}, []float64{30, 26, 26, 26, 26, 48}, "RRRRRR")
	}
	if len(l.TopErrors) > 0 {
		d.section("Top errors", 14)
		var rows [][]string
		for _, e := range l.TopErrors {
			rows = append(rows, []string{e.Message, strconv.FormatInt(e.Count, 10)})
		}
		d.table([]string{"Message", "Count"}, rows, []float64{162, 20}, "LR")
	}
}

// sec formats milliseconds as seconds.
func sec(msv float64) string { return strconv.FormatFloat(msv/1000, 'f', 2, 64) }

// ComparePDF writes a comparison of runs.
func ComparePDF(w io.Writer, c *service.Comparison, opt Options) error {
	lang := Lang(opt.Lang)
	f := fpdf.New("L", "mm", "A4", "")
	d := &doc{Fpdf: f, tr: f.UnicodeTranslatorFromDescriptor(""), lang: lang, pw: 297, rate: c.Rate}
	for _, row := range c.Rows {
		for _, st := range row.Stats {
			if st != nil && useSeconds(st.P95) {
				d.secs = true
			}
		}
	}
	f.SetMargins(marginX, 16, marginX)
	f.AddPage()
	d.fill(navy)
	f.Rect(0, 0, 297, 12, "F")
	f.SetXY(marginX, 3)
	d.font("B", 12)
	f.SetTextColor(255, 255, 255)
	f.CellFormat(0, 6, d.raw(strings.Trim(opt.Branding.Company+" · "+map[string]string{"en": "Run comparison", "pt-BR": "Comparação de execuções"}[lang], " ·")), "", 1, "L", false, 0, "")
	f.SetY(18)
	head := []string{d.lvl()}
	widths := []float64{16}
	for _, r := range c.Runs {
		head = append(head, fmt.Sprintf("#%d p50 %s", r.ID, d.unit()), fmt.Sprintf("#%d p95 %s", r.ID, d.unit()), fmt.Sprintf("#%d err", r.ID), "Δp95")
		widths = append(widths, 16, 16, 14, 14)
	}
	var rows [][]string
	for _, row := range c.Rows {
		rec := []string{levelLabel(row)}
		for i, s := range row.Stats {
			if s == nil {
				rec = append(rec, "—", "—", "—", "—")
				continue
			}
			dl := ""
			if row.DeltaP95[i] != nil && i > 0 {
				dl = fmt.Sprintf("%+.1f%%", *row.DeltaP95[i])
			}
			rec = append(rec, d.tv(s.P50), d.tv(s.P95), pct(s.ErrorRate), dl)
		}
		rows = append(rows, rec)
	}
	d.table(head, rows, widths, strings.Repeat("R", len(head)))
	d.Ln(4)
	var labels []string
	for _, row := range c.Rows {
		labels = append(labels, levelLabel(row))
	}
	var ss []serie
	for i, r := range c.Runs {
		s := serie{name: fmt.Sprintf("#%d p95", r.ID), c: series[i%len(series)]}
		for _, row := range c.Rows {
			v := 0.0
			if row.Stats[i] != nil {
				v = d.tf(row.Stats[i].P95)
			}
			s.ys = append(s.ys, v)
		}
		ss = append(ss, s)
	}
	d.barChart(labels, ss, 70, d.unit())
	if err := f.Error(); err != nil {
		return err
	}
	return f.Output(w)
}

// levelLabel names a compared level; a repeated value (spike) gets its occurrence: "20", "100", "20 (2)".
func levelLabel(row service.CompareRow) string {
	if row.Occurrence > 0 {
		return fmt.Sprintf("%d (%d)", row.Agents, row.Occurrence+1)
	}
	return strconv.Itoa(row.Agents)
}
