package cmd

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/client"
	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
	"github.com/jniltinho/reqfire/internal/report"
	"github.com/jniltinho/reqfire/internal/server"
	"github.com/jniltinho/reqfire/internal/service"
)

type runFlags struct {
	scenario, mix, url, method, body, bodyFile, expect, typ, planArg string
	headers                                                          []string
	agents, mode, label, notes, logConn, pdf, csv, lang              string
	pdfKind                                                          string
	duration, rampUp, think, interval, timeout                       time.Duration
	requests                                                         int64
	abortRate                                                        float64
	noKeepAlive, quiet                                               bool
	sloP50, sloP95, sloP99, sloJitter                                time.Duration
	sloErr, sloRPS                                                   float64
	rate, profile, junit                                             string
	maxAgents                                                        int
	sloDropped                                                       int64
	// changed tells whether a flag was given (an explicit 0 differs from an absent flag)
	changed func(string) bool
}

func init() {
	var f runFlags
	c := &cobra.Command{
		Use:   "run",
		Short: "Run a load or latency test and print its results",
		Example: `  reqfire run --scenario auth --agents 10,20,50 --duration 60s --slo-p95 2s
  reqfire run --mix auth:30,search:40,extension:20,orders:10 --agents 20 --requests 2000 --pdf auth.pdf
  reqfire run --url https://api.example.org/health --agents 10 --duration 30s
  reqfire run --scenario search --mode latency --interval 2s --duration 5m --slo-jitter 300ms
  reqfire run --scenario auth --rate 10,50,100 --duration 1m --max-agents 200 --slo-max-dropped 0
  reqfire run --scenario search --profile spike --agents 20
  reqfire run --plan plans/api.json --junit results.xml
  reqfire run --server https://console:8080 --token $REQFIRE_TOKEN --scenario auth --agents 10`,
		RunE: func(cmd *cobra.Command, _ []string) error {
			f.changed = cmd.Flags().Changed
			return runCmd(cmd, &f)
		},
	}
	fl := c.Flags()
	fl.StringVar(&f.scenario, "scenario", "", "stored scenario name")
	fl.StringVar(&f.mix, "mix", "", "weighted scenarios: name:weight,name:weight")
	fl.StringVar(&f.url, "url", "", "ad-hoc request URL (its host must be an authorized target)")
	fl.StringVarP(&f.method, "method", "X", "", "ad-hoc request method (default GET, POST with a body)")
	fl.StringArrayVarP(&f.headers, "header", "H", nil, `ad-hoc request header "Name: value" (repeatable)`)
	fl.StringVar(&f.body, "body", "", "ad-hoc request body")
	fl.StringVar(&f.bodyFile, "body-file", "", "ad-hoc request body read from a file")
	fl.StringVar(&f.expect, "expect", "", "expected status: 2xx, 200, 200-299,404")
	fl.StringVar(&f.typ, "type", "", "ad-hoc request type label")
	fl.StringVar(&f.planArg, "plan", "", "plan: a JSON file or the name of a stored plan")
	fl.StringVarP(&f.agents, "agents", "a", "", "agents per level, e.g. 10,20,30,40,50,100,200,300,400,500")
	fl.StringVar(&f.mode, "mode", "", "load (agents send back to back), latency (one request per interval) or rate (requests per second)")
	fl.StringVar(&f.rate, "rate", "", "requests per second per level, e.g. 10,50,100 (mode rate; not with --agents)")
	fl.IntVar(&f.maxAgents, "max-agents", 0, "mode rate: most agents sending at once (default: the agent limit)")
	fl.StringVar(&f.profile, "profile", "", "test profile: smoke, load, stress, spike or soak; --agents or --rate is its base value")
	fl.StringVar(&f.junit, "junit", "", "write the JUnit XML report to this file (one test suite per run)")
	fl.DurationVarP(&f.duration, "duration", "d", 0, "duration of each level")
	fl.Int64VarP(&f.requests, "requests", "n", 0, "requests per level (instead of a duration)")
	fl.DurationVar(&f.rampUp, "ramp-up", 0, "time to start all agents of a level")
	fl.DurationVar(&f.think, "think", 0, "pause of an agent between requests")
	fl.DurationVar(&f.interval, "interval", 0, "latency mode: time between requests of an agent")
	fl.DurationVar(&f.timeout, "timeout", 0, "timeout of one request")
	fl.Float64Var(&f.abortRate, "abort-error-rate", -1, "stop when the error rate over 10 s exceeds this (0..1; 0 never stops)")
	fl.BoolVar(&f.noKeepAlive, "no-keep-alive", false, "open a new connection for every request")
	fl.DurationVar(&f.sloP50, "slo-p50", 0, "SLO: highest p50")
	fl.DurationVar(&f.sloP95, "slo-p95", 0, "SLO: highest p95")
	fl.DurationVar(&f.sloP99, "slo-p99", 0, "SLO: highest p99")
	fl.DurationVar(&f.sloJitter, "slo-jitter", 0, "SLO: highest jitter")
	fl.Float64Var(&f.sloErr, "slo-error-rate", -1, "SLO: highest error rate (0..1)")
	fl.Float64Var(&f.sloRPS, "slo-min-rps", 0, "SLO: lowest throughput (requests/s)")
	fl.Int64Var(&f.sloDropped, "slo-max-dropped", -1, "SLO, mode rate: most requests dropped per level (0 = none)")
	fl.StringVar(&f.label, "label", "", "label of the run")
	fl.StringVar(&f.notes, "notes", "", "notes of the run")
	fl.StringVar(&f.logConn, "log-connection", "", "log connection to read the server logs of the run from")
	fl.StringVar(&f.pdf, "pdf", "", "write the PDF report to this file")
	fl.StringVar(&f.pdfKind, "pdf-kind", report.KindFull, "PDF report: full (every section) or summary (verdict, criteria, key findings)")
	fl.StringVar(&f.csv, "csv", "", "write the summary CSV to this file")
	fl.StringVar(&f.lang, "lang", "", "report language: pt-BR or en")
	fl.BoolVarP(&f.quiet, "quiet", "q", false, "no progress lines")
	root.AddCommand(c)
}

