package service

import (
	"encoding/json"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// scenarioSlots opens a scenario's sealed parts as the stored values of a tab opened from it; they may only go to
// the scenario's own host.
func (s *Service) scenarioSlots(id uint) (map[string]apiclient.SecretValue, error) {
	var sc model.Scenario
	if err := s.DB.First(&sc, id).Error; err != nil {
		return nil, NotFound("scenario")
	}
	out := map[string]apiclient.SecretValue{}
	host := literalHost(sc.URL)
	if len(sc.Secret) == 0 || host == "" {
		return out, nil
	}
	txt, err := s.Box.Open(sc.Secret)
	if err != nil {
		return out, nil
	}
	var sec scenarioSecret
	_ = json.Unmarshal([]byte(txt), &sec)
	label := "the scenario " + sc.Name
	put := func(slot, v string) {
		if v != "" {
			out[slot] = apiclient.SecretValue{Value: v, Hosts: []string{host}, Label: "the stored " + slotLabel(slot) + " of " + label}
		}
	}
	put(apiclient.SlotToken, sec.Token)
	put(apiclient.SlotPassword, sec.Password)
	for _, h := range sec.SecretHeaders {
		put(apiclient.HeaderSlot(h.Name), h.Value)
	}
	if len(sec.Cookies) > 0 {
		var v string
		for i, c := range sec.Cookies {
			if i > 0 {
				v += "; "
			}
			v += c.Name + "=" + c.Value
		}
		put(apiclient.HeaderSlot("Cookie"), v)
	}
	return out, nil
}
