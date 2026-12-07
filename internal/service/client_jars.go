package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// CookieSessionTTL is how long a cookie session lives after its last use.
const CookieSessionTTL = 24 * time.Hour

func jarKey(key string) string {
	h := sha256.Sum256([]byte(key))
	return hex.EncodeToString(h[:])
}

// loadJar reads a stored cookie session (empty when missing, expired or another owner's).
func (s *Service) loadJar(key, owner string) []apiclient.JarCookie {
	var row model.ClientCookieSession
	if s.DB.First(&row, "id = ?", jarKey(key)).Error != nil || row.Owner != owner {
		return nil
	}
	if s.now().Sub(row.LastUsed) > CookieSessionTTL {
		s.DB.Delete(&row)
		return nil
	}
	txt, err := s.Box.Open(row.Secret)
	if err != nil {
		return nil
	}
	var cs []apiclient.JarCookie
	_ = json.Unmarshal([]byte(txt), &cs)
	return cs
}

// saveJar stores a cookie session sealed and marks it used now.
func (s *Service) saveJar(key, owner string, j *apiclient.Jar) {
	b, _ := json.Marshal(j.List())
	s.DB.Save(&model.ClientCookieSession{ID: jarKey(key), Owner: owner, Secret: s.Box.Seal(string(b)), LastUsed: s.now()})
}

// CookieSession lists a tab's cookies.
func (s *Service) CookieSession(p *Principal, session string) []apiclient.JarCookie {
	j := s.jarFor(Owner(p), session)
	if j == nil {
		return []apiclient.JarCookie{}
	}
	return j.List()
}

// SetCookieSession replaces a tab's cookies (an edit, a delete, or clearing them with an empty list).
func (s *Service) SetCookieSession(p *Principal, session string, cs []apiclient.JarCookie) []apiclient.JarCookie {
	owner := Owner(p)
	j := s.jarFor(owner, session)
	if j == nil {
		return []apiclient.JarCookie{}
	}
	j.Replace(cs)
	s.saveJar(owner+"|"+session, owner, j)
	return j.List()
}

// pruneCookieSessions deletes the sessions unused for longer than their lifetime.
func (s *Service) pruneCookieSessions() {
	s.DB.Where("last_used < ?", s.now().Add(-CookieSessionTTL)).Delete(&model.ClientCookieSession{})
	c := s.cs()
	c.mu.Lock()
	c.jars = map[string]*apiclient.Jar{}
	c.mu.Unlock()
}
