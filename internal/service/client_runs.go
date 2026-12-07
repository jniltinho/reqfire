package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// A collection run sends the requests of a collection or folder once, one after another. Results stay in memory
// for an hour after the run ends.
const clientRunKeep = time.Hour

// Collection run states.
const (
	RunPending = "pending" // created, its stream not opened yet
	RunGoing   = "running"
	RunStopped = "stopped"
	RunDone    = "done"
)

// RunStep is the result of one request of a run.
type RunStep struct {
	Index      int                       `json:"index"`
	ItemID     uint                      `json:"item_id"`
	Name       string                    `json:"name"`
	Method     string                    `json:"method"`
	URL        string                    `json:"url"` // the URL as typed
	Status     int                       `json:"status"`
	ErrorClass string                    `json:"error_class,omitempty"`
	Error      string                    `json:"error,omitempty"`
	DurationMS float64                   `json:"duration_ms"`
	Checks     []apiclient.CheckResult   `json:"checks"`
	Captures   []apiclient.CaptureResult `json:"captures"`
	Passed     bool                      `json:"passed"`
	Reason     string                    `json:"reason,omitempty"` // why it failed (the first failed check, the error…)
}

// RunView is a run as the API shows it.
type RunView struct {
	ID            string    `json:"id"`
	ItemID        uint      `json:"item_id"`
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	Total         int       `json:"total"`
	Done          int       `json:"done"`
	Passed        int       `json:"passed"`
	Failed        int       `json:"failed"`
	StopOnFailure bool      `json:"stop_on_failure"`
	Steps         []RunStep `json:"steps"`
	Started       time.Time `json:"started"`
	Ended         time.Time `json:"ended,omitzero"`
	Note          string    `json:"note,omitempty"`
}

type clientRun struct {
	mu     sync.Mutex
	owner  string
	in     CollRunInput
	items  []ItemView
	view   RunView
	cancel context.CancelFunc
	ended  time.Time
}

func (r *clientRun) snapshot() RunView {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.view
	v.Steps = append([]RunStep{}, r.view.Steps...)
	return v
}

type runRegistry struct {
	mu   sync.Mutex
	runs map[string]*clientRun
}

func (s *Service) runs() *runRegistry { return &s.cs().runs }

// CollRunInput starts a run of a collection or folder.
type CollRunInput struct {
	ItemID        uint   `json:"item_id"`
	EnvID         uint   `json:"environment_id"`
	SessionID     string `json:"session_id"`
	StopOnFailure bool   `json:"stop_on_failure"`
}

// runRequests lists the requests under an item, depth first, in their order.
func (s *Service) runRequests(id uint) (*model.ClientItem, []ItemView, error) {
	var it model.ClientItem
	if err := s.DB.First(&it, id).Error; err != nil {
		return nil, nil, NotFound("collection or folder")
	}
	if it.Kind != model.ItemCollection && it.Kind != model.ItemFolder {
		return nil, nil, Bad("only a collection or a folder can be run")
	}
	var all []model.ClientItem
	s.DB.Where("collection_id = ?", it.CollectionID).Find(&all)
	children := map[uint][]model.ClientItem{}
	for _, x := range all {
		if x.ParentID != nil {
			children[*x.ParentID] = append(children[*x.ParentID], x)
		}
	}
	var out []ItemView
	var walk func(uint)
	walk = func(p uint) {
		kids := children[p]
		sort.SliceStable(kids, func(i, j int) bool {
			if kids[i].Position != kids[j].Position {
				return kids[i].Position < kids[j].Position
			}
			return kids[i].ID < kids[j].ID
		})
		for i := range kids {
			switch kids[i].Kind {
			case model.ItemFolder:
				walk(kids[i].ID)
			case model.ItemREST, model.ItemGraphQL:
				out = append(out, s.itemView(&kids[i]))
			}
		}
	}
	walk(it.ID)
	return &it, out, nil
}

// ClientRunStart creates a run; it starts sending when its stream opens. A user has at most one run going.
func (s *Service) ClientRunStart(p *Principal, in CollRunInput) (*RunView, error) {
	it, items, err := s.runRequests(in.ItemID)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, Bad(it.Name + " holds no request")
	}
	if max := s.Settings().Client.RunRequests; len(items) > max {
		return nil, Invalid(map[string]string{"item_id": fmt.Sprintf("%d requests: a run sends at most %d (Settings)", len(items), max)})
	}
	owner := Owner(p)
	reg := s.runs()
	reg.mu.Lock()
	defer reg.mu.Unlock()
	now := s.now()
	for id, r := range reg.runs {
		r.mu.Lock()
		st, ended, name, unwinding := r.view.Status, r.ended, r.view.Name, r.cancel != nil
		r.mu.Unlock()
		if !ended.IsZero() && now.Sub(ended) > clientRunKeep {
			delete(reg.runs, id)
			continue
		}
		if r.owner == owner && (st == RunPending || st == RunGoing) {
			return nil, Conflict(fmt.Sprintf("the run of %s (%s) is still going: stop it first", name, id))
		}
		// stopped, but its last request has not unwound yet: no second run overlaps it
		if r.owner == owner && unwinding {
			return nil, Conflict(fmt.Sprintf("the run of %s (%s) is stopping: try again in a moment", name, id))
		}
	}
	r := &clientRun{owner: owner, in: in, items: items, view: RunView{ID: apiclient.NewID(), ItemID: it.ID, Name: it.Name,
		Status: RunPending, Total: len(items), StopOnFailure: in.StopOnFailure, Steps: []RunStep{}, Started: now}}
	reg.runs[r.view.ID] = r
	v := r.snapshot()
	return &v, nil
}

