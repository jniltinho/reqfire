// Package plan reads JSON test plans: several entries (one scenario or a weighted mix), each with its own test
// settings over shared defaults. Validation reports every error with its JSON path.
package plan

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
)

//go:embed plan.schema.json
var Schema []byte

// Settings of an entry; nil/zero fields take the defaults.
type Settings struct {
	Mode           string             `json:"mode,omitempty"`
	Levels         []int              `json:"levels,omitempty"`
	Duration       engine.Dur         `json:"duration,omitempty"`
	Requests       int64              `json:"requests,omitempty"`
	RampUp         *engine.Dur        `json:"rampUp,omitempty"` // nil = the default; "0s" = no ramp-up
	Think          engine.Dur         `json:"think,omitempty"`
	Interval       engine.Dur         `json:"interval,omitempty"`
	Timeout        engine.Dur         `json:"timeout,omitempty"`
	AbortErrorRate *float64           `json:"abortErrorRate,omitempty"`
	KeepAlive      *bool              `json:"keepAlive,omitempty"`
	MaxAgents      int                `json:"maxAgents,omitempty"` // rate mode: agent pool cap
	SLO            *engine.Thresholds `json:"slo,omitempty"`
	LogConnection  string             `json:"logConnection,omitempty"`
	LogQuery       string             `json:"logQuery,omitempty"`
	Label          string             `json:"label,omitempty"`
}

// Weighted is one scenario of a mix.
type Weighted struct {
	Scenario string `json:"scenario"`
	Weight   int    `json:"weight"`
}

// Inline is a request written in the plan itself (secrets only as ${env:NAME}).
type Inline struct {
	Name    string            `json:"name"`
	Type    string            `json:"type,omitempty"`
	Method  string            `json:"method,omitempty"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    json.RawMessage   `json:"body,omitempty"`
	Expect  string            `json:"expect,omitempty"`
}

// Entry is one run of the plan.
type Entry struct {
	Name      string     `json:"name,omitempty"`
	Scenario  string     `json:"scenario,omitempty"`
	Scenarios []Weighted `json:"scenarios,omitempty"`
	Request   *Inline    `json:"request,omitempty"`
	Settings
}

// Plan is the document.
type Plan struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Version     int      `json:"version,omitempty"`
	Defaults    Settings `json:"defaults,omitempty"`
	Entries     []Entry  `json:"entries"`
}

// FieldError is one validation error.
type FieldError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// Errors is a list of validation errors.
type Errors []FieldError

func (e Errors) Error() string {
	parts := make([]string, len(e))
	for i, f := range e {
		parts[i] = f.Path + ": " + f.Message
	}
	return strings.Join(parts, "; ")
}

var settingsKeys = map[string]string{"mode": "string", "levels": "array", "duration": "duration", "requests": "number",
	"rampUp": "duration", "think": "duration", "interval": "duration", "timeout": "duration", "abortErrorRate": "number",
	"keepAlive": "bool", "maxAgents": "number", "slo": "object", "logConnection": "string", "logQuery": "string", "label": "string"}
var sloKeys = map[string]string{"p50": "duration", "p95": "duration", "p99": "duration", "jitter": "duration",
	"errorRate": "number", "minRps": "number", "maxDropped": "number", "byScenario": "object"}
var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,63}$`)

// Parse validates a document and decodes it. Unknown keys, wrong types and out-of-range values are all reported.
func Parse(doc []byte) (*Plan, Errors) {
	var raw any
	if err := json.Unmarshal(doc, &raw); err != nil {
		return nil, Errors{{"$", "not valid JSON: " + err.Error()}}
	}
	var errs Errors
	add := func(p, m string) { errs = append(errs, FieldError{p, m}) }
	top, ok := raw.(map[string]any)
	if !ok {
		return nil, Errors{{"$", "a plan is a JSON object"}}
	}
	for k := range top {
		switch k {
		case "name", "description", "version", "defaults", "entries", "$schema":
		default:
			add("$."+k, "unknown key")
		}
	}
	if s, _ := top["name"].(string); !nameRe.MatchString(s) {
		add("$.name", "a name of 1 to 64 letters, digits, space, dot, dash or underscore is required")
	}
	if d, ok := top["defaults"]; ok {
		checkSettings("$.defaults", d, add)
	}
	es, ok := top["entries"].([]any)
	if !ok || len(es) == 0 {
		add("$.entries", "at least one entry is required")
	}
	for i, e := range es {
		p := fmt.Sprintf("$.entries[%d]", i)
		m, ok := e.(map[string]any)
		if !ok {
			add(p, "an entry is an object")
			continue
		}
		rest := map[string]any{}
		n := 0
		for k, v := range m {
			switch k {
			case "name":
				if _, ok := v.(string); !ok {
					add(p+".name", "must be text")
				}
			case "scenario":
				n++
				if s, ok := v.(string); !ok || s == "" {
					add(p+".scenario", "must be a scenario name")
				}
			case "scenarios":
				n++
				checkMix(p+".scenarios", v, add)
			case "request":
				n++
				checkInline(p+".request", v, add)
			default:
				rest[k] = v
			}
		}
		if n != 1 {
			add(p, "give exactly one of scenario, scenarios or request")
		}
		checkSettings(p, rest, add)
	}
	checkLevels(top, es, add)
	if len(errs) > 0 {
		sort.SliceStable(errs, func(i, j int) bool { return errs[i].Path < errs[j].Path })
		return nil, errs
	}
	var pl Plan
	if err := json.Unmarshal(doc, &pl); err != nil {
		return nil, Errors{{"$", err.Error()}}
	}
	for i := range pl.Entries {
		if pl.Entries[i].Name == "" {
			pl.Entries[i].Name = pl.Entries[i].label()
		}
	}
	return &pl, nil
}

