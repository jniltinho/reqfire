// Package logs reads application logs from Kibana or OpenSearch Dashboards through their console proxy, for the
// time window of a run. It only reads, and bounds every query.
package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Kinds and auth types.
const (
	KindOpenSearch = "opensearch"
	KindKibana     = "kibana"

	AuthNone   = "none"
	AuthCookie = "cookie"
	AuthLogin  = "login"
	AuthBasic  = "basic"
	AuthBearer = "bearer"
	AuthAPIKey = "apikey"
)

// Limits of one fetch.
const (
	MaxBuckets = 1440
	MaxEntries = 500
	MaxValues  = 10000
	MaxIDs     = 1000
)

// ErrAuth means the console refused the credentials (expired cookie, wrong password).
var ErrAuth = errors.New("authentication expired or refused")

// Conn is a log connection with its secrets opened.
type Conn struct {
	Name, Kind, BaseURL, AuthType, Username string
	Secret                                  string // password, token, api key or Cookie header
	Session                                 string // cookie obtained by a login
	Index, TimeField, LevelField            string
	MessageField, ServiceField              string
	DurationField, DurationUnit             string
	IDField                                 string
	BaseQuery                               string
	MarginSec                               int
}

// Client talks to one console.
type Client struct {
	C    Conn
	HTTP *http.Client
	// OnSession is called with a new session cookie after a login, to store it.
	OnSession func(cookie string)
	mu        sync.Mutex
	fields    map[string]string
}

