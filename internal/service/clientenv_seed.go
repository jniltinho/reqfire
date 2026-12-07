package service

import "github.com/jniltinho/reqfire/internal/model"

// GlobalEnvName is the name of the API client's global environment.
const GlobalEnvName = "Global"

// EnsureGlobalEnv creates the API client's global environment when it is missing and returns it.
func (s *Service) EnsureGlobalEnv() model.ClientEnvironment {
	var e model.ClientEnvironment
	if s.DB.Where("global = ?", true).First(&e).Error == nil {
		return e
	}
	e = model.ClientEnvironment{Name: GlobalEnvName, Global: true}
	if err := s.DB.Create(&e).Error; err != nil {
		// a concurrent start created it, or a user environment already holds the name
		if s.DB.Where("global = ?", true).First(&e).Error == nil {
			return e
		}
		e = model.ClientEnvironment{Name: GlobalEnvName + " (global)", Global: true}
		s.DB.Create(&e)
	}
	return e
}
