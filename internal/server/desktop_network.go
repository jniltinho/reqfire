package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/service"
)

// network is the console of a desktop window served on the local network: a second listener on the same handler,
// started and stopped from Settings. Sign-in, permissions, origin checks and audit are the handler's, so they are
// the same for a browser of the network as for the window.
type network struct {
	// life makes a whole change (store, stop, start) one step: two at once would each start a listener, and only
	// the last would be known and ever stopped. It is never taken by a request the listener is waiting for.
	life sync.Mutex

	mu     sync.Mutex
	cancel context.CancelFunc // nil while nothing is served
	done   chan struct{}
	// why the stored choice is not being served: in_use, no_address, not_permitted, password, other; "" when it is,
	// or when it is off
	failure, detail string
	// realtime sessions opened through the network listener: stopping it ends them (a hijacked or streaming
	// connection is not ended by the HTTP server's graceful stop)
	sessions map[*service.RealtimeSession]struct{}
}

const networkOff = "network serving was turned off"

// networkGrace is how long requests in flight on the network listener get to finish when it stops.
var networkGrace = 5 * time.Second

// applyNetwork makes the listener match the choice: it stops what was served and, when the choice is on, serves it.
// A choice that cannot be served (the port is taken, the address is not here) leaves the window as it is and the
// reason in the state.
func (srv *Server) applyNetwork(n service.Network) {
	srv.desktop.net.life.Lock()
	defer srv.desktop.net.life.Unlock()
	srv.serveNetwork(n)
}

