package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jniltinho/reqfire/internal/model"
)

const (
	deskHost = "127.0.0.1:43210"
	deskID   = "0123456789abcdef"
	// lanHost stands for the network listener: a request marked as having arrived there
	lanHost = "192.168.1.10:8080"
)

// desktop builds the window's server over e's service and returns it with its start path.
func (e *env) desktop(host string) (*Server, string) { return e.window(host, deskID) }

func (e *env) window(host, id string) (*Server, string) {
	e.t.Helper()
	cfg := e.srv.Cfg
	// a server configuration lying around must not leak into the window
	cfg.Addr, cfg.PublicURL, cfg.SecureCookie = "0.0.0.0:8080", "https://console.example.org", true
	srv, start, err := NewDesktop(e.s, cfg, host, id, func(u string) error {
		e.opened = append(e.opened, u)
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return srv, start
}

// pending leaves the first administrator's password as the generated one: a first start, or an installation that
// has only used the window.
func (e *env) pending() string {
	e.t.Helper()
	file := filepath.Join(e.s.Cfg.DataDir, "admin-password.txt")
	if err := os.WriteFile(file, []byte("password-0123\n"), 0o600); err != nil {
		e.t.Fatal(err)
	}
	return file
}

// arrive marks a request as having come through the listener at addr, as the HTTP server does for a connection.
func arrive(req *http.Request, addr string) *http.Request {
	a, _ := net.ResolveTCPAddr("tcp", addr)
	return req.WithContext(context.WithValue(req.Context(), http.LocalAddrContextKey, net.Addr(a)))
}

// call sends a request that arrived through the listener at via and names that address, as the console's page does.
func call(srv *Server, via, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = via
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	srv.E.ServeHTTP(rec, arrive(req, via))
	return rec
}

// get asks with a Host of its own choice; a window's server sees it arrive through the window's listener.
func get(srv *Server, host, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.Host = host
	for _, c := range cookies {
		req.AddCookie(c)
	}
	if srv.desktop != nil {
		req = arrive(req, srv.desktop.host)
	}
	rec := httptest.NewRecorder()
	srv.E.ServeHTTP(rec, req)
	return rec
}

// session is the session cookie an answer set; nil when it set none or cleared it.
func session(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if strings.HasPrefix(c.Name, sessionCookie) && c.Value != "" && c.MaxAge >= 0 {
			return c
		}
	}
	return nil
}

// signIn signs user in with the password through the listener at via.
func (e *env) signIn(srv *Server, via, user string, remember bool) *http.Cookie {
	e.t.Helper()
	body := `{"username":"` + user + `","password":"password-0123","remember":false}`
	if remember {
		body = strings.Replace(body, "false", "true", 1)
	}
	rec := call(srv, via, "POST", "/api/auth/login", body)
	ck := session(rec)
	if rec.Code != 200 || ck == nil {
		e.t.Fatalf("sign-in of %s: %d %s", user, rec.Code, rec.Body)
	}
	return ck
}

func (e *env) audited(action, result string) int64 {
	var n int64
	e.s.DB.Model(&model.Event{}).Where("action = ? AND result = ?", action, result).Count(&n)
	return n
}

func TestDesktopHostCheck(t *testing.T) {
	e := newEnv(t)
	srv, _ := e.desktop(deskHost)
	for _, host := range []string{"evil.example.org", "localhost:43210", "127.0.0.1:8080", "127.0.0.1", lanHost} {
		if r := get(srv, host, "/api/health"); r.Code != 403 {
			t.Errorf("Host %s: %d", host, r.Code)
		}
		if r := get(srv, host, "/"); r.Code != 403 {
			t.Errorf("Host %s, page: %d", host, r.Code)
		}
	}
	if r := get(srv, deskHost, "/api/health"); r.Code != 200 || !strings.Contains(r.Body.String(), `"desktop":true`) {
		t.Fatalf("own host: %d %s", r.Code, r.Body)
	}
	// a request that came through no listener is nobody's: refused
	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Host = deskHost
	rec := httptest.NewRecorder()
	srv.E.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Fatalf("no local address: %d", rec.Code)
	}
	// the network listener: its own address is the only Host, and it is not told it is a window
	if r := call(srv, lanHost, "GET", "/api/health", ""); r.Code != 200 || strings.Contains(r.Body.String(), "desktop") {
		t.Fatalf("network health: %d %s", r.Code, r.Body)
	}
	for _, host := range []string{"my-pc:8080", "my-pc.local:8080", deskHost, "203.0.113.7:8080", "192.168.1.10"} {
		req := httptest.NewRequest("GET", "/api/health", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		srv.E.ServeHTTP(rec, arrive(req, lanHost))
		if rec.Code != 403 {
			t.Errorf("network, Host %s: %d", host, rec.Code)
		}
	}
	// `serve` is unaffected: any Host, no desktop mark, no window route
	if r := get(e.srv, "console.example.org", "/api/health"); r.Code != 200 || strings.Contains(r.Body.String(), "desktop") {
		t.Fatalf("serve health: %d %s", r.Code, r.Body)
	}
	for _, path := range []string{"/api/auth/desktop?ticket=00", "/api/desktop/network"} {
		if r := get(e.srv, deskHost, path); r.Code != 404 {
			t.Fatalf("serve has %s: %d", path, r.Code)
		}
	}
	if r := e.do(e.login("adm"), "POST", "/api/auth/setup", `{"password":"long-enough-pw"}`); r.Code != 404 {
		t.Fatalf("serve has the first-password route: %d", r.Code)
	}
}

// With a chosen password and nobody remembered, the start secret opens no session: the window gets the sign-in page.
func TestDesktopTicket(t *testing.T) {
	e := newEnv(t)
	srv, start := e.desktop(deskHost)
	if len(start) < len("/api/auth/desktop?ticket=")+64 {
		t.Fatalf("short ticket: %s", start)
	}
	if r := get(srv, deskHost, "/api/auth/desktop?ticket=00"); r.Code != 403 {
		t.Fatalf("wrong ticket: %d", r.Code)
	}
	// through the network the route does not exist, and the secret is not spent
	if r := call(srv, lanHost, "GET", start, ""); r.Code != 404 {
		t.Fatalf("ticket through the network: %d", r.Code)
	}
	r := get(srv, deskHost, start)
	if r.Code != http.StatusSeeOther || r.Header().Get("Location") != "/" || session(r) != nil {
		t.Fatalf("first use: %d %v", r.Code, r.Result().Cookies())
	}
	if cc, rp := r.Header().Get("Cache-Control"), r.Header().Get("Referrer-Policy"); cc != "no-store" || rp != "no-referrer" {
		t.Fatalf("headers: %q %q", cc, rp)
	}
	if e.audited("auth.desktop", "ok") != 1 {
		t.Fatal("the start of the window was not audited")
	}
	// the page asking who is signed in, refused, marks the window ready
	select {
	case <-srv.Ready():
		t.Fatal("ready before the page called")
	default:
	}
	if me := call(srv, lanHost, "GET", "/api/auth/me", ""); me.Code != 401 {
		t.Fatalf("me through the network: %d", me.Code)
	}
	select {
	case <-srv.Ready():
		t.Fatal("ready after a call through the network")
	default:
	}
	if me := get(srv, deskHost, "/api/auth/me"); me.Code != 401 {
		t.Fatalf("me: %d", me.Code)
	}
	select {
	case <-srv.Ready():
	case <-time.After(time.Second):
		t.Fatal("not ready after the page asked who is signed in")
	}
	// the ticket works once
	before := e.audited("auth.desktop", "denied")
	if r := get(srv, deskHost, start); r.Code != 403 || session(r) != nil {
		t.Fatalf("second use: %d", r.Code)
	}
	if e.audited("auth.desktop", "denied") != before+1 {
		t.Fatal("the refused reuse was not audited")
	}
	// the ticket is not in the audit trail
	var n int64
	e.s.DB.Model(&model.Event{}).Where("detail LIKE ? OR target LIKE ?", "%"+start[len(start)-64:]+"%", "%ticket%").Count(&n)
	if n != 0 {
		t.Fatal("the ticket is in the audit trail")
	}
	// a sign-in in the window: its cookie is named after the data directory, plain HTTP, and means nothing to `serve`
	ck := e.signIn(srv, deskHost, "op", false)
	if ck.Name != "reqfire_session_"+deskID || ck.Secure || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie: %+v", ck)
	}
	if me := get(srv, deskHost, "/api/auth/me", ck); me.Code != 200 || !strings.Contains(me.Body.String(), `"username":"op"`) || strings.Contains(me.Body.String(), "setup") {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}
	if r := get(e.srv, deskHost, "/api/auth/me", ck); r.Code != 401 {
		t.Fatalf("serve accepted the window's cookie name: %d", r.Code)
	}
}

