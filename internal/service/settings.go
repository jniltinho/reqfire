package service

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
)

// RunDefaults prefill the new-run form and fill what a plan or a CLI call leaves out.
type RunDefaults struct {
	Mode           string     `json:"mode"`
	Levels         []int      `json:"levels"`
	Duration       engine.Dur `json:"duration"`
	Requests       int64      `json:"requests"`
	RampUp         engine.Dur `json:"ramp_up"`
	Think          engine.Dur `json:"think"`
	Interval       engine.Dur `json:"interval"`
	Timeout        engine.Dur `json:"timeout"`
	Expect         string     `json:"expect"`
	AbortErrorRate float64    `json:"abort_error_rate"`
	KeepAlive      bool       `json:"keep_alive"`
	LogConnection  string     `json:"log_connection"`
}

// Limits every run is checked against.
type Limits struct {
	MaxAgents         int        `json:"max_agents"`
	MaxDuration       engine.Dur `json:"max_duration"`
	MaxRequests       int64      `json:"max_requests"`
	WorkerConcurrency int        `json:"worker_concurrency"`
}

// Branding of the reports.
type Branding struct {
	Company string `json:"company"`
	Title   string `json:"title"`
	Footer  string `json:"footer"`
	Lang    string `json:"lang"`
	HasLogo bool   `json:"has_logo"`
}

// Retention of the stored data (days; 0 keeps forever).
type Retention struct {
	SamplesDays int `json:"samples_days"`
	RunsDays    int `json:"runs_days"`
	LogsDays    int `json:"logs_days"`
	AuditDays   int `json:"audit_days"`
	MaxSamples  int `json:"max_samples"`
	// ClientHistoryDays keeps the API client's history entries.
	ClientHistoryDays int `json:"client_history_days"`
}

// ClientLimits bound what the API client may send, read and keep open.
type ClientLimits struct {
	ResponseBytes    int64      `json:"response_bytes"`    // response body read (after decompression)
	RequestBytes     int64      `json:"request_bytes"`     // request body, fields and files together
	MaxTimeout       engine.Dur `json:"max_timeout"`       // the longest timeout a request may ask for
	InFlight         int        `json:"in_flight"`         // requests waiting at once, per user
	RunRequests      int        `json:"run_requests"`      // requests in one collection run
	RealtimeDuration engine.Dur `json:"realtime_duration"` // one realtime session
	RealtimeMessages int        `json:"realtime_messages"` // messages of one realtime session, both ways
	RealtimeSessions int        `json:"realtime_sessions"` // open realtime sessions per user
	// AnyHost lets the API client reach any host, not only the authorized targets (load runs still need them).
	// Loopback, link-local and cloud metadata addresses stay refused unless that very address is authorized.
	AnyHost bool `json:"any_host"`
}

// API client limit bounds.
const (
	MaxClientResponseBytes = 50 << 20
	MaxClientRequestBytes  = 100 << 20
	MaxClientTimeout       = 5 * time.Minute
)

// DefaultClientLimits are the API client limits until an administrator changes them.
func DefaultClientLimits() ClientLimits {
	return ClientLimits{ResponseBytes: 5 << 20, RequestBytes: 10 << 20, MaxTimeout: engine.Dur(2 * time.Minute), InFlight: 5,
		RunRequests: 200, RealtimeDuration: engine.Dur(10 * time.Minute), RealtimeMessages: 1000, RealtimeSessions: 3}
}

// Settings is everything the Settings page changes (log connections and targets have their own tables).
type Settings struct {
	AppName     string       `json:"app_name"`
	DefaultLang string       `json:"default_lang"`
	Defaults    RunDefaults  `json:"defaults"`
	Limits      Limits       `json:"limits"`
	Report      Branding     `json:"report"`
	Retention   Retention    `json:"retention"`
	Client      ClientLimits `json:"client"`
}

// DefaultReportTitle is the report title in a language until an administrator names it.
func DefaultReportTitle(lang string) string {
	if lang == "en" {
		return "Load test report"
	}
	return "Relatório de teste de carga"
}