// New returns a client.
func New(c Conn) *Client {
	if c.Kind == "" {
		c.Kind = KindOpenSearch
	}
	if c.TimeField == "" {
		c.TimeField = "@timestamp"
	}
	if c.DurationUnit == "" {
		c.DurationUnit = "s"
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	return &Client{C: c, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

func (cl *Client) xsrf(h http.Header) {
	if cl.C.Kind == KindKibana {
		h.Set("kbn-xsrf", "true")
	} else {
		h.Set("osd-xsrf", "true")
	}
}

func (cl *Client) auth(h http.Header) {
	switch cl.C.AuthType {
	case AuthCookie:
		h.Set("Cookie", cl.C.Secret)
	case AuthLogin:
		if cl.C.Session != "" {
			h.Set("Cookie", cl.C.Session)
		}
	case AuthBasic:
		req := &http.Request{Header: http.Header{}}
		req.SetBasicAuth(cl.C.Username, cl.C.Secret)
		h.Set("Authorization", req.Header.Get("Authorization"))
	case AuthBearer:
		h.Set("Authorization", "Bearer "+cl.C.Secret)
	case AuthAPIKey:
		h.Set("Authorization", "ApiKey "+cl.C.Secret)
	}
}

// Login signs in with username and password and keeps the session cookie.
func (cl *Client) Login(ctx context.Context) error {
	var path string
	var body any
	if cl.C.Kind == KindKibana {
		path = "/internal/security/login"
		body = map[string]any{"providerType": "basic", "providerName": "basic", "currentURL": cl.C.BaseURL + "/login",
			"params": map[string]string{"username": cl.C.Username, "password": cl.C.Secret}}
	} else {
		path = "/auth/login"
		body = map[string]string{"username": cl.C.Username, "password": cl.C.Secret}
	}
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", cl.C.BaseURL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	cl.xsrf(req.Header)
	res, err := cl.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return fmt.Errorf("%w: the console refused the username or password", ErrAuth)
	}
	if res.StatusCode >= 300 {
		if strings.Contains(string(msg), "Cognito") || strings.Contains(string(msg), "sign in using") || res.StatusCode == 404 {
			return fmt.Errorf("this console only offers single sign-on: use a session cookie or a token instead (%d)", res.StatusCode)
		}
		return fmt.Errorf("login failed: %d %s", res.StatusCode, strings.TrimSpace(string(msg)))
	}
	var parts []string
	for _, ck := range res.Cookies() {
		if ck.Value != "" {
			parts = append(parts, ck.Name+"="+ck.Value)
		}
	}
	if len(parts) == 0 {
		return errors.New("login answered without a session cookie")
	}
	cl.C.Session = strings.Join(parts, "; ")
	if cl.OnSession != nil {
		cl.OnSession(cl.C.Session)
	}
	return nil
}

// call sends one request through the console proxy (or to a console API when proxyPath is empty).
func (cl *Client) call(ctx context.Context, method, esPath string, body any, out any) error {
	try := func() (int, []byte, error) {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		u := cl.C.BaseURL + "/api/console/proxy?path=" + url.QueryEscape(esPath) + "&method=" + method
		req, err := http.NewRequestWithContext(ctx, "POST", u, rd)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		cl.xsrf(req.Header)
		cl.auth(req.Header)
		res, err := cl.HTTP.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
		return res.StatusCode, b, err
	}
	if cl.C.AuthType == AuthLogin && cl.C.Session == "" {
		if err := cl.Login(ctx); err != nil {
			return err
		}
	}
	code, b, err := try()
	if err != nil {
		return err
	}
	if (code == 401 || code == 403) && cl.C.AuthType == AuthLogin {
		if err := cl.Login(ctx); err != nil {
			return err
		}
		if code, b, err = try(); err != nil {
			return err
		}
	}
	if code == 401 || (code == 403 && !bytes.Contains(b, []byte("security_exception"))) {
		return ErrAuth
	}
	if code == 302 || bytes.HasPrefix(bytes.TrimSpace(b), []byte("<")) {
		return ErrAuth // redirected to a sign-in page
	}
	if code >= 300 {
		return fmt.Errorf("log console %d: %s", code, clip(string(b), 400))
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return fmt.Errorf("log console answered something that is not JSON: %s", clip(string(b), 200))
		}
	}
	return nil
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// TestResult of a connection test.
type TestResult struct {
	AuthOK     bool   `json:"auth_ok"`
	User       string `json:"user"`
	Version    string `json:"version"`
	DocsHour   int64  `json:"docs_last_hour"`
	Message    string `json:"message"`
	DurationOK bool   `json:"duration_field_found"`
}

// Test checks the credentials, the index pattern and the duration field.
func (cl *Client) Test(ctx context.Context) (*TestResult, error) {
	out := &TestResult{}
	var count struct {
		Count int64 `json:"count"`
	}
	q := map[string]any{"query": map[string]any{"range": map[string]any{cl.C.TimeField: map[string]any{"gte": "now-1h"}}}}
	if err := cl.call(ctx, "POST", cl.C.Index+"/_count", q, &count); err != nil {
		return out, err
	}
	out.AuthOK = true
	out.DocsHour = count.Count
	if cl.C.DurationField != "" {
		f, err := cl.resolve(ctx)
		if err == nil && f[cl.C.DurationField] != "" {
			out.DurationOK = true
		}
	}
	switch {
	case count.Count == 0:
		out.Message = "signed in; the index pattern matched no document in the last hour"
	default:
		out.Message = fmt.Sprintf("signed in; %d documents in the last hour", count.Count)
	}
	return out, nil
}

// resolve finds, for each configured field, the name that can be aggregated (the field or its .keyword).
func (cl *Client) resolve(ctx context.Context) (map[string]string, error) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.fields != nil {
		return cl.fields, nil
	}
	var names []string
	for _, f := range []string{cl.C.LevelField, cl.C.MessageField, cl.C.ServiceField, cl.C.DurationField, cl.C.IDField} {
		if f != "" {
			names = append(names, f, f+".keyword")
		}
	}
	out := map[string]string{}
	if len(names) == 0 {
		cl.fields = out
		return out, nil
	}
	var caps struct {
		Fields map[string]map[string]struct {
			Type         string `json:"type"`
			Aggregatable bool   `json:"aggregatable"`
		} `json:"fields"`
	}
	if err := cl.call(ctx, "GET", cl.C.Index+"/_field_caps?fields="+strings.Join(names, ","), nil, &caps); err != nil {
		return nil, err
	}
	agg := func(n string) (string, bool) {
		for t, c := range caps.Fields[n] {
			if c.Aggregatable {
				return t, true
			}
		}
		return "", false
	}
	for _, f := range []string{cl.C.LevelField, cl.C.MessageField, cl.C.ServiceField, cl.C.DurationField, cl.C.IDField} {
		if f == "" {
			continue
		}
		if _, ok := agg(f); ok {
			out[f] = f
		} else if _, ok := agg(f + ".keyword"); ok {
			out[f] = f + ".keyword"
		}
	}
	cl.fields = out
	return out, nil
}

// Bucket is the log count of one interval.
type Bucket struct {
	T       int64            `json:"t"` // unix ms
	Count   int64            `json:"n"`
	ByLevel map[string]int64 `json:"levels,omitempty"`
	// Server timing of the documents of this interval, in ms.
	SrvN    int64   `json:"srv_n,omitempty"`
	SrvMean float64 `json:"srv_mean,omitempty"`
	SrvP95  float64 `json:"srv_p95,omitempty"`
}

// MsgCount is one message and its count.
type MsgCount struct {
	Message string `json:"message"`
	Count   int64  `json:"count"`
}

// Entry is one log document (only the configured fields).
type Entry struct {
	Time     string   `json:"time"`
	Level    string   `json:"level"`
	Service  string   `json:"service"`
	Message  string   `json:"message"`
	Duration *float64 `json:"duration_ms,omitempty"`
	ID       string   `json:"id,omitempty"`
}

// Timing is the summary of the server duration field, in ms.
type Timing struct {
	Count int64   `json:"count"`
	Mean  float64 `json:"mean"`
	P50   float64 `json:"p50"`
	P95   float64 `json:"p95"`
	P99   float64 `json:"p99"`
	Max   float64 `json:"max"`
}

// Matched compares each request with its own log document (joined by the correlation id).
type Matched struct {
	Requests     int     `json:"requests"`
	Found        int     `json:"found"`
	ClientP50    float64 `json:"client_p50"`
	ClientP95    float64 `json:"client_p95"`
	ServerP50    float64 `json:"server_p50"`
	ServerP95    float64 `json:"server_p95"`
	OverheadMean float64 `json:"overhead_mean"`
	OverheadP95  float64 `json:"overhead_p95"`
}

// Result of a fetch.
type Result struct {
	From        time.Time        `json:"from"`
	To          time.Time        `json:"to"`
	Index       string           `json:"index"`
	Query       string           `json:"query"`
	Total       int64            `json:"total"`
	IntervalSec int              `json:"interval_sec"`
	Buckets     []Bucket         `json:"buckets"`
	TopMessages []MsgCount       `json:"top_messages"`
	TopErrors   []MsgCount       `json:"top_errors"`
	Levels      map[string]int64 `json:"levels"`
	Entries     []Entry          `json:"entries"`
	Server      *Timing          `json:"server,omitempty"`
	Matched     *Matched         `json:"matched,omitempty"`
	DiscoverURL string           `json:"discover_url"`
	Note        string           `json:"note,omitempty"`
}

// Query joins the base query and the run's filter, each written plainly or in the search syntax (see Normalize).
func (cl *Client) Query(extra string) string { return Combine(cl.C.BaseQuery, extra) }

// Combine is the search of a connection's base filter and an API's filter: both converted, joined with AND.
func Combine(base, extra string) string {
	var parts []string
	for _, q := range []string{base, extra} {
		if q = Normalize(strings.TrimSpace(q)); q != "" {
			parts = append(parts, "("+q+")")
		}
	}
	return strings.Join(parts, " AND ")
}

func (cl *Client) filter(from, to time.Time, q string, more ...any) map[string]any {
	must := []any{map[string]any{"range": map[string]any{cl.C.TimeField: map[string]any{
		"gte": from.UTC().Format(time.RFC3339Nano), "lte": to.UTC().Format(time.RFC3339Nano), "format": "strict_date_optional_time"}}}}
	if q != "" {
		must = append(must, map[string]any{"query_string": map[string]any{"query": q, "analyze_wildcard": true}})
	}
	must = append(must, more...)
	return map[string]any{"bool": map[string]any{"filter": must}}
}

// Interval keeps the histogram at MaxBuckets points or fewer (at least 1 s).
func Interval(from, to time.Time) int {
	sec := int(math.Ceil(to.Sub(from).Seconds() / MaxBuckets))
	if sec < 1 {
		sec = 1
	}
	return sec
}

// SearchBody builds the main query (exported for tests).
func (cl *Client) SearchBody(from, to time.Time, q string, f map[string]string) map[string]any {
	iv := Interval(from, to)
	hist := map[string]any{"date_histogram": map[string]any{"field": cl.C.TimeField, "fixed_interval": strconv.Itoa(iv) + "s",
		"min_doc_count": 0, "extended_bounds": map[string]any{"min": from.UnixMilli(), "max": to.UnixMilli()}}}
	aggs := map[string]any{"hist": hist}
	if lf := f[cl.C.LevelField]; lf != "" {
		hist["aggs"] = map[string]any{"lvl": map[string]any{"terms": map[string]any{"field": lf, "size": 10}}}
		aggs["levels"] = map[string]any{"terms": map[string]any{"field": lf, "size": 20}}
	}
	if mf := f[cl.C.MessageField]; mf != "" {
		aggs["top"] = map[string]any{"terms": map[string]any{"field": mf, "size": 10}}
		if lf := f[cl.C.LevelField]; lf != "" {
			aggs["errors"] = map[string]any{"filter": map[string]any{"terms": map[string]any{lf: []string{"ERROR", "error", "FATAL", "fatal", "CRITICAL"}}},
				"aggs": map[string]any{"top": map[string]any{"terms": map[string]any{"field": mf, "size": 10}}}}
		}
	}
	src := []string{cl.C.TimeField}
	for _, x := range []string{cl.C.LevelField, cl.C.MessageField, cl.C.ServiceField, cl.C.DurationField, cl.C.IDField} {
		if x != "" {
			src = append(src, x)
		}
	}
	return map[string]any{"size": MaxEntries, "track_total_hits": true, "sort": []any{map[string]any{cl.C.TimeField: "asc"}},
		"_source": src, "query": cl.filter(from, to, q), "aggs": aggs}
}

type esHit struct {
	Source map[string]any   `json:"_source"`
	Fields map[string][]any `json:"fields"`
}

type esResp struct {
	Hits struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []esHit `json:"hits"`
	} `json:"hits"`
	Aggregations map[string]json.RawMessage `json:"aggregations"`
}

