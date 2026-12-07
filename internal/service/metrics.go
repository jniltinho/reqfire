package service

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/model"
)

// terminal statuses: a run that ended, whatever the outcome.
var terminal = []string{model.StatusDone, model.StatusFailed, model.StatusAborted, model.StatusCancelled, model.StatusInterrupted}

// maxLastEntries bounds the last-result series: the most recently ended (plan, entry) pairs.
const maxLastEntries = 200

// Metrics writes the Prometheus text exposition (version 0.0.4): run counts, live gauges of running runs and the
// last result of each plan entry. Labels hold only ids, plan and entry names, modes and statuses.
func (s *Service) Metrics(ctx context.Context, w io.Writer) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	db := s.DB.WithContext(ctx)

	var counts []struct {
		Status string
		N      int64
	}
	if err := db.Model(&model.Run{}).Select("status, COUNT(*) AS n").Group("status").Scan(&counts).Error; err != nil {
		return err
	}
	sort.Slice(counts, func(i, j int) bool { return counts[i].Status < counts[j].Status })
	gauge(w, "reqfire_runs", "Runs by status.")
	for _, c := range counts {
		sample(w, "reqfire_runs", lbl("status", c.Status), float64(c.N))
	}

	// live: the latest complete second of each running run (the newest row may still be partial)
	var running []model.Run
	if err := db.Where("status = ?", model.StatusRunning).Order("id").Find(&running).Error; err != nil {
		return err
	}
	type live struct {
		run model.Run
		sec model.RunSecond
	}
	var lives []live
	for _, r := range running {
		var rows []model.RunSecond
		db.Where("run_id = ? AND scenario = ''", r.ID).Order("second DESC").Limit(2).Find(&rows)
		if len(rows) == 2 {
			lives = append(lives, live{r, rows[1]})
		}
	}
	liveSeries := []struct {
		name, help string
		v          func(x model.RunSecond) float64
	}{
		{"reqfire_live_rps", "Requests completed in the latest complete second of a running run.", func(x model.RunSecond) float64 { return float64(x.Count) }},
		{"reqfire_live_errors_per_second", "Failed requests in the latest complete second.", func(x model.RunSecond) float64 { return float64(x.Errors) }},
		{"reqfire_live_p95_seconds", "p95 latency of the latest complete second, in seconds.", func(x model.RunSecond) float64 { return float64(x.P95) / 1e6 }},
		{"reqfire_live_dropped_per_second", "Rate mode: requests dropped in the latest complete second.", func(x model.RunSecond) float64 { return float64(x.Dropped) }},
		{"reqfire_live_level", "Current level: agents, or requests per second in mode rate.", func(x model.RunSecond) float64 { return float64(x.Agents) }},
	}
	for _, m := range liveSeries {
		gauge(w, m.name, m.help)
		for _, l := range lives {
			sample(w, m.name, lbl("run", strconv.FormatUint(uint64(l.run.ID), 10), "plan", l.run.PlanName, "entry", l.run.EntryName,
				"mode", l.run.Mode), m.v(l.sec))
		}
	}

	// last result of each (plan, entry): the terminal run that ended last
	var last []model.Run
	sub := db.Model(&model.Run{}).Select("plan_name, entry_name, MAX(ended_at) AS m").
		Where("status IN ? AND ended_at IS NOT NULL", terminal).Group("plan_name, entry_name").Order("m DESC").Limit(maxLastEntries)
	if err := db.Table("runs AS r").Select("r.*").
		Joins("JOIN (?) AS x ON r.plan_name = x.plan_name AND r.entry_name = x.entry_name AND r.ended_at = x.m", sub).
		Where("r.status IN ?", terminal).Order("r.ended_at DESC, r.id DESC").Find(&last).Error; err != nil {
		return err
	}
	seen := map[[2]string]bool{}
	type lastRow struct {
		plan, entry string
		r           model.Run
	}
	var rows []lastRow
	for _, r := range last {
		k := [2]string{r.PlanName, r.EntryName}
		if seen[k] {
			continue // same end time: the newest id only
		}
		seen[k] = true
		rows = append(rows, lastRow{r.PlanName, r.EntryName, r})
	}
	// labels are cut to 64 characters: names equal after the cut are told apart by the run id
	shown := map[[2]string]bool{}
	for i := range rows {
		k := [2]string{cut(rows[i].plan), cut(rows[i].entry)}
		if shown[k] {
			suffix := "~" + strconv.FormatUint(uint64(rows[i].r.ID), 10)
			r := []rune(cut(rows[i].entry))
			rows[i].entry = string(r[:min(len(r), 64-len(suffix))]) + suffix
		}
		shown[k] = true
	}
	lastSeries := []struct {
		name, help string
		v          func(r model.Run) (float64, bool)
	}{
		{"reqfire_last_p95_seconds", "Last finished run of an entry: p95 of its worst level, in seconds.", func(r model.Run) (float64, bool) { return float64(r.P95US) / 1e6, true }},
		{"reqfire_last_rps", "Last finished run of an entry: throughput of its fastest level, requests per second.", func(r model.Run) (float64, bool) { return r.RPS, true }},
		{"reqfire_last_error_rate", "Last finished run of an entry: failed requests over all requests (0..1).", func(r model.Run) (float64, bool) {
			if r.Requests == 0 {
				return 0, true
			}
			return float64(r.Errors) / float64(r.Requests), true
		}},
		{"reqfire_last_passed", "Last finished run of an entry: 1 passed, 0 failed (absent when not evaluated).", func(r model.Run) (float64, bool) {
			switch r.Verdict {
			case model.VerdictPassed:
				return 1, true
			case model.VerdictFailed:
				return 0, true
			}
			return 0, false
		}},
		{"reqfire_last_ended_timestamp_seconds", "Last finished run of an entry: when it ended (Unix time).", func(r model.Run) (float64, bool) {
			return float64(r.EndedAt.Unix()), true
		}},
	}
	for _, m := range lastSeries {
		gauge(w, m.name, m.help)
		for _, x := range rows {
			if v, ok := m.v(x.r); ok {
				sample(w, m.name, lbl("plan", x.plan, "entry", x.entry, "mode", x.r.Mode, "status", x.r.Status), v)
			}
		}
	}
	return ctx.Err()
}

func gauge(w io.Writer, name, help string) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n", name, help, name)
}

func sample(w io.Writer, name, labels string, v float64) {
	fmt.Fprintf(w, "%s{%s} %s\n", name, labels, strconv.FormatFloat(v, 'g', -1, 64))
}

// lbl writes name="value" pairs, values cut to 64 characters and escaped for the exposition format.
func lbl(kv ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(kv); i += 2 {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(kv[i])
		b.WriteString(`="`)
		b.WriteString(escapeLabel(cut(kv[i+1])))
		b.WriteByte('"')
	}
	return b.String()
}

func cut(s string) string {
	r := []rune(s)
	if len(r) > 64 {
		return string(r[:64])
	}
	return s
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

func escapeLabel(s string) string { return labelEscaper.Replace(s) }
