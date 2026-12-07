// Package service holds the rules of the application: what may be saved, started, cancelled or deleted, and the
// audit of it. HTTP handlers and CLI commands only call it.
package service

import (
	"crypto/tls"
	"errors"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/config"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/secret"
)

// Queue runs tests in the background (internal/jobs): Asynq on Redis or in-process.
type Queue interface {
	Enqueue(runID uint) error
	// WorkerAlive tells whether something will execute queued runs.
	WorkerAlive() (bool, error)
}

// Service is the application.
type Service struct {
	DB    *gorm.DB
	Box   *secret.Box
	Cfg   config.Config
	Queue Queue
	// Proc names the process in system events ("web", "worker", "cli").
	Proc     string
	throttle throttle
	setMu    sync.Mutex
	settings *Settings
	client   clientState
	// ClientTLS is the API client's TLS configuration (nil: the system roots); tests trust their servers with it.
	ClientTLS *tls.Config
	// Now is the clock (tests move it).
	Now func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// New wires a service.
func New(db *gorm.DB, box *secret.Box, cfg config.Config, proc string) *Service {
	return &Service{DB: db, Box: box, Cfg: cfg, Proc: proc, throttle: throttle{hits: map[string][]time.Time{}}}
}

// Error is a refusal with an HTTP meaning.
type Error struct {
	Status int
	Title  string
	Detail string
	Errors map[string]string // field → message
}

func (e *Error) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return e.Title
}

// Invalid is a form with field errors.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: 422, Title: "Invalid data", Detail: "check the highlighted fields", Errors: fields}
}

// Bad is a request that cannot be served as given.
func Bad(detail string) *Error { return &Error{Status: 422, Title: "Invalid data", Detail: detail} }

// NotFound is a missing record.
func NotFound(what string) *Error {
	return &Error{Status: 404, Title: "Not found", Detail: what + " not found"}
}

// Conflict is a state that forbids the action.
func Conflict(detail string) *Error { return &Error{Status: 409, Title: "Conflict", Detail: detail} }

// Forbidden is an action the role does not allow.
func Forbidden(detail string) *Error { return &Error{Status: 403, Title: "Forbidden", Detail: detail} }

// Failed is an operation that was tried and did not work (a test, a fetch).
func Failed(detail string) *Error {
	return &Error{Status: 502, Title: "Operation failed", Detail: detail}
}

func unique(err error) bool {
	return err != nil && (errors.Is(err, gorm.ErrDuplicatedKey) || strings.Contains(err.Error(), "UNIQUE constraint"))
}

// Principal is who is acting.
type Principal struct {
	UserID   uint
	Username string
	Role     string
	IP       string
	Token    string // API token name when the call used one
}

// Audit records what a user did. detail never carries a secret: callers pass field names, not values.
func (s *Service) Audit(p *Principal, action, target, result, detail string) {
	e := model.Event{At: time.Now(), Kind: "audit", Level: "info", Action: action, Target: clip(target, 300), Result: result, Detail: clip(detail, 2000)}
	if result != "ok" {
		e.Level = "warn"
	}
	if p != nil {
		e.Username, e.Role, e.IP = p.Username, p.Role, p.IP
		if p.Token != "" {
			e.Detail = strings.TrimSpace("token " + p.Token + "; " + e.Detail)
		}
	}
	s.DB.Create(&e)
}

// System records what the platform did by itself.
func (s *Service) System(level, action, target, detail string) {
	result := "ok"
	if level == "error" {
		result = "error"
	}
	s.DB.Create(&model.Event{At: time.Now(), Kind: "system", Level: level, Username: "system", Role: s.Proc,
		Action: action, Target: clip(target, 300), Result: result, Detail: clip(detail, 2000)})
}

// EventFilter selects audit or system entries.
type EventFilter struct {
	Kind, Username, Action, Result, Text string
	From, To                             time.Time
	Limit, Offset                        int
}

// Events lists entries newest first with the total for the filter.
func (s *Service) Events(f EventFilter) ([]model.Event, int64) {
	q := s.DB.Model(&model.Event{})
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.Username != "" {
		q = q.Where("username = ?", f.Username)
	}
	if f.Action != "" {
		q = q.Where("action LIKE ?", f.Action+"%")
	}
	if f.Result != "" {
		q = q.Where("result = ?", f.Result)
	}
	if f.Text != "" {
		like := "%" + f.Text + "%"
		q = q.Where("target LIKE ? OR detail LIKE ? OR action LIKE ? OR username LIKE ?", like, like, like, like)
	}
	if !f.From.IsZero() {
		q = q.Where("at >= ?", f.From)
	}
	if !f.To.IsZero() {
		q = q.Where("at < ?", f.To)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 5000 {
		f.Limit = 100
	}
	var out []model.Event
	q.Order("id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// SecretsSet says which secrets a form carried, by name only (for the audit).
func SecretsSet(m map[string]string) string {
	var set []string
	for k, v := range m {
		if v != "" {
			set = append(set, k)
		}
	}
	if len(set) == 0 {
		return ""
	}
	return "secrets set: " + strings.Join(set, ", ")
}