func parseLevels(flag, v string, maxN int, what string) ([]int, error) {
	if v == "" {
		return nil, nil
	}
	var out []int
	for _, p := range strings.Split(v, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 || n > maxN {
			return nil, fmt.Errorf("--%s: %q is not %s from 1 to %d", flag, p, what, maxN)
		}
		out = append(out, n)
	}
	return out, nil
}

func (f *runFlags) isSet(name string) bool { return f.changed != nil && f.changed(name) }

func (f *runFlags) input() (service.RunInput, error) {
	in := service.RunInput{Scenario: f.scenario, Notes: f.notes}
	if !report.ValidKind(f.pdfKind) {
		return in, fmt.Errorf("--pdf-kind must be full or summary")
	}
	if f.rate != "" && f.agents != "" {
		return in, fmt.Errorf("--rate and --agents exclude each other: --rate sets requests per second, --agents simultaneous users")
	}
	mode := f.mode
	var levels []int
	var err error
	if f.rate != "" {
		if mode != "" && mode != engine.ModeRate {
			return in, fmt.Errorf("--rate needs --mode rate (got %s)", mode)
		}
		mode = engine.ModeRate
		levels, err = parseLevels("rate", f.rate, engine.MaxRate, "a rate in requests per second")
	} else {
		levels, err = parseLevels("agents", f.agents, engine.MaxAgents, "a number of agents")
	}
	if err != nil {
		return in, err
	}
	in.Settings = plan.Settings{Mode: mode, Levels: levels, Duration: engine.Dur(f.duration), Requests: f.requests,
		Think: engine.Dur(f.think), Interval: engine.Dur(f.interval), Timeout: engine.Dur(f.timeout),
		LogConnection: f.logConn, Label: f.label, MaxAgents: f.maxAgents}
	if f.isSet("ramp-up") {
		ramp := engine.Dur(f.rampUp)
		in.RampUp = &ramp
	}
	if f.profile != "" {
		if f.planArg != "" {
			return in, fmt.Errorf("--profile does not apply to a plan: a plan sets its own levels")
		}
		if len(levels) > 1 {
			return in, fmt.Errorf("--profile takes one base value in --agents or --rate, not a list")
		}
		base := 0
		if len(levels) == 1 {
			base = levels[0]
		}
		ps, err := plan.ExpandProfile(f.profile, base, mode, 0)
		if err != nil {
			return in, err
		}
		in.Levels = ps.Levels
		if !f.isSet("duration") && !f.isSet("requests") {
			in.Duration = ps.Duration
		}
		if !f.isSet("ramp-up") {
			in.RampUp = ps.RampUp
		}
	}
	if f.abortRate >= 0 {
		in.AbortErrorRate = &f.abortRate
	}
	if f.noKeepAlive {
		ka := false
		in.KeepAlive = &ka
	}
	slo := &engine.Thresholds{P50: engine.Dur(f.sloP50), P95: engine.Dur(f.sloP95), P99: engine.Dur(f.sloP99), Jitter: engine.Dur(f.sloJitter), MinRPS: f.sloRPS}
	if f.sloErr >= 0 {
		slo.ErrorRate = &f.sloErr
	}
	if f.isSet("slo-max-dropped") {
		if f.sloDropped < 0 {
			return in, fmt.Errorf("--slo-max-dropped must be 0 or more")
		}
		slo.MaxDropped = &f.sloDropped
	}
	if !slo.Empty() {
		in.SLO = slo
	}
	if f.mix != "" {
		for _, p := range strings.Split(f.mix, ",") {
			name, w, ok := strings.Cut(strings.TrimSpace(p), ":")
			n, err := strconv.Atoi(w)
			if !ok || err != nil || n < 1 {
				return in, fmt.Errorf("--mix: %q must be name:weight", p)
			}
			in.Scenarios = append(in.Scenarios, plan.Weighted{Scenario: name, Weight: n})
		}
	}
	if f.url != "" {
		body := f.body
		if f.bodyFile != "" {
			b, err := os.ReadFile(f.bodyFile)
			if err != nil {
				return in, err
			}
			body = string(b)
		}
		r := &engine.Request{Name: "adhoc", Type: f.typ, Method: strings.ToUpper(f.method), URL: f.url, Expect: f.expect}
		if r.Method == "" {
			r.Method = http.MethodGet
			if body != "" {
				r.Method = http.MethodPost
			}
		}
		if u, err := urlHost(f.url); err == nil {
			r.Name = u
		}
		for _, h := range f.headers {
			k, v, ok := strings.Cut(h, ":")
			if !ok {
				return in, fmt.Errorf("--header %q must be \"Name: value\"", h)
			}
			r.Headers = append(r.Headers, engine.Header{Name: strings.TrimSpace(k), Value: strings.TrimSpace(v)})
		}
		if body != "" {
			r.Variants = []engine.Variant{{Name: "v1", Body: body}}
			hasCT := false
			for _, h := range r.Headers {
				hasCT = hasCT || strings.EqualFold(h.Name, "Content-Type")
			}
			if !hasCT {
				r.Headers = append(r.Headers, engine.Header{Name: "Content-Type", Value: "application/json"})
			}
		}
		in.Request = r
	}
	n := 0
	for _, set := range []bool{f.scenario != "", f.mix != "", f.url != "", f.planArg != ""} {
		if set {
			n++
		}
	}
	if n != 1 {
		return in, fmt.Errorf("give exactly one of --scenario, --mix, --url or --plan")
	}
	return in, nil
}

