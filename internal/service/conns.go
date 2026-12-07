package service

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/importer"
	"github.com/jniltinho/reqfire/internal/logs"
	"github.com/jniltinho/reqfire/internal/model"
)

var connNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Connections lists the log connections.
func (s *Service) Connections() []model.LogConnection {
	var out []model.LogConnection
	s.DB.Order("name").Find(&out)
	return out
}

// ConnectionByName reads one connection.
func (s *Service) ConnectionByName(name string) (*model.LogConnection, error) {
	var c model.LogConnection
	if err := s.DB.First(&c, "name = ?", name).Error; err != nil {
		return nil, NotFound("log connection " + name)
	}
	return &c, nil
}

// ConnInput is the log connection form. An empty Secret keeps the stored one; for the cookie type Secret may be
// a browser export (JSON array) or a Cookie header.
type ConnInput struct {
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	BaseURL       string `json:"base_url"`
	AuthType      string `json:"auth_type"`
	Username      string `json:"username"`
	Secret        string `json:"secret"`
	Index         string `json:"index"`
	TimeField     string `json:"time_field"`
	LevelField    string `json:"level_field"`
	MessageField  string `json:"message_field"`
	ServiceField  string `json:"service_field"`
	DurationField string `json:"duration_field"`
	DurationUnit  string `json:"duration_unit"`
	IDField       string `json:"id_field"`
	BaseQuery     string `json:"base_query"`
	MarginSec     int    `json:"margin_sec"`
	Enabled       bool   `json:"enabled"`
}

// SaveConnection creates (id 0) or edits a log connection.
func (s *Service) SaveConnection(id uint, in ConnInput) (*model.LogConnection, error) {
	in.Name, in.BaseURL = strings.TrimSpace(in.Name), strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	f := map[string]string{}
	if !connNameRe.MatchString(in.Name) {
		f["name"] = "1 to 64 letters, digits, dot, dash or underscore"
	}
	if !oneOf(in.Kind, logs.KindOpenSearch, logs.KindKibana) {
		f["kind"] = "opensearch or kibana"
	}
	if u, err := url.Parse(in.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		f["base_url"] = "the console URL, e.g. https://logs.example.org/_dashboards"
	}
	if !oneOf(in.AuthType, logs.AuthNone, logs.AuthCookie, logs.AuthLogin, logs.AuthBasic, logs.AuthBearer, logs.AuthAPIKey) {
		f["auth_type"] = "none, cookie, login, basic, bearer or apikey"
	}
	if (in.AuthType == logs.AuthLogin || in.AuthType == logs.AuthBasic) && strings.TrimSpace(in.Username) == "" {
		f["username"] = "required"
	}
	if strings.TrimSpace(in.Index) == "" {
		f["index"] = "an index pattern, e.g. logs-*"
	}
	if in.DurationUnit == "" {
		in.DurationUnit = "s"
	}
	if !oneOf(in.DurationUnit, "s", "ms") {
		f["duration_unit"] = "s or ms"
	}
	if in.TimeField == "" {
		in.TimeField = "@timestamp"
	}
	if in.MarginSec < 0 || in.MarginSec > 3600 {
		f["margin_sec"] = "0 to 3600"
	}
	if len(f) > 0 {
		return nil, Invalid(f)
	}
	var c model.LogConnection
	if id != 0 {
		if err := s.DB.First(&c, id).Error; err != nil {
			return nil, NotFound("log connection")
		}
	}
	changedAuth := c.AuthType != in.AuthType || c.Username != in.Username || c.BaseURL != in.BaseURL
	if in.Secret != "" {
		sec, info := in.Secret, "stored"
		if in.AuthType == logs.AuthCookie {
			if strings.HasPrefix(strings.TrimSpace(sec), "[") {
				cs, err := importer.ParseCookies([]byte(sec))
				if err != nil {
					return nil, Invalid(map[string]string{"secret": err.Error()})
				}
				var keep []importer.Cookie
				var exp *time.Time
				for _, ck := range cs {
					if ck.Matches(in.BaseURL + "/") {
						keep = append(keep, ck)
						if ck.ExpirationDate != nil && *ck.ExpirationDate > 0 {
							t := time.Unix(int64(*ck.ExpirationDate), 0)
							if exp == nil || t.Before(*exp) {
								exp = &t
							}
						}
					}
				}
				if len(keep) == 0 {
					return nil, Invalid(map[string]string{"secret": "no cookie of this export matches the console URL"})
				}
				sec = importer.Header(keep)
				info = "cookies: " + strings.Join(names(keep), ", ")
				if exp != nil {
					info += " (expire " + exp.UTC().Format(time.RFC3339) + ")"
				}
			}
		}
		c.Secret, c.SecretInfo, c.Session = s.Box.Seal(sec), info, nil
	} else if changedAuth {
		c.Session = nil
	}
	if in.AuthType != logs.AuthNone && len(c.Secret) == 0 {
		return nil, Invalid(map[string]string{"secret": "the credential is required"})
	}
	c.Name, c.Kind, c.BaseURL, c.AuthType, c.Username = in.Name, in.Kind, in.BaseURL, in.AuthType, strings.TrimSpace(in.Username)
	c.Index, c.TimeField, c.LevelField, c.MessageField, c.ServiceField = strings.TrimSpace(in.Index), in.TimeField, in.LevelField, in.MessageField, in.ServiceField
	c.DurationField, c.DurationUnit, c.IDField, c.BaseQuery, c.MarginSec, c.Enabled = in.DurationField, in.DurationUnit, in.IDField, in.BaseQuery, in.MarginSec, in.Enabled
	if c.State == "" || in.Secret != "" {
		c.State = "untested"
	}
	if err := s.DB.Save(&c).Error; err != nil {
		if unique(err) {
			return nil, Invalid(map[string]string{"name": "this name is already in use"})
		}
		return nil, err
	}
	return &c, nil
}