// checkLevels applies the mode to the levels of each entry over the defaults: above MaxAgents is only a rate. An
// entry without a mode (here and in the defaults) is checked as agents: validation never depends on the server.
func checkLevels(top map[string]any, es []any, add func(string, string)) {
	defs, _ := top["defaults"].(map[string]any)
	for i, x := range es {
		e, ok := x.(map[string]any)
		if !ok {
			continue
		}
		mode, ok := e["mode"].(string)
		if !ok && defs != nil {
			mode, _ = defs["mode"].(string)
		}
		if mode == engine.ModeRate {
			continue
		}
		p := fmt.Sprintf("$.entries[%d]", i)
		levels, ok := e["levels"].([]any)
		if !ok && defs != nil {
			p = "$.defaults"
			levels, _ = defs["levels"].([]any)
		}
		for j, l := range levels {
			if n, ok := l.(float64); ok && n > engine.MaxAgents && n <= engine.MaxRate {
				add(fmt.Sprintf("%s.levels[%d]", p, j), fmt.Sprintf("agents must be from 1 to %d; levels above %d need mode rate (entry %d)",
					engine.MaxAgents, engine.MaxAgents, i))
			}
		}
	}
}

func (e Entry) label() string {
	switch {
	case e.Scenario != "":
		return e.Scenario
	case e.Request != nil:
		return e.Request.Name
	default:
		names := make([]string, len(e.Scenarios))
		for i, w := range e.Scenarios {
			names[i] = w.Scenario
		}
		return "mix " + strings.Join(names, "+")
	}
}

func typeOK(kind string, v any) bool {
	switch kind {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "bool":
		_, ok := v.(bool)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "duration":
		switch x := v.(type) {
		case float64:
			return x >= 0
		case string:
			if x == "" {
				return true
			}
			d, err := time.ParseDuration(x)
			return err == nil && d >= 0
		}
	}
	return false
}

func checkSettings(p string, v any, add func(string, string)) {
	m, ok := v.(map[string]any)
	if !ok {
		add(p, "must be an object")
		return
	}
	for k, x := range m {
		kind, known := settingsKeys[k]
		if !known {
			add(p+"."+k, "unknown key")
			continue
		}
		if !typeOK(kind, x) {
			add(p+"."+k, "must be a "+map[string]string{"duration": "duration such as \"30s\""}[kind]+kindName(kind))
			continue
		}
		switch k {
		case "mode":
			if s := x.(string); s != engine.ModeLoad && s != engine.ModeLatency && s != engine.ModeRate {
				add(p+".mode", `must be "load", "latency" or "rate"`)
			}
		case "levels":
			l := x.([]any)
			if len(l) == 0 {
				add(p+".levels", "at least one level")
			}
			for i, a := range l {
				n, ok := a.(float64)
				if !ok || n != float64(int(n)) || n < 1 || n > engine.MaxRate {
					add(fmt.Sprintf("%s.levels[%d]", p, i), fmt.Sprintf("a whole number from 1 to %d (agents up to %d; requests per second up to %d in mode rate)",
						engine.MaxRate, engine.MaxAgents, engine.MaxRate))
				}
			}
		case "requests":
			if n := x.(float64); n < 1 || n != float64(int64(n)) {
				add(p+".requests", "must be a whole number of at least 1")
			}
		case "maxAgents":
			if n := x.(float64); n < 1 || n > engine.MaxAgents || n != float64(int(n)) {
				add(p+".maxAgents", fmt.Sprintf("a whole number from 1 to %d", engine.MaxAgents))
			}
		case "abortErrorRate":
			if n := x.(float64); n < 0 || n > 1 {
				add(p+".abortErrorRate", "a fraction from 0 to 1 (0.5 = 50%)")
			}
		case "slo":
			checkSLO(p+".slo", x.(map[string]any), add, true)
		}
	}
}

func kindName(k string) string {
	switch k {
	case "duration":
		return ""
	case "bool":
		return "true/false"
	}
	return k
}