func runCmd(cmd *cobra.Command, f *runFlags) error {
	in, err := f.input()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if c := remote(); c != nil {
		return runRemote(ctx, c, f, in)
	}
	s, _, err := open("cli")
	if err != nil {
		return err
	}
	p := cliPrincipal()
	var runs []model.Run
	if f.planArg != "" {
		doc := ""
		if b, err := os.ReadFile(f.planArg); err == nil {
			doc = string(b)
		} else if row, err2 := s.PlanByName(f.planArg); err2 == nil {
			doc = row.Document
		} else {
			return fmt.Errorf("--plan %s: neither a readable file nor a stored plan", f.planArg)
		}
		_, runs, err = s.StartPlanDoc(p, "cli", doc, f.notes)
	} else {
		var r *model.Run
		r, err = s.StartRun(p, "cli", in)
		if r != nil {
			runs = append(runs, *r)
		}
	}
	if err != nil {
		return err
	}
	failed := false
	var details []*service.RunDetail
	for _, r := range runs {
		if ctx.Err() != nil {
			// interrupted: the runs not started yet are cancelled, and still reported
			_, _ = s.CancelRun(r.ID)
			if d, err := s.Run(r.ID); err == nil {
				details = append(details, d)
			}
			failed = true
			continue
		}
		d, err := runLocal(ctx, s, r.ID, f.quiet)
		if err != nil {
			return err
		}
		details = append(details, d)
		printDetail(d)
		if err := writeReports(f, d, s); err != nil {
			return err
		}
		failed = failed || d.Run.Verdict == model.VerdictFailed || d.Run.Status != model.StatusDone
	}
	if err := writeJUnit(f.junit, details); err != nil {
		return err
	}
	if failed {
		return exitCode{2, "the test did not pass (failed SLO, aborted or cancelled)"}
	}
	return nil
}