func names(cs []importer.Cookie) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	return out
}

// DeleteConnection removes a connection no scenario or plan refers to.
func (s *Service) DeleteConnection(id uint) (*model.LogConnection, error) {
	var c model.LogConnection
	if err := s.DB.First(&c, id).Error; err != nil {
		return nil, NotFound("log connection")
	}
	var sc model.Scenario
	if s.DB.Where("log_connection = ?", c.Name).First(&sc).Error == nil {
		return nil, Conflict("the scenario " + sc.Name + " uses this connection")
	}
	var plans []model.Plan
	s.DB.Find(&plans)
	for _, p := range plans {
		if strings.Contains(p.Document, `"`+c.Name+`"`) {
			return nil, Conflict("the plan " + p.Name + " uses this connection")
		}
	}
	return &c, s.DB.Delete(&c).Error
}

// LogClient opens a connection's secrets into a client that stores renewed sessions.
func (s *Service) LogClient(c *model.LogConnection) *logs.Client {
	sec, _ := s.Box.Open(c.Secret)
	ses, _ := s.Box.Open(c.Session)
	cl := logs.New(logs.Conn{Name: c.Name, Kind: c.Kind, BaseURL: c.BaseURL, AuthType: c.AuthType, Username: c.Username, Secret: sec,
		Session: ses, Index: c.Index, TimeField: c.TimeField, LevelField: c.LevelField, MessageField: c.MessageField,
		ServiceField: c.ServiceField, DurationField: c.DurationField, DurationUnit: c.DurationUnit, IDField: c.IDField,
		BaseQuery: c.BaseQuery, MarginSec: c.MarginSec})
	id := c.ID
	cl.OnSession = func(cookie string) {
		s.DB.Model(&model.LogConnection{}).Where("id = ?", id).Update("session", s.Box.Seal(cookie))
	}
	return cl
}

func (s *Service) connState(c *model.LogConnection, err error, detail string) {
	now := time.Now()
	state := "ok"
	if err != nil {
		state, detail = "error", err.Error()
		if errors.Is(err, logs.ErrAuth) {
			state = "auth-expired"
		}
	}
	s.DB.Model(c).Updates(map[string]any{"state": state, "state_detail": clip(detail, 500), "checked_at": now})
}

// TestConnection checks the credentials, the index and the duration field.
func (s *Service) TestConnection(ctx context.Context, id uint) (*model.LogConnection, *logs.TestResult, error) {
	var c model.LogConnection
	if err := s.DB.First(&c, id).Error; err != nil {
		return nil, nil, NotFound("log connection")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	res, err := s.LogClient(&c).Test(ctx)
	if err != nil {
		s.connState(&c, err, "")
		return &c, nil, Failed(err.Error())
	}
	msg := res.Message
	if c.DurationField != "" && !res.DurationOK {
		msg += "; the duration field " + c.DurationField + " was not found"
	}
	res.Message = msg
	s.connState(&c, nil, msg)
	return &c, res, nil
}

// LogCheckInput is a log filter to try on a connection before a test: the connection (by id or name), its base
// filter as being edited (nil keeps the saved one), the API's filter and how many hours back to look.
type LogCheckInput struct {
	ConnectionID uint    `json:"connection_id"`
	Connection   string  `json:"connection"`
	BaseQuery    *string `json:"base_query"`
	Query        string  `json:"query"`
	Hours        int     `json:"hours"`
}

// CheckLogFilter searches the connection's logs of the last hours with the filters, to see that they match
// documents: the count, levels, top messages, a sample and the server timing, as a run's logs would show them.
func (s *Service) CheckLogFilter(ctx context.Context, in LogCheckInput) (*model.LogConnection, *logs.Result, error) {
	var c model.LogConnection
	q := s.DB
	if in.ConnectionID != 0 {
		q = q.Where("id = ?", in.ConnectionID)
	} else if in.Connection != "" {
		q = q.Where("name = ?", in.Connection)
	} else {
		return nil, nil, Bad("choose a log connection")
	}
	if err := q.First(&c).Error; err != nil {
		return nil, nil, NotFound("log connection")
	}
	if in.BaseQuery != nil {
		c.BaseQuery = *in.BaseQuery
	}
	if in.Hours <= 0 {
		in.Hours = 24
	}
	if in.Hours > 24*30 {
		return &c, nil, Bad("at most 30 days")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	to := time.Now()
	res, err := s.LogClient(&c).Fetch(ctx, to.Add(-time.Duration(in.Hours)*time.Hour), to, in.Query, nil)
	if err != nil {
		return &c, nil, Failed(err.Error())
	}
	return &c, res, nil
}
