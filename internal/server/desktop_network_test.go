package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

// lanIP stands for an address of the network: another loopback address, so the tests need no network.
const lanIP = "127.0.0.2"

// served is a window's server on a real listener, as `desktop` runs it.
type served struct {
	*env
	srv *Server
	win string // the window's origin
}

func serveWindow(t *testing.T) *served {
	e := newEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, _ := e.desktop(ln.Addr().String())
	hs := httptest.NewUnstartedServer(srv.E)
	hs.Listener.Close()
	hs.Listener = ln
	hs.Start()
	t.Cleanup(func() { srv.StopNetwork(); hs.Close() })
	return &served{e, srv, hs.URL}
}

// freePort is a port nobody listens on at lanIP.
func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp4", lanIP+":0")
	if err != nil {
		t.Skipf("no second loopback address here: %v", err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// send is a console call over the wire; hdr are header pairs.
func (s *served) send(method, url, body string, ck *http.Cookie, hdr ...string) (int, string, *http.Response) {
	s.t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
			continue
		}
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if ck != nil {
		req.AddCookie(ck)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp
}

func (s *served) enter(base, user string) *http.Cookie {
	s.t.Helper()
	code, body, resp := s.send("POST", base+"/api/auth/login", `{"username":"`+user+`","password":"password-0123"}`, nil)
	for _, c := range resp.Cookies() {
		if strings.HasPrefix(c.Name, sessionCookie) && c.Value != "" {
			return c
		}
	}
	s.t.Fatalf("sign-in of %s at %s: %d %s", user, base, code, body)
	return nil
}

// network asks the window to change network serving and returns what it answered.
func (s *served) network(adm *http.Cookie, n service.Network) (int, networkView) {
	s.t.Helper()
	b, _ := json.Marshal(n)
	code, body, _ := s.send("PUT", s.win+"/api/desktop/network", string(b), adm)
	var v networkView
	_ = json.Unmarshal([]byte(body), &v)
	return code, v
}

func refused(addr string) bool {
	c, err := net.DialTimeout("tcp4", addr, time.Second)
	if err == nil {
		c.Close()
	}
	return err != nil
}

func dial(base string, ck *http.Cookie, origin string) (*websocket.Conn, *http.Response, error) {
	h := http.Header{}
	h.Set("Cookie", ck.Name+"="+ck.Value)
	h.Set("Origin", origin)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(base, "http")+"/api/client/ws", &websocket.DialOptions{HTTPHeader: h})
}

func TestNetworkServing(t *testing.T) {
	s := serveWindow(t)
	port := freePort(t)
	addr := lanIP + ":" + strconv.Itoa(port)
	lan := "http://" + addr
	adm, op := s.enter(s.win, "adm"), s.enter(s.win, "op")

	// off until asked for; the port suggested is 8080
	code, body, _ := s.send("GET", s.win+"/api/desktop/network", "", adm)
	var v networkView
	_ = json.Unmarshal([]byte(body), &v)
	if code != 200 || v.Enabled || v.Serving || v.Port != 8080 || v.URLs == nil || v.PasswordPending {
		t.Fatalf("before: %d %s", code, body)
	}
	if code, _, _ := s.send("GET", s.win+"/api/desktop/network", "", op); code != 403 {
		t.Fatalf("operator reads: %d", code)
	}
	on := service.Network{Enabled: true, Host: lanIP, Port: port}
	b, _ := json.Marshal(on)
	if code, _, _ := s.send("PUT", s.win+"/api/desktop/network", string(b), op); code != 403 || !refused(addr) {
		t.Fatalf("operator turns it on: %d", code)
	}
	if code, body, _ := s.send("PUT", s.win+"/api/desktop/network", `{"enabled":true,"host":"not an address","port":70000}`, adm); code != 422 || !strings.Contains(body, `"field":"host"`) || !strings.Contains(body, `"field":"port"`) {
		t.Fatalf("bad choice: %d %s", code, body)
	}

	code, v = s.network(adm, on)
	if code != 200 || !v.Serving || v.Error != "" || len(v.URLs) != 1 || v.URLs[0] != lan {
		t.Fatalf("on: %d %+v", code, v)
	}
	var ev model.Event
	if s.s.DB.Where("action = ? AND result = ?", "desktop.network", "ok").Last(&ev); ev.Detail != "network serving on "+addr {
		t.Fatalf("audit: %+v", ev)
	}

	// through the network: the console, not told it is a window, with the protections of the web console
	if code, body, _ := s.send("GET", lan+"/api/health", "", nil); code != 200 || strings.Contains(body, "desktop") {
		t.Fatalf("network health: %d %s", code, body)
	}
	if code, body, _ := s.send("GET", lan+"/", "", nil); code != 200 || !strings.Contains(strings.ToLower(body), "<!doctype html") {
		t.Fatalf("network page: %d", code)
	}
	if code, _, _ := s.send("GET", lan+"/api/auth/me", "", nil); code != 401 {
		t.Fatalf("network, nobody signed in: %d", code)
	}
	if code, _, _ := s.send("POST", lan+"/api/auth/login", `{"username":"op","password":"wrong-password"}`, nil); code != 401 {
		t.Fatalf("network, wrong password: %d", code)
	}
	far := s.enter(lan, "view")
	if far.Name != adm.Name || !far.HttpOnly || far.SameSite != http.SameSiteLaxMode || far.Secure {
		t.Fatalf("network cookie: %+v", far)
	}
	if code, body, _ := s.send("GET", lan+"/api/auth/me", "", far); code != 200 || !strings.Contains(body, `"username":"view"`) {
		t.Fatalf("network me: %d %s", code, body)
	}
	if code, _, _ := s.send("POST", lan+"/api/targets", `{"host":"127.0.0.9","confirmed":true}`, far); code != 403 {
		t.Fatalf("a viewer changed something through the network: %d", code)
	}
	target := `{"host":"127.0.0.1","confirmed":true}`
	if code, _, _ := s.send("POST", lan+"/api/targets", target, adm, "Origin", "http://evil.example.org"); code != 403 {
		t.Fatalf("foreign origin: %d", code)
	}
	for _, host := range []string{"my-pc:" + strconv.Itoa(port), "localhost:" + strconv.Itoa(port), strings.TrimPrefix(s.win, "http://")} {
		if code, _, _ := s.send("GET", lan+"/api/health", "", nil, "Host", host); code != 403 {
			t.Fatalf("network, Host %s: %d", host, code)
		}
	}
	if code, body, _ := s.send("POST", lan+"/api/targets", target, adm, "Origin", lan); code != 200 {
		t.Fatalf("network, own origin: %d %s", code, body)
	}
	// what is the window's is not there, even for the administrator
	for _, path := range []string{"/api/desktop/network", "/api/auth/desktop?ticket=00"} {
		if code, _, _ := s.send("GET", lan+path, "", adm); code != 404 {
			t.Fatalf("network has %s: %d", path, code)
		}
	}
	if code, _, _ := s.send("PUT", lan+"/api/desktop/network", `{"enabled":false}`, adm); code != 404 {
		t.Fatalf("network serving changed through the network: %d", code)
	}
	// the WebSocket relay: the origin of the address it was asked at, no other
	if _, resp, err := dial(lan, adm, "http://evil.example.org"); err == nil || resp == nil || resp.StatusCode != 403 {
		t.Fatalf("foreign WebSocket origin: %v %v", resp, err)
	}
	if _, resp, err := dial(lan, adm, s.win); err == nil || resp == nil || resp.StatusCode != 403 {
		t.Fatalf("the window's origin through the network: %v %v", resp, err)
	}
	c, _, err := dial(lan, adm, lan)
	if err != nil {
		t.Fatalf("own WebSocket origin: %v", err)
	}
	c.CloseNow()

	// another port, taken: the choice is kept, nothing is served, the window goes on
	busy, err := net.Listen("tcp4", lanIP+":0")
	if err != nil {
		t.Fatal(err)
	}
	taken := service.Network{Enabled: true, Host: lanIP, Port: busy.Addr().(*net.TCPAddr).Port}
	code, v = s.network(adm, taken)
	if code != 200 || v.Serving || v.Error != "in_use" || v.Detail == "" || !v.Enabled || v.Port != taken.Port || len(v.URLs) != 0 {
		t.Fatalf("taken port: %d %+v", code, v)
	}
	if !refused(addr) {
		t.Fatal("the old port is still served")
	}
	var failed model.Event // a fresh one: a filled ID would be a condition
	if s.s.DB.Where("action = ?", "desktop.network").Last(&failed); !strings.HasSuffix(failed.Detail, "not served: in_use") {
		t.Fatalf("audit of the failure: %+v", failed)
	}
	if code, _, _ := s.send("GET", s.win+"/api/health", "", nil); code != 200 {
		t.Fatalf("the window after the failure: %d", code)
	}
	// the port is free at the next start: served again, with no click
	busy.Close()
	if s.srv.StartNetwork(); refused(busy.Addr().String()) {
		t.Fatal("not served again at the start")
	}
	// the window closes: nothing is left listening
	if s.srv.StopNetwork(); !refused(busy.Addr().String()) {
		t.Fatal("still served after the console stopped")
	}
	for _, action := range []string{"network.start", "network.stop", "network.error"} {
		var n int64
		if s.s.DB.Model(&model.Event{}).Where("kind = ? AND action = ?", "system", action).Count(&n); n == 0 {
			t.Fatalf("no %s system event", action)
		}
	}
	// an address that left this computer
	s.srv.applyNetwork(service.Network{Enabled: true, Host: "192.0.2.1", Port: port})
	if v := s.srv.networkView(); v.Serving || v.Error != "no_address" {
		t.Fatalf("address not here: %+v", v)
	}
	if code, body, _ := s.send("PUT", s.win+"/api/desktop/network", `{"enabled":true,"host":"192.0.2.1","port":8080}`, adm); code != 422 || !strings.Contains(body, `"field":"host"`) {
		t.Fatalf("choosing an address that is not here: %d %s", code, body)
	}

	// off
	if code, v = s.network(adm, service.Network{Host: lanIP, Port: port}); code != 200 || v.Serving || v.Error != "" || !refused(addr) {
		t.Fatalf("off: %d %+v", code, v)
	}
	// not while the administrator password is the generated one
	s.pending()
	if code, _ := s.network(adm, on); code != 409 || !refused(addr) {
		t.Fatalf("on with the password pending: %d", code)
	}
	if code, body, _ := s.send("GET", s.win+"/api/desktop/network", "", adm); code != 200 || !strings.Contains(body, `"password_pending":true`) {
		t.Fatalf("pending shown: %d %s", code, body)
	}
	// a choice stored before the password went back to pending (a reset) is not served at the start
	s.srv.applyNetwork(on)
	if v := s.srv.networkView(); v.Serving || v.Error != "password" || !refused(addr) {
		t.Fatalf("start with the password pending: %+v", v)
	}
}

// Changes that arrive together are made one at a time: what is served is what was stored last, and turning it off
// leaves nothing listening.
func TestNetworkChangesOneAtATime(t *testing.T) {
	s := serveWindow(t)
	adm := s.enter(s.win, "adm")
	a, b := freePort(t), freePort(t)
	for b == a {
		b = freePort(t)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.network(adm, service.Network{Enabled: true, Host: lanIP, Port: []int{a, b}[i%2]})
		}()
	}
	wg.Wait()
	v := s.srv.networkView()
	other := a + b - v.Port
	if !v.Serving || refused(lanIP+":"+strconv.Itoa(v.Port)) || !refused(lanIP+":"+strconv.Itoa(other)) {
		t.Fatalf("stored %d: serving %v, port %d refused %v, port %d refused %v", v.Port, v.Serving,
			v.Port, refused(lanIP+":"+strconv.Itoa(v.Port)), other, refused(lanIP+":"+strconv.Itoa(other)))
	}
	if code, v := s.network(adm, service.Network{Host: lanIP, Port: a}); code != 200 || v.Serving {
		t.Fatalf("off: %d %+v", code, v)
	}
	for _, p := range []int{a, b} {
		if !refused(lanIP + ":" + strconv.Itoa(p)) {
			t.Fatalf("port %d is still served after it was turned off", p)
		}
	}
}

