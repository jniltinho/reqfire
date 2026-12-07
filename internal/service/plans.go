package service

import (
	"encoding/json"
	"strings"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/plan"
)

// Plans lists the plans.
func (s *Service) Plans() []model.Plan {
	var out []model.Plan
	s.DB.Order("name").Find(&out)
	return out
}

// PlanByName reads one plan.
func (s *Service) PlanByName(name string) (*model.Plan, error) {
	var p model.Plan
	if err := s.DB.First(&p, "name = ?", name).Error; err != nil {
		return nil, NotFound("plan " + name)
	}
	return &p, nil
}

// PlanError is a plan refused with every error and its path.
type PlanError struct {
	*Error
	Fields plan.Errors
}

// ValidatePlan parses a document and checks that the scenarios and log connections it names exist.
func (s *Service) ValidatePlan(doc string) (*plan.Plan, plan.Errors) {
	p, errs := plan.Parse([]byte(doc))
	if errs != nil {
		return nil, errs
	}
	scenarioOK := func(name string) bool {
		var n int64
		s.DB.Model(&model.Scenario{}).Where("name = ?", name).Count(&n)
		return n > 0
	}
	connOK := func(name string) bool {
		var n int64
		s.DB.Model(&model.LogConnection{}).Where("name = ?", name).Count(&n)
		return n > 0
	}
	if c := p.Defaults.LogConnection; c != "" && !connOK(c) {
		errs = append(errs, plan.FieldError{Path: "$.defaults.logConnection", Message: "no log connection named " + c})
	}
	for i, e := range p.Entries {
		for j, name := range e.ScenarioNames() {
			if !scenarioOK(name) {
				path := "$.entries[" + itoa(i) + "].scenario"
				if len(e.Scenarios) > 0 {
					path = "$.entries[" + itoa(i) + "].scenarios[" + itoa(j) + "].scenario"
				}
				errs = append(errs, plan.FieldError{Path: path, Message: "no scenario named " + name})
			}
		}
		if c := e.LogConnection; c != "" && !connOK(c) {
			errs = append(errs, plan.FieldError{Path: "$.entries[" + itoa(i) + "].logConnection", Message: "no log connection named " + c})
		}
		eff := p.Effective(e)
		if eff.MaxAgents > s.Settings().Limits.MaxAgents {
			errs = append(errs, plan.FieldError{Path: "$.entries[" + itoa(i) + "].maxAgents", Message: "above the maximum agents of Settings"})
		}
		for _, l := range eff.Levels {
			if eff.Mode != engine.ModeRate && l > s.Settings().Limits.MaxAgents {
				errs = append(errs, plan.FieldError{Path: "$.entries[" + itoa(i) + "].levels", Message: "above the maximum agents of Settings"})
				break
			}
		}
	}
	if errs != nil {
		return nil, errs
	}
	return p, nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func planInvalid(errs plan.Errors) *Error {
	f := map[string]string{}
	for _, e := range errs {
		if f[e.Path] == "" {
			f[e.Path] = e.Message
		} else {
			f[e.Path] += "; " + e.Message
		}
	}
	return &Error{Status: 422, Title: "Invalid plan", Detail: errs.Error(), Errors: f}
}

// SavePlan creates (id 0) or replaces a plan; its version goes up on every change.
func (s *Service) SavePlan(id uint, doc string) (*model.Plan, error) {
	p, errs := s.ValidatePlan(doc)
	if errs != nil {
		return nil, planInvalid(errs)
	}
	var row model.Plan
	if id != 0 {
		if err := s.DB.First(&row, id).Error; err != nil {
			return nil, NotFound("plan")
		}
	} else if s.DB.First(&row, "name = ?", p.Name).Error == nil {
		return nil, Invalid(map[string]string{"$.name": "a plan with this name exists"})
	}
	pretty, _ := json.MarshalIndent(json.RawMessage(doc), "", "  ")
	row.Name, row.Description, row.Document = p.Name, p.Description, string(pretty)
	row.Version++
	if err := s.DB.Save(&row).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"$.name": "a plan with this name exists"})
		}
		return nil, err
	}
	return &row, nil
}

// DeletePlan removes a plan.
func (s *Service) DeletePlan(id uint) (*model.Plan, error) {
	var p model.Plan
	if err := s.DB.First(&p, id).Error; err != nil {
		return nil, NotFound("plan")
	}
	return &p, s.DB.Delete(&p).Error
}