func TestDesktopTicketExpires(t *testing.T) {
	e := newEnv(t)
	e.pending()
	srv, start := e.desktop(deskHost)
	srv.desktop.expires = time.Now().Add(-time.Second)
	if r := get(srv, deskHost, start); r.Code != 403 {
		t.Fatalf("expired ticket: %d", r.Code)
	}
}

// While the administrator password is the generated one, the window is signed in to choose it, and only the window.
func TestDesktopFirstPassword(t *testing.T) {
	e := newEnv(t)
	file := e.pending()
	srv, start := e.desktop(deskHost)
	r := get(srv, deskHost, start)
	win := session(r)
	if r.Code != http.StatusSeeOther || win == nil {
		t.Fatalf("start: %d %v", r.Code, r.Result().Cookies())
	}
	if me := get(srv, deskHost, "/api/auth/me", win); me.Code != 200 || !strings.Contains(me.Body.String(), `"username":"adm"`) || !strings.Contains(me.Body.String(), `"setup":true`) {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}
	// through the network the same session is not told to choose anything, and cannot
	if me := call(srv, lanHost, "GET", "/api/auth/me", "", win); me.Code != 200 || strings.Contains(me.Body.String(), "setup") {
		t.Fatalf("me through the network: %d %s", me.Code, me.Body)
	}
	good := `{"password":"chosen-password","remember":false}`
	if r := call(srv, lanHost, "POST", "/api/auth/setup", good, win); r.Code != 404 {
		t.Fatalf("setup through the network: %d", r.Code)
	}
	// another client of the port: no session, no choosing
	if me := get(srv, deskHost, "/api/auth/me"); me.Code != 401 {
		t.Fatalf("anonymous me: %d", me.Code)
	}
	if r := call(srv, deskHost, "POST", "/api/auth/setup", good); r.Code != 401 {
		t.Fatalf("anonymous setup: %d", r.Code)
	}
	// a browser that signed in with the generated password is not the starting window
	other := e.signIn(srv, deskHost, "adm", false)
	if me := get(srv, deskHost, "/api/auth/me", other); me.Code != 200 || strings.Contains(me.Body.String(), "setup") {
		t.Fatalf("password session: %d %s", me.Code, me.Body)
	}
	if r := call(srv, deskHost, "POST", "/api/auth/setup", good, other); r.Code != 403 || e.s.PendingAdmin() == nil {
		t.Fatalf("setup by a password session: %d", r.Code)
	}
	// too short: refused at the field, still pending
	if r := call(srv, deskHost, "POST", "/api/auth/setup", `{"password":"1234567"}`, win); r.Code != 422 || !strings.Contains(r.Body.String(), `"field":"password"`) || e.s.PendingAdmin() == nil {
		t.Fatalf("short password: %d %s", r.Code, r.Body)
	}
	if r := call(srv, deskHost, "POST", "/api/auth/setup", good, win); r.Code != 204 {
		t.Fatalf("setup: %d %s", r.Code, r.Body)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("the generated-password file is still there")
	}
	if me := get(srv, deskHost, "/api/auth/me", win); me.Code != 200 || strings.Contains(me.Body.String(), "setup") {
		t.Fatalf("me after setup: %d %s", me.Code, me.Body)
	}
	if me := get(srv, deskHost, "/api/auth/me", other); me.Code != 401 {
		t.Fatalf("the account's other session survived: %d", me.Code)
	}
	if r := call(srv, deskHost, "POST", "/api/auth/login", `{"username":"adm","password":"password-0123"}`); r.Code != 401 {
		t.Fatalf("the generated password still signs in: %d", r.Code)
	}
	if r := call(srv, deskHost, "POST", "/api/auth/login", `{"username":"adm","password":"chosen-password"}`); r.Code != 200 {
		t.Fatalf("the chosen password: %d", r.Code)
	}
	if e.audited("auth.setup", "ok") != 1 {
		t.Fatal("choosing the password was not audited")
	}
	if r := call(srv, deskHost, "POST", "/api/auth/setup", good, win); r.Code != 403 {
		t.Fatalf("setup twice: %d", r.Code)
	}
	// unticked: the next start asks for the password
	next, start := e.desktop("127.0.0.1:43211")
	if r := get(next, "127.0.0.1:43211", start, win); session(r) != nil {
		t.Fatal("the window opened signed in without being remembered")
	}
}