// Turning network serving off ends what came through it, and only that.
func TestNetworkStopEndsStreams(t *testing.T) {
	old := networkGrace
	networkGrace = 300 * time.Millisecond
	t.Cleanup(func() { networkGrace = old })

	var closed atomic.Int32
	wsfx := wsFixture(t, &closed)
	defer wsfx.Close()
	var gone atomic.Int32
	ssefx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, ": hello\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		gone.Add(1)
	}))
	defer ssefx.Close()

	s := serveWindow(t)
	// a handler that never ends by itself: what the grace period is for
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	s.srv.E.GET("/endless", func(c *echo.Context) error {
		c.Response().WriteHeader(200)
		_, _ = c.Response().Write([]byte("x"))
		http.NewResponseController(c.Response()).Flush()
		<-release
		return nil
	})
	port := freePort(t)
	addr := lanIP + ":" + strconv.Itoa(port)
	lan := "http://" + addr
	adm := s.enter(s.win, "adm")
	if code, body, _ := s.send("POST", s.win+"/api/targets", `{"host":"127.0.0.1","confirmed":true}`, adm); code != 200 {
		t.Fatal(body)
	}
	if code, v := s.network(adm, service.Network{Enabled: true, Host: lanIP, Port: port}); code != 200 || !v.Serving {
		t.Fatalf("on: %d %+v", code, v)
	}
	op := s.enter(lan, "op")

	open := func(base string, ck *http.Cookie) *wsClient {
		c, _, err := dial(base, ck, base)
		if err != nil {
			t.Fatal(err)
		}
		w := &wsClient{t, c}
		w.send(connectMsg("ws" + strings.TrimPrefix(wsfx.URL, "http") + "/echo"))
		if o := w.next(); o.Type != "open" {
			t.Fatalf("want open, got %+v", o)
		}
		return w
	}
	inWindow, inNetwork := open(s.win, adm), open(lan, op)
	defer inWindow.c.CloseNow()
	defer inNetwork.c.CloseNow()

	stream := func(base string, ck *http.Cookie) (*bufio.Reader, io.Closer) {
		req, _ := http.NewRequest("POST", base+"/api/client/sse", strings.NewReader(`{"request":{"url":"`+ssefx.URL+`/hold"}}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Requested-With", "x")
		req.AddCookie(ck)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewReader(resp.Body)
		if l, err := lines.ReadString('\n'); err != nil || !strings.Contains(l, `"open"`) {
			t.Fatalf("stream at %s: %q %v", base, l, err)
		}
		return lines, resp.Body
	}
	// the window's own: its target must still be held at the end. Closed before the fixture, which waits for it.
	_, own := stream(s.win, adm)
	defer own.Close()
	lines, far := stream(lan, op)
	defer far.Close()
	endless, err := http.Get(lan + "/endless")
	if err != nil {
		t.Fatal(err)
	}
	defer endless.Body.Close()

	began := time.Now()
	if code, v := s.network(adm, service.Network{Host: lanIP, Port: port}); code != 200 || v.Serving {
		t.Fatalf("off: %d %+v", code, v)
	}
	if took := time.Since(began); took < networkGrace || took > 3*time.Second {
		t.Fatalf("stopping took %s", took)
	}
	if !refused(addr) {
		t.Fatal("the port still accepts connections")
	}
	// the relays through the network were told why, and their targets were let go
	if o := inNetwork.next(); o.Type != "close" || o.By != "server" || o.Reason != networkOff {
		t.Fatalf("network WebSocket: %+v", o)
	}
	var last rtOut
	for {
		l, err := lines.ReadString('\n')
		if strings.TrimSpace(l) != "" {
			_ = json.Unmarshal([]byte(l), &last)
		}
		if err != nil {
			break
		}
	}
	if last.Type != "close" || last.By != "server" || last.Reason != networkOff {
		t.Fatalf("network stream: %+v", last)
	}
	deadline := time.Now().Add(3 * time.Second)
	for (closed.Load() == 0 || gone.Load() == 0) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if closed.Load() != 1 || gone.Load() != 1 {
		t.Fatalf("targets let go: WebSocket %d, stream %d", closed.Load(), gone.Load())
	}
	// what would never end was cut
	if _, err := io.ReadAll(endless.Body); err == nil {
		t.Fatal("the endless answer ended without being cut")
	}
	// the window's own relay and stream go on (one stream target let go, not two)
	inWindow.send(map[string]any{"type": "send", "data": "still here"})
	if out, in := inWindow.next(), inWindow.next(); out.Dir != "out" || in.Data != "still here" {
		t.Fatalf("the window's relay: %+v %+v", out, in)
	}
}
