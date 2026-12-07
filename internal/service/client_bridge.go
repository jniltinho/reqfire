package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
)

// SnippetInput is a tab to render as code.
type SnippetInput struct {
	SendInput
	Lang string `json:"lang"`
	// Typed includes the secrets typed in the tab and not saved (stored ones are always placeholders).
	Typed bool `json:"include_typed"`
}

// ClientSnippet renders a tab as a cURL / HTTPie / Go / fetch / Python snippet; nothing is sent.
func (s *Service) ClientSnippet(in SnippetInput) (string, error) {
	src, err := s.source(&in.SendInput)
	if err != nil {
		return "", err
	}
	ph := apiclient.SnippetSource(src, in.Typed)
	prep, err := apiclient.Prepare(ph, s.clientLimits(), s.ClientPolicy())
	if err != nil {
		return "", refusalError(err)
	}
	out, err := apiclient.Snippet(in.Lang, prep, ph.Draft)
	if err != nil {
		return "", refusalError(err)
	}
	return out, nil
}

// ClientPrepared shows a prepared request again without using it up (the Probe page shows what it will repeat).
func (s *Service) ClientPrepared(p *Principal, id string) (*PrepareResult, error) {
	prep, ok := s.cs().store.Peek(Owner(p), id)
	if !ok {
		return nil, NotFound("prepared request (it expires after 60 seconds)")
	}
	return &PrepareResult{ID: id, View: prep.View, Unresolved: nz(prep.Unresolved), Warnings: nz(prep.Warnings)}, nil
}

// probeFromPrepared is the engine request of a prepared request (the Probe page repeating a tab).
func (s *Service) probeFromPrepared(owner, id string) (*engine.Request, string, error) {
	prep, ok := s.cs().store.Peek(owner, id)
	if !ok {
		return nil, "", Conflict("the prepared request expired: open it from the API client again")
	}
	r := &engine.Request{Name: "probe", Method: prep.Method, URL: prep.URL.String(), Timeout: prep.Timeout,
		FollowRedirects: prep.Follow}
	for name, vs := range prep.Header {
		for _, v := range vs {
			r.Headers = append(r.Headers, engine.Header{Name: name, Value: v})
		}
	}
	// the cookies of the tab's session, as the preview showed them (the probe itself keeps no jar)
	if j := s.jarFor(owner, prep.Session); j != nil {
		var parts []string
		for _, c := range j.Cookies(prep.URL) {
			parts = append(parts, c.Name+"="+c.Value)
		}
		if len(parts) > 0 {
			r.Headers = append(r.Headers, engine.Header{Name: "Cookie", Value: strings.Join(parts, "; ")})
		}
	}
	if len(prep.Body) > 0 {
		r.Variants = []engine.Variant{{Name: "v1", Body: string(prep.Body)}}
	}
	return r, apiclient.AuditTarget(prep.URL.String(), prep.TypedPath), nil
}

// ScenarioTab is a scenario opened as a REST tab: its non-secret parts and its first body; the sealed parts are
// marked stored and used by the server at send.
type ScenarioTab struct {
	ScenarioID uint            `json:"scenario_id"`
	Name       string          `json:"name"`
	Request    apiclient.Draft `json:"request"`
}

// ScenarioRequest opens a scenario as a request (the route is operator-only and audited: it shows a body).
func (s *Service) ScenarioRequest(id uint) (*ScenarioTab, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, NotFound("scenario")
	}
	v := s.view(&sc)
	sec := s.openSecret(&sc)
	d := apiclient.Draft{Kind: model.ItemREST, Method: sc.Method, URL: sc.URL, Follow: sc.FollowRedirects,
		TimeoutMS: sc.TimeoutMS, Auth: apiclient.Auth{Type: apiclient.AuthNone}, Body: apiclient.Body{Type: apiclient.BodyNone}}
	for _, h := range v.Headers {
		d.Headers = append(d.Headers, apiclient.KV{Name: h.Name, Value: h.Value})
	}
	for _, n := range v.SecretHeaders {
		d.Headers = append(d.Headers, apiclient.KV{Name: n, Secret: true, Stored: true})
	}
	switch sc.AuthType {
	case ScAuthBearer:
		d.Auth = apiclient.Auth{Type: apiclient.AuthBearer, Stored: true}
	case ScAuthBasic:
		d.Auth = apiclient.Auth{Type: apiclient.AuthBasic, User: sc.AuthUser, Stored: true}
	case ScAuthCookie:
		if len(sec.Cookies) > 0 {
			d.Headers = append(d.Headers, apiclient.KV{Name: "Cookie", Secret: true, Stored: true})
		}
	}
	if len(sec.Variants) > 0 {
		body := sec.Variants[0].Body
		d.Body = apiclient.Body{Type: apiclient.BodyText, Raw: body}
		if json.Valid([]byte(body)) {
			d.Body.Type = apiclient.BodyJSON
		}
	}
	if sc.Expect != "" {
		d.Checks = append(d.Checks, apiclient.Check{Kind: "status", Op: "equals", Value: sc.Expect})
	}
	for _, a := range v.Assertions {
		val := ""
		if a.Value != nil {
			if b, err := json.Marshal(a.Value); err == nil {
				val = string(b)
				if str, ok := a.Value.(string); ok {
					val = str
				}
			}
		}
		d.Checks = append(d.Checks, apiclient.Check{Kind: "json", Path: a.Path, Op: a.Op, Value: val})
	}
	return &ScenarioTab{ScenarioID: sc.ID, Name: sc.Name, Request: d}, nil
}

