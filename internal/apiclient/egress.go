// Package apiclient sends the manual requests of the API client: it prepares a request (inheritance, variables,
// authorization, body), checks where it may go (authorized targets, the address actually dialled, the hosts each
// secret is bound to), sends it with the engine's timing and reads the answer within the configured budget.
package apiclient

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
)

// Refusal classes (also the audit's error classes for refusals).
const (
	RefusedHost   = "refused_host"
	RefusedAddr   = "refused_address"
	RefusedSecret = "refused_secret"
	RefusedLimit  = "limit"
	RefusedInput  = "invalid"
)

// Refusal is a request that was not sent, and why.
type Refusal struct {
	Class  string
	Detail string
}

func (r *Refusal) Error() string { return r.Detail }

func refuse(class, format string, a ...any) *Refusal {
	return &Refusal{Class: class, Detail: fmt.Sprintf(format, a...)}
}

// AsRefusal returns the refusal inside err, if any.
func AsRefusal(err error) (*Refusal, bool) {
	var r *Refusal
	ok := errors.As(err, &r)
	return r, ok
}

// Resolver resolves host names (net.DefaultResolver; tests stub it).
type Resolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// Policy says where API client traffic may go: hosts in the authorized targets (exact or "*.domain"), schemes http,
// https, ws and wss, and never to a loopback, link-local (cloud metadata included), unspecified or multicast address
// unless that very address is an authorized target. Proxies from the environment are never used.
type Policy struct {
	Targets []string // normalized authorized hosts
	// AnyHost skips the hostname layer (Settings → API client): the address layer still applies.
	AnyHost  bool
	Resolver Resolver
	// TLS is the client TLS configuration (nil: the system's roots); tests trust their own servers with it.
	TLS *tls.Config
}

// HostCheck is the hostname layer, the same rule as runs and probes.
func (p Policy) HostCheck(host string) error {
	h := strings.ToLower(strings.Trim(host, "[]"))
	if p.AnyHost && h != "" {
		return nil
	}
	for _, t := range p.Targets {
		if t == h || (strings.HasPrefix(t, "*.") && strings.HasSuffix(h, t[1:])) {
			return nil
		}
	}
	return refuse(RefusedHost, "the host %s is not an authorized target: an administrator must authorize it in Settings (or `reqfire target add %s`), or let the API client reach any host (Settings → API client)", h, h)
}

// CheckURL checks a URL's scheme and host before anything is sent.
func (p Policy) CheckURL(u *url.URL) error {
	switch u.Scheme {
	case "http", "https", "ws", "wss":
	default:
		return refuse(RefusedInput, "the scheme %q is not allowed: use http, https, ws or wss", u.Scheme)
	}
	if u.Hostname() == "" {
		return refuse(RefusedInput, "the URL has no host")
	}
	return p.HostCheck(u.Hostname())
}

// literal tells whether ip is itself an authorized target.
func (p Policy) literal(ip net.IP) bool {
	s := ip.String()
	for _, t := range p.Targets {
		if t == s {
			return true
		}
	}
	return false
}

// AddrAllowed is the address layer.
func (p Policy) AddrAllowed(ip net.IP) error {
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast() {
		if !p.literal(ip) {
			return refuse(RefusedAddr, "the address %s is not allowed (loopback, link-local or metadata): authorize that exact address to use it", ip)
		}
	}
	return nil
}

// DialContext resolves the host itself, checks every address and dials a checked one, so nothing can change
// between the check and the connection.
func (p Policy) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		r := p.Resolver
		if r == nil {
			r = net.DefaultResolver
		}
		// the lookup happens here, not in net/http: tell the request's trace so its DNS time is measured
		trace := httptrace.ContextClientTrace(ctx)
		if trace != nil && trace.DNSStart != nil {
			trace.DNSStart(httptrace.DNSStartInfo{Host: host})
		}
		as, err := r.LookupIPAddr(ctx, host)
		if trace != nil && trace.DNSDone != nil {
			trace.DNSDone(httptrace.DNSDoneInfo{Addrs: as, Err: err})
		}
		if err != nil {
			return nil, err
		}
		for _, a := range as {
			ips = append(ips, a.IP)
		}
	}
	if len(ips) == 0 {
		return nil, &net.DNSError{Err: "no address", Name: host, IsNotFound: true}
	}
	var first error
	d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	for _, ip := range ips {
		if err := p.AddrAllowed(ip); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		if first == nil {
			first = err
		}
	}
	return nil, first
}

// Transport is a connection pool that dials through the policy and ignores proxy settings.
func (p Policy) Transport() *http.Transport {
	return &http.Transport{
		Proxy:               nil,
		DialContext:         p.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        8,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
		TLSClientConfig:     p.TLS,
	}
}

// Client wraps a transport with the engine's redirect rule (same host only, checked again) and this policy.
func (p Policy) Client(tr *http.Transport, follow bool) *http.Client {
	return engine.NewClient(tr, follow, p.HostCheck)
}

// ErrorClass maps a send error to the audit's error class, never its raw text.
func ErrorClass(err error) string {
	if err == nil {
		return ""
	}
	if r, ok := AsRefusal(err); ok {
		return r.Class
	}
	var dnsErr *net.DNSError
	switch {
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &dnsErr):
		return "dns"
	}
	return "other"
}

// CheckHostHeader refuses a Host header that names another host than the URL (it would let a request reach a host
// the checks never saw).
func CheckHostHeader(u *url.URL, name, value string) error {
	if !strings.EqualFold(name, "Host") {
		return nil
	}
	v := strings.ToLower(strings.TrimSpace(value))
	if v == strings.ToLower(u.Host) || v == strings.ToLower(u.Hostname()) {
		return nil
	}
	return refuse(RefusedInput, "the header Host: %s differs from the URL's host %s", value, u.Host)
}
