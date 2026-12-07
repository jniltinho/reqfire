package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

// ticketLife is how long the start secret of a desktop window can be used.
const ticketLife = 30 * time.Second

// desktopMode is the console of a native window: served to that window on one loopback address, and, when an
// administrator turns it on, to the local network on a second address (see network). What only the window may do
// is told apart by the listener a request came through.
type desktopMode struct {
	host string // 127.0.0.1:<port>, the window's listener

	mu      sync.Mutex
	ticket  []byte
	expires time.Time
	// setup names (never holds) the session the start secret opened while the first administrator password was
	// pending: the one session that may choose it
	setup string

	ready     chan struct{}
	readyOnce sync.Once

	open func(url string) error // opens an address of another site in the system's browser

	net network
}

// NewDesktop builds the server for a desktop window listening on host (127.0.0.1:<port>). It returns the server
// and the path the window opens first, which tells the console the window is starting. The listen address, public
// URL and secure-cookie settings of a server configuration do not apply to a window. id names the window's data
// directory and goes into the cookie name; open hands a link to another site to the system's browser (the window
// has no tab to show it in).
func NewDesktop(s *service.Service, cfg config.Config, host, id string, open func(url string) error) (*Server, string, error) {
	ticket := make([]byte, 32)
	if _, err := rand.Read(ticket); err != nil {
		return nil, "", err
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		return nil, "", err
	}
	cfg.Addr, cfg.PublicURL, cfg.SecureCookie = host, "", false
	d := &desktopMode{host: host, ticket: ticket, expires: time.Now().Add(ticketLife), ready: make(chan struct{}), open: open}
	// cookies are scoped by host, not by port: a name per data directory keeps two windows from signing each other
	// out, and stays the same when the window restarts on another port
	srv := build(s, cfg, d, sessionCookie+"_"+id)
	return srv, "/api/auth/desktop?ticket=" + hex.EncodeToString(ticket), nil
}

// Ready is closed once the window's page has loaded and asked who is signed in. Nil outside desktop mode.
func (srv *Server) Ready() <-chan struct{} {
	if srv.desktop == nil {
		return nil
	}
	return srv.desktop.ready
}

// arrived is the local address of the request's connection, which tells the listener it came through. It is empty
// for a request that has no connection.
func arrived(r *http.Request) string {
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		return a.String()
	}
	return ""
}

// window tells whether the request came through the window's own listener, not the network's.
func (d *desktopMode) window(r *http.Request) bool { return arrived(r) == d.host }

// onlyHost refuses a request that does not name the very address it arrived on: a page of another site that
// resolves its own name to this machine (DNS rebinding) must not reach the console. It stops pages, whose browser
// chooses the Host, not programs: what keeps those out is the sign-in.
func (d *desktopMode) onlyHost(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		if a := arrived(r); a == "" || r.Host != a {
			return service.Forbidden("this console answers by its own address only")
		}
		if r.URL.Path == "/api/auth/me" && d.window(r) {
			d.readyOnce.Do(func() { close(d.ready) })
		}
		return next(c)
	}
}

// windowOnly hides a route from the network: there it does not exist.
func (d *desktopMode) windowOnly(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !d.window(c.Request()) {
			return service.NotFound("route")
		}
		return next(c)
	}
}

// redeem tells whether ticket is the start secret, and burns it: it works once.
func (d *desktopMode) redeem(ticket string) bool {
	got, err := hex.DecodeString(ticket)
	d.mu.Lock()
	defer d.mu.Unlock()
	if err != nil || d.ticket == nil || time.Now().After(d.expires) || subtle.ConstantTimeCompare(got, d.ticket) != 1 {
		return false
	}
	d.ticket = nil
	return true
}

func (d *desktopMode) setSetup(session string) {
	d.mu.Lock()
	d.setup = session
	d.mu.Unlock()
}

// isSetup tells whether token is the session that may choose the first administrator password.
func (d *desktopMode) isSetup(token string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return token != "" && d.setup != "" && d.setup == service.SessionKey(token)
}

