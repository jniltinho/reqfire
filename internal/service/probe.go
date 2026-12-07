package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/probe"
)

// ProbeInput measures a stored scenario (Scenario) or an ad-hoc request (URL…).
type ProbeInput struct {
	Scenario  string          `json:"scenario"`
	Variant   string          `json:"variant"`
	Count     int             `json:"count"`
	Method    string          `json:"method"`
	URL       string          `json:"url"`
	Headers   []engine.Header `json:"headers"`
	Body      string          `json:"body"`
	TimeoutMS int             `json:"timeout_ms"`
	// Prepared repeats a request prepared in the API client (its owner is set by the server, never by the body).
	Prepared string `json:"prepared"`
	Owner    string `json:"-"`
	// Principal is who probes (each repetition of a prepared request is audited as an API client attempt)
	Principal *Principal `json:"-"`

	auditTarget string // set by ProbeRequest for a prepared request: its sanitized destination
}

// Probe sends one request (or up to 50 in a row) and says where the time went.
func (s *Service) Probe(ctx context.Context, in ProbeInput) (*probe.Result, error) {
	r, err := s.ProbeRequest(&in)
	if err != nil {
		return nil, err
	}
	return s.ProbeRun(ctx, r, in, nil)
}

// ProbeRun sends a checked probe, telling each about every repetition as it ends. A request prepared in the API
// client goes through the API client's destination policy and each repetition is audited like a send.
func (s *Service) ProbeRun(ctx context.Context, r *engine.Request, in ProbeInput, each probe.Progress) (*probe.Result, error) {
	var tr *http.Transport
	if in.Prepared != "" {
		tr = s.ClientPolicy().Transport()
		inner := each
		each = func(i int, o probe.One) {
			s.AuditClient(in.Principal, "client.probe", r.Method, in.auditTarget, o.Status, o.ErrClass)
			if inner != nil {
				inner(i, o)
			}
		}
	}
	check := s.TargetCheck()
	if in.Prepared != "" {
		check = s.ClientPolicy().HostCheck
	}
	res, err := probe.RunWith(ctx, r, in.Count, check, each, tr)
	if err != nil {
		return nil, Bad(err.Error())
	}
	return res, nil
}

// ProbeRequest checks a probe and builds its request (in.Count is brought into range): nothing is sent yet.
func (s *Service) ProbeRequest(in *ProbeInput) (*engine.Request, error) {
	if in.Count < 1 {
		in.Count = 1
	}
	if in.Count > probe.MaxCount {
		return nil, Invalid(map[string]string{"count": "at most 50"})
	}
	var r *engine.Request
	if in.Prepared != "" {
		pr, target, err := s.probeFromPrepared(in.Owner, in.Prepared)
		if err != nil {
			return nil, err
		}
		r, in.auditTarget = pr, target
	} else if in.Scenario != "" {
		sc, err := s.ScenarioByName(in.Scenario)
		if err != nil {
			return nil, err
		}
		r, _ = s.Resolve(sc)
		if in.Variant != "" {
			var keep []engine.Variant
			for _, v := range r.Variants {
				if v.Name == in.Variant {
					keep = append(keep, v)
				}
			}
			if len(keep) == 0 {
				return nil, NotFound("body " + in.Variant)
			}
			r.Variants = keep
		}
	} else {
		r = &engine.Request{Name: "probe", Method: strings.ToUpper(in.Method), URL: strings.TrimSpace(in.URL), Headers: in.Headers}
		if r.Method == "" {
			r.Method = "GET"
		}
		if in.Body != "" {
			r.Variants = []engine.Variant{{Name: "v1", Body: in.Body}}
		}
		if in.TimeoutMS > 0 {
			r.Timeout = time.Duration(in.TimeoutMS) * time.Millisecond
		}
	}
	if r.Timeout == 0 {
		r.Timeout = s.Settings().Defaults.Timeout.D()
	}
	// the same checks the run makes, host authorization included, so a stream never opens for a refused probe
	check := s.TargetCheck()
	if in.Prepared != "" {
		check = s.ClientPolicy().HostCheck // checked again by the API client's rule, any-host setting included
	}
	cfg := engine.Config{Levels: []int{1}, Requests: 1, Scenarios: []*engine.Request{r}, Check: check}
	if err := cfg.Validate(); err != nil {
		var se *Error
		if errors.As(err, &se) {
			return nil, se
		}
		return nil, Bad(err.Error())
	}
	return r, nil
}

// Dashboard is the home page.
type Dashboard struct {
	Running   []model.Run    `json:"running"`
	Queued    int64          `json:"queued"`
	Recent    []model.Run    `json:"recent"`
	Counts    map[string]int `json:"counts"`
	Worker    bool           `json:"worker"`
	WorkerErr string         `json:"worker_error,omitempty"`
	Conns     []ConnState    `json:"connections"`
}

// ConnState is a log connection's last known state.
type ConnState struct {
	Name      string     `json:"name"`
	State     string     `json:"state"`
	CheckedAt *time.Time `json:"checked_at"`
}

// Dashboard collects the home page.
func (s *Service) Dashboard() Dashboard {
	d := Dashboard{Running: []model.Run{}, Recent: []model.Run{}, Counts: map[string]int{}}
	s.DB.Where("status = ?", model.StatusRunning).Order("id").Find(&d.Running)
	s.DB.Model(&model.Run{}).Where("status = ?", model.StatusQueued).Count(&d.Queued)
	s.DB.Order("id DESC").Limit(10).Find(&d.Recent)
	for _, t := range []struct {
		k string
		m any
	}{{"scenarios", &model.Scenario{}}, {"plans", &model.Plan{}}, {"runs", &model.Run{}}, {"targets", &model.Target{}}} {
		var n int64
		s.DB.Model(t.m).Count(&n)
		d.Counts[t.k] = int(n)
	}
	if s.Queue != nil {
		ok, err := s.Queue.WorkerAlive()
		d.Worker = ok
		if err != nil {
			d.WorkerErr = err.Error()
		}
	}
	for _, c := range s.Connections() {
		d.Conns = append(d.Conns, ConnState{Name: c.Name, State: c.State, CheckedAt: c.CheckedAt})
	}
	return d
}
