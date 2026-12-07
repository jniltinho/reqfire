// Package server exposes the HTTP API and serves the embedded web console.
package server

import (
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
	"github.com/jniltinho/reqfire/web"
)

// Version is set at build time, from `git describe` ("v0.1.0-3-gabc"). It is kept without the leading "v": the
// console, the reports and the command line add it when they show it.
var Version = "0.1.0-dev"

func init() { Version = strings.TrimPrefix(Version, "v") }

// sessionCookie is the name of the session cookie; a desktop window adds its port (see NewDesktop).
const sessionCookie = "reqfire_session"

// Permissions. Every route names exactly one.
const (
	permNone    = ""        // no session needed (sign-in, health, branding)
	permSelf    = "self"    // own session, password, language and API tokens
	permRead    = "read"    // dashboard, runs, reports, scenarios, plans, connections (no secrets)
	permOperate = "operate" // start and cancel runs, probe, test connections, fetch logs, read request bodies
	permManage  = "manage"  // create, edit and delete scenarios, plans and log connections
	permAdmin   = "admin"   // users, settings, authorized targets, delete runs, import/export
	permAudit   = "audit"   // audit trail and system log
)

var rolePerms = map[string][]string{
	model.RoleAdmin:    {permSelf, permRead, permOperate, permManage, permAdmin, permAudit},
	model.RoleOperator: {permSelf, permRead, permOperate, permManage},
	model.RoleViewer:   {permSelf, permRead},
}

func allowed(role, perm string) bool {
	for _, p := range rolePerms[role] {
		if p == perm {
			return true
		}
	}
	return false
}

// Route is one API route with its rule.
type Route struct {
	Method, Path, Perm, Action string
	Audit                      bool
	// SelfAudit: the handler audits each outbound attempt itself (sanitized), so the route is not audited again.
	SelfAudit bool
	// Window: the route belongs to a desktop window and does not exist for the network (nor in `serve`).
	Window bool
	h      echo.HandlerFunc
}

// Server wires the HTTP API to the service.
type Server struct {
	S      *service.Service
	Cfg    config.Config
	E      *echo.Echo
	Routes []Route

	cookieName string
	desktop    *desktopMode // nil for `serve`
}

// New builds the server and its routes.
func New(s *service.Service, cfg config.Config) *Server { return build(s, cfg, nil, sessionCookie) }

func build(s *service.Service, cfg config.Config, d *desktopMode, cookieName string) *Server {
	srv := &Server{S: s, Cfg: cfg, E: echo.New(), cookieName: cookieName, desktop: d}
	srv.E.HTTPErrorHandler = errorHandler
	srv.E.Use(securityHeaders)
	srv.routes()
	if d != nil {
		srv.E.Use(d.onlyHost)
		srv.window("GET", "/auth/desktop", permNone, "auth.desktop", srv.desktopLogin)
		srv.window("POST", "/auth/setup", permSelf, "auth.setup", srv.desktopSetup)
		srv.window("POST", "/desktop/open", permSelf, "desktop.open", srv.desktopOpen)
		srv.networkRoutes()
	}
	for _, r := range srv.Routes {
		h := srv.guard(r)
		if r.Window {
			h = d.windowOnly(h)
		}
		srv.E.Add(r.Method, r.Path, h)
	}
	srv.E.Any("/api/*", func(*echo.Context) error { return service.NotFound("route") })
	srv.spa()
	return srv
}