// AsScenarioInput is a tab to save as a load-test scenario.
type AsScenarioInput struct {
	SendInput
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// ClientSaveScenario saves a REST tab as a scenario: environment variables are resolved, built-in placeholders kept,
// secrets moved server-side into the scenario's sealed fields. A part scenarios do not support refuses the save, one
// reason per field.
func (s *Service) ClientSaveScenario(in AsScenarioInput) (*ScenarioView, []string, error) {
	d := in.Request
	f := map[string]string{}
	if d.Kind == model.ItemGraphQL {
		f["kind"] = "a GraphQL request cannot be a scenario"
	}
	if !scNameRe.MatchString(strings.TrimSpace(in.Name)) {
		f["name"] = "1 to 64 letters, digits, dot, dash or underscore"
	}
	if m := strings.ToUpper(strings.TrimSpace(d.Method)); m != "" && !oneOf(m, methods...) {
		f["method"] = "scenarios support GET, POST, PUT, PATCH, DELETE, HEAD and OPTIONS"
	}
	switch d.Body.Type {
	case apiclient.BodyMultipart:
		f["body"] = "a multipart body (files) is not supported by scenarios"
	case apiclient.BodyJSON:
		if strings.TrimSpace(d.Body.Raw) != "" && apiclient.JSONError(d.Body.Raw) != "" {
			f["body"] = "the JSON body does not parse: " + apiclient.JSONError(d.Body.Raw)
		}
	}
	expect := ""
	var asserts []engine.Assertion
	for i, c := range d.Checks {
		key := fmt.Sprintf("checks.%d", i)
		switch c.Kind {
		case "status":
			v := strings.TrimSpace(c.Value)
			if c.Op == "range" {
				lo, hi, _ := strings.Cut(v, "-")
				lo, hi = strings.TrimSpace(lo), strings.TrimSpace(hi)
				if len(lo) == 3 && len(hi) == 3 && lo[0] == hi[0] && lo[1:] == "00" && hi[1:] == "99" {
					v = lo[:1] + "xx"
				} else {
					f[key] = "scenarios take a status range only as a whole class (200-299)"
					continue
				}
			}
			if _, err := engine.ParseExpect(v); err != nil {
				f[key] = err.Error()
				continue
			}
			if expect != "" {
				f[key] = "scenarios take a single status check"
				continue
			}
			expect = v
		case "json":
			if !oneOf(c.Op, assertOps...) {
				f[key] = "equals, not_equals, exists or contains"
				continue
			}
			a := engine.Assertion{Path: c.Path, Op: c.Op}
			if c.Op != "exists" {
				var v any
				if json.Unmarshal([]byte(c.Value), &v) == nil {
					a.Value = v
				} else {
					a.Value = c.Value
				}
			}
			asserts = append(asserts, a)
		default:
			f[key] = "a " + c.Kind + " check is not supported by scenarios (only status and JSON path)"
		}
	}
	// the authorization that applies, after inheritance
	src, err := s.source(&in.SendInput)
	if err != nil {
		return nil, nil, err
	}
	src.KeepBuiltins = true
	var prep *apiclient.Prepared
	if p, perr := apiclient.Prepare(src, s.clientLimits(), s.ClientPolicy()); perr != nil {
		if len(f) == 0 {
			return nil, nil, refusalError(perr)
		}
	} else {
		prep = p
		if p.AuthType == apiclient.AuthAPIKey && p.AuthIn == "query" {
			f["auth"] = "an API key in the query is not supported by scenarios (send it in a header)"
		}
		// a sealed value (stored secret, secret variable) may only become the scenario's sealed authorization or a
		// secret header: the same request prepared with placeholders in their place must have the same URL and body
		ph := apiclient.SnippetSource(src, true)
		ph.KeepBuiltins = true
		if pp, err := apiclient.Prepare(ph, s.clientLimits(), s.ClientPolicy()); err == nil {
			if pp.RawURL != p.RawURL {
				f["url"] = "a secret would be saved in the scenario's URL, which is not sealed: send it in a header or the authorization"
			}
			if !bytes.Equal(pp.Body, p.Body) {
				f["body"] = "a secret would be saved in the scenario's body, which is not sealed: send it in a header or the authorization"
			}
		}
	}
	if len(f) > 0 {
		return nil, nil, Invalid(f)
	}

	sin := ScenarioInput{Name: strings.TrimSpace(in.Name), Type: in.Type, Description: in.Description, Method: prep.Method,
		URL: prep.RawURL, AuthType: ScAuthNone, Expect: expect, Assertions: asserts, FollowRedirects: prep.Follow,
		TimeoutMS: int(prep.Timeout / time.Millisecond)}
	if sin.Expect == "" {
		sin.Expect = "2xx"
	}
	masked := map[string]bool{}
	for _, h := range prep.View.Headers {
		if strings.Contains(h.Value, apiclient.Mask) {
			masked[http.CanonicalHeaderKey(h.Name)] = true
		}
	}
	for _, h := range prep.View.Headers {
		name := http.CanonicalHeaderKey(h.Name)
		if name == "Content-Length" {
			continue
		}
		val := prep.Header.Get(name)
		if name == "Authorization" {
			switch prep.AuthType {
			case apiclient.AuthBearer:
				sin.AuthType, sin.Token = ScAuthBearer, strings.TrimPrefix(val, "Bearer ")
				continue
			case apiclient.AuthBasic:
				if raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(val, "Basic ")); err == nil {
					u, pw, _ := strings.Cut(string(raw), ":")
					sin.AuthType, sin.AuthUser, sin.Password = ScAuthBasic, u, pw
					continue
				}
			}
		}
		sin.Headers = append(sin.Headers, HeaderInput{Name: name, Value: val, Secret: masked[name] || apiclient.Sensitive(name)})
	}
	if len(prep.Body) > 0 {
		sin.Variants = []VariantInput{{Name: "v1", Body: string(prep.Body)}}
	}
	return s.SaveScenario(0, sin)
}
