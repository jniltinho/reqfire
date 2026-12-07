// Package engine generates concurrent HTTP load and measures every request.
package engine

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Variant is one body of a scenario.
type Variant struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Assertion checks a JSON path of the response body.
type Assertion struct {
	Path  string `json:"path"`
	Op    string `json:"op"` // equals | not_equals | exists | contains
	Value any    `json:"value,omitempty"`
}

// Header is one request header.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Request is a scenario fully resolved, secrets included: what the agents send.
type Request struct {
	Name            string        `json:"name"`
	Type            string        `json:"type"`
	Method          string        `json:"method"`
	URL             string        `json:"url"`
	Headers         []Header      `json:"headers"`
	Variants        []Variant     `json:"variants"`
	VariantMode     string        `json:"variant_mode"`
	Expect          string        `json:"expect"`
	BodyContains    string        `json:"body_contains"`
	Assertions      []Assertion   `json:"assertions"`
	Outcomes        []string      `json:"outcomes"`
	Timeout         time.Duration `json:"timeout"`
	FollowRedirects bool          `json:"follow_redirects"`
	// Correlate is the response path of an id that also appears in the application logs.
	Correlate string `json:"correlate"`
	Weight    int    `json:"weight"`

	seq     atomic.Int64
	rot     atomic.Int64
	expects []statusRange
}

type statusRange struct{ lo, hi int }

// ParseExpect reads "2xx", "200,201", "200-299" (default 2xx).
func ParseExpect(s string) ([]statusRange, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		s = "2xx"
	}
	var out []statusRange
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(strings.ToLower(p))
		switch {
		case len(p) == 3 && strings.HasSuffix(p, "xx") && p[0] >= '1' && p[0] <= '5':
			d := int(p[0]-'0') * 100
			out = append(out, statusRange{d, d + 99})
		case strings.Contains(p, "-"):
			a, b, _ := strings.Cut(p, "-")
			lo, e1 := strconv.Atoi(a)
			hi, e2 := strconv.Atoi(b)
			if e1 != nil || e2 != nil || lo > hi {
				return nil, fmt.Errorf("expected status %q is not valid", p)
			}
			out = append(out, statusRange{lo, hi})
		default:
			n, err := strconv.Atoi(p)
			if err != nil || n < 100 || n > 599 {
				return nil, fmt.Errorf("expected status %q is not valid", p)
			}
			out = append(out, statusRange{n, n})
		}
	}
	return out, nil
}

func (r *Request) prepare() error {
	e, err := ParseExpect(r.Expect)
	if err != nil {
		return err
	}
	r.expects = e
	if r.Method == "" {
		r.Method = "GET"
	}
	if r.Timeout <= 0 {
		r.Timeout = 30 * time.Second
	}
	if len(r.Variants) == 0 {
		r.Variants = []Variant{{Name: "default"}}
	}
	return nil
}

func (r *Request) expected(status int) bool {
	for _, x := range r.expects {
		if status >= x.lo && status <= x.hi {
			return true
		}
	}
	return false
}

// pickVariant returns the body of this request (rotation by default).
func (r *Request) pickVariant(rnd func(int) int) *Variant {
	if len(r.Variants) == 1 {
		return &r.Variants[0]
	}
	if r.VariantMode == "random" {
		return &r.Variants[rnd(len(r.Variants))]
	}
	return &r.Variants[int(r.rot.Add(1)-1)%len(r.Variants)]
}

// NeedsBody tells whether the response body must be kept for checks.
func (r *Request) NeedsBody() bool {
	return r.BodyContains != "" || len(r.Assertions) > 0 || len(r.Outcomes) > 0 || r.Correlate != ""
}

// Expand replaces the placeholders {{uuid}}, {{seq}}, {{agent}}, {{now}} and {{randInt a b}}.
func Expand(s string, seq int64, agent int) string {
	if !strings.Contains(s, "{{") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, "{{")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		j := strings.Index(s[i:], "}}")
		if j < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		tok := strings.TrimSpace(s[i+2 : i+j])
		b.WriteString(placeholder(tok, seq, agent, s[i:i+j+2]))
		s = s[i+j+2:]
	}
}

func placeholder(tok string, seq int64, agent int, raw string) string {
	f := strings.Fields(tok)
	if len(f) == 0 {
		return raw
	}
	switch f[0] {
	case "uuid":
		return uuid4()
	case "seq":
		return strconv.FormatInt(seq, 10)
	case "agent":
		return strconv.Itoa(agent)
	case "now":
		return time.Now().UTC().Format(time.RFC3339Nano)
	case "randInt":
		if len(f) == 3 {
			a, e1 := strconv.ParseInt(f[1], 10, 64)
			z, e2 := strconv.ParseInt(f[2], 10, 64)
			if e1 == nil && e2 == nil && z >= a {
				n, _ := rand.Int(rand.Reader, big.NewInt(z-a+1))
				return strconv.FormatInt(a+n.Int64(), 10)
			}
		}
	}
	return raw
}

func uuid4() string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = u[6]&0x0f | 0x40
	u[8] = u[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:])
}

// lookup follows a dotted path ("a.b.0.c") through decoded JSON.
func lookup(doc any, path string) (any, bool) {
	cur := doc
	if path == "" {
		return cur, true
	}
	for _, part := range strings.Split(path, ".") {
		switch v := cur.(type) {
		case map[string]any:
			x, ok := v[part]
			if !ok {
				return nil, false
			}
			cur = x
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(v) {
				return nil, false
			}
			cur = v[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

func canon(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// Check applies one assertion to a decoded document; it returns "" when it holds, otherwise why not.
func (a Assertion) Check(doc any) string {
	got, ok := lookup(doc, a.Path)
	switch a.Op {
	case "exists":
		if !ok {
			return a.Path + " is missing"
		}
		return ""
	case "not_equals":
		if ok && canon(got) == canon(a.Value) {
			return fmt.Sprintf("%s is %s", a.Path, canon(got))
		}
		return ""
	case "contains":
		if !ok || !strings.Contains(canon(got), canon(a.Value)) {
			return fmt.Sprintf("%s does not contain %s", a.Path, canon(a.Value))
		}
		return ""
	default: // equals
		if !ok {
			return a.Path + " is missing"
		}
		if canon(got) != canon(a.Value) {
			return fmt.Sprintf("%s is %s, expected %s", a.Path, canon(got), canon(a.Value))
		}
		return ""
	}
}

// Lookup follows a dotted path ("a.b.0.c") through decoded JSON. found is false when the path is missing; a JSON
// null is found with a nil value, so missing, null and empty ("") can be told apart.
func Lookup(doc any, path string) (v any, found bool) { return lookup(doc, path) }

// DecodeJSON decodes a body keeping numbers exact, as the checks see it.
func DecodeJSON(b []byte) (any, error) { return decodeJSON(b) }

// Text renders a looked-up value as the checks compare it: strings as they are, anything else as JSON.
func Text(v any) string { return canon(v) }

// OutcomeValue reads an outcome field of a decoded document as text.
func OutcomeValue(doc any, path string) string {
	v, ok := lookup(doc, path)
	if !ok {
		return "(missing)"
	}
	s := canon(v)
	if len(s) > 60 {
		s = s[:60]
	}
	return s
}

func decodeJSON(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return v, err
}
