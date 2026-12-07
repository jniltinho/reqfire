package engine

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"
)

// Result is one measured request. Times are in microseconds.
type Result struct {
	Start      time.Time
	DNS        int64
	Connect    int64
	TLS        int64
	TTFB       int64
	Transfer   int64
	Total      int64
	Status     int
	Bytes      int64
	ErrClass   string // "" when the request succeeded
	Detail     string
	Reused     bool
	RemoteAddr string
	Proto      string
	TLSVersion string
	TLSState   *tls.ConnectionState // the negotiated TLS connection, kept only when the body is (probe)
	Header     http.Header
	Body       []byte // kept only when asked (checks, probe preview)
	Truncated  bool
	Outcomes   map[string]string
	CorrID     string
}

// Error classes.
const (
	ErrDNS       = "dns"
	ErrConnect   = "connect"
	ErrTLS       = "tls"
	ErrTimeout   = "timeout"
	ErrStatus    = "status"
	ErrAssertion = "assertion"
	ErrBody      = "body"
	ErrRead      = "read"
	ErrRedirect  = "redirect"
	ErrOther     = "other"
	errCancelled = "cancelled"
)

// HostCheck refuses hosts that are not authorized (nil allows every host).
type HostCheck func(host string) error

// NewTransport is one client's connection pool.
func NewTransport(keepAlive bool) *http.Transport {
	return &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		DialContext:         (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        4,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
		DisableKeepAlives:   !keepAlive,
		DisableCompression:  false,
	}
}

// NewClient wraps a transport with the redirect policy of a request and the host check.
func NewClient(tr *http.Transport, follow bool, check HostCheck) *http.Client {
	return &http.Client{Transport: tr, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !follow {
			return http.ErrUseLastResponse
		}
		if len(via) >= 5 {
			return errors.New("more than 5 redirects")
		}
		// a redirect never leads to another host than the one called
		if req.URL.Host != via[0].URL.Host {
			return &redirectErr{req.URL.Host}
		}
		if check != nil {
			return check(req.URL.Hostname())
		}
		return nil
	}}
}

type redirectErr struct{ host string }

func (e *redirectErr) Error() string { return "redirect to another host refused: " + e.host }

// Do sends one request and measures it. keep: how many body bytes to keep (0 = only what the checks need).
func Do(ctx context.Context, c *http.Client, r *Request, v *Variant, seq int64, agent int, keep int) Result {
	body := Expand(v.Body, seq, agent)
	u := Expand(r.URL, seq, agent)
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, u, rd)
	if err != nil {
		return Result{Start: time.Now(), ErrClass: ErrOther, Detail: err.Error()}
	}
	for _, h := range r.Headers {
		if strings.EqualFold(h.Name, "Host") {
			req.Host = h.Value
			continue
		}
		req.Header.Add(h.Name, Expand(h.Value, seq, agent))
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "reqfire")
	}
	need := keep
	if r.NeedsBody() && need < 1<<20 {
		need = 1 << 20
	}
	var buf bytes.Buffer
	res, resp := Trip(c, req, func(resp *http.Response) (int64, bool, error) {
		if need <= 0 {
			n, err := io.Copy(io.Discard, resp.Body)
			return n, false, err
		}
		n, err := io.Copy(&buf, io.LimitReader(resp.Body, int64(need)))
		if err != nil {
			return n, false, err
		}
		m, err := io.Copy(io.Discard, resp.Body)
		return n + m, m > 0, err
	})
	if resp == nil {
		return res
	}
	if keep > 0 {
		res.TLSState = resp.TLS
	}
	if res.ErrClass != "" {
		return res
	}
	if keep > 0 {
		b := buf.Bytes()
		if len(b) > keep {
			b, res.Truncated = b[:keep], true
		}
		res.Body = append([]byte(nil), b...)
	}
	if !r.expected(resp.StatusCode) {
		res.ErrClass, res.Detail = ErrStatus, resp.Status
		return res
	}
	if r.BodyContains != "" && !bytes.Contains(buf.Bytes(), []byte(r.BodyContains)) {
		res.ErrClass, res.Detail = ErrBody, "body does not contain the expected text"
		return res
	}
	if len(r.Assertions) > 0 || len(r.Outcomes) > 0 || r.Correlate != "" {
		doc, derr := decodeJSON(buf.Bytes())
		if r.Correlate != "" && derr == nil {
			if v, ok := lookup(doc, r.Correlate); ok && v != nil {
				res.CorrID = canon(v)
			}
		}
		if len(r.Outcomes) > 0 {
			res.Outcomes = map[string]string{}
			for _, p := range r.Outcomes {
				if derr != nil {
					res.Outcomes[p] = "(not JSON)"
				} else {
					res.Outcomes[p] = OutcomeValue(doc, p)
				}
			}
		}
		if len(r.Assertions) > 0 {
			if derr != nil {
				res.ErrClass, res.Detail = ErrAssertion, "response is not JSON"
				return res
			}
			for _, a := range r.Assertions {
				if why := a.Check(doc); why != "" {
					res.ErrClass, res.Detail = ErrAssertion, why
					return res
				}
			}
		}
	}
	return res
}

