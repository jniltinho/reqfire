package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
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

// throttle counts sign-in attempts in memory (one web process).
type throttle struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

// limit is how many attempts a key may make in a minute.
type limit struct {
	key string
	max int
}

// admit counts one attempt against every key, unless one of them is at its limit: then nothing is counted and the
// attempt is refused. Checking and counting under one lock, before the password is compared, keeps attempts that
// arrive together from all passing before any of them is counted.
func (t *throttle) admit(limits ...limit) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	cut := now.Add(-time.Minute)
	// keys are made of what the caller typed: the ones whose minute is over are dropped, so that made-up user
	// names cannot grow the map
	if len(t.hits) > 4096 {
		for k, h := range t.hits {
			if len(h) == 0 || !h[len(h)-1].After(cut) {
				delete(t.hits, k)
			}
		}
	}
	for _, l := range limits {
		kept := t.hits[l.key][:0]
		for _, h := range t.hits[l.key] {
			if h.After(cut) {
				kept = append(kept, h)
			}
		}
		if len(kept) == 0 {
			delete(t.hits, l.key) // a refused attempt leaves nothing behind
		} else {
			t.hits[l.key] = kept
		}
		if len(kept) >= l.max {
			return false
		}
	}
	for _, l := range limits {
		t.hits[l.key] = append(t.hits[l.key], now)
	}
	return true
}

// forgive takes back the attempt a successful sign-in counted: only failures stay.
func (t *throttle) forgive(limits ...limit) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, l := range limits {
		if n := len(t.hits[l.key]); n > 0 {
			t.hits[l.key] = t.hits[l.key][:n-1]
		}
	}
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
	// failures from the network must not lock out a sign-in made on this machine itself (the desktop window's
	// owner), so the per-user count is kept apart for loopback
	name := username
	if len(name) > 32 { // longer than any user name: one count for all of them, and no key of the caller's size
		name = name[:32]
	}
	user := limit{"u:" + name, 5}
	if a := net.ParseIP(ip); a != nil && a.IsLoopback() {
		user.key = "ul:" + name
	}
	limits := []limit{user, {"ip:" + ip, 20}}
	if !s.throttle.admit(limits...) {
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
		s.Audit(&Principal{Username: username, IP: ip}, "auth.login", "", "denied", "wrong username or password")
		return "", nil, errLogin
	}
	s.throttle.forgive(limits...)
	token, err := s.newSession(&u)
	if err != nil {
		return "", nil, err
	}
	s.Audit(&Principal{UserID: u.ID, Username: u.Username, Role: u.Role, IP: ip}, "auth.login", "", "ok", "")
	return token, &u, nil
}

// newSession opens a session for u and returns its cookie token.
func (s *Service) newSession(u *model.User) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	now := time.Now()
	if err := s.DB.Create(&model.Session{TokenHash: tokenHash(token), UserID: u.ID, CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(s.Cfg.SessionHours) * time.Hour)}).Error; err != nil {
		return "", err
	}
	s.DB.Model(u).Update("last_login_at", now)
	s.DB.Where("expires_at < ?", now).Delete(&model.Session{})
	return token, nil
}

// DesktopLogin opens a session for u without a password: for a desktop window that has proved itself with the
// start secret, while the first password is pending or the window is remembered. how says which, in the audit.
func (s *Service) DesktopLogin(u *model.User, ip, how string) (string, error) {
	token, err := s.newSession(u)
	if err != nil {
		return "", err
	}
	s.Audit(&Principal{UserID: u.ID, Username: u.Username, Role: u.Role, IP: ip}, "auth.desktop", "", "ok", how)
	return token, nil
}

// generatedPassword is the file EnsureAdmin leaves the password it generated in.
func (s *Service) generatedPassword() string {
	return filepath.Join(s.Cfg.DataDir, "admin-password.txt")
}

// PendingAdmin is the first enabled administrator while its password is still the one generated at first start:
// nobody has chosen one. It is nil once a password was chosen, configured or reset (the file is gone or stale).
func (s *Service) PendingAdmin() *model.User {
	b, err := os.ReadFile(s.generatedPassword())
	if err != nil {
		return nil
	}
	var u model.User
	if s.DB.Where("role = ? AND enabled = ?", model.RoleAdmin, true).Order("id").Limit(1).Find(&u).Error != nil || u.ID == 0 ||
		bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(strings.TrimSpace(string(b)))) != nil {
		return nil
	}
	return &u
}

// ChooseFirstPassword sets the password its owner chose for the administrator whose password was still the
// generated one, ends that account's other sessions and removes the file that held the generated password.
func (s *Service) ChooseFirstPassword(userID uint, password, keepToken string) error {
	u := s.PendingAdmin()
	if u == nil || u.ID != userID {
		return Conflict("the administrator password was already chosen")
	}
	h, err := hashPassword(password)
	if err != nil {
		return err
	}
	err = s.DB.Transaction(func(tx *gorm.DB) error {
		// only over the hash that was checked: a password chosen or reset meanwhile is not overwritten
		r := tx.Model(&model.User{}).Where("id = ? AND password_hash = ?", u.ID, u.PasswordHash).Update("password_hash", h)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return Conflict("the administrator password was already chosen")
		}
		return tx.Where("user_id = ? AND token_hash <> ?", u.ID, tokenHash(keepToken)).Delete(&model.Session{}).Error
	})
	if err != nil {
		return err
	}
	_ = os.Remove(s.generatedPassword()) // left behind, it no longer matches: the password is not pending either way
	return nil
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
	save := s.DB
	if id != 0 {
		// the theme is its owner's (SetTheme): an edit of the account must not write back the one it read
		save = save.Omit("Theme")
	}
	if err := save.Save(&u).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"username": "this username is already in use"})
		}
		return nil, err
	}
	if end {
		s.DB.Where("user_id = ?", u.ID).Delete(&model.Session{})
		_ = s.ForgetWindow(u.ID)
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
		file = s.generatedPassword()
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

var themeRe = regexp.MustCompile(`^[a-z0-9:-]{0,64}$`)

// SetTheme stores the look the user picked for the console. Which themes exist is the page's business: the server
// only bounds what it keeps, and the page ignores a value it does not know.
func (s *Service) SetTheme(userID uint, theme string) error {
	if !themeRe.MatchString(theme) {
		return Invalid(map[string]string{"theme": "lowercase letters, digits, - and :, up to 64 characters"})
	}
	return s.DB.Model(&model.User{}).Where("id = ?", userID).Update("theme", theme).Error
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
