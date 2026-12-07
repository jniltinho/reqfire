package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/model"
)

// MinPassword is the shortest password accepted.
const MinPassword = 8

var usernameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

// throttle counts failed sign-ins in memory (one web process).
type throttle struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (t *throttle) blocked(key string, max int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	cut := time.Now().Add(-time.Minute)
	kept := t.hits[key][:0]
	for _, h := range t.hits[key] {
		if h.After(cut) {
			kept = append(kept, h)
		}
	}
	t.hits[key] = kept
	return len(kept) >= max
}

func (t *throttle) fail(key string) {
	t.mu.Lock()
	t.hits[key] = append(t.hits[key], time.Now())
	t.mu.Unlock()
}

func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

var errLogin = &Error{Status: 401, Title: "Unauthorized", Detail: "wrong username or password"}

// a real hash to compare against when the user does not exist, so both failures take the same time
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("reqfire"), bcrypt.DefaultCost)

// Login checks the credentials and opens a session; the token goes in the cookie.
func (s *Service) Login(username, password, ip string) (string, *model.User, error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if s.throttle.blocked("u:"+username, 5) || s.throttle.blocked("ip:"+ip, 20) {
		s.Audit(&Principal{Username: username, IP: ip}, "auth.login", "", "denied", "too many failed sign-ins")
		return "", nil, &Error{Status: 429, Title: "Too many attempts", Detail: "too many failed sign-ins, wait a minute"}
	}
	var u model.User
	err := s.DB.Where("username = ?", username).First(&u).Error
	hash := dummyHash
	if err == nil {
		hash = []byte(u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || err != nil || !u.Enabled {
		s.throttle.fail("u:" + username)
		s.throttle.fail("ip:" + ip)
		s.Audit(&Principal{Username: username, IP: ip}, "auth.login", "", "denied", "wrong username or password")
		return "", nil, errLogin
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := time.Now()
	if err := s.DB.Create(&model.Session{TokenHash: tokenHash(token), UserID: u.ID, CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(s.Cfg.SessionHours) * time.Hour)}).Error; err != nil {
		return "", nil, err
	}
	s.DB.Model(&u).Update("last_login_at", now)
	s.DB.Where("expires_at < ?", now).Delete(&model.Session{})
	s.Audit(&Principal{UserID: u.ID, Username: u.Username, Role: u.Role, IP: ip}, "auth.login", "", "ok", "")
	return token, &u, nil
}

// SessionUser resolves a cookie token; the idle expiry slides forward while the session is used.
func (s *Service) SessionUser(token string) (*model.User, error) {
	unauth := &Error{Status: 401, Title: "Unauthorized", Detail: "sign in first"}
	var ses model.Session
	if token == "" || s.DB.First(&ses, "token_hash = ?", tokenHash(token)).Error != nil || time.Now().After(ses.ExpiresAt) {
		return nil, unauth
	}
	var u model.User
	if s.DB.First(&u, ses.UserID).Error != nil || !u.Enabled {
		return nil, unauth
	}
	life := time.Duration(s.Cfg.SessionHours) * time.Hour
	if time.Until(ses.ExpiresAt) < life-5*time.Minute { // at most one write every five minutes
		s.DB.Model(&ses).Update("expires_at", time.Now().Add(life))
	}
	return &u, nil
}

// Logout ends a session.
func (s *Service) Logout(token string) {
	s.DB.Delete(&model.Session{}, "token_hash = ?", tokenHash(token))
}

func hashPassword(pw string) (string, error) {
	if len(pw) < MinPassword {
		return "", Invalid(map[string]string{"password": fmt.Sprintf("the password needs at least %d characters", MinPassword)})
	}
	if len(pw) > 72 {
		return "", Invalid(map[string]string{"password": "the password is longer than 72 characters"})
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h), err
}

// ChangePassword changes the caller's own password and ends their other sessions.
func (s *Service) ChangePassword(userID uint, current, next, keepToken string) error {
	var u model.User
	if err := s.DB.First(&u, userID).Error; err != nil {
		return NotFound("user")
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(current)) != nil {
		return Invalid(map[string]string{"current": "the current password is wrong"})
	}
	h, err := hashPassword(next)
	if err != nil {
		return err
	}
	s.DB.Model(&u).Update("password_hash", h)
	s.DB.Where("user_id = ? AND token_hash <> ?", u.ID, tokenHash(keepToken)).Delete(&model.Session{})
	return nil
}

// Users lists the accounts.
func (s *Service) Users() []model.User {
	var out []model.User
	s.DB.Order("username").Find(&out)
	return out
}

// UserInput is a user form; an empty Password keeps the current one.
type UserInput struct {
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Enabled  bool   `json:"enabled"`
	Password string `json:"password"`
	Lang     string `json:"lang"`
}

func (s *Service) admins(except uint) int64 {
	var n int64
	s.DB.Model(&model.User{}).Where("role = ? AND enabled = ? AND id <> ?", model.RoleAdmin, true, except).Count(&n)
	return n
}

// SaveUser creates (id 0) or edits a user. A changed role, password or a disabled account ends the sessions.
func (s *Service) SaveUser(id uint, in UserInput) (*model.User, error) {
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	fields := map[string]string{}
	if !usernameRe.MatchString(in.Username) {
		fields["username"] = "2 to 32 lowercase letters, digits, dot, dash or underscore"
	}
	if !oneOf(in.Role, model.RoleAdmin, model.RoleOperator, model.RoleViewer) {
		fields["role"] = "pick a role"
	}
	if id == 0 && in.Password == "" {
		fields["password"] = "a new user needs a password"
	}
	if len(fields) > 0 {
		return nil, Invalid(fields)
	}
	var u model.User
	if id != 0 {
		if err := s.DB.First(&u, id).Error; err != nil {
			return nil, NotFound("user")
		}
		if u.Role == model.RoleAdmin && u.Enabled && (in.Role != model.RoleAdmin || !in.Enabled) && s.admins(u.ID) == 0 {
			return nil, Conflict("this is the last enabled administrator")
		}
	}
	end := id != 0 && (u.Role != in.Role || !in.Enabled || in.Password != "")
	u.Username, u.FullName, u.Role, u.Enabled = in.Username, strings.TrimSpace(in.FullName), in.Role, in.Enabled
	if oneOf(in.Lang, "en", "pt-BR") {
		u.Lang = in.Lang
	}
	if in.Password != "" {
		h, err := hashPassword(in.Password)
		if err != nil {
			return nil, err
		}
		u.PasswordHash = h
	}
	if err := s.DB.Save(&u).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"username": "this username is already in use"})
		}
		return nil, err
	}
	if end {
		s.DB.Where("user_id = ?", u.ID).Delete(&model.Session{})
	}
	return &u, nil
}