// The password is reset on the command line while the first-start page is open: that session ends.
func TestDesktopFirstPasswordChosenElsewhere(t *testing.T) {
	e := newEnv(t)
	e.pending()
	srv, start := e.desktop(deskHost)
	win := session(get(srv, deskHost, start))
	var adm model.User
	e.s.DB.First(&adm, "username = ?", "adm")
	e.s.DB.Model(&adm).Update("password_hash", "$2a$10$notthegeneratedpasswordanymore")
	if r := call(srv, deskHost, "POST", "/api/auth/setup", `{"password":"chosen-password"}`, win); r.Code != 409 {
		t.Fatalf("setup: %d %s", r.Code, r.Body)
	}
	if me := get(srv, deskHost, "/api/auth/me", win); me.Code != 401 {
		t.Fatalf("the session opened without a password outlived it: %d", me.Code)
	}
}

// What the window's webview kept from its last start does not decide what it shows.
func TestDesktopStaleSession(t *testing.T) {
	e := newEnv(t)
	srv, _ := e.desktop(deskHost)
	ck := e.signIn(srv, deskHost, "op", false)
	// the window restarts on another port: same data directory, same cookie name, the session is still good
	next, start := e.desktop("127.0.0.1:43999")
	if r := get(next, "127.0.0.1:43999", "/api/auth/me", ck); r.Code != 200 {
		t.Fatalf("the cookie did not survive the restart: %d", r.Code)
	}
	if r := get(next, "127.0.0.1:43999", start, ck); r.Code != http.StatusSeeOther || session(r) != nil {
		t.Fatalf("start: %d %v", r.Code, r.Result().Cookies())
	}
	if r := get(next, "127.0.0.1:43999", "/api/auth/me", ck); r.Code != 401 {
		t.Fatalf("the session left from the last start is still open: %d", r.Code)
	}
}

