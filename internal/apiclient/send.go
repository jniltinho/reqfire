package apiclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/probe"
)

// Timing is where a request's time went, in milliseconds.
type Timing struct {
	DNS      float64 `json:"dns_ms"`
	Connect  float64 `json:"connect_ms"`
	TLS      float64 `json:"tls_ms"`
	TTFB     float64 `json:"ttfb_ms"`
	Transfer float64 `json:"transfer_ms"`
	Total    float64 `json:"total_ms"`
}

// Cookie is a cookie a response set.
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Domain   string `json:"domain,omitempty"`
	Path     string `json:"path,omitempty"`
	Expires  string `json:"expires,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	HTTPOnly bool   `json:"http_only,omitempty"`
}

// CheckResult is one evaluated check.
type CheckResult struct {
	Check  Check  `json:"check"`
	Passed bool   `json:"passed"`
	Reason string `json:"reason,omitempty"`
}

// CaptureResult is one capture after a response.
type CaptureResult struct {
	Capture Capture `json:"capture"`
	Found   bool    `json:"found"`
	Value   string  `json:"-"`
	Shown   string  `json:"value,omitempty"` // the value, or the mask when it goes to a secret variable
	Note    string  `json:"note,omitempty"`
	Saved   bool    `json:"saved"`
}

// Response is what came back, as the console shows it.
type Response struct {
	Status      int             `json:"status"`
	StatusText  string          `json:"status_text"`
	Proto       string          `json:"proto,omitempty"`
	Headers     []KV            `json:"headers,omitempty"`
	Cookies     []Cookie        `json:"cookies,omitempty"`
	ContentType string          `json:"content_type,omitempty"`
	Body        string          `json:"body,omitempty"`        // text bodies
	BodyBase64  string          `json:"body_base64,omitempty"` // other bodies
	Size        int64           `json:"size"`                  // the declared length, or the bytes read
	SizeKnown   bool            `json:"size_known"`            // false: the body was cut and its length was not declared
	Truncated   bool            `json:"truncated"`
	Timing      Timing          `json:"timing"`
	RemoteAddr  string          `json:"remote_addr,omitempty"`
	TLS         *probe.TLSInfo  `json:"tls,omitempty"`
	Error       string          `json:"error,omitempty"`
	ErrorClass  string          `json:"error_class,omitempty"`
	Checks      []CheckResult   `json:"checks,omitempty"`
	Captures    []CaptureResult `json:"captures,omitempty"`
	Warnings    []string        `json:"warnings,omitempty"`
	Unresolved  []string        `json:"unresolved,omitempty"`

	raw []byte
}

// Raw is the body as read (at most the limit).
func (r *Response) Raw() []byte { return r.raw }

func ms(us int64) float64 { return float64(us) / 1000 }

// Send sends a prepared request through the policy and reads the answer within the response budget. jar (may be
// nil) is the tab's cookie session. ctx cancels it.
func Send(ctx context.Context, pol Policy, p *Prepared, responseBytes int64, jar http.CookieJar) *Response {
	tr := pol.Transport()
	defer tr.CloseIdleConnections()
	c := pol.Client(tr, p.Follow)
	c.Jar = jar
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()
	out := &Response{Warnings: p.Warnings, Unresolved: p.Unresolved}
	req, err := p.Request(ctx)
	if err != nil {
		out.Error, out.ErrorClass = err.Error(), RefusedInput
		return out
	}
	if responseBytes <= 0 {
		responseBytes = 5 << 20
	}
	var buf bytes.Buffer
	res, resp := engine.Trip(c, req, func(resp *http.Response) (int64, bool, error) {
		n, err := io.Copy(&buf, io.LimitReader(resp.Body, responseBytes+1))
		if n > responseBytes {
			// over the budget: stop reading, the connection is dropped with the body
			buf.Truncate(int(responseBytes))
			return n, true, nil
		}
		return n, false, err
	})
	out.Timing = Timing{ms(res.DNS), ms(res.Connect), ms(res.TLS), ms(res.TTFB), ms(res.Transfer), ms(res.Total)}
	out.RemoteAddr = res.RemoteAddr
	if res.ErrClass != "" {
		out.ErrorClass, out.Error = res.ErrClass, res.Detail
		if r, ok := AsRefusal(unwrapRefusal(res.Detail)); ok {
			out.ErrorClass = r.Class
		}
		if ctx.Err() == context.DeadlineExceeded && out.ErrorClass != "timeout" {
			out.ErrorClass = "timeout"
		}
		if resp == nil {
			return out
		}
	}
	out.Status, out.StatusText, out.Proto = resp.StatusCode, http.StatusText(resp.StatusCode), resp.Proto
	out.ContentType = resp.Header.Get("Content-Type")
	out.TLS = probe.TLSOf(resp.TLS)
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		for _, v := range resp.Header[k] {
			out.Headers = append(out.Headers, KV{Name: k, Value: v})
		}
	}
	for _, ck := range resp.Cookies() {
		c := Cookie{Name: ck.Name, Value: ck.Value, Domain: ck.Domain, Path: ck.Path, Secure: ck.Secure, HTTPOnly: ck.HttpOnly}
		if !ck.Expires.IsZero() {
			c.Expires = ck.Expires.UTC().Format(time.RFC3339)
		}
		out.Cookies = append(out.Cookies, c)
	}
	out.Truncated = res.Truncated
	out.raw = buf.Bytes()
	out.Size, out.SizeKnown = res.Bytes, true
	if res.Truncated {
		out.Size, out.SizeKnown = responseBytes, false
		if resp.ContentLength >= 0 {
			out.Size, out.SizeKnown = resp.ContentLength, true
		}
	}
	if textual(out.ContentType, out.raw) {
		out.Body = string(out.raw)
	} else {
		out.BodyBase64 = b64(out.raw)
	}
	return out
}

// unwrapRefusal recognises a refusal of the dialer or the redirect rule from its text (the client wraps errors).
func unwrapRefusal(detail string) error {
	switch {
	case strings.Contains(detail, "is not allowed (loopback"):
		return refuse(RefusedAddr, "%s", detail)
	case strings.Contains(detail, "is not an authorized target"), strings.Contains(detail, "redirect to another host refused"):
		return refuse(RefusedHost, "%s", detail)
	}
	return nil
}

func textual(ct string, b []byte) bool {
	ct = lower(ct)
	if strings.HasPrefix(ct, "text/") || strings.Contains(ct, "json") || strings.Contains(ct, "xml") ||
		strings.Contains(ct, "javascript") || strings.Contains(ct, "x-www-form-urlencoded") || strings.Contains(ct, "graphql") {
		return utf8.Valid(b)
	}
	if ct == "" {
		return utf8.Valid(b) && !bytes.ContainsRune(b, 0)
	}
	return false
}

// StatusLine is "200 OK".
func (r *Response) StatusLine() string {
	if r.Status == 0 {
		return ""
	}
	return strconv.Itoa(r.Status) + " " + r.StatusText
}

func b64(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}
