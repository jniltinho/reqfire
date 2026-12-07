package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// clientState is the API client's live state of this process: prepared requests, requests in flight, open cookie
// sessions.
type clientState struct {
	once     sync.Once
	store    *apiclient.Store
	mu       sync.Mutex
	inFlight map[string]int
	jars     map[string]*apiclient.Jar
	runs     runRegistry
	rt       realtimeRegistry
}

func (s *Service) cs() *clientState {
	s.client.once.Do(func() {
		s.client.store = apiclient.NewStore()
		s.client.inFlight = map[string]int{}
		s.client.jars = map[string]*apiclient.Jar{}
		s.client.runs.runs = map[string]*clientRun{}
	})
	return &s.client
}

// Owner names who an API client history entry or cookie session belongs to: a console or token user, or the local
// command line's OS user.
func Owner(p *Principal) string {
	if p == nil {
		return ""
	}
	if p.UserID > 0 {
		return fmt.Sprintf("u:%d", p.UserID)
	}
	return p.Username
}

// ClientPolicy is where API client traffic may go now.
func (s *Service) ClientPolicy() apiclient.Policy {
	var hosts []string
	for _, t := range s.Targets() {
		hosts = append(hosts, t.Host)
	}
	return apiclient.Policy{Targets: hosts, AnyHost: s.Settings().Client.AnyHost, TLS: s.ClientTLS}
}

// ClientLimits are the per-request limits from the settings.
func (s *Service) clientLimits() apiclient.Limits {
	st := s.Settings()
	return apiclient.Limits{RequestBytes: st.Client.RequestBytes, ResponseBytes: st.Client.ResponseBytes,
		MaxTimeoutMS: int(st.Client.MaxTimeout.D() / time.Millisecond), DefaultMS: int(st.Defaults.Timeout.D() / time.Millisecond)}
}

// SendInput is a request to prepare or send from the API client.
type SendInput struct {
	Request    apiclient.Draft `json:"request"`
	ItemID     uint            `json:"item_id"`        // the saved request the tab came from: its stored parts
	ParentID   *uint           `json:"parent_id"`      // inherit from this folder or collection (when not saved yet)
	ScenarioID uint            `json:"scenario_id"`    // a tab opened from a scenario
	EnvID      uint            `json:"environment_id"` // the active environment (0: none)
	SessionID  string          `json:"session_id"`     // the tab's cookie session ("" when off)
	PreparedID string          `json:"prepared_id"`    // send this previewed request unchanged
}

// source assembles what a request is prepared from.
func (s *Service) source(in *SendInput) (*apiclient.Source, error) {
	src := &apiclient.Source{Draft: in.Request}
	parent := in.ParentID
	if in.ItemID != 0 {
		var it model.ClientItem
		if err := s.DB.First(&it, in.ItemID).Error; err != nil {
			return nil, NotFound("saved request")
		}
		if it.Kind != model.ItemREST && it.Kind != model.ItemGraphQL {
			return nil, Bad("not a request")
		}
		src.Saved = s.openSlots(&it, "the request "+it.Name)
		parent = it.ParentID
	}
	if in.ScenarioID != 0 {
		saved, err := s.scenarioSlots(in.ScenarioID)
		if err != nil {
			return nil, err
		}
		src.Saved = saved
	}
	src.Chain = s.itemChain(parent)
	g := s.EnsureGlobalEnv()
	src.Global = s.envVars(g.ID)
	if in.EnvID != 0 && in.EnvID != g.ID {
		var e model.ClientEnvironment
		if err := s.DB.First(&e, in.EnvID).Error; err != nil {
			return nil, NotFound("environment")
		}
		src.Env, src.EnvName = s.envVars(e.ID), e.Name
	}
	return src, nil
}

// refusalError turns a refusal into the API's answer.
func refusalError(err error) error {
	r, ok := apiclient.AsRefusal(err)
	if !ok {
		return err
	}
	switch r.Class {
	case apiclient.RefusedHost, apiclient.RefusedAddr, apiclient.RefusedSecret:
		return Forbidden(r.Detail)
	case apiclient.RefusedLimit:
		return &Error{Status: 413, Title: "Too large", Detail: r.Detail}
	}
	return Bad(r.Detail)
}

