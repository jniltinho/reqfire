package plan

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
)

// Profile is a named test type: its levels are factors of a base value (agents, or req/s in mode rate).
type Profile struct {
	Name     string    `json:"name"`
	Factors  []float64 `json:"-"`
	Duration time.Duration
	RampUp   time.Duration
	Fixed    []int `json:"-"` // levels that do not depend on the base (smoke)
}

// Profiles are the test types of the strategy: smoke, load, stress, spike, soak.
var Profiles = []Profile{
	{Name: "smoke", Fixed: []int{1}, Duration: 30 * time.Second},
	{Name: "load", Factors: []float64{1}, Duration: 5 * time.Minute, RampUp: 30 * time.Second},
	{Name: "stress", Factors: []float64{0.5, 1, 2, 3, 4}, Duration: 2 * time.Minute, RampUp: 15 * time.Second},
	{Name: "spike", Factors: []float64{1, 5, 1}, Duration: time.Minute},
	{Name: "soak", Factors: []float64{1}, Duration: 30 * time.Minute, RampUp: time.Minute},
}

// ProfileNames lists the names in order.
func ProfileNames() []string {
	out := make([]string, len(Profiles))
	for i, p := range Profiles {
		out[i] = p.Name
	}
	return out
}

// ExpandProfile turns a profile and a base value into levels, duration and ramp-up. Levels are rounded, at least
// 1 and at most maxLevel (0 = the mode's ceiling).
func ExpandProfile(name string, base int, mode string, maxLevel int) (Settings, error) {
	if maxLevel <= 0 {
		maxLevel = engine.MaxAgents
		if mode == engine.ModeRate {
			maxLevel = engine.MaxRate
		}
	}
	if base < 1 {
		base = 10
	}
	for _, p := range Profiles {
		if p.Name != name {
			continue
		}
		ramp := engine.Dur(p.RampUp)
		s := Settings{Mode: mode, Duration: engine.Dur(p.Duration), RampUp: &ramp}
		if p.Fixed != nil {
			s.Levels = append([]int(nil), p.Fixed...)
			return s, nil
		}
		for _, f := range p.Factors {
			l := int(math.Round(float64(base) * f))
			s.Levels = append(s.Levels, min(max(l, 1), maxLevel))
		}
		return s, nil
	}
	return Settings{}, fmt.Errorf("profile %q is not one of %s", name, strings.Join(ProfileNames(), ", "))
}