type termsAgg struct {
	Buckets []struct {
		Key      any   `json:"key"`
		DocCount int64 `json:"doc_count"`
	} `json:"buckets"`
}

// Fetch reads the logs of [from, to] (the margin is added here). client maps correlation ids to the client
// latency in ms of the request that returned them, to compare each request with its own log.
func (cl *Client) Fetch(ctx context.Context, from, to time.Time, extra string, client map[string]float64) (*Result, error) {
	m := time.Duration(cl.C.MarginSec) * time.Second
	from, to = from.Add(-m), to.Add(m)
	q := cl.Query(extra)
	f, err := cl.resolve(ctx)
	if err != nil {
		return nil, err
	}
	out := &Result{From: from, To: to, Index: cl.C.Index, Query: q, IntervalSec: Interval(from, to), Levels: map[string]int64{},
		DiscoverURL: cl.DiscoverURL(from, to, q)}
	var r esResp
	if err := cl.call(ctx, "POST", cl.C.Index+"/_search", cl.SearchBody(from, to, q, f), &r); err != nil {
		return nil, err
	}
	out.Total = r.Hits.Total.Value
	var hist struct {
		Buckets []struct {
			Key      int64    `json:"key"`
			DocCount int64    `json:"doc_count"`
			Lvl      termsAgg `json:"lvl"`
		} `json:"buckets"`
	}
	_ = json.Unmarshal(r.Aggregations["hist"], &hist)
	idx := map[int64]int{}
	for _, b := range hist.Buckets {
		bk := Bucket{T: b.Key, Count: b.DocCount}
		if len(b.Lvl.Buckets) > 0 {
			bk.ByLevel = map[string]int64{}
			for _, l := range b.Lvl.Buckets {
				bk.ByLevel[fmt.Sprint(l.Key)] = l.DocCount
			}
		}
		idx[b.Key] = len(out.Buckets)
		out.Buckets = append(out.Buckets, bk)
	}
	terms := func(name string) []MsgCount {
		var t termsAgg
		raw := r.Aggregations[name]
		if name == "errors" {
			var e struct {
				Top termsAgg `json:"top"`
			}
			_ = json.Unmarshal(raw, &e)
			t = e.Top
		} else {
			_ = json.Unmarshal(raw, &t)
		}
		var mc []MsgCount
		for _, b := range t.Buckets {
			mc = append(mc, MsgCount{clip(fmt.Sprint(b.Key), 300), b.DocCount})
		}
		return mc
	}
	out.TopMessages, out.TopErrors = terms("top"), terms("errors")
	for _, l := range terms("levels") {
		out.Levels[l.Message] = l.Count
	}
	for _, h := range r.Hits.Hits {
		e := Entry{Time: str(get(h.Source, cl.C.TimeField)), Level: str(get(h.Source, cl.C.LevelField)),
			Service: str(get(h.Source, cl.C.ServiceField)), Message: clip(str(get(h.Source, cl.C.MessageField)), 1000), ID: str(get(h.Source, cl.C.IDField))}
		if v, ok := num(get(h.Source, cl.C.DurationField)); ok {
			v = cl.toMS(v)
			e.Duration = &v
		}
		out.Entries = append(out.Entries, e)
	}
	if df := f[cl.C.DurationField]; cl.C.DurationField != "" {
		if df == "" {
			out.Note = "the duration field " + cl.C.DurationField + " was not found in " + cl.C.Index
		} else if err := cl.serverTiming(ctx, from, to, q, df, f[cl.C.IDField], out, idx, client); err != nil {
			out.Note = "server timing: " + err.Error()
		}
	}
	return out, nil
}