func TestDesktopRemember(t *testing.T) {
	e := newEnv(t)
	n := 43300
	// restart builds the window's server again, as a new start does, and presents its start secret
	restart := func() (*Server, string, *http.Cookie) {
		n++
		host := "127.0.0.1:" + strconv.Itoa(n)
		srv, start := e.desktop(host)
		return srv, host, session(get(srv, host, start))
	}
	srv, host, ck := restart()
	if ck != nil {
		t.Fatal("signed in before anybody was remembered")
	}
	e.signIn(srv, host, "op", true)
	srv, host, ck = restart()
	if ck == nil {
		t.Fatal("the remembered window asked for a password")
	}
	if me := get(srv, host, "/api/auth/me", ck); me.Code != 200 || !strings.Contains(me.Body.String(), `"username":"op"`) {
		t.Fatalf("me: %d %s", me.Code, me.Body)
	}
	var remembered int64
	e.s.DB.Model(&model.Event{}).Where("action = ? AND detail = ?", "auth.desktop", "remembered sign-in").Count(&remembered)
	if remembered != 1 {
		t.Fatalf("remembered sign-ins audited: %d", remembered)
	}
	// signing out ends it
	if r := call(srv, host, "POST", "/api/auth/logout", "", ck); r.Code != 204 {
		t.Fatalf("sign-out: %d", r.Code)
	}
	if _, _, ck = restart(); ck != nil {
		t.Fatal("remembered after the sign-out")
	}
	// a sign-in without the option ends it
	e.signIn(srv, host, "op", true)
	e.signIn(srv, host, "op", false)
	if _, _, ck = restart(); ck != nil {
		t.Fatal("remembered after a sign-in without the option")
	}
	// a sign-in or a sign-out through the network changes nothing
	e.signIn(srv, lanHost, "view", true)
	if _, _, ck = restart(); ck != nil {
		t.Fatal("a sign-in through the network was remembered")
	}
	e.signIn(srv, host, "op", true)
	if r := call(srv, lanHost, "POST", "/api/auth/logout", "", e.signIn(srv, lanHost, "op", false)); r.Code != 204 {
		t.Fatalf("network sign-out: %d", r.Code)
	}
	if srv, host, ck = restart(); ck == nil {
		t.Fatal("a sign-in and sign-out through the network ended the remembering")
	}
	// the first-password page wins over a remembered user
	e.pending()
	srv, host, ck = restart()
	if me := get(srv, host, "/api/auth/me", ck); !strings.Contains(me.Body.String(), `"username":"adm"`) || !strings.Contains(me.Body.String(), `"setup":true`) {
		t.Fatalf("pending with a remembered user: %s", me.Body)
	}
	// choosing the password with the option remembers the administrator
	if r := call(srv, host, "POST", "/api/auth/setup", `{"password":"chosen-password","remember":true}`, ck); r.Code != 204 {
		t.Fatalf("setup: %d %s", r.Code, r.Body)
	}
	srv, host, ck = restart()
	if me := get(srv, host, "/api/auth/me", ck); ck == nil || !strings.Contains(me.Body.String(), `"username":"adm"`) || strings.Contains(me.Body.String(), "setup") {
		t.Fatalf("after the first password: %s", me.Body)
	}
}

