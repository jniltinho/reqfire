package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// Realtime (WebSocket and SSE) sessions are opened by the server for a user. Each is registered so that signing out,
// a revoked session and the server's shutdown close it, and so a user cannot hold more than the configured number.

// RealtimeSession is one live session.
type RealtimeSession struct {
	ID      string
	Owner   string
	Session string // the console session (token hash) it belongs to; "" for a token call
	Kind    string // websocket | sse
	Started time.Time
	Ctx     context.Context
	cancel  context.CancelCauseFunc
}

// Close ends the session, saying why.
func (r *RealtimeSession) Close(reason string) { r.cancel(fmt.Errorf("%s", reason)) }

type realtimeRegistry struct {
	mu       sync.Mutex
	sessions map[string]*RealtimeSession
}

func (s *Service) rt() *realtimeRegistry {
	c := s.cs()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rt.sessions == nil {
		c.rt.sessions = map[string]*RealtimeSession{}
	}
	return &c.rt
}

// RealtimeOpen registers a session, refusing one over the user's limit. Its context ends when the session must close.
func (s *Service) RealtimeOpen(parent context.Context, p *Principal, session, kind string) (*RealtimeSession, error) {
	reg := s.rt()
	owner := Owner(p)
	lim := s.Settings().Client.RealtimeSessions
	reg.mu.Lock()
	defer reg.mu.Unlock()
	n := 0
	for _, r := range reg.sessions {
		if r.Owner == owner {
			n++
		}
	}
	if n >= lim {
		return nil, &Error{Status: 429, Title: "Too many realtime sessions", Detail: fmt.Sprintf("at most %d realtime sessions may be open at once (Settings)", lim)}
	}
	ctx, cancel := context.WithCancelCause(parent)
	r := &RealtimeSession{ID: apiclient.NewID(), Owner: owner, Session: session, Kind: kind, Started: s.now(), Ctx: ctx, cancel: cancel}
	reg.sessions[r.ID] = r
	return r, nil
}

// RealtimeDone unregisters a session.
func (s *Service) RealtimeDone(r *RealtimeSession) {
	reg := s.rt()
	reg.mu.Lock()
	delete(reg.sessions, r.ID)
	reg.mu.Unlock()
	r.cancel(nil)
}

// CloseRealtime closes the sessions of a console session (sign-out, revocation), or every one when session is "".
func (s *Service) CloseRealtime(session, reason string) int {
	reg := s.rt()
	reg.mu.Lock()
	defer reg.mu.Unlock()
	n := 0
	for _, r := range reg.sessions {
		if session == "" || r.Session == session {
			r.Close(reason)
			n++
		}
	}
	return n
}

// SessionKey is how a console session is named in the realtime registry (never the token itself).
func SessionKey(token string) string {
	if token == "" {
		return ""
	}
	return tokenHash(token)
}

// SessionAlive tells whether a console session still exists (a revoked or expired one closes its realtime sessions).
func (s *Service) SessionAlive(token string) bool {
	if token == "" {
		return true
	}
	_, err := s.SessionUser(token)
	return err == nil
}

// RealtimePrepare prepares a realtime connection like a request: destination rules and secret bindings apply.
func (s *Service) RealtimePrepare(p *Principal, in SendInput) (*apiclient.Prepared, error) {
	in.Request.Method = "GET"
	in.Request.Body = apiclient.Body{Type: apiclient.BodyNone}
	in.Request.Checks, in.Request.Captures = nil, nil
	src, err := s.source(&in)
	if err != nil {
		return nil, err
	}
	prep, err := apiclient.Prepare(src, s.clientLimits(), s.ClientPolicy())
	if err != nil {
		s.auditRefusal(p, in.Request, err)
		return nil, refusalError(err)
	}
	return prep, nil
}

// RealtimeHistory keeps a realtime session in the user's history: no message content.
func (s *Service) RealtimeHistory(p *Principal, kind string, prep *apiclient.Prepared, started time.Time, sent, received int, ended string) {
	if p == nil || p.UserID == 0 {
		return
	}
	b, _ := json.Marshal(prep.Typed)
	s.DB.Create(&model.ClientHistory{Owner: Owner(p), Kind: kind, Method: prep.Method, URL: prep.Typed.URL, Data: string(b),
		DurationMS: float64(s.now().Sub(started).Milliseconds()), Sent: sent, Received: received, Ended: ended})
}