type problem struct {
	Type   string       `json:"type"`
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Detail string       `json:"detail,omitempty"`
	Errors []fieldError `json:"errors,omitempty"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func errorHandler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}
	p := problem{Type: "about:blank", Status: 500, Title: "Internal Server Error"}
	var se *service.Error
	var he *echo.HTTPError
	var sc echo.HTTPStatusCoder
	switch {
	case errors.As(err, &se):
		p.Status, p.Title, p.Detail = se.Status, se.Title, se.Detail
		keys := make([]string, 0, len(se.Errors))
		for k := range se.Errors {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p.Errors = append(p.Errors, fieldError{k, se.Errors[k]})
		}
	case errors.As(err, &he):
		p.Status, p.Title, p.Detail = he.Code, http.StatusText(he.Code), he.Message
	case errors.As(err, &sc) && sc.StatusCode() >= 400:
		p.Status, p.Title = sc.StatusCode(), http.StatusText(sc.StatusCode())
	default:
		slog.Error("request failed", "path", c.Request().URL.Path, "err", err)
	}
	c.Response().Header().Set("Content-Type", "application/problem+json")
	_ = c.JSON(p.Status, p)
}

func securityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Response().Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; frame-ancestors 'none'")
		return next(c)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func principal(c *echo.Context) *service.Principal {
	p, _ := c.Get("principal").(*service.Principal)
	return p
}

func target(c *echo.Context, name string) { c.Set("audit.target", name) }
func detail(c *echo.Context, text string) { c.Set("audit.detail", text) }

var unsafeMethod = map[string]bool{"POST": true, "PUT": true, "PATCH": true, "DELETE": true}

// guard applies a route's rule: cross-site defence, session or API token, permission, audit.
func (srv *Server) guard(rt Route) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		bearer := ""
		if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "Bearer ") {
			bearer = strings.TrimSpace(strings.TrimPrefix(a, "Bearer "))
		}
		// a cookie session needs a header a foreign page cannot send without a preflight; a token call has no cookie
		if unsafeMethod[r.Method] && bearer == "" {
			if r.Header.Get("X-Requested-With") == "" {
				return service.Forbidden("missing X-Requested-With header")
			}
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || u.Host != r.Host {
					return service.Forbidden("cross-origin request")
				}
			}
		}
		var p *service.Principal
		if rt.Perm != permNone {
			var u *model.User
			if bearer != "" {
				user, tok, err := srv.S.TokenUser(bearer)
				if err != nil {
					return err
				}
				u = user
				p = &service.Principal{UserID: u.ID, Username: u.Username, Role: u.Role, IP: clientIP(r), Token: tok.Name}
			} else {
				ck, _ := c.Cookie(srv.cookieName)
				token := ""
				if ck != nil {
					token = ck.Value
				}
				user, err := srv.S.SessionUser(token)
				if err != nil {
					return err
				}
				u = user
				p = &service.Principal{UserID: u.ID, Username: u.Username, Role: u.Role, IP: clientIP(r)}
				c.Set("token", token)
			}
			c.Set("principal", p)
			c.Set("user", u)
			if !allowed(u.Role, rt.Perm) {
				srv.S.Audit(p, rt.Action, r.URL.Path, "denied", "the role "+u.Role+" does not allow this")
				return service.Forbidden("your role does not allow this")
			}
		}
		err := rt.h(c)
		if !rt.SelfAudit && (rt.Audit || (unsafeMethod[r.Method] && rt.Perm != permNone)) {
			tgt, _ := c.Get("audit.target").(string)
			det, _ := c.Get("audit.detail").(string)
			result := "ok"
			if err != nil {
				result = "error"
				var se *service.Error
				if errors.As(err, &se) && se.Status == 403 {
					result = "denied"
				}
				det = strings.TrimSpace(det + " " + err.Error())
			}
			srv.S.Audit(p, rt.Action, tgt, result, det)
		}
		return err
	}
}

func (srv *Server) add(method, path, perm, action string, h echo.HandlerFunc) {
	srv.Routes = append(srv.Routes, Route{Method: method, Path: "/api" + path, Perm: perm, Action: action, h: h})
}

func (srv *Server) audited(method, path, perm, action string, h echo.HandlerFunc) {
	srv.Routes = append(srv.Routes, Route{Method: method, Path: "/api" + path, Perm: perm, Action: action, Audit: true, h: h})
}

// window registers a route of the desktop window: it answers only through the window's own listener.
func (srv *Server) window(method, path, perm, action string, h echo.HandlerFunc) {
	srv.Routes = append(srv.Routes, Route{Method: method, Path: "/api" + path, Perm: perm, Action: action, Window: true, h: h})
}

// selfAudited registers a route whose handler audits what it does (the API client's sends).
func (srv *Server) selfAudited(method, path, perm, action string, h echo.HandlerFunc) {
	srv.Routes = append(srv.Routes, Route{Method: method, Path: "/api" + path, Perm: perm, Action: action, SelfAudit: true, h: h})
}

func id(c *echo.Context) uint {
	n, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	return uint(n)
}

func qint(c *echo.Context, name string) int {
	n, _ := strconv.Atoi(c.QueryParam(name))
	return n
}

type page struct {
	Items any   `json:"items"`
	Total int64 `json:"total"`
}

// spa serves the embedded console: real files as they are, any other path as index.html.
func (srv *Server) spa() {
	assets := web.Assets()
	files := http.FileServerFS(assets)
	srv.E.GET("/*", func(c *echo.Context) error {
		p := strings.TrimPrefix(c.Request().URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(assets, p); err != nil || st.IsDir() {
			p = "index.html"
		}
		if p == "index.html" {
			b, err := fs.ReadFile(assets, "index.html")
			if err != nil {
				return c.String(http.StatusServiceUnavailable, "The console is not built into this binary (run `make frontend`).")
			}
			c.Response().Header().Set("Cache-Control", "no-cache")
			return c.Blob(http.StatusOK, "text/html; charset=utf-8", b)
		}
		if strings.HasPrefix(p, "assets/") {
			c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(c.Response(), c.Request())
		return nil
	})
}
