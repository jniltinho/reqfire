package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jniltinho/reqfire/internal/importer"
	"github.com/jniltinho/reqfire/internal/logs"
)

// SeedOptions tune what Seed registers.
type SeedOptions struct {
	// LoginConn, LoginUser and LoginPassword switch that cookie connection to a username/password sign-in
	// (the console renews its session by itself).
	LoginConn, LoginUser, LoginPassword string
}

// SeedReport says what was registered.
type SeedReport struct {
	Scenarios   []string `json:"scenarios"`
	Variants    []string `json:"variants"`
	Connections []string `json:"connections"`
	Targets     []string `json:"targets"`
	Plans       []string `json:"plans"`
	Warnings    []string `json:"warnings"`
}

// Seed registers the request files and cookie exports of a directory (base/): one scenario per request, log
// connections, authorized targets and a plan with every scenario. Secrets are sealed.
func (s *Service) Seed(p *Principal, dir string, opt SeedOptions) (*SeedReport, error) {
	rep := &SeedReport{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var requestFiles [][]byte
	hosts := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if cs, err := importer.ParseCookies(b); err == nil {
			name, err := s.seedConnection(cs, b, opt)
			if err != nil {
				rep.Warnings = append(rep.Warnings, e.Name()+": "+err.Error())
				continue
			}
			// a log console is read, never loaded: its host is not an authorized target
			rep.Connections = append(rep.Connections, name)
			continue
		}
		if len(importer.ParseRequests(b)) > 0 {
			requestFiles = append(requestFiles, b)
			continue
		}
		rep.Warnings = append(rep.Warnings, e.Name()+": neither a request file nor a cookie export, skipped")
	}
	logConn := ""
	if c, err := s.ConnectionByName(opt.LoginConn); err == nil {
		logConn = c.Name
	} else if len(rep.Connections) > 0 {
		logConn = rep.Connections[0]
	}
	for _, b := range requestFiles {
		for _, blk := range importer.ParseRequests(b) {
			if u, err := url.Parse(blk.URL); err == nil {
				hosts[strings.ToLower(u.Hostname())] = true
			}
		}
		res, err := s.ImportRequests(b, logConn)
		if err != nil {
			return nil, err
		}
		rep.Scenarios = append(rep.Scenarios, res.Created...)
		rep.Variants = append(rep.Variants, res.Variants...)
		for _, e := range res.Errors {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("request at line %d: %s", e.Line, e.Error))
		}
	}
	for h := range hosts {
		if h == "" {
			continue
		}
		if _, err := s.AuthorizeTarget(p, h, "seeded from base/", true); err == nil {
			rep.Targets = append(rep.Targets, h)
		}
	}
	sort.Strings(rep.Targets)
	if logConn != "" {
		st := s.Settings()
		st.Defaults.LogConnection = logConn
		if err := s.SaveSettings(st); err != nil {
			return nil, err
		}
	}
	if name, err := s.seedPlan(rep.Scenarios, logConn); err == nil && name != "" {
		rep.Plans = append(rep.Plans, name)
	} else if err != nil {
		rep.Warnings = append(rep.Warnings, "plan: "+err.Error())
	}
	return rep, nil
}

func (s *Service) seedConnection(cs []importer.Cookie, raw []byte, opt SeedOptions) (string, error) {
	domain := importer.Domain(cs)
	if domain == "" {
		return "", fmt.Errorf("no domain")
	}
	name := strings.Split(domain, ".")[0]
	base := "https://" + domain + "/_dashboards"
	in := ConnInput{Name: name, Kind: logs.KindOpenSearch, BaseURL: base, AuthType: logs.AuthCookie, Secret: string(raw),
		Index: "logs-*", TimeField: "@timestamp", LevelField: "level", MessageField: "message", MarginSec: 30, Enabled: true}
	if opt.LoginConn == name && opt.LoginUser != "" && opt.LoginPassword != "" {
		in.AuthType, in.Username, in.Secret = logs.AuthLogin, opt.LoginUser, opt.LoginPassword
	}
	id := uint(0)
	if c, err := s.ConnectionByName(name); err == nil {
		id = c.ID
	}
	if _, err := s.SaveConnection(id, in); err != nil {
		return "", err
	}
	return name, nil
}

// seedPlan registers the "seed" plan: every seeded scenario alone, with the same levels.
func (s *Service) seedPlan(scenarios []string, logConn string) (string, error) {
	if len(scenarios) == 0 {
		return "", nil
	}
	// low levels: the seeded hosts may be shared services
	defaults := map[string]any{"levels": []int{1, 2, 5}, "duration": "30s", "rampUp": "5s", "abortErrorRate": 0.5}
	if logConn != "" {
		defaults["logConnection"] = logConn
	}
	var entries []map[string]any
	for _, name := range scenarios {
		entries = append(entries, map[string]any{"name": name, "scenario": name})
	}
	doc := map[string]any{"name": "seed", "description": "Every seeded scenario, one at a time", "version": 1,
		"defaults": defaults, "entries": entries}
	b, _ := json.Marshal(doc)
	id := uint(0)
	if p, err := s.PlanByName("seed"); err == nil {
		id = p.ID
	}
	if _, err := s.SavePlan(id, string(b)); err != nil {
		return "", err
	}
	return "seed", nil
}
