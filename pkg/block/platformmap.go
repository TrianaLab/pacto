package block

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// PlatformMap is the ladder kind's document: the environments and their
// upstreams and offerings, the named ladders over them with the gate blocks
// on each segment, and which services follow which ladder.
type PlatformMap struct {
	Environments []MapEnvironment `json:"environments"`
	Ladders      []MapLadder      `json:"ladders"`
	Assignments  []MapAssignment  `json:"assignments,omitempty"`
}

// MapEnvironment is one environment of the platform map. Offerings is nil
// when the environment lists none, which leaves every offering unjudged
// there; an empty list makes none available.
type MapEnvironment struct {
	Name      string   `json:"name"`
	Upstreams []string `json:"upstreams,omitempty"`
	Offerings []string `json:"offerings"`
}

// MapLadder is one named ladder: its path and the gate blocks on each
// segment, keyed <from>><to>.
type MapLadder struct {
	Name  string              `json:"name"`
	Path  []string            `json:"path"`
	Gates map[string][]string `json:"gates,omitempty"`
}

// MapAssignment is which services follow a ladder.
type MapAssignment struct {
	Ladder string `json:"ladder"`
	Domain string `json:"domain,omitempty"`
	Team   string `json:"team,omitempty"`
	Label  string `json:"label,omitempty"`
}

// ParsePlatformMap reads a ladder document's values.
func ParsePlatformMap(values map[string]any) (PlatformMap, error) {
	var m PlatformMap
	data, err := json.Marshal(values)
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	return m, err
}

// Values is m as a ladder document's values.
func (m PlatformMap) Values() map[string]any {
	var out map[string]any
	data, _ := json.Marshal(m) // plain data; marshalling cannot fail
	_ = json.Unmarshal(data, &out)
	envs, _ := out["environments"].([]any) // null for a map with no environments
	for _, e := range envs {
		if e := e.(map[string]any); e["offerings"] == nil {
			delete(e, "offerings") // lists none: the key is absent, never null
		}
	}
	return out
}

// environment is the environment of m named env, nil when m names none.
func (m PlatformMap) environment(env string) *MapEnvironment {
	i := slices.IndexFunc(m.Environments, func(e MapEnvironment) bool { return e.Name == env })
	if i < 0 {
		return nil
	}
	return &m.Environments[i]
}

// unavailable refuses consuming offering in env when the map lists the
// offerings of env and offering is not among them (OfferingNotAccepted at
// environments.<env>); nil when it is, or the map does not judge env.
func (m *PlatformMap) unavailable(env, offering string) *refusal.Refusal {
	if m == nil {
		return nil
	}
	e := m.environment(env)
	if e == nil || e.Offerings == nil || slices.Contains(e.Offerings, offering) {
		return nil
	}
	return refusal.New(refusal.OfferingNotAccepted, "environments."+env,
		offering+" is not an offering environment "+env+" makes available: the platform map lists "+listed(e.Offerings)+" there")
}

func listed(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// RemovedOffering is an offering an environment listed and a new map no
// longer lists.
type RemovedOffering struct{ Environment, Offering string }

// RemovedOfferings are the offerings each environment of was lists that
// the same environment of now does not, in was's order. An environment now
// drops entirely is the environment's own in-use rule, not counted here.
func RemovedOfferings(was, now PlatformMap) []RemovedOffering {
	var out []RemovedOffering
	for _, e := range was.Environments {
		n := now.environment(e.Name)
		if n == nil {
			continue
		}
		for _, o := range e.Offerings {
			if n.Offerings != nil && !slices.Contains(n.Offerings, o) {
				out = append(out, RemovedOffering{e.Name, o})
			}
		}
	}
	return out
}

// MapFocus is what the platform map says at a focus path: the environment
// card (its upstreams, offerings (null when it lists none), the ladders through it and the gates on
// the segments that touch it) and, when the path names one, the offering
// and whether the environment makes it available.
type MapFocus struct {
	Environment string              `json:"environment"`
	Upstreams   []string            `json:"upstreams"`
	Offerings   []string            `json:"offerings"`
	Ladders     []string            `json:"ladders"`
	Gates       map[string][]string `json:"gates"`
	Offering    string              `json:"offering,omitempty"`
	// Available is unset when the environment lists no offerings.
	Available *bool `json:"available,omitempty"`
}

// Focus is what m says at path, the block path after a ref's '#'
// (environments.<env> or environments.<env>.offerings.<offering>); any
// other path is ArgumentInvalid and an environment m does not name
// NotFound.
func (m PlatformMap) Focus(path string) (MapFocus, *refusal.Refusal) {
	parts := strings.Split(path, ".")
	if parts[0] != "environments" || (len(parts) != 2 && (len(parts) != 4 || parts[2] != "offerings")) {
		return MapFocus{}, refusal.New(refusal.ArgumentInvalid, "focus", "a platform map focus is environments.<env> or environments.<env>.offerings.<offering>, not "+path)
	}
	e := m.environment(parts[1])
	if e == nil {
		return MapFocus{}, refusal.New(refusal.NotFound, "focus", "the platform map names no environment "+parts[1])
	}
	f := MapFocus{Environment: e.Name, Upstreams: cmpNil(e.Upstreams), Offerings: e.Offerings, Ladders: []string{}, Gates: map[string][]string{}}
	for _, l := range m.Ladders {
		if !slices.Contains(l.Path, e.Name) {
			continue
		}
		f.Ladders = append(f.Ladders, l.Name)
		for seg := range maps.Keys(l.Gates) {
			if from, to, _ := strings.Cut(seg, ">"); from == e.Name || to == e.Name {
				f.Gates[l.Name+"/"+seg] = l.Gates[seg]
			}
		}
	}
	if len(parts) == 4 {
		f.Offering = parts[3]
		if e.Offerings != nil { // an environment that lists none leaves it unknown, never available
			ok := slices.Contains(e.Offerings, f.Offering)
			f.Available = &ok
		}
	}
	return f, nil
}

// FocusOf is what the platform map b publishes (its ladder.yaml) says at
// focus; a block of another kind, or one that carries no readable map, is
// ArgumentInvalid.
func FocusOf(b Block, focus string) (MapFocus, *refusal.Refusal) {
	var values map[string]any
	if b.Kind != KindLadder || yaml.Unmarshal(b.Files["ladder.yaml"], &values) != nil || values == nil {
		return MapFocus{}, refusal.New(refusal.ArgumentInvalid, "focus", b.Ref.String()+" is not a platform map: only a ladder block takes a focus")
	}
	m, err := ParsePlatformMap(values)
	if err != nil {
		return MapFocus{}, refusal.New(refusal.ArgumentInvalid, "focus", b.Ref.String()+" carries no readable platform map: "+err.Error())
	}
	return m.Focus(focus)
}

func cmpNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