func (cl *Client) toMS(v float64) float64 {
	if cl.C.DurationUnit == "ms" {
		return v
	}
	return v * 1000
}

// serverTiming reads the duration field as doc values (it may be a numeric string, as duration_seconds is)
// and aggregates it here: per interval, over the window and, with correlation ids, per request.
func (cl *Client) serverTiming(ctx context.Context, from, to time.Time, q, df, idf string, out *Result, idx map[int64]int, client map[string]float64) error {
	fields := []any{cl.C.TimeField, df}
	if idf != "" {
		fields = append(fields, idf)
	}
	body := map[string]any{"size": MaxValues, "_source": false, "docvalue_fields": fields, "sort": []any{map[string]any{cl.C.TimeField: "asc"}},
		"query": cl.filter(from, to, q, map[string]any{"exists": map[string]any{"field": df}})}
	var r esResp
	if err := cl.call(ctx, "POST", cl.C.Index+"/_search", body, &r); err != nil {
		return err
	}
	var all []float64
	per := map[int][]float64{}
	byID := map[string]float64{}
	ivMS := int64(out.IntervalSec) * 1000
	for _, h := range r.Hits.Hits {
		v, ok := num(first(h.Fields[df]))
		if !ok {
			continue
		}
		v = cl.toMS(v)
		all = append(all, v)
		if t, err := time.Parse(time.RFC3339Nano, str(first(h.Fields[cl.C.TimeField]))); err == nil {
			// fixed_interval buckets are aligned on multiples of the interval since the epoch
			if i, ok := idx[t.UnixMilli()-t.UnixMilli()%ivMS]; ok {
				per[i] = append(per[i], v)
			}
		}
		if idf != "" {
			if id := str(first(h.Fields[idf])); id != "" {
				byID[id] = v
			}
		}
	}
	if len(all) == 0 {
		out.Note = "no server timing found"
		return nil
	}
	out.Server = summarize(all)
	for i, vs := range per {
		s := summarize(vs)
		out.Buckets[i].SrvN, out.Buckets[i].SrvMean, out.Buckets[i].SrvP95 = s.Count, s.Mean, s.P95
	}
	if len(client) > 0 {
		m := &Matched{Requests: len(client)}
		var cs, ss, ov []float64
		for id, c := range client {
			if s, ok := byID[id]; ok {
				m.Found++
				cs, ss, ov = append(cs, c), append(ss, s), append(ov, c-s)
			}
		}
		if m.Found > 0 {
			c, s, o := summarize(cs), summarize(ss), summarize(ov)
			m.ClientP50, m.ClientP95, m.ServerP50, m.ServerP95, m.OverheadMean, m.OverheadP95 = c.P50, c.P95, s.P50, s.P95, o.Mean, o.P95
		}
		out.Matched = m
	}
	return nil
}