// DeleteUser removes a user; never oneself, never the last administrator.
func (s *Service) DeleteUser(actor, id uint) (*model.User, error) {
	var u model.User
	if err := s.DB.First(&u, id).Error; err != nil {
		return nil, NotFound("user")
	}
	if actor == id {
		return nil, Conflict("you cannot delete your own account")
	}
	if u.Role == model.RoleAdmin && u.Enabled && s.admins(u.ID) == 0 {
		return nil, Conflict("this is the last enabled administrator")
	}
	return &u, s.DB.Transaction(func(tx *gorm.DB) error {
		tx.Where("user_id = ?", u.ID).Delete(&model.Session{})
		return tx.Delete(&u).Error
	})
}

// EnsureAdmin creates the first administrator when no user exists. A generated password goes to a 0600 file,
// never to the log; it returns that file's path.
func (s *Service) EnsureAdmin() (string, error) {
	var n int64
	s.DB.Model(&model.User{}).Count(&n)
	if n > 0 {
		return "", nil
	}
	pw, file := s.Cfg.AdminPassword, ""
	if pw == "" {
		b := make([]byte, 15)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		pw = base64.RawURLEncoding.EncodeToString(b)
		file = filepath.Join(s.Cfg.DataDir, "admin-password.txt")
		if err := os.WriteFile(file, []byte(pw+"\n"), 0o600); err != nil {
			return "", err
		}
	}
	_, err := s.SaveUser(0, UserInput{Username: "admin", FullName: "Administrator", Role: model.RoleAdmin, Enabled: true, Password: pw})
	var se *Error
	if errors.As(err, &se) && se.Errors["password"] != "" {
		return "", errors.New("admin_password: " + se.Errors["password"])
	}
	return file, err
}

// SetLang stores the user's interface language.
func (s *Service) SetLang(userID uint, lang string) error {
	if !oneOf(lang, "en", "pt-BR") {
		return Invalid(map[string]string{"lang": "en or pt-BR"})
	}
	return s.DB.Model(&model.User{}).Where("id = ?", userID).Update("lang", lang).Error
}

// APITokenPrefix starts every API token.
const APITokenPrefix = "ovt_"

// CreateToken makes a personal API token; the clear value is returned once and never stored.
func (s *Service) CreateToken(u *model.User, name string, days int) (string, *model.APIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return "", nil, Invalid(map[string]string{"name": "a name of 1 to 64 characters"})
	}
	if days < 0 || days > 3650 {
		return "", nil, Invalid(map[string]string{"days": "0 (no expiry) to 3650"})
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	tok := APITokenPrefix + base64.RawURLEncoding.EncodeToString(b)
	t := &model.APIToken{UserID: u.ID, Username: u.Username, Name: name, Hash: tokenHash(tok), Prefix: tok[:10]}
	if days > 0 {
		e := time.Now().AddDate(0, 0, days)
		t.ExpiresAt = &e
	}
	if err := s.DB.Create(t).Error; err != nil {
		return "", nil, err
	}
	return tok, t, nil
}

// Tokens lists the tokens of a user (all users when userID is 0).
func (s *Service) Tokens(userID uint) []model.APIToken {
	var out []model.APIToken
	q := s.DB.Order("id DESC")
	if userID != 0 {
		q = q.Where("user_id = ?", userID)
	}
	q.Find(&out)
	return out
}

// RevokeToken revokes a token of the user (an administrator may revoke any).
func (s *Service) RevokeToken(p *Principal, id uint) (*model.APIToken, error) {
	var t model.APIToken
	if err := s.DB.First(&t, id).Error; err != nil {
		return nil, NotFound("token")
	}
	if t.UserID != p.UserID && p.Role != model.RoleAdmin {
		return nil, Forbidden("not your token")
	}
	return &t, s.DB.Model(&t).Update("revoked", true).Error
}

// TokenUser resolves a bearer token.
func (s *Service) TokenUser(tok string) (*model.User, *model.APIToken, error) {
	unauth := &Error{Status: 401, Title: "Unauthorized", Detail: "invalid, expired or revoked API token"}
	var t model.APIToken
	if !strings.HasPrefix(tok, APITokenPrefix) || s.DB.First(&t, "hash = ?", tokenHash(tok)).Error != nil || t.Revoked ||
		(t.ExpiresAt != nil && time.Now().After(*t.ExpiresAt)) {
		return nil, nil, unauth
	}
	var u model.User
	if s.DB.First(&u, t.UserID).Error != nil || !u.Enabled {
		return nil, nil, unauth
	}
	now := time.Now()
	if t.LastUsedAt == nil || now.Sub(*t.LastUsedAt) > time.Minute {
		s.DB.Model(&t).Update("last_used_at", now)
	}
	return &u, &t, nil
}