func checkSLO(p string, m map[string]any, add func(string, string), top bool) {
	for k, x := range m {
		kind, ok := sloKeys[k]
		if !ok || (!top && (k == "byScenario" || k == "maxDropped")) {
			add(p+"."+k, "unknown key")
			continue
		}
		if !typeOK(kind, x) {
			add(p+"."+k, "must be a "+kindName(kind)+map[string]string{"duration": "duration such as \"800ms\""}[kind])
			continue
		}
		if k == "maxDropped" {
			if n := x.(float64); n < 0 || n != float64(int64(n)) {
				add(p+".maxDropped", "a whole number of at least 0")
			}
		}
		if k == "errorRate" {
			if n := x.(float64); n < 0 || n > 1 {
				add(p+".errorRate", "a fraction from 0 to 1 (0.01 = 1%)")
			}
		}
		if k == "byScenario" {
			for name, o := range x.(map[string]any) {
				om, ok := o.(map[string]any)
				if !ok {
					add(p+".byScenario."+name, "must be an object")
					continue
				}
				checkSLO(p+".byScenario."+name, om, add, false)
			}
		}
	}
}

func checkMix(p string, v any, add func(string, string)) {
	l, ok := v.([]any)
	if !ok || len(l) == 0 {
		add(p, "a list of {scenario, weight}")
		return
	}
	for i, x := range l {
		q := fmt.Sprintf("%s[%d]", p, i)
		m, ok := x.(map[string]any)
		if !ok {
			add(q, "must be {scenario, weight}")
			continue
		}
		for k := range m {
			if k != "scenario" && k != "weight" {
				add(q+"."+k, "unknown key")
			}
		}
		if s, ok := m["scenario"].(string); !ok || s == "" {
			add(q+".scenario", "a scenario name is required")
		}
		if w, ok := m["weight"].(float64); !ok || w < 1 || w != float64(int(w)) {
			add(q+".weight", "a whole number of at least 1")
		}
	}
}

func checkInline(p string, v any, add func(string, string)) {
	m, ok := v.(map[string]any)
	if !ok {
		add(p, "must be an object")
		return
	}
	for k, x := range m {
		switch k {
		case "name", "type", "method", "url", "expect":
			if _, ok := x.(string); !ok {
				add(p+"."+k, "must be text")
			}
		case "headers":
			h, ok := x.(map[string]any)
			if !ok {
				add(p+".headers", "an object of name: value")
			}
			for hk, hv := range h {
				if _, ok := hv.(string); !ok {
					add(p+".headers."+hk, "must be text")
				}
			}
		case "body":
		default:
			add(p+"."+k, "unknown key")
		}
	}
	if s, _ := m["name"].(string); s == "" {
		add(p+".name", "required")
	}
	if s, _ := m["url"].(string); !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		add(p+".url", "an http(s) URL is required")
	}
}

// Effective merges the defaults under the entry.
func (pl *Plan) Effective(e Entry) Settings {
	d, s := pl.Defaults, e.Settings
	if s.Mode == "" {
		s.Mode = d.Mode
	}
	if len(s.Levels) == 0 {
		s.Levels = d.Levels
	}
	if s.Duration == 0 {
		s.Duration = d.Duration
	}
	if s.Requests == 0 {
		s.Requests = d.Requests
	}
	if s.RampUp == nil {
		s.RampUp = d.RampUp
	}
	if s.Think == 0 {
		s.Think = d.Think
	}
	if s.Interval == 0 {
		s.Interval = d.Interval
	}
	if s.Timeout == 0 {
		s.Timeout = d.Timeout
	}
	if s.AbortErrorRate == nil {
		s.AbortErrorRate = d.AbortErrorRate
	}
	if s.KeepAlive == nil {
		s.KeepAlive = d.KeepAlive
	}
	if s.MaxAgents == 0 {
		s.MaxAgents = d.MaxAgents
	}
	if s.SLO == nil {
		s.SLO = d.SLO
	}
	if s.LogConnection == "" {
		s.LogConnection = d.LogConnection
	}
	if s.LogQuery == "" {
		s.LogQuery = d.LogQuery
	}
	if s.Label == "" {
		s.Label = d.Label
	}
	return s
}

// ScenarioNames lists every saved scenario an entry refers to.
func (e Entry) ScenarioNames() []string {
	if e.Scenario != "" {
		return []string{e.Scenario}
	}
	out := make([]string, 0, len(e.Scenarios))
	for _, w := range e.Scenarios {
		out = append(out, w.Scenario)
	}
	return out
}

var envRe = regexp.MustCompile(`\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}`)

// ResolveEnv replaces ${env:NAME} with the environment variable (CLI only); a missing variable is an error.
func ResolveEnv(s string) (string, error) {
	var missing []string
	out := envRe.ReplaceAllStringFunc(s, func(m string) string {
		name := envRe.FindStringSubmatch(m)[1]
		v, ok := os.LookupEnv(name)
		if !ok {
			missing = append(missing, name)
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("environment variable %s is not set", strings.Join(missing, ", "))
	}
	return out, nil
}