func summarize(v []float64) *Timing {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	t := &Timing{Count: int64(len(s))}
	if len(s) == 0 {
		return t
	}
	var sum float64
	for _, x := range s {
		sum += x
	}
	p := func(q float64) float64 { return s[int(math.Ceil(q*float64(len(s))))-1] }
	t.Mean, t.P50, t.P95, t.P99, t.Max = sum/float64(len(s)), p(0.5), p(0.95), p(0.99), s[len(s)-1]
	return t
}

func first(v []any) any {
	if len(v) == 0 {
		return nil
	}
	return v[0]
}

func get(m map[string]any, path string) any {
	if path == "" || m == nil {
		return nil
	}
	if v, ok := m[path]; ok {
		return v
	}
	var cur any = m
	for _, p := range strings.Split(path, ".") {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[p]
	}
	return cur
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

func num(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(strings.ReplaceAll(x, ",", ".")), 64)
		return f, err == nil
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

// DiscoverURL opens the same window and query in the console.
func (cl *Client) DiscoverURL(from, to time.Time, q string) string {
	esc := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "!", "!!"), "'", "!'") }
	g := fmt.Sprintf("(time:(from:'%s',to:'%s'))", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	a := fmt.Sprintf("(query:(language:lucene,query:'%s'))", esc(q))
	return cl.C.BaseURL + "/app/discover#/?_g=" + url.QueryEscape(g) + "&_a=" + url.QueryEscape(a)
}