// DefaultSettings are used until an administrator saves the page.
func DefaultSettings() Settings {
	return Settings{
		AppName: "Reqfire", DefaultLang: "en",
		Defaults: RunDefaults{Mode: engine.ModeLoad, Levels: []int{10}, Duration: engine.Dur(60 * time.Second), RampUp: engine.Dur(5 * time.Second),
			Interval: engine.Dur(time.Second), Timeout: engine.Dur(60 * time.Second), Expect: "2xx", AbortErrorRate: 0.5, KeepAlive: true},
		Limits:    Limits{MaxAgents: engine.MaxAgents, MaxDuration: engine.Dur(30 * time.Minute), MaxRequests: 1_000_000, WorkerConcurrency: 1},
		Report:    Branding{Title: DefaultReportTitle("en"), Lang: "en"},
		Retention: Retention{SamplesDays: 30, RunsDays: 365, LogsDays: 90, AuditDays: 365, MaxSamples: 500_000, ClientHistoryDays: 90},
		Client:    DefaultClientLimits(),
	}
}

// Settings returns the current settings (read from the database on every call in the worker, cached in the web
// process and refreshed on save).
func (s *Service) Settings() Settings {
	s.setMu.Lock()
	defer s.setMu.Unlock()
	if s.settings != nil && s.Proc == "web" {
		return *s.settings
	}
	st := DefaultSettings()
	var row model.Setting
	if s.DB.First(&row, "key = ?", "settings").Error == nil {
		_ = json.Unmarshal([]byte(row.Value), &st)
	}
	var logo int64
	s.DB.Model(&model.Setting{}).Where("key = ? AND length(value) > 0", "report.logo").Count(&logo)
	st.Report.HasLogo = logo > 0
	// a title left at a default follows the language of the reports
	if st.Report.Title == "" || st.Report.Title == DefaultReportTitle("en") || st.Report.Title == DefaultReportTitle("pt-BR") {
		st.Report.Title = DefaultReportTitle(st.Report.Lang)
	}
	s.settings = &st
	return st
}

// SaveSettings validates and stores the settings.
func (s *Service) SaveSettings(in Settings) error {
	f := map[string]string{}
	in.AppName = strings.TrimSpace(in.AppName)
	if in.AppName == "" || len(in.AppName) > 60 {
		f["app_name"] = "1 to 60 characters"
	}
	if !oneOf(in.DefaultLang, "en", "pt-BR") {
		f["default_lang"] = "en or pt-BR"
	}
	if !oneOf(in.Report.Lang, "en", "pt-BR") {
		f["report.lang"] = "en or pt-BR"
	}
	l := in.Limits
	if l.MaxAgents < 1 || l.MaxAgents > engine.MaxAgents {
		f["limits.max_agents"] = fmt.Sprintf("1 to %d", engine.MaxAgents)
	}
	if l.MaxDuration.D() < 10*time.Second || l.MaxDuration.D() > 24*time.Hour {
		f["limits.max_duration"] = "10s to 24h"
	}
	if l.MaxRequests < 1 {
		f["limits.max_requests"] = "at least 1"
	}
	if l.WorkerConcurrency < 1 || l.WorkerConcurrency > 8 {
		f["limits.worker_concurrency"] = "1 to 8"
	}
	d := in.Defaults
	if !oneOf(d.Mode, engine.ModeLoad, engine.ModeLatency, engine.ModeRate) {
		f["defaults.mode"] = "load, latency or rate"
	}
	if len(d.Levels) == 0 {
		f["defaults.levels"] = "at least one level"
	}
	for _, x := range d.Levels {
		if d.Mode == engine.ModeRate {
			if x < 1 || x > engine.MaxRate {
				f["defaults.levels"] = fmt.Sprintf("every rate from 1 to %d requests per second", engine.MaxRate)
			}
		} else if x < 1 || x > l.MaxAgents {
			f["defaults.levels"] = "every level from 1 to the maximum agents"
		}
	}
	if _, err := engine.ParseExpect(d.Expect); err != nil {
		f["defaults.expect"] = err.Error()
	}
	if d.AbortErrorRate < 0 || d.AbortErrorRate > 1 {
		f["defaults.abort_error_rate"] = "0 to 1"
	}
	r := in.Retention
	if r.SamplesDays < 0 || r.RunsDays < 0 || r.LogsDays < 0 || r.AuditDays < 0 || r.ClientHistoryDays < 0 {
		f["retention"] = "days cannot be negative"
	}
	if r.MaxSamples < 1000 || r.MaxSamples > 10_000_000 {
		f["retention.max_samples"] = "1 000 to 10 000 000"
	}
	checkClientLimits(in.Client, f)
	if len(f) > 0 {
		return Invalid(f)
	}
	in.Report.HasLogo = false
	b, _ := json.Marshal(in)
	if err := s.DB.Save(&model.Setting{Key: "settings", Value: string(b)}).Error; err != nil {
		return err
	}
	s.setMu.Lock()
	s.settings = nil
	s.setMu.Unlock()
	return nil
}