// runLocal executes a queued run in this process, printing one line per second of progress.
func runLocal(ctx context.Context, s *service.Service, id uint, quiet bool) (*service.RunDetail, error) {
	done := make(chan error, 1)
	go func() { done <- s.ExecuteRun(context.Background(), id) }()
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	last := -1
	for {
		select {
		case err := <-done:
			if err != nil {
				return nil, err
			}
			return s.Run(id)
		case <-ctx.Done():
			fmt.Fprintln(os.Stderr, "stopping the run…")
			_, _ = s.CancelRun(id)
			ctx = context.Background()
		case <-t.C:
			if quiet {
				continue
			}
			l, err := s.LiveRun(id, last)
			if err == nil {
				last = progress(l, last)
			}
		}
	}
}

func progress(l *service.Live, last int) int {
	var n, e, dropped int64
	var p95, sec, agents int
	for _, x := range l.Seconds {
		if x.Scenario != "" {
			continue
		}
		n += x.Count
		e += x.Errors
		dropped += x.Dropped
		p95, sec, agents = int(x.P95), x.Second, x.Agents
	}
	if len(l.Seconds) > 0 {
		if l.Run.Mode == engine.ModeRate {
			fmt.Fprintf(os.Stderr, "  t=%3ds  rate=%-4d/s  req=%-5d err=%-4d dropped=%-4d p95=%s\n", sec, agents, n, e, dropped, report.Ms(int64(p95)))
		} else {
			fmt.Fprintf(os.Stderr, "  t=%3ds  agents=%-3d  req=%-5d err=%-4d p95=%s\n", sec, agents, n, e, report.Ms(int64(p95)))
		}
		return sec
	}
	return last
}

func printDetail(d *service.RunDetail) {
	if jsonOut {
		_ = printJSON(d)
		return
	}
	r := d.Run
	fmt.Printf("\nrun #%d  %s  status=%s  verdict=%s", r.ID, r.EntryName, r.Status, r.Verdict)
	if r.Reason != "" {
		fmt.Printf("  (%s)", r.Reason)
	}
	fmt.Println()
	rate := d.Config.Mode == engine.ModeRate
	var rows [][]string
	for _, l := range d.Levels {
		st := l.Stats
		name := l.Scenario
		if name == "" {
			name = "all"
		}
		row := []string{strconv.Itoa(l.Agents), name, strconv.FormatInt(st.Requests, 10), fmt.Sprintf("%.2f%%", st.ErrorRate*100),
			fmt.Sprintf("%.1f", st.RPS), report.Ms(st.P50), report.Ms(st.P90), report.Ms(st.P95), report.Ms(st.P99), report.Ms(st.Max), report.Ms(st.Jitter)}
		if rate {
			dropped, peak := "", ""
			if l.Scenario == "" {
				dropped, peak = strconv.FormatInt(st.Dropped, 10), strconv.Itoa(st.PeakAgents)
			}
			row = append(row, dropped, peak)
		}
		rows = append(rows, row)
	}
	head := []string{"AGENTS", "SCENARIO", "REQ", "ERR", "RPS", "P50ms", "P90ms", "P95ms", "P99ms", "MAXms", "JITTERms"}
	unit := "agents"
	if rate {
		head[0], unit = "RATE/s", "req/s"
		head = append(head, "DROPPED", "PEAK_AGENTS")
	}
	table(head, rows)
	for _, c := range d.Checks {
		mark := "PASS"
		if !c.Passed {
			mark = "FAIL"
		}
		fmt.Printf("  %s  %d %s %s %s: %s (limit %s)\n", mark, c.Agents, unit, c.Scenario, c.Metric, c.Measured, c.Threshold)
	}
	for _, w := range d.Warnings {
		fmt.Println("  warning:", w)
	}
	if d.LogData != nil && d.LogData.Server != nil {
		fmt.Printf("  server logs: %d documents, server p50 %.1fs p95 %.1fs\n", d.LogData.Total, d.LogData.Server.P50/1000, d.LogData.Server.P95/1000)
	}
}

