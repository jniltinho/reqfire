package apiclient

import (
	"fmt"
	"net/textproto"
	"strconv"
	"strings"

	"github.com/jniltinho/reqfire/internal/engine"
)

// Evaluate runs the checks and the captures of a prepared request on its response (captures are found, not saved:
// the caller writes them to the environment).
func Evaluate(p *Prepared, r *Response) {
	if r.ErrorClass != "" && r.Status == 0 {
		for _, c := range p.Checks {
			r.Checks = append(r.Checks, CheckResult{Check: c, Reason: "no response"})
		}
		for _, c := range p.Captures {
			r.Captures = append(r.Captures, CaptureResult{Capture: c, Note: "no response"})
		}
		return
	}
	var doc any
	var docErr error
	docDone := false
	json := func() (any, string) {
		if !docDone {
			doc, docErr = engine.DecodeJSON(r.raw)
			docDone = true
		}
		if r.Truncated {
			return nil, "response truncated"
		}
		if docErr != nil {
			return nil, "response is not JSON"
		}
		return doc, ""
	}
	header := func(name string) ([]string, bool) {
		var vs []string
		k := textproto.CanonicalMIMEHeaderKey(name)
		for _, h := range r.Headers {
			if textproto.CanonicalMIMEHeaderKey(h.Name) == k {
				vs = append(vs, h.Value)
			}
		}
		return vs, len(vs) > 0
	}
	for _, c := range p.Checks {
		res := CheckResult{Check: c}
		switch c.Kind {
		case "status":
			res.Reason = checkStatus(c, r.Status)
		case "header":
			vs, ok := header(c.Path)
			switch {
			case !ok:
				res.Reason = c.Path + " is missing"
			case c.Op == "equals" && !contains(vs, c.Value):
				res.Reason = fmt.Sprintf("%s is %s, expected %s", c.Path, strings.Join(vs, ", "), c.Value)
			}
		case "json":
			d, why := json()
			if why != "" {
				res.Reason = why
				break
			}
			a := engine.Assertion{Path: c.Path, Op: c.Op, Value: jsonValue(c.Value)}
			if c.Op == "" {
				a.Op = "equals"
			}
			res.Reason = a.Check(d)
		case "time":
			lim, err := strconv.ParseFloat(strings.TrimSpace(c.Value), 64)
			if err != nil {
				res.Reason = "the time limit is not a number"
			} else if r.Timing.Total >= lim {
				res.Reason = fmt.Sprintf("took %.0f ms, expected below %.0f ms", r.Timing.Total, lim)
			}
		default:
			res.Reason = "unknown check " + c.Kind
		}
		res.Passed = res.Reason == ""
		r.Checks = append(r.Checks, res)
	}
	for _, c := range p.Captures {
		res := CaptureResult{Capture: c}
		switch c.From {
		case "header":
			if vs, ok := header(c.Path); ok {
				res.Found, res.Value = true, vs[0]
			} else {
				res.Note = "the header " + c.Path + " is missing"
			}
		default:
			d, why := json()
			if why != "" {
				res.Note = why
				break
			}
			v, ok := engine.Lookup(d, c.Path)
			switch {
			case !ok:
				res.Note = c.Path + " was not found"
			case v == nil:
				res.Note = c.Path + " is null"
			default:
				res.Found, res.Value = true, engine.Text(v)
				if res.Value == "" {
					res.Note = c.Path + " is empty"
				}
			}
		}
		r.Captures = append(r.Captures, res)
	}
}

func contains(vs []string, v string) bool {
	for _, x := range vs {
		if x == v {
			return true
		}
	}
	return false
}

// jsonValue reads an expected value typed in a check: JSON when it parses (numbers, true, null, objects), else text.
func jsonValue(s string) any {
	if v, err := engine.DecodeJSON([]byte(s)); err == nil {
		return v
	}
	return s
}

func checkStatus(c Check, status int) string {
	v := strings.TrimSpace(c.Value)
	if lo, hi, ok := strings.Cut(v, "-"); ok {
		a, e1 := strconv.Atoi(strings.TrimSpace(lo))
		b, e2 := strconv.Atoi(strings.TrimSpace(hi))
		if e1 != nil || e2 != nil {
			return "the status range is not valid"
		}
		if status < a || status > b {
			return fmt.Sprintf("status is %d, expected %d to %d", status, a, b)
		}
		return ""
	}
	if strings.HasSuffix(v, "xx") && len(v) == 3 {
		if strconv.Itoa(status)[:1] != v[:1] {
			return fmt.Sprintf("status is %d, expected %s", status, v)
		}
		return ""
	}
	for _, x := range strings.Split(v, ",") {
		if strings.TrimSpace(x) == strconv.Itoa(status) {
			return ""
		}
	}
	return fmt.Sprintf("status is %d, expected %s", status, v)
}