// PrepareResult is a previewed request: nothing was sent.
type PrepareResult struct {
	ID         string         `json:"id"`
	View       apiclient.View `json:"view"`
	Unresolved []string       `json:"unresolved"`
	Warnings   []string       `json:"warnings"`
}

func (s *Service) jarFor(owner, session string) *apiclient.Jar {
	if session == "" {
		return nil
	}
	c := s.cs()
	key := owner + "|" + session
	// a session unused for longer than its lifetime is gone, even when this process still holds it
	var row model.ClientCookieSession
	if s.DB.First(&row, "id = ?", jarKey(key)).Error == nil && s.now().Sub(row.LastUsed) > CookieSessionTTL {
		s.DB.Delete(&row)
		c.mu.Lock()
		delete(c.jars, key)
		c.mu.Unlock()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if j, ok := c.jars[key]; ok {
		return j
	}
	j := apiclient.NewJar(s.loadJar(key, owner))
	c.jars[key] = j
	return j
}

// ClientPrepare prepares a request and keeps it for 60 seconds: it is neither sent, audited as a send, nor written to
// the history.
func (s *Service) ClientPrepare(p *Principal, in SendInput) (*PrepareResult, error) {
	src, err := s.source(&in)
	if err != nil {
		return nil, err
	}
	prep, err := apiclient.Prepare(src, s.clientLimits(), s.ClientPolicy())
	if err != nil {
		return nil, refusalError(err)
	}
	if j := s.jarFor(Owner(p), in.SessionID); j != nil && len(j.Cookies(prep.URL)) > 0 {
		prep.View.Headers = append(prep.View.Headers, apiclient.KV{Name: "Cookie", Value: apiclient.Mask})
	}
	// the prepared request owns its whole send: cookies, captures and history follow what was previewed
	prep.Session, prep.EnvID, prep.Kind = in.SessionID, in.EnvID, in.Request.Kind
	if prep.Kind == "" {
		prep.Kind = model.ItemREST
	}
	id := s.cs().store.Put(Owner(p), prep, src)
	return &PrepareResult{ID: id, View: prep.View, Unresolved: nz(prep.Unresolved), Warnings: nz(prep.Warnings)}, nil
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (s *Service) acquire(owner string) bool {
	c := s.cs()
	lim := s.Settings().Client.InFlight
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inFlight[owner] >= lim {
		return false
	}
	c.inFlight[owner]++
	return true
}

func (s *Service) release(owner string) {
	c := s.cs()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.inFlight[owner]--
	if c.inFlight[owner] <= 0 {
		delete(c.inFlight, owner)
	}
}

// ClientSend prepares (or takes a previewed request) and sends it, then applies checks and captures, audits the
// attempt and writes the history.
func (s *Service) ClientSend(ctx context.Context, p *Principal, in SendInput) (*apiclient.Response, error) {
	owner := Owner(p)
	kind := in.Request.Kind
	if kind == "" {
		kind = model.ItemREST
	}
	var prep *apiclient.Prepared
	if in.PreparedID != "" {
		pp, _, ok := s.cs().store.Take(owner, in.PreparedID)
		if !ok {
			return nil, Conflict("the preview expired: prepare the request again")
		}
		prep = pp
		in.SessionID, in.EnvID = pp.Session, pp.EnvID
		if pp.Kind != "" {
			kind = pp.Kind
		}
	} else {
		src, err := s.source(&in)
		if err != nil {
			return nil, err
		}
		prep, err = apiclient.Prepare(src, s.clientLimits(), s.ClientPolicy())
		if err != nil {
			s.auditRefusal(p, in.Request, err)
			return nil, refusalError(err)
		}
	}
	target := apiclient.AuditTarget(prep.URL.String(), prep.TypedPath)
	if !s.acquire(owner) {
		s.AuditClient(p, "client.send", prep.Method, target, 0, apiclient.RefusedLimit)
		return nil, &Error{Status: 429, Title: "Too many requests", Detail: fmt.Sprintf("at most %d requests may wait at once", s.Settings().Client.InFlight)}
	}
	defer s.release(owner)
	jar := s.jarFor(owner, in.SessionID)
	var cj http.CookieJar
	if jar != nil {
		cj = jar
	}
	resp := apiclient.Send(ctx, s.ClientPolicy(), prep, s.Settings().Client.ResponseBytes, cj)
	if jar != nil {
		s.saveJar(owner+"|"+in.SessionID, owner, jar)
	}
	apiclient.Evaluate(prep, resp)
	s.applyCaptures(in.EnvID, prep, resp)
	s.AuditClient(p, "client.send", prep.Method, target, resp.Status, auditClass(resp))
	s.addHistory(p, kind, prep, resp)
	return resp, nil
}

// auditClass is the audit's class of a response: "" when an answer came back.
func auditClass(r *apiclient.Response) string {
	if r.Status != 0 {
		return ""
	}
	return r.ErrorClass
}

func (s *Service) auditRefusal(p *Principal, d apiclient.Draft, err error) {
	r, ok := apiclient.AsRefusal(err)
	if !ok {
		return
	}
	m := strings.ToUpper(strings.TrimSpace(d.Method))
	if m == "" {
		m = "GET"
	}
	typed := d.URL
	if i := strings.IndexAny(typed, "?#"); i >= 0 {
		typed = typed[:i]
	}
	s.AuditClient(p, "client.send", m, apiclient.AuditTarget(typed, ""), 0, r.Class)
}

// applyCaptures writes what the captures found into the active environment.
func (s *Service) applyCaptures(envID uint, prep *apiclient.Prepared, r *apiclient.Response) {
	for i := range r.Captures {
		c := &r.Captures[i]
		if !c.Found {
			continue
		}
		if envID == 0 {
			c.Note = "skipped: no environment is active"
			continue
		}
		if err := s.SetCaptured(envID, c.Capture.Var, c.Value, c.Capture.NotSecret, prep.Host); err != nil {
			c.Note = "not saved"
			continue
		}
		c.Saved = true
		var v model.ClientVariable
		s.DB.Where("environment_id = ? AND name = ?", envID, c.Capture.Var).First(&v)
		if v.IsSecret {
			c.Shown = apiclient.Mask
		} else {
			c.Shown = c.Value
		}
	}
}

// addHistory keeps a console or token user's request: as typed, sensitive values masked, no response body.
func (s *Service) addHistory(p *Principal, kind string, prep *apiclient.Prepared, r *apiclient.Response) {
	if p == nil || p.UserID == 0 {
		return // the local command line has no console history
	}
	b, _ := json.Marshal(prep.Typed)
	h := model.ClientHistory{Owner: Owner(p), Kind: kind, Method: prep.Method, URL: prep.Typed.URL, Data: string(b),
		Status: r.Status, Bytes: r.Size, DurationMS: r.Timing.Total, Error: r.ErrorClass}
	s.DB.Create(&h)
}

// ClientIntrospect fetches a GraphQL endpoint's schema: the tab's endpoint, headers and authorization with the
// introspection query. The attempt is audited; it writes no history.
func (s *Service) ClientIntrospect(ctx context.Context, p *Principal, in SendInput) (*apiclient.Schema, error) {
	in.Request.Kind = model.ItemGraphQL
	in.Request.Method = "POST"
	in.Request.GraphQL = &apiclient.GraphQL{Query: apiclient.IntrospectionQuery}
	in.Request.Checks, in.Request.Captures = nil, nil
	src, err := s.source(&in)
	if err != nil {
		return nil, err
	}
	prep, err := apiclient.Prepare(src, s.clientLimits(), s.ClientPolicy())
	if err != nil {
		s.auditRefusal(p, in.Request, err)
		return nil, refusalError(err)
	}
	owner := Owner(p)
	if !s.acquire(owner) {
		return nil, &Error{Status: 429, Title: "Too many requests", Detail: fmt.Sprintf("at most %d requests may wait at once", s.Settings().Client.InFlight)}
	}
	defer s.release(owner)
	resp := apiclient.Send(ctx, s.ClientPolicy(), prep, s.Settings().Client.ResponseBytes, nil)
	s.AuditClient(p, "client.introspect", prep.Method, apiclient.AuditTarget(prep.URL.String(), prep.TypedPath), resp.Status, auditClass(resp))
	if resp.Error != "" && resp.Status == 0 {
		return nil, &Error{Status: 502, Title: "Schema unavailable", Detail: resp.Error}
	}
	sc, err := apiclient.ParseIntrospection(resp.Body)
	if err != nil {
		return nil, &Error{Status: 502, Title: "Schema unavailable", Detail: err.Error()}
	}
	return sc, nil
}
