package server

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/labstack/echo/v5"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/service"
)

// MaxRealtimeMessage is the largest WebSocket message or SSE event relayed; a larger one ends the session (1009).
const MaxRealtimeMessage = 1 << 20

// MaxConnectFrame bounds the console's first frame (where to connect: URL, headers, subprotocols).
const MaxConnectFrame = 64 << 10

// realtime messages between the console and the server (JSON text frames, or NDJSON lines for SSE)
type rtIn struct {
	Type      string          `json:"type"` // connect | send | close
	Request   apiclient.Draft `json:"request"`
	EnvID     uint            `json:"environment_id"`
	ItemID    uint            `json:"item_id"`
	Protocols []string        `json:"protocols"`
	Data      string          `json:"data"`
	Binary    bool            `json:"binary"`
}

type rtOut struct {
	Type     string `json:"type"` // open | msg | event | close | error
	Dir      string `json:"dir,omitempty"`
	Data     string `json:"data,omitempty"`
	Binary   bool   `json:"binary,omitempty"`
	Size     int    `json:"size,omitempty"`
	At       string `json:"at"`
	Protocol string `json:"protocol,omitempty"`
	Status   int    `json:"status,omitempty"`
	Code     int    `json:"code,omitempty"`
	Reason   string `json:"reason,omitempty"`
	By       string `json:"by,omitempty"` // target | you | limit | server
	Event    string `json:"event,omitempty"`
	ID       string `json:"id,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// consoleOrigin is the origin the console is served from: public_url when set, else the request's scheme and host.
func (srv *Server) consoleOrigin(r *http.Request) string {
	if srv.Cfg.PublicURL != "" {
		return srv.Cfg.PublicURL
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + strings.ToLower(r.Host)
}

// sessionToken is the console session cookie of a request ("" for a token call).
func sessionToken(c *echo.Context) string {
	if t, ok := c.Get("token").(string); ok {
		return t
	}
	return ""
}

func (srv *Server) clientRealtimeRoutes() {
	s := srv.S
	// WebSocket: a cross-site page must not be able to open it with the user's cookie, so the Origin must be exactly
	// the console's; the first frame says where to connect
	srv.selfAudited("GET", "/client/ws", permOperate, "client.ws", func(c *echo.Context) error {
		p := principal(c)
		r := c.Request()
		if o := r.Header.Get("Origin"); o == "" || o != srv.consoleOrigin(r) {
			s.AuditClient(p, "client.ws.open", "GET", "origin "+fmt.Sprintf("%q", o), 0, apiclient.RefusedInput)
			return service.Forbidden("the WebSocket relay only accepts the console's own origin")
		}
		// only the console page opens it: an API token (no browser session) cannot hold a relay a sign-out would not end
		token := sessionToken(c)
		if token == "" {
			s.AuditClient(p, "client.ws.open", "GET", "-", 0, apiclient.RefusedInput)
			return service.Forbidden("the WebSocket relay needs a console session (sign in on the console)")
		}
		sess, err := s.RealtimeOpen(context.Background(), p, service.SessionKey(token), "websocket")
		if err != nil {
			s.AuditClient(p, "client.ws.open", "GET", "-", 0, apiclient.RefusedLimit)
			return err
		}
		defer s.RealtimeDone(sess)
		defer srv.trackRealtime(r, sess)()
		browser, err := websocket.Accept(c.Response(), r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // Origin checked above
		if err != nil {
			return nil
		}
		browser.SetReadLimit(MaxConnectFrame) // raised once the connect frame is read
		srv.relayWS(sess, p, token, browser)
		return nil
	})

	// SSE: the console posts the request, the server opens the stream and relays each event as an NDJSON line
	srv.selfAudited("POST", "/client/sse", permOperate, "client.sse", func(c *echo.Context) error {
		p := principal(c)
		var in service.SendInput
		if err := bindLimited(srv, c, &in); err != nil {
			return err
		}
		in.Request.Kind = "sse"
		prep, err := s.RealtimePrepare(p, in)
		if err != nil {
			return err
		}
		sess, err := s.RealtimeOpen(c.Request().Context(), p, service.SessionKey(sessionToken(c)), "sse")
		if err != nil {
			s.AuditClient(p, "client.sse.open", "GET", apiclient.AuditTarget(prep.URL.String(), prep.TypedPath), 0, apiclient.RefusedLimit)
			return err
		}
		defer s.RealtimeDone(sess)
		defer srv.trackRealtime(c.Request(), sess)()
		srv.relaySSE(c, sess, p, prep)
		return nil
	})
}

// relayWS connects to the target named by the console's first frame and relays both ways until one side closes, a
// limit is reached or the session is closed (sign-out, revocation, shutdown).
func (srv *Server) relayWS(sess *service.RealtimeSession, p *service.Principal, token string, browser *websocket.Conn) {
	s := srv.S
	ctx := sess.Ctx
	var wmu sync.Mutex
	// order keeps the log in the order things happened: a message is written to the target and logged "out" as one
	// step, so the target's reply ("in") is never logged before the message it answers
	var order sync.Mutex
	tell := func(o rtOut) {
		o.At = now()
		b, _ := json.Marshal(o)
		wmu.Lock()
		defer wmu.Unlock()
		wctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = browser.Write(wctx, websocket.MessageText, b)
	}
	defer browser.CloseNow()

	// the first frame: where to connect
	first, cancelFirst := context.WithTimeout(ctx, 30*time.Second)
	_, raw, err := browser.Read(first)
	cancelFirst()
	if err != nil {
		return
	}
	// a message is relayed as JSON with its data as a string (base64 when binary): room for that encoding
	browser.SetReadLimit(2 * MaxRealtimeMessage)
	var in rtIn
	if json.Unmarshal(raw, &in) != nil || in.Type != "connect" {
		tell(rtOut{Type: "error", Detail: "the first message must be connect"})
		_ = browser.Close(websocket.StatusPolicyViolation, "connect first")
		return
	}
	in.Request.Kind = "websocket"
	prep, err := s.RealtimePrepare(p, service.SendInput{Request: in.Request, EnvID: in.EnvID, ItemID: in.ItemID})
	if err != nil {
		tell(rtOut{Type: "error", Detail: err.Error()})
		_ = browser.Close(websocket.StatusPolicyViolation, "refused")
		return
	}
	target := apiclient.AuditTarget(prep.URL.String(), prep.TypedPath)
	pol := s.ClientPolicy()
	tr := pol.Transport()
	tr.ForceAttemptHTTP2 = false
	tr.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	hdr := prep.Header.Clone()
	for k := range hdr {
		if strings.HasPrefix(strings.ToLower(k), "sec-websocket-") || strings.EqualFold(k, "Connection") || strings.EqualFold(k, "Upgrade") {
			hdr.Del(k)
		}
	}
	dctx, cancelDial := context.WithTimeout(ctx, prep.Timeout)
	up, resp, err := websocket.Dial(dctx, prep.URL.String(), &websocket.DialOptions{HTTPClient: pol.Client(tr, false), HTTPHeader: hdr, Subprotocols: in.Protocols})
	cancelDial()
	if err != nil {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		class := apiclient.ErrorClass(err)
		if status != 0 {
			class = ""
		}
		s.AuditClient(p, "client.ws.open", "GET", target, status, orClass(class, status))
		detail := "could not connect: " + class
		if status != 0 {
			detail = fmt.Sprintf("the target answered %d instead of switching to WebSocket", status)
		}
		tell(rtOut{Type: "error", Detail: detail, Status: status})
		_ = browser.Close(websocket.StatusNormalClosure, "not connected")
		return
	}
	defer up.CloseNow()
	up.SetReadLimit(MaxRealtimeMessage)
	s.AuditClient(p, "client.ws.open", "GET", target, http.StatusSwitchingProtocols, "")
	tell(rtOut{Type: "open", Protocol: up.Subprotocol(), Status: http.StatusSwitchingProtocols})

	lim := s.Settings().Client
	var sent, received int
	var cmu sync.Mutex
	count := func(in bool) int {
		cmu.Lock()
		defer cmu.Unlock()
		if in {
			received++
		} else {
			sent++
		}
		return sent + received
	}
	type ending struct {
		code   websocket.StatusCode
		reason string
		by     string
	}
	done := make(chan ending, 4)
	end := func(e ending) {
		select {
		case done <- e:
		default:
		}
	}

	// reads use their own context: cancelling a read closes its connection, and the console must hear why first
	rctx, rcancel := context.WithCancel(context.Background())
	defer rcancel()
	// target → console
	go func() {
		for {
			typ, b, err := up.Read(rctx)
			if err != nil {
				code := websocket.CloseStatus(err)
				switch {
				case strings.Contains(err.Error(), "read limited"):
					end(ending{websocket.StatusMessageTooBig, "message too big (over 1 MiB)", "limit"})
				case code != -1:
					var ce websocket.CloseError
					reason := ""
					if errors.As(err, &ce) {
						reason = ce.Reason
					}
					end(ending{code, reason, "target"})
				default:
					end(ending{websocket.StatusGoingAway, "connection lost", "target"})
				}
				return
			}
			o := rtOut{Type: "msg", Dir: "in", Size: len(b)}
			if typ == websocket.MessageBinary {
				o.Binary, o.Data = true, base64.StdEncoding.EncodeToString(b)
			} else {
				o.Data = string(b)
			}
			order.Lock()
			tell(o)
			order.Unlock()
			if count(true) >= lim.RealtimeMessages {
				end(ending{websocket.StatusPolicyViolation, fmt.Sprintf("message limit reached (%d)", lim.RealtimeMessages), "limit"})
				return
			}
		}
	}()
	// console → target
	go func() {
		for {
			_, raw, err := browser.Read(rctx)
			if err != nil {
				if websocket.CloseStatus(err) == websocket.StatusMessageTooBig {
					end(ending{websocket.StatusMessageTooBig, "message too big (more than 1 MiB): not sent", "limit"})
					return
				}
				end(ending{websocket.StatusNormalClosure, "the page closed the session", "you"})
				return
			}
			var m rtIn
			if json.Unmarshal(raw, &m) != nil {
				continue
			}
			switch m.Type {
			case "close":
				end(ending{websocket.StatusNormalClosure, "disconnected", "you"})
				return
			case "send":
				typ, data := websocket.MessageText, []byte(m.Data)
				if m.Binary {
					if b, err := base64.StdEncoding.DecodeString(m.Data); err == nil {
						typ, data = websocket.MessageBinary, b
					}
				}
				if len(data) > MaxRealtimeMessage {
					end(ending{websocket.StatusMessageTooBig, "message too big (more than 1 MiB): not sent", "limit"})
					return
				}
				wctx, cancel := context.WithTimeout(rctx, 30*time.Second)
				order.Lock()
				err := up.Write(wctx, typ, data)
				if err == nil {
					tell(rtOut{Type: "msg", Dir: "out", Data: m.Data, Binary: m.Binary, Size: len(data)})
				}
				order.Unlock()
				cancel()
				if err != nil {
					end(ending{websocket.StatusGoingAway, "could not send: connection lost", "target"})
					return
				}
				if count(false) >= lim.RealtimeMessages {
					end(ending{websocket.StatusPolicyViolation, fmt.Sprintf("message limit reached (%d)", lim.RealtimeMessages), "limit"})
					return
				}
			}
		}
	}()

	timer := time.NewTimer(lim.RealtimeDuration.D())
	defer timer.Stop()
	alive := time.NewTicker(30 * time.Second)
	defer alive.Stop()
	var e ending
wait:
	for {
		select {
		case e = <-done:
			break wait
		case <-timer.C:
			e = ending{websocket.StatusNormalClosure, fmt.Sprintf("duration limit reached (%s)", lim.RealtimeDuration.D()), "limit"}
			break wait
		case <-alive.C:
			if !s.SessionAlive(token) {
				e = ending{websocket.StatusPolicyViolation, "the console session ended", "server"}
				break wait
			}
		case <-ctx.Done():
			reason := "closed by the server"
			if c := context.Cause(ctx); c != nil && !errors.Is(c, context.Canceled) {
				reason = c.Error()
			}
			e = ending{websocket.StatusGoingAway, reason, "server"}
			break wait
		}
	}
	if e.by != "target" {
		code := e.code
		if code == websocket.StatusMessageTooBig || code < 1000 {
			code = websocket.StatusNormalClosure
		}
		cctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		go func() { <-cctx.Done(); _ = up.CloseNow() }()
		_ = up.Close(code, truncReason(e.reason))
		cancel()
	}
	cmu.Lock()
	ns, nr := sent, received
	cmu.Unlock()
	ended := fmt.Sprintf("%d %s (%s)", int(e.code), e.reason, e.by)
	s.AuditClient(p, "client.ws.close", "GET", target, 0, "")
	s.RealtimeHistory(p, "websocket", prep, sess.Started, ns, nr, ended)
	tell(rtOut{Type: "close", Code: int(e.code), Reason: e.reason, By: e.by})
	if e.by != "you" {
		_ = browser.Close(websocket.StatusNormalClosure, "")
	}
}

func orClass(class string, status int) string {
	if status != 0 {
		return ""
	}
	if class == "" {
		return "connect"
	}
	return class
}

// truncReason keeps a close reason within the 123 bytes the protocol allows.
func truncReason(s string) string {
	if len(s) > 120 {
		return s[:120]
	}
	return s
}

// relaySSE opens an event stream and relays each event as an NDJSON line until the stream ends, the console stops
// (closes the request), a limit is reached or the session is closed.
func (srv *Server) relaySSE(c *echo.Context, sess *service.RealtimeSession, p *service.Principal, prep *apiclient.Prepared) {
	s := srv.S
	ctx := sess.Ctx
	lim := s.Settings().Client
	ctx, cancel := context.WithTimeout(ctx, lim.RealtimeDuration.D())
	defer cancel()
	target := apiclient.AuditTarget(prep.URL.String(), prep.TypedPath)
	send := ndjson(c)
	tell := func(o rtOut) {
		o.At = now()
		send(o)
	}
	req, err := prep.Request(ctx)
	if err != nil {
		tell(rtOut{Type: "error", Detail: err.Error()})
		return
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/event-stream")
	}
	req.Header.Set("Cache-Control", "no-cache")
	pol := s.ClientPolicy()
	cl := pol.Client(pol.Transport(), prep.Follow)
	resp, err := cl.Do(req)
	if err != nil {
		class := apiclient.ErrorClass(err)
		s.AuditClient(p, "client.sse.open", "GET", target, 0, class)
		tell(rtOut{Type: "error", Detail: "could not connect: " + class})
		return
	}
	defer resp.Body.Close()
	s.AuditClient(p, "client.sse.open", "GET", target, resp.StatusCode, "")
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != 200 || !strings.HasPrefix(ct, "text/event-stream") {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		tell(rtOut{Type: "error", Status: resp.StatusCode, Detail: fmt.Sprintf("the target answered %d %s, not an event stream", resp.StatusCode, ct), Data: string(b)})
		s.RealtimeHistory(p, "sse", prep, sess.Started, 0, 0, fmt.Sprintf("status %d", resp.StatusCode))
		return
	}
	tell(rtOut{Type: "open", Status: resp.StatusCode})
	received := 0
	reason, by := "the stream ended", "target"
	rd := bufio.NewReaderSize(resp.Body, 64<<10)
	var ev rtOut
	var data bytes.Buffer
	size := 0
	reset := func() {
		ev = rtOut{Type: "event"}
		data.Reset()
		size = 0
	}
	reset()
loop:
	for {
		line, err := readLine(rd, MaxRealtimeMessage-size)
		if errors.Is(err, errTooBig) {
			reason, by = "event too big (over 1 MiB)", "limit"
			break
		}
		if err != nil {
			switch {
			case errors.Is(context.Cause(ctx), context.DeadlineExceeded):
				reason, by = fmt.Sprintf("duration limit reached (%s)", lim.RealtimeDuration.D()), "limit"
			case c.Request().Context().Err() != nil:
				reason, by = "stopped", "you"
			case ctx.Err() != nil:
				reason, by = "closed by the server", "server"
				if cs := context.Cause(sess.Ctx); cs != nil && !errors.Is(cs, context.Canceled) {
					reason = cs.Error()
				}
			}
			break loop
		}
		size += len(line)
		if line == "" { // dispatch
			if data.Len() > 0 || ev.Event != "" {
				ev.Data = strings.TrimSuffix(data.String(), "\n")
				ev.Size = len(ev.Data)
				if ev.Event == "" {
					ev.Event = "message"
				}
				tell(ev)
				received++
				if received >= lim.RealtimeMessages {
					reason, by = fmt.Sprintf("message limit reached (%d)", lim.RealtimeMessages), "limit"
					break loop
				}
			}
			reset()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, _ := strings.Cut(line, ":")
		val = strings.TrimPrefix(val, " ")
		switch field {
		case "event":
			ev.Event = val
		case "data":
			data.WriteString(val)
			data.WriteByte('\n')
		case "id":
			ev.ID = val
		}
	}
	tell(rtOut{Type: "close", Reason: reason, By: by})
	s.AuditClient(p, "client.sse.close", "GET", target, 0, "")
	s.RealtimeHistory(p, "sse", prep, sess.Started, 0, received, reason+" ("+by+")")
}

var errTooBig = errors.New("too big")

// readLine reads one line (without its end) of at most max bytes.
func readLine(r *bufio.Reader, max int) (string, error) {
	var b []byte
	for {
		chunk, isPrefix, err := r.ReadLine()
		if err != nil {
			return "", err
		}
		b = append(b, chunk...)
		if len(b) > max {
			return "", errTooBig
		}
		if !isPrefix {
			return string(b), nil
		}
	}
}
