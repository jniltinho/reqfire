package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jniltinho/reqfire/internal/model"
)

// wsFixture: /echo echoes, /close1008 closes with 1008, /big sends 3 MiB, /hold keeps the connection until it closes.
func wsFixture(t *testing.T, closed *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.CloseNow()
		c.SetReadLimit(8 << 20)
		ctx := r.Context()
		switch r.URL.Path {
		case "/close1008":
			_ = c.Close(websocket.StatusPolicyViolation, "go away")
		case "/big":
			_ = c.Write(ctx, websocket.MessageText, []byte(strings.Repeat("x", 3<<20)))
			_, _, _ = c.Read(ctx)
		default:
			for {
				typ, b, err := c.Read(ctx)
				if err != nil {
					if closed != nil {
						closed.Add(1)
					}
					return
				}
				if r.URL.Path == "/echo" {
					_ = c.Write(ctx, typ, b)
				}
			}
		}
	}))
}

type wsClient struct {
	t *testing.T
	c *websocket.Conn
}

func (e *env) ws(t *testing.T, base, session, origin string) (*wsClient, *http.Response, error) {
	h := http.Header{}
	h.Set("Cookie", sessionCookie+"="+session)
	if origin != "" {
		h.Set("Origin", origin)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(base, "http")+"/api/client/ws", &websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		return nil, resp, err
	}
	c.SetReadLimit(4 << 20)
	return &wsClient{t, c}, resp, nil
}