func TestDesktopWithoutAdministrator(t *testing.T) {
	e := newEnv(t)
	e.pending()
	e.s.DB.Model(&model.User{}).Where("role = ?", model.RoleAdmin).Update("enabled", false)
	srv, start := e.desktop(deskHost)
	r := get(srv, deskHost, start)
	if r.Code != http.StatusSeeOther || session(r) != nil {
		t.Fatalf("no administrator: %d, cookies %v", r.Code, r.Result().Cookies())
	}
}

// The web console's cross-site defences hold for the window's origin as they are.
func TestDesktopOrigin(t *testing.T) {
	e := newEnv(t)
	srv, _ := e.desktop(deskHost)
	ck := e.signIn(srv, deskHost, "adm", false)
	hosts := 0
	post := func(via, origin, xrw string) int {
		hosts++ // a target is registered once: each accepted call needs its own
		req := httptest.NewRequest("POST", "/api/targets", strings.NewReader(`{"host":"127.0.0.`+strconv.Itoa(hosts)+`","confirmed":true}`))
		req.Host = via
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if xrw != "" {
			req.Header.Set("X-Requested-With", xrw)
		}
		req.AddCookie(ck)
		rec := httptest.NewRecorder()
		srv.E.ServeHTTP(rec, arrive(req, via))
		return rec.Code
	}
	for _, via := range []string{deskHost, lanHost} {
		if c := post(via, "http://"+via, "XMLHttpRequest"); c != 200 && c != 201 {
			t.Fatalf("%s, own origin: %d", via, c)
		}
		if c := post(via, "http://evil.example.org", "XMLHttpRequest"); c != 403 {
			t.Fatalf("%s, foreign origin: %d", via, c)
		}
		if c := post(via, "http://"+via, ""); c != 403 {
			t.Fatalf("%s, no X-Requested-With: %d", via, c)
		}
	}
	// the other listener's origin is foreign too
	if c := post(lanHost, "http://"+deskHost, "XMLHttpRequest"); c != 403 {
		t.Fatalf("the window's origin through the network: %d", c)
	}
	// a link to another site goes to the system's browser, for the signed-in window only
	const link = `{"url":"https://example.org/docs"}`
	if r := call(srv, deskHost, "POST", "/api/desktop/open", link); r.Code != 401 || len(e.opened) != 0 {
		t.Fatalf("anonymous open: %d %v", r.Code, e.opened)
	}
	if r := call(srv, lanHost, "POST", "/api/desktop/open", link, ck); r.Code != 404 || len(e.opened) != 0 {
		t.Fatalf("open through the network: %d %v", r.Code, e.opened)
	}
	if r := call(srv, deskHost, "POST", "/api/desktop/open", link, ck); r.Code != 204 || len(e.opened) != 1 || e.opened[0] != "https://example.org/docs" {
		t.Fatalf("open: %d %v", r.Code, e.opened)
	}
	// the WebSocket relay accepts the origin of the address the request arrived on, not the configured public URL
	for _, via := range []string{deskHost, lanHost} {
		req := httptest.NewRequest("GET", "/api/client/ws", nil)
		req.Host = via
		if o := srv.consoleOrigin(req); o != "http://"+via {
			t.Fatalf("console origin %q", o)
		}
	}
}

