package service

import (
	"encoding/json"
	"strings"

	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// VarView is a variable as the API returns it: a secret one has no value, only the mark that it is stored.
type VarView struct {
	Name        string   `json:"name"`
	Value       string   `json:"value"`
	Secret      bool     `json:"secret"`
	Stored      bool     `json:"stored"`
	Hosts       []string `json:"hosts"`
	Description string   `json:"description"`
}

// EnvView is an environment with its variables.
type EnvView struct {
	model.ClientEnvironment
	Variables []VarView `json:"variables"`
}

// EnvInput replaces an environment's name and variables. A secret variable sent with an empty value and stored set
// keeps its sealed value.
type EnvInput struct {
	Name      string    `json:"name"`
	Variables []VarView `json:"variables"`
}

func hostsOf(v *model.ClientVariable) []string {
	var h []string
	_ = json.Unmarshal([]byte(v.Hosts), &h)
	if h == nil {
		h = []string{}
	}
	return h
}

func (s *Service) envView(e model.ClientEnvironment) EnvView {
	var vars []model.ClientVariable
	s.DB.Where("environment_id = ?", e.ID).Order("position, id").Find(&vars)
	out := EnvView{ClientEnvironment: e, Variables: []VarView{}}
	for _, v := range vars {
		vv := VarView{Name: v.Name, Secret: v.IsSecret, Hosts: hostsOf(&v), Description: v.Description}
		if v.IsSecret {
			vv.Stored = len(v.Secret) > 0
		} else {
			vv.Value = v.Value
		}
		out.Variables = append(out.Variables, vv)
	}
	return out
}

// Environments lists the environments, the global one first.
func (s *Service) Environments() []EnvView {
	s.EnsureGlobalEnv()
	var es []model.ClientEnvironment
	s.DB.Order("global DESC, name").Find(&es)
	out := []EnvView{}
	for _, e := range es {
		out = append(out, s.envView(e))
	}
	return out
}

// Environment returns one environment.
func (s *Service) Environment(id uint) (EnvView, error) {
	var e model.ClientEnvironment
	if err := s.DB.First(&e, id).Error; err != nil {
		return EnvView{}, NotFound("environment")
	}
	return s.envView(e), nil
}

// SaveEnvironment creates (id 0) or replaces an environment.
func (s *Service) SaveEnvironment(id uint, in EnvInput) (EnvView, error) {
	f := map[string]string{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 {
		f["name"] = "1 to 80 characters"
	}
	var e model.ClientEnvironment
	if id != 0 {
		if err := s.DB.First(&e, id).Error; err != nil {
			return EnvView{}, NotFound("environment")
		}
	}
	old := map[string]model.ClientVariable{}
	if id != 0 {
		var vars []model.ClientVariable
		s.DB.Where("environment_id = ?", id).Find(&vars)
		for _, v := range vars {
			old[v.Name] = v
		}
	}
	// the default host of a secret: the host of base_url when it is typed literally
	defHost := ""
	for _, v := range in.Variables {
		if v.Name == "base_url" && !v.Secret {
			defHost = literalHost(v.Value)
		}
	}
	seen := map[string]bool{}
	var rows []model.ClientVariable
	for i, v := range in.Variables {
		v.Name = strings.TrimSpace(v.Name)
		key := "variables." + v.Name
		if err := apiclient.ValidVarName(v.Name); err != nil {
			f[key] = err.Error()
			continue
		}
		if seen[v.Name] {
			f[key] = "defined twice"
			continue
		}
		seen[v.Name] = true
		row := model.ClientVariable{Name: v.Name, IsSecret: v.Secret, Description: strings.TrimSpace(v.Description), Position: i}
		if v.Secret {
			ov, had := old[v.Name]
			switch {
			case v.Value != "":
				row.Secret = s.Box.Seal(v.Value)
			case v.Stored && had && len(ov.Secret) > 0:
				row.Secret = ov.Secret
			case had && !ov.IsSecret && ov.Value != "":
				row.Secret = s.Box.Seal(ov.Value) // turned secret: its value is sealed
			}
			hosts := cleanHosts(v.Hosts)
			if len(hosts) == 0 && had {
				hosts = hostsOf(&ov)
			}
			if len(hosts) == 0 && defHost != "" {
				hosts = []string{defHost}
			}
			if len(hosts) == 0 && len(row.Secret) > 0 {
				f[key] = "name the hosts this secret may be sent to"
			}
			hb, _ := json.Marshal(hosts)
			row.Hosts = string(hb)
		} else {
			row.Value = v.Value
			row.Hosts = "[]"
		}
		rows = append(rows, row)
	}
	if len(f) > 0 {
		return EnvView{}, Invalid(f)
	}
	e.Name = in.Name
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&e).Error; err != nil {
			if unique(err) {
				return Conflict("an environment named " + in.Name + " already exists")
			}
			return err
		}
		if err := tx.Where("environment_id = ?", e.ID).Delete(&model.ClientVariable{}).Error; err != nil {
			return err
		}
		for i := range rows {
			rows[i].EnvironmentID = e.ID
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return EnvView{}, err
	}
	return s.envView(e), nil
}

func cleanHosts(in []string) []string {
	var out []string
	for _, h := range in {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// DeleteEnvironment deletes an environment (never the global one).
func (s *Service) DeleteEnvironment(id uint) (model.ClientEnvironment, error) {
	var e model.ClientEnvironment
	if err := s.DB.First(&e, id).Error; err != nil {
		return e, NotFound("environment")
	}
	if e.Global {
		return e, Conflict("the global environment cannot be deleted")
	}
	return e, s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("environment_id = ?", id).Delete(&model.ClientVariable{}).Error; err != nil {
			return err
		}
		return tx.Delete(&e).Error
	})
}

// DuplicateEnvironment copies an environment (secrets included, sealed as they are) as "… (copy)".
func (s *Service) DuplicateEnvironment(id uint) (EnvView, error) {
	var e model.ClientEnvironment
	if err := s.DB.First(&e, id).Error; err != nil {
		return EnvView{}, NotFound("environment")
	}
	var vars []model.ClientVariable
	s.DB.Where("environment_id = ?", id).Find(&vars)
	c := model.ClientEnvironment{Name: e.Name + " (copy)"}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&c).Error; err != nil {
			if unique(err) {
				return Conflict(c.Name + " already exists")
			}
			return err
		}
		for _, v := range vars {
			v.ID, v.EnvironmentID = 0, c.ID
			if err := tx.Create(&v).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return EnvView{}, err
	}
	return s.envView(c), nil
}