// BodyReader consumes a response body for Trip: it returns the bytes received, whether some were left out of what
// it kept, and the read error.
type BodyReader func(resp *http.Response) (n int64, truncated bool, err error)

// Trip sends a prepared request with c, traces where its time went (DNS, connect, TLS, first byte, transfer) and
// lets read consume the body (nil discards it). The response is returned with its body already consumed and closed;
// it is nil when the request failed before an answer. A failed read leaves the error class in the result.
func Trip(c *http.Client, req *http.Request, read BodyReader) (Result, *http.Response) {
	res := Result{Start: time.Now()}
	ctx := req.Context()
	var dnsStart, connStart, tlsStart time.Time
	t0 := time.Now()
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { dnsStart = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			if !dnsStart.IsZero() {
				res.DNS = time.Since(dnsStart).Microseconds()
			}
		},
		ConnectStart: func(string, string) { connStart = time.Now() },
		ConnectDone: func(_, _ string, err error) {
			if !connStart.IsZero() && err == nil {
				res.Connect = time.Since(connStart).Microseconds()
			}
		},
		TLSHandshakeStart: func() { tlsStart = time.Now() },
		TLSHandshakeDone: func(st tls.ConnectionState, err error) {
			if !tlsStart.IsZero() && err == nil {
				res.TLS = time.Since(tlsStart).Microseconds()
				res.TLSVersion = tls.VersionName(st.Version)
			}
		},
		GotConn: func(i httptrace.GotConnInfo) {
			res.Reused = i.Reused
			if i.Conn != nil {
				res.RemoteAddr = i.Conn.RemoteAddr().String()
			}
		},
		GotFirstResponseByte: func() { res.TTFB = time.Since(t0).Microseconds() },
	}
	req = req.WithContext(httptrace.WithClientTrace(ctx, trace))
	resp, err := c.Do(req)
	if err != nil {
		res.Total = time.Since(t0).Microseconds()
		res.ErrClass, res.Detail = classify(ctx, err)
		return res, nil
	}
	defer resp.Body.Close()
	res.Status, res.Proto, res.Header = resp.StatusCode, resp.Proto, resp.Header
	// a reused connection has no handshake to trace: the response still carries the connection's TLS state
	if res.TLSVersion == "" && resp.TLS != nil {
		res.TLSVersion = tls.VersionName(resp.TLS.Version)
	}
	if read == nil {
		read = func(resp *http.Response) (int64, bool, error) {
			n, err := io.Copy(io.Discard, resp.Body)
			return n, false, err
		}
	}
	n, trunc, err := read(resp)
	res.Bytes, res.Truncated = n, trunc
	res.Total = time.Since(t0).Microseconds()
	if res.TTFB > 0 {
		res.Transfer = res.Total - res.TTFB
	}
	if err != nil {
		res.ErrClass, res.Detail = classify(ctx, err)
		if res.ErrClass != ErrTimeout && res.ErrClass != errCancelled {
			res.ErrClass = ErrRead
		}
	}
	return res, resp
}

func classify(ctx context.Context, err error) (string, string) {
	msg := err.Error()
	var dnsErr *net.DNSError
	var opErr *net.OpError
	var re *redirectErr
	var tlsRec tls.RecordHeaderError
	var certErr *tls.CertificateVerificationError
	switch {
	case errors.As(err, &re):
		return ErrRedirect, msg
	case errors.Is(err, context.Canceled):
		return errCancelled, "cancelled"
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) || os.IsTimeout(err):
		return ErrTimeout, "no response within the timeout"
	case errors.As(err, &dnsErr):
		return ErrDNS, dnsErr.Error()
	case errors.As(err, &certErr) || errors.As(err, &tlsRec) || strings.Contains(msg, "tls:") || strings.Contains(msg, "x509:"):
		return ErrTLS, msg
	case errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET):
		return ErrConnect, msg
	case errors.As(err, &opErr) && opErr.Op == "dial":
		return ErrConnect, msg
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		msg = ue.Err.Error()
	}
	return ErrOther, msg
}