// desktopLogin is the window starting. Whatever session it still holds from its last start ends here, so that what
// it shows depends on these rules alone: it is signed in while the first administrator password is pending (to
// choose it) or when it is remembered, and otherwise gets the sign-in page.
func (srv *Server) desktopLogin(c *echo.Context) error {
	h := c.Response().Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	ip := clientIP(c.Request())
	window := &service.Principal{Username: "desktop", IP: ip}
	if !srv.desktop.redeem(c.QueryParam("ticket")) {
		srv.S.Audit(window, "auth.desktop", "", "denied", "the start secret was refused")
		return service.Forbidden("this address is for the desktop window only, once")
	}
	if ck, _ := c.Cookie(srv.cookieName); ck != nil && ck.Value != "" {
		srv.S.Logout(ck.Value)
		srv.S.CloseRealtime(service.SessionKey(ck.Value), "the window started again")
	}
	u, how := srv.S.PendingAdmin(), "first start: the administrator password is not chosen yet"
	pending := u != nil
	if !pending {
		u, how = srv.S.RememberedUser(), "remembered sign-in"
	}
	token := ""
	if u != nil {
		token, _ = srv.S.DesktopLogin(u, ip, how)
	}
	if token == "" {
		srv.S.Audit(window, "auth.desktop", "", "ok", "the window started: sign-in required")
		srv.cookie(c, "", -1)
		return c.Redirect(http.StatusSeeOther, "/")
	}
	if pending {
		srv.desktop.setSetup(service.SessionKey(token))
	}
	srv.cookie(c, token, 0)
	return c.Redirect(http.StatusSeeOther, "/")
}

// desktopSetup stores the administrator password chosen on the window's first-start page.
func (srv *Server) desktopSetup(c *echo.Context) error {
	token, _ := c.Get("token").(string)
	if !srv.desktop.isSetup(token) {
		return service.Forbidden("only the desktop window, while it starts for the first time, chooses this password")
	}
	var in struct {
		Password string
		Remember bool
	}
	if err := c.Bind(&in); err != nil {
		return err
	}
	u := c.Get("user").(*model.User)
	err := srv.S.ChooseFirstPassword(u.ID, in.Password, token)
	var se *service.Error
	if errors.As(err, &se) && se.Status == http.StatusConflict {
		// chosen or reset elsewhere meanwhile: this session was opened without a password and must not outlive that
		srv.desktop.setSetup("")
		srv.S.Logout(token)
		srv.cookie(c, "", -1)
	}
	if err != nil {
		return err
	}
	srv.desktop.setSetup("")
	target(c, u.Username)
	detail(c, "administrator password chosen")
	// the hash changed: read the user again so that the remembering checks against the new one
	var now model.User
	if srv.S.DB.First(&now, u.ID).Error == nil {
		srv.rememberWindow(c, &now, in.Remember)
	}
	return c.NoContent(http.StatusNoContent)
}

// rememberWindow records, for a sign-in made through the window's listener, whether the window opens signed in as
// u from now on. A sign-in from the network never changes it.
func (srv *Server) rememberWindow(c *echo.Context, u *model.User, remember bool) {
	if srv.desktop == nil || !srv.desktop.window(c.Request()) {
		return
	}
	var err error
	if remember {
		err = srv.S.RememberWindow(u)
	} else {
		err = srv.S.ForgetWindow(0)
	}
	if err != nil { // the sign-in stands; the trail says the window's next start is not what was asked for
		detail(c, "the choice to keep the window signed in was not stored: "+err.Error())
		slog.Warn("the choice to keep the window signed in was not stored", "err", err)
	}
}

// desktopOpen opens a link to another site in the system's browser, for the signed-in window.
func (srv *Server) desktopOpen(c *echo.Context) error {
	var in struct{ URL string }
	if err := c.Bind(&in); err != nil {
		return err
	}
	target(c, in.URL)
	if srv.desktop.open == nil {
		return service.NotFound("browser")
	}
	if err := srv.desktop.open(in.URL); err != nil {
		return service.Invalid(map[string]string{"url": err.Error()})
	}
	return c.NoContent(http.StatusNoContent)
}