// StartPlan queues one run per entry, grouped under one plan execution.
func (s *Service) StartPlan(pr *Principal, origin, name string, notes string) (string, []model.Run, error) {
	row, err := s.PlanByName(name)
	if err != nil {
		return "", nil, err
	}
	return s.StartPlanDoc(pr, origin, row.Document, notes)
}

// StartPlanDoc runs a plan document (stored or given by the CLI).
func (s *Service) StartPlanDoc(pr *Principal, origin, doc, notes string) (string, []model.Run, error) {
	p, errs := s.ValidatePlan(doc)
	if errs != nil {
		return "", nil, planInvalid(errs)
	}
	group := newGroup()
	var runs []model.Run
	// every entry is prepared before any is queued, so a bad entry queues nothing
	var inputs []RunInput
	for _, e := range p.Entries {
		in := RunInput{Scenario: e.Scenario, Scenarios: e.Scenarios, Inline: e.Request, Settings: p.Effective(e), Notes: notes,
			Group: group, PlanName: p.Name, EntryName: e.Name}
		if _, _, err := s.prepare(origin, in); err != nil {
			return "", nil, &Error{Status: 422, Title: "Invalid plan", Detail: "entry " + e.Name + ": " + err.Error()}
		}
		inputs = append(inputs, in)
	}
	for _, in := range inputs {
		r, err := s.StartRun(pr, origin, in)
		if err != nil {
			return group, runs, err
		}
		runs = append(runs, *r)
	}
	return group, runs, nil
}

// Bundle is the settings, scenarios, plans, connections and targets of an installation, without secret values.
type Bundle struct {
	Kind        string            `json:"kind"`
	Settings    Settings          `json:"settings"`
	Targets     []string          `json:"targets"`
	Connections []ConnInput       `json:"connections"`
	Scenarios   []ScenarioExport  `json:"scenarios"`
	Plans       []json.RawMessage `json:"plans"`
}

// Export writes the whole configuration.
func (s *Service) Export() Bundle {
	b := Bundle{Kind: "github.com/jniltinho/reqfire/export", Settings: s.Settings()}
	for _, t := range s.Targets() {
		b.Targets = append(b.Targets, t.Host)
	}
	for _, c := range s.Connections() {
		b.Connections = append(b.Connections, ConnInput{Name: c.Name, Kind: c.Kind, BaseURL: c.BaseURL, AuthType: c.AuthType,
			Username: c.Username, Index: c.Index, TimeField: c.TimeField, LevelField: c.LevelField, MessageField: c.MessageField,
			ServiceField: c.ServiceField, DurationField: c.DurationField, DurationUnit: c.DurationUnit, IDField: c.IDField,
			BaseQuery: c.BaseQuery, MarginSec: c.MarginSec, Enabled: c.Enabled})
	}
	var scs []model.Scenario
	s.DB.Order("name").Find(&scs)
	for i := range scs {
		b.Scenarios = append(b.Scenarios, s.ExportScenario(&scs[i]))
	}
	for _, p := range s.Plans() {
		b.Plans = append(b.Plans, json.RawMessage(p.Document))
	}
	return b
}

// Import recreates an exported configuration; it returns the secrets to fill in.
func (s *Service) Import(p *Principal, b Bundle) ([]string, error) {
	if b.Kind != "github.com/jniltinho/reqfire/export" {
		return nil, Bad("not a reqfire export")
	}
	var missing []string
	if err := s.SaveSettings(b.Settings); err != nil {
		return nil, err
	}
	for _, h := range b.Targets {
		if _, err := s.AuthorizeTarget(p, h, "imported", true); err != nil {
			if se, ok := err.(*Error); !ok || se.Status != 409 {
				return nil, err
			}
		}
	}
	for _, c := range b.Connections {
		var ex model.LogConnection
		id := uint(0)
		if s.DB.First(&ex, "name = ?", c.Name).Error == nil {
			id = ex.ID
		}
		auth := c.AuthType
		if id == 0 && auth != "none" {
			c.AuthType = "none"
			missing = append(missing, "log connection "+c.Name+": "+auth+" credentials")
		}
		if _, err := s.SaveConnection(id, c); err != nil {
			return nil, err
		}
	}
	for _, e := range b.Scenarios {
		_, m, err := s.ImportScenarioExport(e)
		if err != nil {
			return nil, err
		}
		missing = append(missing, m...)
	}
	for _, raw := range b.Plans {
		var head struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(raw, &head)
		id := uint(0)
		if ex, err := s.PlanByName(head.Name); err == nil {
			id = ex.ID
		}
		if _, err := s.SavePlan(id, string(raw)); err != nil {
			return nil, err
		}
	}
	return missing, nil
}

var _ = strings.TrimSpace
