package service

import (
	"fmt"
	"net"
	"regexp"
	"strings"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
)

var hostRe = regexp.MustCompile(`^(\*\.)?[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// Targets lists the authorized hosts.
func (s *Service) Targets() []model.Target {
	var out []model.Target
	s.DB.Order("host").Find(&out)
	return out
}

// NormalizeHost lowercases a host and checks its shape ("api.example.org", "*.example.org" or an IP address).
func NormalizeHost(h string) (string, error) {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
	h = strings.TrimSuffix(strings.SplitN(h, "/", 2)[0], ".")
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	if net.ParseIP(strings.Trim(h, "[]")) != nil {
		return strings.Trim(h, "[]"), nil
	}
	if !hostRe.MatchString(h) {
		return "", fmt.Errorf("%q is not a host name", h)
	}
	return h, nil
}

// AuthorizeTarget adds a host after the user confirmed they are authorized to load test it.
func (s *Service) AuthorizeTarget(p *Principal, host, note string, confirmed bool) (*model.Target, error) {
	h, err := NormalizeHost(host)
	if err != nil {
		return nil, Invalid(map[string]string{"host": err.Error()})
	}
	if !confirmed {
		return nil, Invalid(map[string]string{"confirmed": "confirm that you are authorized to send load to this host"})
	}
	t := &model.Target{Host: h, Note: strings.TrimSpace(note), AuthorizedBy: p.Username}
	if err := s.DB.Create(t).Error; err != nil {
		if unique(err) {
			return nil, Conflict(h + " is already authorized")
		}
		return nil, err
	}
	return t, nil
}

// DeleteTarget removes an authorized host.
func (s *Service) DeleteTarget(id uint) (*model.Target, error) {
	var t model.Target
	if err := s.DB.First(&t, id).Error; err != nil {
		return nil, NotFound("target")
	}
	return &t, s.DB.Delete(&t).Error
}

// TargetCheck is the engine's host check: only authorized hosts receive load or probes.
func (s *Service) TargetCheck() engine.HostCheck {
	list := s.Targets()
	return func(host string) error {
		h := strings.ToLower(strings.Trim(host, "[]"))
		for _, t := range list {
			if t.Host == h || (strings.HasPrefix(t.Host, "*.") && strings.HasSuffix(h, t.Host[1:])) {
				return nil
			}
		}
		return Forbidden(fmt.Sprintf("the host %s is not an authorized target: an administrator must authorize it in Settings", h))
	}
}