func writeReports(f *runFlags, d *service.RunDetail, s *service.Service) error {
	if f.pdf != "" {
		st := s.Settings()
		lang := f.lang
		if lang == "" {
			lang = st.Report.Lang
		}
		logo, mime := s.Logo()
		out, err := os.Create(f.pdf)
		if err != nil {
			return err
		}
		err = report.PDF(out, d, report.Options{Kind: f.pdfKind, Version: server.Version, Lang: lang, Branding: st.Report, AppName: st.AppName, Logo: logo, LogoType: strings.TrimPrefix(mime, "image/")})
		out.Close()
		if err != nil {
			return err
		}
		fmt.Println("  pdf:", f.pdf)
	}
	if f.csv != "" {
		out, err := os.Create(f.csv)
		if err != nil {
			return err
		}
		defer out.Close()
		if err := report.SummaryCSV(out, d); err != nil {
			return err
		}
		fmt.Println("  csv:", f.csv)
	}
	return nil
}

// writeJUnit writes the JUnit XML of every run of the invocation (nothing when no file was asked for).
func writeJUnit(path string, details []*service.RunDetail) error {
	if path == "" {
		return nil
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := report.JUnit(out, details); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	fmt.Println("  junit:", path)
	return nil
}

func runRemote(ctx context.Context, c *client.Client, f *runFlags, in service.RunInput) error {
	if in.Request != nil {
		return fmt.Errorf("--url runs locally only; on a console, register a scenario")
	}
	var ids []uint
	if f.planArg != "" {
		var plans []model.Plan
		if err := c.Do("GET", "/plans", nil, &plans); err != nil {
			return err
		}
		var pid uint
		for _, p := range plans {
			if p.Name == f.planArg {
				pid = p.ID
			}
		}
		if pid == 0 {
			return fmt.Errorf("the console has no plan named %s", f.planArg)
		}
		var res struct{ Runs []model.Run }
		if err := c.Do("POST", fmt.Sprintf("/plans/%d/run", pid), map[string]string{"notes": f.notes}, &res); err != nil {
			return err
		}
		for _, r := range res.Runs {
			ids = append(ids, r.ID)
		}
	} else {
		var r model.Run
		if err := c.Do("POST", "/runs", in, &r); err != nil {
			return err
		}
		ids = append(ids, r.ID)
	}
	failed := false
	var details []*service.RunDetail
	stopping := false // after Ctrl-C every run of the invocation is cancelled, and still reported
	for _, id := range ids {
		fmt.Fprintf(os.Stderr, "run #%d queued on %s\n", id, c.Base)
		last := -1
		cancelled := false
		cancel := func() {
			if !cancelled {
				_ = c.Do("POST", fmt.Sprintf("/runs/%d/cancel", id), nil, nil)
				cancelled = true
			}
		}
		if stopping {
			cancel()
		}
		for {
			select {
			case <-ctx.Done():
				fmt.Fprintln(os.Stderr, "cancelling the run…")
				stopping = true
				cancel()
				ctx = context.Background()
			case <-time.After(2 * time.Second):
			}
			var l service.Live
			if err := c.Do("GET", fmt.Sprintf("/runs/%d/live?after=%d", id, last), nil, &l); err != nil {
				return err
			}
			if !f.quiet {
				last = progress(&l, last)
			}
			if l.Run.Status != model.StatusQueued && l.Run.Status != model.StatusRunning {
				break
			}
		}
		var d service.RunDetail
		if err := c.Do("GET", fmt.Sprintf("/runs/%d", id), nil, &d); err != nil {
			return err
		}
		details = append(details, &d)
		printDetail(&d)
		if f.pdf != "" {
			q := "?kind=" + f.pdfKind
			if f.lang != "" {
				q += "&lang=" + f.lang
			}
			b, err := c.Raw("GET", fmt.Sprintf("/runs/%d/report.pdf%s", id, q), nil)
			if err != nil {
				return err
			}
			if err := os.WriteFile(f.pdf, b, 0o644); err != nil {
				return err
			}
		}
		if f.csv != "" {
			b, err := c.Raw("GET", fmt.Sprintf("/runs/%d/report.csv", id), nil)
			if err != nil {
				return err
			}
			if err := os.WriteFile(f.csv, b, 0o644); err != nil {
				return err
			}
		}
		failed = failed || d.Run.Verdict == model.VerdictFailed || d.Run.Status != model.StatusDone
	}
	if err := writeJUnit(f.junit, details); err != nil {
		return err
	}
	if failed {
		return exitCode{2, "the test did not pass (failed SLO, aborted or cancelled)"}
	}
	return nil
}