// envVars opens an environment's variables for resolution.
func (s *Service) envVars(id uint) map[string]apiclient.Var {
	var vars []model.ClientVariable
	s.DB.Where("environment_id = ?", id).Find(&vars)
	out := map[string]apiclient.Var{}
	for _, v := range vars {
		x := apiclient.Var{Value: v.Value, Secret: v.IsSecret, Hosts: hostsOf(&v)}
		if v.IsSecret {
			if len(v.Secret) == 0 {
				continue
			}
			val, err := s.Box.Open(v.Secret)
			if err != nil {
				continue
			}
			x.Value = val
		}
		out[v.Name] = x
	}
	return out
}

// SetCaptured writes a captured value into an environment: a new variable is secret unless the capture says not,
// and is bound to the host that answered; an existing one keeps its mark and hosts.
func (s *Service) SetCaptured(envID uint, name, value string, notSecret bool, host string) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var v model.ClientVariable
		err := tx.Where("environment_id = ? AND name = ?", envID, name).First(&v).Error
		if err != nil {
			var max struct{ M int }
			tx.Model(&model.ClientVariable{}).Select("coalesce(max(position), -1) as m").Where("environment_id = ?", envID).Scan(&max)
			v = model.ClientVariable{EnvironmentID: envID, Name: name, IsSecret: !notSecret, Position: max.M + 1, Hosts: "[]"}
			if v.IsSecret {
				hb, _ := json.Marshal([]string{strings.ToLower(host)})
				v.Hosts = string(hb)
			}
		}
		if v.IsSecret {
			v.Secret, v.Value = s.Box.Seal(value), ""
		} else {
			v.Value = value
		}
		return tx.Save(&v).Error
	})
}