func (w *wsClient) send(v any) {
	w.t.Helper()
	b, _ := json.Marshal(v)
	if err := w.c.Write(context.Background(), websocket.MessageText, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *wsClient) next() rtOut {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, b, err := w.c.Read(ctx)
	if err != nil {
		w.t.Fatalf("read: %v", err)
	}
	var o rtOut
	_ = json.Unmarshal(b, &o)
	return o
}

func connectMsg(url string) map[string]any {
	return map[string]any{"type": "connect", "request": map[string]any{"url": url}}
}

func TestWebSocketRelay(t *testing.T) {
	var closed atomic.Int32
	fx := wsFixture(t, &closed)
	defer fx.Close()
	e := newEnv(t)
	adm, op := e.login("adm"), e.login("op")
	if r := e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`); r.Code != 200 {
		t.Fatal(r.Body)
	}
	hs := httptest.NewServer(e.srv.E)
	defer hs.Close()
	origin := hs.URL
	fxWS := "ws" + strings.TrimPrefix(fx.URL, "http")

	// Origin: missing, "null" and foreign are refused before the upgrade, and audited
	for _, o := range []string{"", "null", "https://evil.example"} {
		if _, resp, err := e.ws(t, hs.URL, op, o); err == nil || resp == nil || resp.StatusCode != 403 {
			t.Fatalf("origin %q: want 403, got %v %v", o, resp, err)
		}
	}
	var denied int64
	e.s.DB.Model(&model.Event{}).Where("action = ? AND result = ?", "client.ws.open", "denied").Count(&denied)
	if denied != 3 {
		t.Fatalf("origin refusals audited %d", denied)
	}

	// echo round trip
	c, _, err := e.ws(t, hs.URL, op, origin)
	if err != nil {
		t.Fatal(err)
	}
	c.send(connectMsg(fxWS + "/echo"))
	if o := c.next(); o.Type != "open" {
		t.Fatalf("want open, got %+v", o)
	}
	c.send(map[string]any{"type": "send", "data": `{"ping":1}`})
	out, in := c.next(), c.next()
	if out.Dir != "out" || in.Dir != "in" || in.Data != `{"ping":1}` {
		t.Fatalf("echo: %+v %+v", out, in)
	}
	c.send(map[string]any{"type": "close"})
	if o := c.next(); o.Type != "close" || o.By != "you" {
		t.Fatalf("close: %+v", o)
	}
	var h model.ClientHistory
	e.s.DB.Last(&h)
	if h.Kind != "websocket" || h.Sent != 1 || h.Received != 1 {
		t.Fatalf("history: %+v", h)
	}

	// the target closes with 1008
	c2, _, _ := e.ws(t, hs.URL, op, origin)
	c2.send(connectMsg(fxWS + "/close1008"))
	c2.next()
	if o := c2.next(); o.Type != "close" || o.Code != 1008 || o.Reason != "go away" {
		t.Fatalf("1008: %+v", o)
	}

	// a 3 MiB message ends the session with 1009
	c3, _, _ := e.ws(t, hs.URL, op, origin)
	c3.send(connectMsg(fxWS + "/big"))
	c3.next()
	if o := c3.next(); o.Type != "close" || o.Code != 1009 {
		t.Fatalf("1009: %+v", o)
	}

	// the console sends a message larger than 1 MiB: the session ends with 1009, nothing is relayed
	c5, _, _ := e.ws(t, hs.URL, op, origin)
	c5.send(connectMsg(fxWS + "/echo"))
	c5.next()
	c5.send(map[string]any{"type": "send", "data": strings.Repeat("y", 3<<19)})
	if o := c5.next(); o.Type != "close" || o.Code != 1009 || o.By != "limit" {
		t.Fatalf("console 1009: %+v", o)
	}
	c5.c.CloseNow()

	// a connect frame over 64 KiB is not read: the browser connection closes with 1009. The server stops reading
	// mid-frame, so the write can be reset before it ends and the reset can overtake the close frame
	c6, _, _ := e.ws(t, hs.URL, op, origin)
	b6, _ := json.Marshal(map[string]any{"type": "connect", "request": map[string]any{"url": fxWS + "/echo", "headers": []map[string]string{{"name": "X-Pad", "value": strings.Repeat("z", 100<<10)}}}})
	_ = c6.c.Write(context.Background(), websocket.MessageText, b6)
	ctx6, cancel6 := context.WithTimeout(context.Background(), 5*time.Second)
	_, _, err6 := c6.c.Read(ctx6)
	cancel6()
	if st := websocket.CloseStatus(err6); err6 == nil || errors.Is(err6, context.DeadlineExceeded) || (st != -1 && st != websocket.StatusMessageTooBig) {
		t.Fatalf("connect frame: %v", err6)
	}

	// an API token (no console session) cannot open the relay
	tr := e.do(adm, "POST", "/api/tokens", `{"name":"ws","days":1}`)
	var tok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tr.Body.Bytes(), &tok)
	th := http.Header{"Authorization": {"Bearer " + tok.Token}, "Origin": {origin}}
	tctx, tcancel := context.WithTimeout(context.Background(), 5*time.Second)
	_, tresp, terr := websocket.Dial(tctx, "ws"+strings.TrimPrefix(hs.URL, "http")+"/api/client/ws", &websocket.DialOptions{HTTPHeader: th})
	tcancel()
	if terr == nil || tresp == nil || tresp.StatusCode != 403 {
		t.Fatalf("token upgrade: %v %v", tresp, terr)
	}

	// an unlisted host is refused
	c4, _, _ := e.ws(t, hs.URL, op, origin)
	c4.send(connectMsg("ws://unlisted.example.org/x"))
	if o := c4.next(); o.Type != "error" || !strings.Contains(o.Detail, "unlisted.example.org") {
		t.Fatalf("unlisted: %+v", o)
	}

	// three sessions at most; signing out closes them and their targets
	for _, x := range []*wsClient{c, c2, c3, c4} {
		x.c.CloseNow()
	}
	time.Sleep(100 * time.Millisecond)
	var open []*wsClient
	for i := range 3 {
		ci, _, err := e.ws(t, hs.URL, op, origin)
		if err != nil {
			t.Fatal(i, err)
		}
		ci.send(connectMsg(fxWS + "/hold"))
		if o := ci.next(); o.Type != "open" {
			t.Fatalf("hold %d: %+v", i, o)
		}
		open = append(open, ci)
	}
	if _, resp, err := e.ws(t, hs.URL, op, origin); err == nil || resp.StatusCode != 429 {
		t.Fatalf("4th session: %v %v", resp, err)
	}
	if r := e.do(op, "POST", "/api/auth/logout", ""); r.Code != 204 {
		t.Fatal(r.Code)
	}
	for _, ci := range open {
		if o := ci.next(); o.Type != "close" || o.By != "server" {
			t.Fatalf("after logout: %+v", o)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for closed.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if closed.Load() < 3 {
		t.Fatalf("the targets saw %d closes", closed.Load())
	}
}

func TestSSERelay(t *testing.T) {
	var gone atomic.Int32
	fx := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		switch r.URL.Path {
		case "/three":
			for i := 1; i <= 3; i++ {
				fmt.Fprintf(w, "event: update\nid: %d\ndata: {\"n\":%d}\n\n", i, i)
				fl.Flush()
			}
		case "/big":
			fmt.Fprintf(w, "data: %s\n\n", strings.Repeat("y", 2<<20))
		case "/hold":
			fmt.Fprint(w, ": hello\n\n")
			fl.Flush()
			<-r.Context().Done()
			gone.Add(1)
		}
	}))
	defer fx.Close()
	e := newEnv(t)
	adm, op := e.login("adm"), e.login("op")
	e.do(adm, "POST", "/api/targets", `{"host":"127.0.0.1","confirmed":true}`)

	lines := func(body string) []rtOut {
		var out []rtOut
		for _, l := range strings.Split(strings.TrimSpace(body), "\n") {
			var o rtOut
			_ = json.Unmarshal([]byte(l), &o)
			out = append(out, o)
		}
		return out
	}
	r := e.do(op, "POST", "/api/client/sse", `{"request":{"url":"`+fx.URL+`/three"}}`)
	ev := lines(r.Body.String())
	if len(ev) != 5 || ev[1].Event != "update" || ev[3].Data != `{"n":3}` || ev[4].Type != "close" {
		t.Fatalf("three events: %s", r.Body)
	}
	r = e.do(op, "POST", "/api/client/sse", `{"request":{"url":"`+fx.URL+`/big"}}`)
	ev = lines(r.Body.String())
	if last := ev[len(ev)-1]; last.Type != "close" || last.By != "limit" {
		t.Fatalf("oversized: %s", r.Body)
	}

	// stopping (closing the request) closes the upstream
	hs := httptest.NewServer(e.srv.E)
	defer hs.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "POST", hs.URL+"/api/client/sse", strings.NewReader(`{"request":{"url":"`+fx.URL+`/hold"}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Requested-With", "x")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: op})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 256)
	_, _ = resp.Body.Read(buf)
	cancel()
	resp.Body.Close()
	deadline := time.Now().Add(3 * time.Second)
	for gone.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if gone.Load() != 1 {
		t.Fatal("the upstream stream stayed open")
	}
}