func (s *Service) clientRun(p *Principal, id string) (*clientRun, error) {
	reg := s.runs()
	reg.mu.Lock()
	defer reg.mu.Unlock()
	r, ok := reg.runs[id]
	if !ok || r.owner != Owner(p) {
		return nil, NotFound("run")
	}
	return r, nil
}

// ClientRunGet reads a run (also after its stream closed).
func (s *Service) ClientRunGet(p *Principal, id string) (*RunView, error) {
	r, err := s.clientRun(p, id)
	if err != nil {
		return nil, err
	}
	v := r.snapshot()
	return &v, nil
}

// ClientRunStop stops a run: no further request starts.
func (s *Service) ClientRunStop(p *Principal, id string) (*RunView, error) {
	r, err := s.clientRun(p, id)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	switch r.view.Status {
	case RunPending:
		r.view.Status, r.view.Note, r.ended = RunStopped, "stopped before it started", s.now()
		r.view.Ended = r.ended
	case RunGoing:
		r.view.Status = RunStopped
		if r.cancel != nil {
			r.cancel()
		}
	}
	r.mu.Unlock()
	v := r.snapshot()
	return &v, nil
}

// ClientRunExec sends the run's requests in order, telling each about every result as it is recorded. ctx is the
// stream's: closing the stream stops the run.
func (s *Service) ClientRunExec(ctx context.Context, p *Principal, id string, each func(RunStep)) (*RunView, error) {
	r, err := s.clientRun(p, id)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	r.mu.Lock()
	if r.view.Status != RunPending {
		r.mu.Unlock()
		return nil, Conflict("this run already started")
	}
	r.view.Status, r.cancel = RunGoing, cancel
	r.mu.Unlock()

	stopped := func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.view.Status == RunStopped || ctx.Err() != nil
	}
	for i, it := range r.items {
		if stopped() {
			break
		}
		step := RunStep{Index: i, ItemID: it.ID, Name: it.Name, Checks: []apiclient.CheckResult{}, Captures: []apiclient.CaptureResult{}}
		var d apiclient.Draft
		if it.Request != nil {
			d = *it.Request
		}
		d.Kind = it.Kind
		step.Method, step.URL = d.Method, d.URL
		resp, err := s.ClientSend(ctx, p, SendInput{Request: d, ItemID: it.ID, EnvID: r.in.EnvID, SessionID: r.in.SessionID})
		if ctx.Err() != nil {
			break // stopped while this request was in flight: its result is not recorded
		}
		step.Passed = true
		if err != nil {
			step.Passed, step.Error, step.Reason = false, err.Error(), err.Error()
			if rf, ok := apiclient.AsRefusal(err); ok {
				step.ErrorClass = rf.Class
			}
		} else {
			step.Status, step.ErrorClass, step.Error, step.DurationMS = resp.Status, resp.ErrorClass, resp.Error, resp.Timing.Total
			step.Checks, step.Captures = resp.Checks, resp.Captures
			if step.Checks == nil {
				step.Checks = []apiclient.CheckResult{}
			}
			if step.Captures == nil {
				step.Captures = []apiclient.CaptureResult{}
			}
			if resp.Status == 0 {
				step.Passed, step.Reason = false, resp.Error
			}
			for _, c := range resp.Checks {
				if !c.Passed && step.Passed {
					step.Passed, step.Reason = false, fmt.Sprintf("check %s %s %s %s failed: %s", c.Check.Kind, c.Check.Path, c.Check.Op, c.Check.Value, c.Reason)
				}
			}
			for _, c := range resp.Captures {
				if !c.Found && step.Passed {
					step.Passed, step.Reason = false, "capture "+c.Capture.Var+" found nothing"
				}
			}
		}
		r.mu.Lock()
		r.view.Steps = append(r.view.Steps, step)
		r.view.Done++
		if step.Passed {
			r.view.Passed++
		} else {
			r.view.Failed++
		}
		r.mu.Unlock()
		if each != nil {
			each(step)
		}
		if !step.Passed && r.in.StopOnFailure {
			r.mu.Lock()
			r.view.Status, r.view.Note = RunStopped, "stopped on the first failure: "+step.Name+" ("+step.Reason+")"
			r.mu.Unlock()
			break
		}
	}
	r.mu.Lock()
	if r.view.Status == RunGoing && r.view.Done == r.view.Total {
		r.view.Status = RunDone
	} else if r.view.Status == RunGoing {
		r.view.Status = RunStopped
	}
	if r.view.Status == RunStopped && r.view.Note == "" {
		r.view.Note = fmt.Sprintf("stopped after %d of %d", r.view.Done, r.view.Total)
	}
	r.ended = s.now()
	r.view.Ended = r.ended
	r.cancel = nil
	r.mu.Unlock()
	v := r.snapshot()
	return &v, nil
}