// Logo returns the report logo (PNG or JPEG) and its MIME type.
func (s *Service) Logo() ([]byte, string) {
	var row model.Setting
	if s.DB.First(&row, "key = ?", "report.logo").Error != nil || row.Value == "" {
		return nil, ""
	}
	mime, data, _ := strings.Cut(row.Value, ";")
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil, ""
	}
	return b, mime
}

// SaveLogo stores a PNG or JPEG of at most 512 KiB; nil removes it.
func (s *Service) SaveLogo(b []byte) error {
	if len(b) == 0 {
		s.DB.Delete(&model.Setting{}, "key = ?", "report.logo")
	} else {
		if len(b) > 512<<10 {
			return Bad("the logo is larger than 512 KiB")
		}
		mime := http.DetectContentType(b)
		if mime != "image/png" && mime != "image/jpeg" {
			return Bad("the logo must be a PNG or JPEG image")
		}
		if err := s.DB.Save(&model.Setting{Key: "report.logo", Value: mime + ";" + base64.StdEncoding.EncodeToString(b)}).Error; err != nil {
			return err
		}
	}
	s.setMu.Lock()
	s.settings = nil
	s.setMu.Unlock()
	return nil
}

func checkClientLimits(c ClientLimits, f map[string]string) {
	if c.ResponseBytes < 64<<10 || c.ResponseBytes > MaxClientResponseBytes {
		f["client.response_bytes"] = "64 KiB to 50 MiB"
	}
	if c.RequestBytes < 64<<10 || c.RequestBytes > MaxClientRequestBytes {
		f["client.request_bytes"] = "64 KiB to 100 MiB"
	}
	if c.MaxTimeout.D() < time.Second || c.MaxTimeout.D() > MaxClientTimeout {
		f["client.max_timeout"] = "1s to 5m"
	}
	if c.InFlight < 1 || c.InFlight > 50 {
		f["client.in_flight"] = "1 to 50"
	}
	if c.RunRequests < 1 || c.RunRequests > 5000 {
		f["client.run_requests"] = "1 to 5000"
	}
	if c.RealtimeDuration.D() < 10*time.Second || c.RealtimeDuration.D() > 24*time.Hour {
		f["client.realtime_duration"] = "10s to 24h"
	}
	if c.RealtimeMessages < 1 || c.RealtimeMessages > 1_000_000 {
		f["client.realtime_messages"] = "1 to 1 000 000"
	}
	if c.RealtimeSessions < 1 || c.RealtimeSessions > 50 {
		f["client.realtime_sessions"] = "1 to 50"
	}
}

// UnmarshalJSON starts from the defaults, so settings written by an older version (or a partial document) keep the
// default of every field they do not name.
func (st *Settings) UnmarshalJSON(b []byte) error {
	type plain Settings
	p := plain(DefaultSettings())
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*st = Settings(p)
	return nil
}