// serveNetwork is applyNetwork for a caller that holds net.life.
func (srv *Server) serveNetwork(n service.Network) {
	d := srv.desktop
	if d.stopNetwork() {
		srv.S.System("info", "network.stop", "", "the console is no longer served on the network")
	}
	if !n.Enabled {
		d.net.fail("", "")
		return
	}
	if srv.S.PendingAdmin() != nil {
		d.net.fail("password", "")
		srv.S.System("warn", "network.error", n.Addr(), "not served on the network: the administrator password is not chosen yet")
		return
	}
	ln, err := net.Listen("tcp4", n.Addr())
	if err != nil {
		code := "other"
		switch {
		case errors.Is(err, errInUse):
			code = "in_use"
		case errors.Is(err, errNoAddress):
			code = "no_address"
		case errors.Is(err, errNotPermitted):
			code = "not_permitted"
		}
		d.net.fail(code, err.Error())
		srv.S.System("warn", "network.error", n.Addr(), "not served on the network: "+err.Error())
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var hs *http.Server
	sc := echo.StartConfig{Listener: ln, HideBanner: true, HidePort: true, GracefulTimeout: networkGrace,
		BeforeServeFunc: func(s *http.Server) error { hs = s; return nil },
		// the graceful stop only waits: what is still streaming after it is cut here
		OnShutdownError: func(error) { _ = hs.Close() }}
	d.net.mu.Lock()
	d.net.cancel, d.net.done, d.net.sessions = cancel, done, map[*service.RealtimeSession]struct{}{}
	d.net.failure, d.net.detail = "", ""
	d.net.mu.Unlock()
	go func() {
		defer close(done)
		if err := sc.Start(ctx, srv.E); err != nil {
			slog.Warn("network serving stopped", "addr", n.Addr(), "err", err)
		}
	}()
	srv.S.System("info", "network.start", n.Addr(), "the console is served on the network, without encryption")
}

func (n *network) fail(code, detail string) {
	n.mu.Lock()
	n.failure, n.detail = code, detail
	n.mu.Unlock()
}

// stopNetwork stops serving on the network and waits until it has: the realtime sessions opened there are closed
// first, requests in flight get networkGrace, and what is left is cut. It tells whether anything was being served.
// The caller holds net.life.
func (d *desktopMode) stopNetwork() bool {
	n := &d.net
	n.mu.Lock()
	cancel, done, sessions := n.cancel, n.done, n.sessions
	n.cancel, n.done, n.sessions = nil, nil, nil
	n.mu.Unlock()
	if cancel == nil {
		return false
	}
	for s := range sessions {
		s.Close(networkOff)
	}
	cancel()
	<-done
	return true
}

// StartNetwork serves the console on the network when the stored choice says so. For the window's start.
func (srv *Server) StartNetwork() {
	if n := srv.S.Network(); srv.desktop != nil && n.Enabled {
		srv.applyNetwork(n)
	}
}

// StopNetwork stops serving on the network. For the window's exit.
func (srv *Server) StopNetwork() {
	if d := srv.desktop; d != nil {
		d.net.life.Lock()
		defer d.net.life.Unlock()
		d.stopNetwork()
	}
}

// trackRealtime notes a realtime session opened through the network listener, so that stopping it closes the
// session. The function it returns forgets the session, once it is over.
func (srv *Server) trackRealtime(r *http.Request, sess *service.RealtimeSession) func() {
	d := srv.desktop
	if d == nil || d.window(r) {
		return func() {}
	}
	n := &d.net
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.sessions == nil { // the listener stopped while this request was on its way in
		sess.Close(networkOff)
		return func() {}
	}
	n.sessions[sess] = struct{}{}
	return func() {
		n.mu.Lock()
		delete(n.sessions, sess)
		n.mu.Unlock()
	}
}

// networkView is what the Network group of Settings shows.
type networkView struct {
	service.Network
	// Serving: the console is listening on the network. A firewall may still keep other computers out.
	Serving bool   `json:"serving"`
	Error   string `json:"error,omitempty"`  // why not, when the choice is on
	Detail  string `json:"detail,omitempty"` // the system's own message for it
	// URLs are the addresses to open in a browser of the network.
	URLs []string `json:"urls"`
	// Addresses are this computer's IPv4 addresses, to choose from.
	Addresses []string `json:"addresses"`
	// PasswordPending: the administrator password is still the generated one, so serving cannot be turned on.
	PasswordPending bool `json:"password_pending"`
}

func (srv *Server) networkView() networkView {
	n := &srv.desktop.net
	v := networkView{Network: srv.S.Network(), URLs: []string{}, Addresses: service.LocalIPv4(), PasswordPending: srv.S.PendingAdmin() != nil}
	n.mu.Lock()
	v.Serving, v.Error, v.Detail = n.cancel != nil, n.failure, n.detail
	n.mu.Unlock()
	if v.Serving {
		hosts := []string{v.Host}
		if v.Host == service.AllAddresses {
			hosts = v.Addresses
		}
		for _, h := range hosts {
			v.URLs = append(v.URLs, "http://"+net.JoinHostPort(h, strconv.Itoa(v.Port)))
		}
	}
	return v
}

// networkRoutes read and change network serving: for an administrator, in the window.
func (srv *Server) networkRoutes() {
	srv.window("GET", "/desktop/network", permAdmin, "desktop.network.read", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, srv.networkView())
	})
	srv.window("PUT", "/desktop/network", permAdmin, "desktop.network", func(c *echo.Context) error {
		var in service.Network
		if err := c.Bind(&in); err != nil {
			return err
		}
		// stored and served as one step: the listener is always the one of the choice stored last
		srv.desktop.net.life.Lock()
		defer srv.desktop.net.life.Unlock()
		if err := srv.S.SaveNetwork(in); err != nil {
			return err
		}
		in = srv.S.Network()
		srv.serveNetwork(in)
		v := srv.networkView()
		switch {
		case !in.Enabled:
			detail(c, "network serving off")
		case v.Serving:
			detail(c, "network serving on "+in.Addr())
		default:
			detail(c, "network serving on "+in.Addr()+", not served: "+v.Error)
		}
		return c.JSON(http.StatusOK, v)
	})
}