// Two windows (two data directories) share a cookie jar: each keeps its own session.
func TestDesktopTwoWindows(t *testing.T) {
	a, b := newEnv(t), newEnv(t)
	sa, _ := a.window("127.0.0.1:40001", "aaaaaaaaaaaaaaaa")
	sb, _ := b.window("127.0.0.1:40002", "bbbbbbbbbbbbbbbb")
	jar := []*http.Cookie{a.signIn(sa, "127.0.0.1:40001", "adm", false), b.signIn(sb, "127.0.0.1:40002", "adm", false)}
	if jar[0].Name == jar[1].Name {
		t.Fatalf("both windows use the cookie %s", jar[0].Name)
	}
	if r := get(sa, "127.0.0.1:40001", "/api/auth/me", jar...); r.Code != 200 {
		t.Fatalf("first window: %d", r.Code)
	}
	if r := get(sb, "127.0.0.1:40002", "/api/auth/me", jar...); r.Code != 200 {
		t.Fatalf("second window: %d", r.Code)
	}
}

// The theme picked in the console is kept on the account, for any role: the window finds it at its next start.
func TestAccountTheme(t *testing.T) {
	e := newEnv(t)
	view := e.login("view")
	if r := e.do(view, "GET", "/api/auth/me", ""); r.Code != 200 || strings.Contains(r.Body.String(), "theme") {
		t.Fatalf("before: %d %s", r.Code, r.Body)
	}
	if r := e.do(view, "PUT", "/api/auth/theme", `{"theme":"windows-xp:flat"}`); r.Code != 204 {
		t.Fatalf("save: %d %s", r.Code, r.Body)
	}
	if r := e.do(view, "PUT", "/api/auth/theme", `{"theme":"<script>"}`); r.Code != 422 || !strings.Contains(r.Body.String(), `"field":"theme"`) {
		t.Fatalf("bad value: %d %s", r.Code, r.Body)
	}
	if r := e.do("", "PUT", "/api/auth/theme", `{"theme":"navy"}`); r.Code != 401 {
		t.Fatalf("nobody signed in: %d", r.Code)
	}
	// a new sign-in is told, and so is another account not
	if r := e.do(e.login("view"), "GET", "/api/auth/me", ""); !strings.Contains(r.Body.String(), `"theme":"windows-xp:flat"`) {
		t.Fatalf("after: %s", r.Body)
	}
	if r := e.do("", "POST", "/api/auth/login", `{"username":"view","password":"password-0123"}`); !strings.Contains(r.Body.String(), `"theme":"windows-xp:flat"`) {
		t.Fatalf("sign-in answer: %s", r.Body)
	}
	if r := e.do(e.login("op"), "GET", "/api/auth/me", ""); strings.Contains(r.Body.String(), "theme") {
		t.Fatalf("another account: %s", r.Body)
	}
}
