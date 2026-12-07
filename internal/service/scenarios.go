package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/importer"
	"github.com/jniltinho/reqfire/internal/model"
)

// Scenario authentication types.
const (
	ScAuthNone   = "none"
	ScAuthBearer = "bearer"
	ScAuthBasic  = "basic"
	ScAuthCookie = "cookie"
)

// scenarioSecret is everything sealed of a scenario.
type scenarioSecret struct {
	Cookies       []engine.Header  `json:"cookies"`
	Token         string           `json:"token"`
	Password      string           `json:"password"`
	SecretHeaders []engine.Header  `json:"secret_headers"`
	Variants      []engine.Variant `json:"variants"`
}

// CookieInfo names a stored cookie.
type CookieInfo struct {
	Name    string     `json:"name"`
	Expires *time.Time `json:"expires,omitempty"`
}

// VariantInfo describes a stored body without showing it.
type VariantInfo struct {
	Name   string `json:"name"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type scenarioMeta struct {
	Cookies       []CookieInfo  `json:"cookies"`
	SecretHeaders []string      `json:"secret_headers"`
	Variants      []VariantInfo `json:"variants"`
	HasToken      bool          `json:"has_token"`
	HasPassword   bool          `json:"has_password"`
}

// ScenarioView is a scenario as the API shows it: secret values are never in it.
type ScenarioView struct {
	model.Scenario
	Headers       []engine.Header    `json:"headers"`
	SecretHeaders []string           `json:"secret_headers"`
	Cookies       []CookieInfo       `json:"cookies"`
	Variants      []VariantInfo      `json:"variants"`
	HasToken      bool               `json:"has_token"`
	HasPassword   bool               `json:"has_password"`
	Assertions    []engine.Assertion `json:"assertions"`
	Outcomes      []string           `json:"outcomes"`
}

func (s *Service) view(sc *model.Scenario) ScenarioView {
	v := ScenarioView{Scenario: *sc}
	_ = json.Unmarshal([]byte(sc.Headers), &v.Headers)
	_ = json.Unmarshal([]byte(sc.Assertions), &v.Assertions)
	_ = json.Unmarshal([]byte(sc.Outcomes), &v.Outcomes)
	var m scenarioMeta
	_ = json.Unmarshal([]byte(sc.Meta), &m)
	v.SecretHeaders, v.Cookies, v.Variants, v.HasToken, v.HasPassword = m.SecretHeaders, m.Cookies, m.Variants, m.HasToken, m.HasPassword
	// lists are never null in the API: a scenario saved without them would break the pages that count them
	v.Headers, v.Assertions, v.Outcomes = orEmpty(v.Headers), orEmpty(v.Assertions), orEmpty(v.Outcomes)
	v.SecretHeaders, v.Cookies, v.Variants = orEmpty(v.SecretHeaders), orEmpty(v.Cookies), orEmpty(v.Variants)
	return v
}

// Scenarios lists the scenarios (optionally of one type).
func (s *Service) Scenarios(typ string) []ScenarioView {
	var rows []model.Scenario
	q := s.DB.Order("name")
	if typ != "" {
		q = q.Where("type = ?", typ)
	}
	q.Find(&rows)
	out := make([]ScenarioView, len(rows))
	for i := range rows {
		out[i] = s.view(&rows[i])
	}
	return out
}

// Scenario reads one scenario.
func (s *Service) Scenario(id uint) (*ScenarioView, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, NotFound("scenario")
	}
	v := s.view(&sc)
	return &v, nil
}

// ScenarioByName reads one scenario by name.
func (s *Service) ScenarioByName(name string) (*model.Scenario, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, "name = ?", name).Error; err != nil {
		return nil, NotFound("scenario " + name)
	}
	return &sc, nil
}

func (s *Service) openSecret(sc *model.Scenario) scenarioSecret {
	var sec scenarioSecret
	if txt, err := s.Box.Open(sc.Secret); err == nil && txt != "" {
		_ = json.Unmarshal([]byte(txt), &sec)
	}
	return sec
}

// Variants returns the bodies of a scenario (they may hold personal data: the route is audited).
func (s *Service) Variants(id uint) (*model.Scenario, []engine.Variant, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, nil, NotFound("scenario")
	}
	return &sc, s.openSecret(&sc).Variants, nil
}

// HeaderInput is one header of the form; a secret header with an empty value and Keep keeps the stored value.
type HeaderInput struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
	Keep   bool   `json:"keep"`
}

// VariantInput is one body; Keep with an empty body keeps the stored one of that name.
type VariantInput struct {
	Name string `json:"name"`
	Body string `json:"body"`
	Keep bool   `json:"keep"`
}

// ScenarioInput is the scenario form. Empty Token/Password keep the stored ones; Cookies replaces the cookies
// when not nil (a browser export, or "name=value; …"; "" removes them).
type ScenarioInput struct {
	Name            string             `json:"name"`
	Type            string             `json:"type"`
	Description     string             `json:"description"`
	Method          string             `json:"method"`
	URL             string             `json:"url"`
	Headers         []HeaderInput      `json:"headers"`
	AuthType        string             `json:"auth_type"`
	AuthUser        string             `json:"auth_user"`
	Token           string             `json:"token"`
	Password        string             `json:"password"`
	Cookies         *string            `json:"cookies"`
	Variants        []VariantInput     `json:"variants"`
	VariantMode     string             `json:"variant_mode"`
	Expect          string             `json:"expect"`
	BodyContains    string             `json:"body_contains"`
	Assertions      []engine.Assertion `json:"assertions"`
	Outcomes        []string           `json:"outcomes"`
	Correlate       string             `json:"correlate"`
	TimeoutMS       int                `json:"timeout_ms"`
	FollowRedirects bool               `json:"follow_redirects"`
	LogConnection   string             `json:"log_connection"`
	LogQuery        string             `json:"log_query"`
}

var (
	scNameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	headerRe  = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")
	typeRe    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	methods   = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	assertOps = []string{"equals", "not_equals", "exists", "contains"}
)

// ParseCookieText reads a browser export (JSON array) or a "a=1; b=2" header, keeping the cookies that match u.
func ParseCookieText(text, u string) ([]engine.Header, []CookieInfo, []string, error) {
	text = strings.TrimSpace(text)
	var hs []engine.Header
	var info []CookieInfo
	var warn []string
	if text == "" {
		return nil, nil, nil, nil
	}
	if strings.HasPrefix(text, "[") {
		cs, err := importer.ParseCookies([]byte(text))
		if err != nil {
			return nil, nil, nil, err
		}
		for _, c := range cs {
			if u != "" && !c.Matches(u) {
				warn = append(warn, "cookie "+c.Name+" ignored: its domain or path does not match the URL")
				continue
			}
			ci := CookieInfo{Name: c.Name}
			if c.ExpirationDate != nil && *c.ExpirationDate > 0 {
				t := time.Unix(int64(*c.ExpirationDate), 0)
				ci.Expires = &t
				if c.Expired(time.Now()) {
					warn = append(warn, "cookie "+c.Name+" has already expired")
				}
			}
			hs = append(hs, engine.Header{Name: c.Name, Value: c.Value})
			info = append(info, ci)
		}
		return hs, info, warn, nil
	}
	for _, part := range strings.Split(text, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok || k == "" {
			continue
		}
		hs = append(hs, engine.Header{Name: k, Value: v})
		info = append(info, CookieInfo{Name: k})
	}
	if len(hs) == 0 {
		return nil, nil, nil, fmt.Errorf("no cookie found (paste a browser export or name=value; name2=value2)")
	}
	return hs, info, warn, nil
}

func sha(b string) string {
	h := sha256.Sum256([]byte(b))
	return hex.EncodeToString(h[:8])
}

// SaveScenario creates (id 0) or edits a scenario. It returns warnings (expired cookies…).
func (s *Service) SaveScenario(id uint, in ScenarioInput) (*ScenarioView, []string, error) {
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method == "" {
		in.Method = "GET"
	}
	if in.AuthType == "" {
		in.AuthType = ScAuthNone
	}
	f := map[string]string{}
	if !scNameRe.MatchString(in.Name) {
		f["name"] = "1 to 64 letters, digits, dot, dash or underscore"
	}
	if in.Type != "" && !typeRe.MatchString(in.Type) {
		f["type"] = "lowercase letters, digits, dash or underscore"
	}
	if !oneOf(in.Method, methods...) {
		f["method"] = "an HTTP method"
	}
	if u, err := url.Parse(in.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		f["url"] = "an http(s) URL"
	}
	if !oneOf(in.AuthType, ScAuthNone, ScAuthBearer, ScAuthBasic, ScAuthCookie) {
		f["auth_type"] = "none, bearer, basic or cookie"
	}
	if in.AuthType == ScAuthBasic && strings.TrimSpace(in.AuthUser) == "" {
		f["auth_user"] = "the username is required"
	}
	for i, h := range in.Headers {
		if !headerRe.MatchString(h.Name) || strings.ContainsAny(h.Value, "\r\n") {
			f[fmt.Sprintf("headers.%d", i)] = "invalid header"
		}
	}
	if _, err := engine.ParseExpect(in.Expect); err != nil {
		f["expect"] = err.Error()
	}
	for i, a := range in.Assertions {
		if strings.TrimSpace(a.Path) == "" || !oneOf(a.Op, assertOps...) {
			f[fmt.Sprintf("assertions.%d", i)] = "a path and an operator (equals, not_equals, exists, contains)"
		}
	}
	if in.VariantMode == "" {
		in.VariantMode = "rotate"
	}
	if !oneOf(in.VariantMode, "rotate", "random") {
		f["variant_mode"] = "rotate or random"
	}
	if in.TimeoutMS < 0 || in.TimeoutMS > 600_000 {
		f["timeout_ms"] = "0 to 600000"
	}
	if len(f) > 0 {
		return nil, nil, Invalid(f)
	}
	var sc model.Scenario
	var old scenarioSecret
	if id != 0 {
		if err := s.DB.First(&sc, id).Error; err != nil {
			return nil, nil, NotFound("scenario")
		}
		old = s.openSecret(&sc)
	}
	var meta scenarioMeta
	_ = json.Unmarshal([]byte(sc.Meta), &meta)
	sec := scenarioSecret{Token: old.Token, Password: old.Password, Cookies: old.Cookies}
	var warn []string
	// headers: plain ones in a column, secret ones sealed
	var plain []engine.Header
	meta.SecretHeaders = nil
	for _, h := range in.Headers {
		if !h.Secret {
			plain = append(plain, engine.Header{Name: h.Name, Value: h.Value})
			continue
		}
		v := h.Value
		if v == "" && h.Keep {
			for _, o := range old.SecretHeaders {
				if strings.EqualFold(o.Name, h.Name) {
					v = o.Value
				}
			}
		}
		sec.SecretHeaders = append(sec.SecretHeaders, engine.Header{Name: h.Name, Value: v})
		meta.SecretHeaders = append(meta.SecretHeaders, h.Name)
	}
	if in.Token != "" {
		sec.Token = in.Token
	}
	if in.Password != "" {
		sec.Password = in.Password
	}
	if in.Cookies != nil {
		hs, info, w, err := ParseCookieText(*in.Cookies, in.URL)
		if err != nil {
			return nil, nil, Invalid(map[string]string{"cookies": err.Error()})
		}
		sec.Cookies, meta.Cookies = hs, info
		warn = append(warn, w...)
	}
	switch in.AuthType {
	case ScAuthBearer:
		if sec.Token == "" {
			return nil, nil, Invalid(map[string]string{"token": "the token is required"})
		}
	case ScAuthBasic:
		if sec.Password == "" {
			return nil, nil, Invalid(map[string]string{"password": "the password is required"})
		}
	case ScAuthCookie:
		if len(sec.Cookies) == 0 {
			return nil, nil, Invalid(map[string]string{"cookies": "paste the cookies"})
		}
	}
	// variants
	meta.Variants = nil
	for i, v := range in.Variants {
		name := strings.TrimSpace(v.Name)
		if name == "" {
			name = fmt.Sprintf("v%d", i+1)
		}
		body := v.Body
		if body == "" && v.Keep {
			for _, o := range old.Variants {
				if o.Name == name {
					body = o.Body
				}
			}
		}
		sec.Variants = append(sec.Variants, engine.Variant{Name: name, Body: body})
		meta.Variants = append(meta.Variants, VariantInfo{Name: name, Bytes: len(body), SHA256: sha(body)})
	}
	if in.Method == "GET" || in.Method == "HEAD" {
		for _, v := range sec.Variants {
			if v.Body != "" {
				f["variants"] = "a GET or HEAD request has no body"
			}
		}
	}
	if len(f) > 0 {
		return nil, nil, Invalid(f)
	}
	meta.HasToken, meta.HasPassword = sec.Token != "", sec.Password != ""
	hb, _ := json.Marshal(plain)
	ab, _ := json.Marshal(in.Assertions)
	ob, _ := json.Marshal(in.Outcomes)
	mb, _ := json.Marshal(meta)
	secJSON, _ := json.Marshal(sec)
	sc.Name, sc.Type, sc.Description, sc.Method, sc.URL = in.Name, in.Type, strings.TrimSpace(in.Description), in.Method, in.URL
	sc.Headers, sc.Assertions, sc.Outcomes, sc.Meta, sc.Secret = string(hb), string(ab), string(ob), string(mb), s.Box.Seal(string(secJSON))
	sc.AuthType, sc.AuthUser, sc.VariantMode, sc.Expect, sc.BodyContains = in.AuthType, strings.TrimSpace(in.AuthUser), in.VariantMode, in.Expect, in.BodyContains
	sc.Correlate, sc.TimeoutMS, sc.FollowRedirects, sc.LogConnection, sc.LogQuery = strings.TrimSpace(in.Correlate), in.TimeoutMS, in.FollowRedirects, in.LogConnection, in.LogQuery
	if err := s.DB.Save(&sc).Error; err != nil {
		if unique(err) {
			return nil, nil, Invalid(map[string]string{"name": "this name is already in use"})
		}
		return nil, nil, err
	}
	v := s.view(&sc)
	return &v, warn, nil
}

// DeleteScenario removes a scenario that no plan refers to.
func (s *Service) DeleteScenario(id uint) (*model.Scenario, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, NotFound("scenario")
	}
	var plans []model.Plan
	s.DB.Find(&plans)
	for _, p := range plans {
		if strings.Contains(p.Document, `"`+sc.Name+`"`) {
			return nil, Conflict("the plan " + p.Name + " uses this scenario")
		}
	}
	return &sc, s.DB.Delete(&sc).Error
}

// DuplicateScenario copies a scenario (secrets included) under a new name.
func (s *Service) DuplicateScenario(id uint) (*ScenarioView, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, NotFound("scenario")
	}
	base := sc.Name + "-copy"
	name := base
	for i := 2; ; i++ {
		var n int64
		s.DB.Model(&model.Scenario{}).Where("name = ?", name).Count(&n)
		if n == 0 {
			break
		}
		name = fmt.Sprintf("%s%d", base, i)
	}
	sc.ID, sc.Name = 0, name
	if err := s.DB.Create(&sc).Error; err != nil {
		return nil, err
	}
	v := s.view(&sc)
	return &v, nil
}

// Resolve turns a scenario into the request the agents send, secrets included.
func (s *Service) Resolve(sc *model.Scenario) (*engine.Request, error) {
	sec := s.openSecret(sc)
	r := &engine.Request{Name: sc.Name, Type: sc.Type, Method: sc.Method, URL: sc.URL, VariantMode: sc.VariantMode,
		Expect: sc.Expect, BodyContains: sc.BodyContains, FollowRedirects: sc.FollowRedirects, Correlate: sc.Correlate,
		Timeout: time.Duration(sc.TimeoutMS) * time.Millisecond, Variants: sec.Variants}
	_ = json.Unmarshal([]byte(sc.Headers), &r.Headers)
	_ = json.Unmarshal([]byte(sc.Assertions), &r.Assertions)
	_ = json.Unmarshal([]byte(sc.Outcomes), &r.Outcomes)
	r.Headers = append(r.Headers, sec.SecretHeaders...)
	switch sc.AuthType {
	case ScAuthBearer:
		r.Headers = append(r.Headers, engine.Header{Name: "Authorization", Value: "Bearer " + sec.Token})
	case ScAuthBasic:
		r.Headers = append(r.Headers, engine.Header{Name: "Authorization", Value: "Basic " + base64.StdEncoding.EncodeToString([]byte(sc.AuthUser+":"+sec.Password))})
	}
	if len(sec.Cookies) > 0 && (sc.AuthType == ScAuthCookie || sc.AuthType == ScAuthNone || sc.AuthType == "") {
		r.Headers = append(r.Headers, engine.Header{Name: "Cookie", Value: importer.Header(toCookies(sec.Cookies))})
	}
	return r, nil
}

func toCookies(hs []engine.Header) []importer.Cookie {
	out := make([]importer.Cookie, len(hs))
	for i, h := range hs {
		out[i] = importer.Cookie{Name: h.Name, Value: h.Value}
	}
	return out
}

// ImportResult says what an import did.
type ImportResult struct {
	Created  []string         `json:"created"`
	Variants []string         `json:"variants_added"`
	Skipped  []string         `json:"skipped"`
	Errors   []importer.Block `json:"errors"`
}

// ImportRequests imports a request file: one scenario per block, named from the URL path; a block of an existing
// (method, URL) adds a variant when its body differs.
func (s *Service) ImportRequests(data []byte, logConn string) (*ImportResult, error) {
	res := &ImportResult{}
	blocks := importer.ParseRequests(data)
	if len(blocks) == 0 {
		return nil, Bad("no request found: the file must have a URL line followed by its JSON body")
	}
	for _, b := range blocks {
		if b.Error != "" {
			res.Errors = append(res.Errors, b)
			continue
		}
		var existing model.Scenario
		if s.DB.Where("method = ? AND url = ?", b.Method, b.URL).First(&existing).Error == nil {
			sec := s.openSecret(&existing)
			same := false
			for _, v := range sec.Variants {
				if strings.TrimSpace(v.Body) == b.Body {
					same = true
				}
			}
			if same {
				res.Skipped = append(res.Skipped, existing.Name)
				continue
			}
			v := s.view(&existing)
			in := s.inputOf(&v, sec)
			in.Variants = append(in.Variants, VariantInput{Name: fmt.Sprintf("v%d", len(sec.Variants)+1), Body: b.Body})
			if _, _, err := s.SaveScenario(existing.ID, in); err != nil {
				return nil, err
			}
			res.Variants = append(res.Variants, existing.Name)
			continue
		}
		in := ScenarioInput{Name: s.freeName(b.Name), Method: b.Method, URL: b.URL, Expect: "2xx", TimeoutMS: 120_000,
			Headers:  []HeaderInput{{Name: "Content-Type", Value: "application/json"}, {Name: "Accept", Value: "application/json"}},
			Variants: []VariantInput{{Name: "v1", Body: b.Body}}, LogConnection: logConn}
		if b.Body == "" {
			in.Headers = in.Headers[1:]
		}
		if _, _, err := s.SaveScenario(0, in); err != nil {
			return nil, err
		}
		res.Created = append(res.Created, in.Name)
	}
	return res, nil
}

func (s *Service) freeName(base string) string {
	name := base
	for i := 2; ; i++ {
		var n int64
		s.DB.Model(&model.Scenario{}).Where("name = ?", name).Count(&n)
		if n == 0 {
			return name
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
}

// inputOf rebuilds a form from a stored scenario, keeping every secret.
func (s *Service) inputOf(v *ScenarioView, sec scenarioSecret) ScenarioInput {
	in := ScenarioInput{Name: v.Name, Type: v.Type, Description: v.Description, Method: v.Method, URL: v.URL, AuthType: v.AuthType,
		AuthUser: v.AuthUser, VariantMode: v.VariantMode, Expect: v.Expect, BodyContains: v.BodyContains, Assertions: v.Assertions,
		Outcomes: v.Outcomes, Correlate: v.Correlate, TimeoutMS: v.TimeoutMS, FollowRedirects: v.FollowRedirects,
		LogConnection: v.LogConnection, LogQuery: v.LogQuery}
	for _, h := range v.Headers {
		in.Headers = append(in.Headers, HeaderInput{Name: h.Name, Value: h.Value})
	}
	for _, h := range v.SecretHeaders {
		in.Headers = append(in.Headers, HeaderInput{Name: h, Secret: true, Keep: true})
	}
	for _, x := range sec.Variants {
		in.Variants = append(in.Variants, VariantInput{Name: x.Name, Body: x.Body})
	}
	return in
}

// ImportCookies attaches a browser cookie export to a scenario (only the cookies matching its URL).
func (s *Service) ImportCookies(id uint, data string) (*ScenarioView, []string, error) {
	v, err := s.Scenario(id)
	if err != nil {
		return nil, nil, err
	}
	var sc model.Scenario
	s.DB.First(&sc, id)
	in := s.inputOf(v, s.openSecret(&sc))
	in.Cookies = &data
	if in.AuthType == ScAuthNone || in.AuthType == "" {
		in.AuthType = ScAuthCookie
	}
	return s.SaveScenario(id, in)
}

// ScenarioExport is a scenario as a portable JSON document, without secret values.
type ScenarioExport struct {
	Name          string             `json:"name"`
	Type          string             `json:"type,omitempty"`
	Description   string             `json:"description,omitempty"`
	Method        string             `json:"method"`
	URL           string             `json:"url"`
	Headers       []engine.Header    `json:"headers,omitempty"`
	SecretHeaders []string           `json:"secret_headers,omitempty"`
	AuthType      string             `json:"auth_type,omitempty"`
	AuthUser      string             `json:"auth_user,omitempty"`
	Cookies       []string           `json:"cookies,omitempty"`
	Variants      []engine.Variant   `json:"variants,omitempty"`
	VariantMode   string             `json:"variant_mode,omitempty"`
	Expect        string             `json:"expect,omitempty"`
	BodyContains  string             `json:"body_contains,omitempty"`
	Assertions    []engine.Assertion `json:"assertions,omitempty"`
	Outcomes      []string           `json:"outcomes,omitempty"`
	Correlate     string             `json:"correlate,omitempty"`
	TimeoutMS     int                `json:"timeout_ms,omitempty"`
	LogConnection string             `json:"log_connection,omitempty"`
	LogQuery      string             `json:"log_query,omitempty"`
}

// ExportScenario writes a scenario without cookie values, token, password or secret header values.
func (s *Service) ExportScenario(sc *model.Scenario) ScenarioExport {
	v := s.view(sc)
	e := ScenarioExport{Name: v.Name, Type: v.Type, Description: v.Description, Method: v.Method, URL: v.URL, Headers: v.Headers,
		SecretHeaders: v.SecretHeaders, AuthType: v.AuthType, AuthUser: v.AuthUser, VariantMode: v.VariantMode, Expect: v.Expect,
		BodyContains: v.BodyContains, Assertions: v.Assertions, Outcomes: v.Outcomes, Correlate: v.Correlate, TimeoutMS: v.TimeoutMS,
		LogConnection: v.LogConnection, LogQuery: v.LogQuery, Variants: s.openSecret(sc).Variants}
	for _, c := range v.Cookies {
		e.Cookies = append(e.Cookies, c.Name)
	}
	return e
}

// ImportScenarioExport recreates an exported scenario; it returns the secrets left to fill in.
func (s *Service) ImportScenarioExport(e ScenarioExport) (*ScenarioView, []string, error) {
	in := ScenarioInput{Name: e.Name, Type: e.Type, Description: e.Description, Method: e.Method, URL: e.URL, AuthType: ScAuthNone,
		AuthUser: e.AuthUser, VariantMode: e.VariantMode, Expect: e.Expect, BodyContains: e.BodyContains, Assertions: e.Assertions,
		Outcomes: e.Outcomes, Correlate: e.Correlate, TimeoutMS: e.TimeoutMS, LogConnection: e.LogConnection, LogQuery: e.LogQuery}
	for _, h := range e.Headers {
		in.Headers = append(in.Headers, HeaderInput{Name: h.Name, Value: h.Value})
	}
	for _, v := range e.Variants {
		in.Variants = append(in.Variants, VariantInput{Name: v.Name, Body: v.Body})
	}
	var missing []string
	for _, h := range e.SecretHeaders {
		missing = append(missing, e.Name+": header "+h)
	}
	if e.AuthType != "" && e.AuthType != ScAuthNone {
		missing = append(missing, e.Name+": "+e.AuthType+" credentials")
	}
	for _, c := range e.Cookies {
		missing = append(missing, e.Name+": cookie "+c)
	}
	var existing model.Scenario
	id := uint(0)
	if s.DB.First(&existing, "name = ?", e.Name).Error == nil {
		id = existing.ID
	}
	v, _, err := s.SaveScenario(id, in)
	sort.Strings(missing)
	return v, missing, err
}

// TypeInfo is a scenario type: a free label that groups scenarios.
type TypeInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// ScenarioTypes lists the types in use.
func (s *Service) ScenarioTypes() []TypeInfo {
	var used []string
	s.DB.Model(&model.Scenario{}).Distinct("type").Where("type <> ''").Order("type").Pluck("type", &used)
	out := make([]TypeInfo, len(used))
	for i, u := range used {
		out[i] = TypeInfo{ID: u, Label: u}
	}
	return out
}

var _ = http.MethodGet

// RenameScenario changes a scenario's name (plans naming the old one are not rewritten).
func (s *Service) RenameScenario(from, to string) error {
	if !scNameRe.MatchString(to) {
		return Invalid(map[string]string{"name": "1 to 64 letters, digits, dot, dash or underscore"})
	}
	res := s.DB.Model(&model.Scenario{}).Where("name = ?", from).Update("name", to)
	if res.Error != nil {
		if unique(res.Error) {
			return Invalid(map[string]string{"name": "this name is already in use"})
		}
		return res.Error
	}
	if res.RowsAffected == 0 {
		return NotFound("scenario " + from)
	}
	return nil
}

func orEmpty[T any](x []T) []T {
	if x == nil {
		return []T{}
	}
	return x
}
