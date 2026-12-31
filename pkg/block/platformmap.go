package block

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// PlatformMap is the ladder kind's document: the environments and their
// upstreams and offerings, the named ladders over them with the gate blocks
// on each segment, and which services follow which ladder.
type PlatformMap struct {
	Environments []MapEnvironment `json:"environments"`
	Ladders      []MapLadder      `json:"ladders"`
	Assignments  []MapAssignment  `json:"assignments,omitempty"`
	// MaxLifetime caps how long a temporary environment runs, in days
	// ("14d"); "" caps none.
	MaxLifetime string `json:"maxLifetime,omitempty"`
}

// Lifetime is m's MaxLifetime as a duration, 0 when it caps none.
func (m PlatformMap) Lifetime() time.Duration {
	days, _ := strconv.Atoi(strings.TrimSuffix(m.MaxLifetime, "d")) // the schema bounds it to 1-9999 days
	return time.Duration(days) * 24 * time.Hour
}

// MapEnvironment is one environment of the platform map. Offerings is nil
// when the environment lists none, which leaves every offering unjudged
// there; an empty list makes none available.
type MapEnvironment struct {
	Name      string   `json:"name"`
	Upstreams []string `json:"upstreams,omitempty"`
	Offerings []string `json:"offerings"`
	// Interfaces is the offering that serves each canonical interface
	// here, keyed by interface name (see [ResolveInterface]).
	Interfaces map[string]string `json:"interfaces,omitempty"`
	// Limits is what the environment's namespace carries on each cluster
	// target, or the values of its environment offering target.
	Limits *EnvLimits `json:"limits,omitempty"`
}

// MapLadder is one named ladder: its path and the gate blocks on each
// segment, keyed <from>><to>.
type MapLadder struct {
	Name  string              `json:"name"`
	Path  []string            `json:"path"`
	Gates map[string][]string `json:"gates,omitempty"`
}

// GatesInto is the gate blocks the step into env lists: the step from the
// station before env on l's path. A station first on the path, or off it,
// has no step into it, so none.
func (l MapLadder) GatesInto(env string) []string {
	i := slices.Index(l.Path, env)
	if i <= 0 {
		return nil
	}
	return l.Gates[l.Path[i-1]+">"+env]
}

// MapAssignment is one rule of which services follow a ladder: it names
// the ladder and one rule kind, the golden path a service was created
// from (Origin), its domain, its team, a label key=value it carries, or
// Default for every other service.
type MapAssignment struct {
	Ladder  string `json:"ladder"`
	Origin  string `json:"origin,omitempty"`
	Domain  string `json:"domain,omitempty"`
	Team    string `json:"team,omitempty"`
	Label   string `json:"label,omitempty"`
	Default bool   `json:"default,omitempty"`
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

// WithSet is m with each LadderEditPaths key of set applied, in key order
// (shapeOf refused any other path): environments.<env>.offerings and
// .upstreams, ladders.<ladder>.path and .gates.<from>><to>, and assignments.
// An environment or a ladder the key names that m lacks is added; a null
// gates segment drops it. A value of another type is ArgumentInvalid at
// edit.<key>.
func (m PlatformMap) WithSet(set map[string]any) (PlatformMap, *refusal.Refusal) {
	m = m.clone()
	for _, key := range slices.Sorted(maps.Keys(set)) {
		var list []string
		if key == "assignments" {
			if r := decodeSet(key, set[key], &m.Assignments); r != nil {
				return m, r
			}
			continue
		}
		v := set[key]
		if one, ok := v.(string); ok && !strings.HasSuffix(key, ".path") { // --set k=postgresql, as the flag reads a value that is no JSON (unified audit W24); a path names every step
			v = []string{one}
		}
		if r := decodeSet(key, v, &list); r != nil {
			return m, r
		}
		parts := strings.Split(key, ".")
		switch {
		case parts[0] == "environments" && parts[2] == "offerings":
			m.env(parts[1]).Offerings = list
		case parts[0] == "environments":
			m.env(parts[1]).Upstreams = list
		case parts[2] == "path":
			m.ladderNamed(parts[1]).Path = list
		default: // ladders.<ladder>.gates.<from>><to>
			m.ladderNamed(parts[1]).setGates(parts[3], list, set[key] == nil)
		}
	}
	return m, nil
}

// decodeSet decodes the value of edit key into target.
func decodeSet(key string, v, target any) *refusal.Refusal {
	raw, _ := json.Marshal(v) // decoded JSON always marshals
	if err := json.Unmarshal(raw, target); err != nil {
		return refusal.New(refusal.ArgumentInvalid, "edit."+key, "the value does not fit "+key+": "+err.Error())
	}
	return nil
}

// env is the environment of m named name, added when m names none.
func (m *PlatformMap) env(name string) *MapEnvironment {
	if e := m.environment(name); e != nil {
		return e
	}
	m.Environments = append(m.Environments, MapEnvironment{Name: name})
	return &m.Environments[len(m.Environments)-1]
}

// clone is a copy of m whose slices WithSet may change.
func (m PlatformMap) clone() PlatformMap {
	c, _ := ParsePlatformMap(m.Values()) // m's own values always parse
	return c
}

// ladderNamed is the ladder of m named name, added when m holds none.
func (m *PlatformMap) ladderNamed(name string) *MapLadder {
	for i := range m.Ladders {
		if m.Ladders[i].Name == name {
			return &m.Ladders[i]
		}
	}
	m.Ladders = append(m.Ladders, MapLadder{Name: name})
	return &m.Ladders[len(m.Ladders)-1]
}

// setGates sets the gates of segment seg, or drops the segment when drop.
func (l *MapLadder) setGates(seg string, gates []string, drop bool) {
	if drop {
		delete(l.Gates, seg)
		return
	}
	if l.Gates == nil {
		l.Gates = map[string][]string{}
	}
	l.Gates[seg] = gates
}

// environment is the environment of m named env, nil when m names none.
func (m PlatformMap) environment(env string) *MapEnvironment {
	i := slices.IndexFunc(m.Environments, func(e MapEnvironment) bool { return e.Name == env })
	if i < 0 {
		return nil
	}
	return &m.Environments[i]
}

// Denies reports whether m's environment env denies by default
// (limits.defaultDeny).
func (m PlatformMap) Denies(env string) bool {
	e := m.environment(env)
	return e != nil && e.Limits != nil && e.Limits.DefaultDeny
}

// DenyNew is next with defaultDeny on in each environment was lacks: an
// environment the canvas creates denies by default, while one that runs
// keeps its value, so nothing cuts traffic that runs today.
func (m PlatformMap) DenyNew(was PlatformMap) PlatformMap {
	next := m.clone()
	for i := range next.Environments {
		e := &next.Environments[i]
		if was.environment(e.Name) == nil {
			if e.Limits == nil {
				e.Limits = &EnvLimits{}
			}
			e.Limits.DefaultDeny = true
		}
	}
	return next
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
		"The offering "+offering+" is not one environment "+env+" makes available: the platform map lists "+listed(e.Offerings)+" there")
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
		return MapFocus{}, refusal.New(refusal.ArgumentInvalid, "focus", "The reference "+b.Ref.String()+" is not a platform map, and only a platform map takes a focus")
	}
	m, err := ParsePlatformMap(values)
	if err != nil {
		return MapFocus{}, refusal.New(refusal.ArgumentInvalid, "focus", "The reference "+b.Ref.String()+" carries no readable platform map: "+err.Error())
	}
	return m.Focus(focus)
}

func cmpNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Check is what the platform map's shape cannot say: two environments or
// two ladders of one name (NameTaken), an environment
// upstream of itself or a ladder step into the same environment
// (EnvironmentSelfUpstream), a ladder step that names
// no environment of the map (an environment the map dropped while a ladder
// still passes through it), follows a step its upstreams leave out or
// gates a segment the ladder does not take (LadderNotLinear), a ladder
// that passes through one environment twice (LadderCycle at its path) and
// environments that take their versions from each other (LadderCycle), and
// an assignment to a ladder the map does not hold (NotFound) and a second
// default assignment (NameTaken: LadderOf would follow the first alone).
func (m PlatformMap) Check() []refusal.Refusal {
	var out []refusal.Refusal
	add := func(code refusal.Code, path, msg string) { out = append(out, *refusal.New(code, path, msg)) }
	for i, e := range m.Environments {
		if slices.ContainsFunc(m.Environments[:i], func(o MapEnvironment) bool { return o.Name == e.Name }) {
			add(refusal.NameTaken, "environments."+e.Name, "two environments are named "+e.Name+": give each environment its own name")
		}
		if slices.Contains(e.Upstreams, e.Name) {
			add(refusal.EnvironmentSelfUpstream, "environments."+e.Name+".upstreams", "The environment "+e.Name+" lists itself as an upstream: an environment takes its versions from another one")
		}
	}
	repeats := false
	for i, l := range m.Ladders {
		if slices.ContainsFunc(m.Ladders[:i], func(o MapLadder) bool { return o.Name == l.Name }) {
			add(refusal.NameTaken, "ladders."+l.Name, "two ladders are named "+l.Name+": give each ladder its own name")
		}
		rs := m.checkLadder(l)
		repeats = repeats || slices.ContainsFunc(rs, func(r refusal.Refusal) bool { return r.Code == refusal.LadderCycle })
		out = append(out, rs...)
	}
	if c := m.cycle(); c != nil && !repeats { // a step twice in one path is that ladder's cycle, said at its path
		add(refusal.LadderCycle, "environments."+c[0], "the environments take their versions from each other: "+strings.Join(c, " > "))
	}
	first := -1
	for i, a := range m.Assignments {
		if !slices.ContainsFunc(m.Ladders, func(l MapLadder) bool { return l.Name == a.Ladder }) {
			add(refusal.NotFound, "assignments."+strconv.Itoa(i)+".ladder", "the platform map holds no ladder "+a.Ladder)
		}
		switch {
		case a.Default && first < 0:
			first = i
		case a.Default:
			add(refusal.NameTaken, "assignments."+strconv.Itoa(i)+".default", "assignment "+strconv.Itoa(first)+" is the default already (ladder "+m.Assignments[first].Ladder+"): one assignment is the default")
		}
	}
	return out
}

// Unassigned is the LadderUnassigned note when m holds two or more
// ladders, every one ruled by an assignment, with no default assignment
// and no ladder named default: a service no rule matches then follows no
// ladder (LadderOf). nil when every service follows one.
func (m PlatformMap) Unassigned() *Note {
	if len(m.Ladders) < 2 || slices.ContainsFunc(m.Assignments, func(a MapAssignment) bool { return a.Default }) {
		return nil
	}
	for _, l := range m.Ladders {
		if l.Name == "default" || !slices.ContainsFunc(m.Assignments, func(a MapAssignment) bool { return a.Ladder == l.Name }) {
			return nil
		}
	}
	return &Note{Code: refusal.LadderUnassigned, Path: "assignments", Message: "every ladder is ruled by an assignment and none is the default, so a service no rule matches follows no ladder: mark one assignment default, or name one ladder default"}
}

// checkLadder is LadderNotLinear for each step of l that names no
// environment or follows one its upstreams leave out, LadderCycle for a
// step l already passed through, and each gated segment l does not take. Upstreams left empty are derived from the
// paths, so they leave nothing out.
func (m PlatformMap) checkLadder(l MapLadder) []refusal.Refusal {
	var out []refusal.Refusal
	at := "ladders." + l.Name
	for i, step := range l.Path {
		e := m.environment(step)
		switch {
		case e == nil:
			out = append(out, *ladderFix(refusal.New(refusal.LadderNotLinear, at+".path", "ladder "+l.Name+" steps through "+step+", which the platform map holds no environment for"), "environments."+step+".offerings", []string{}))
		case i > 0 && step == l.Path[i-1]:
			out = append(out, *refusal.New(refusal.EnvironmentSelfUpstream, at+".path", "ladder "+l.Name+" steps from "+step+" into itself: an environment takes its versions from another one"))
		case slices.Contains(l.Path[:i], step):
			out = append(out, *refusal.New(refusal.LadderCycle, at+".path", "ladder "+l.Name+" passes through "+step+" twice: a ladder is one straight path"))
		case i > 0 && len(e.Upstreams) > 0 && !slices.Contains(e.Upstreams, l.Path[i-1]):
			out = append(out, *ladderFix(refusal.New(refusal.LadderNotLinear, at+".path", "ladder "+l.Name+" goes from "+l.Path[i-1]+" to "+step+
				", whose upstreams are "+listed(e.Upstreams)+": add "+l.Path[i-1]+" to them or reorder the path"), "environments."+step+".upstreams", append(slices.Clone(e.Upstreams), l.Path[i-1])))
		}
	}
	for _, seg := range slices.Sorted(maps.Keys(l.Gates)) {
		from, to, _ := strings.Cut(seg, ">")
		if i := slices.Index(l.Path, from); i < 0 || i+1 >= len(l.Path) || l.Path[i+1] != to {
			out = append(out, *ladderFix(refusal.New(refusal.LadderNotLinear, at+".gates."+seg, "ladder "+l.Name+" takes no step from "+from+" to "+to+", so no gate sits there"), at+".gates."+seg, nil))
		}
	}
	return out
}

// cycle is the first chain of environments that take their versions from
// each other, through declared upstreams or ladder steps, starting and
// ending at the same one; nil when there is none. An environment upstream
// of itself is EnvironmentSelfUpstream, never counted here.
func (m PlatformMap) cycle() []string {
	next := map[string][]string{}
	link := func(from, to string) {
		if from != to && !slices.Contains(next[from], to) {
			next[from] = append(next[from], to)
		}
	}
	for _, e := range m.Environments {
		for _, u := range e.Upstreams {
			link(u, e.Name)
		}
	}
	for _, l := range m.Ladders {
		for i := 1; i < len(l.Path); i++ {
			link(l.Path[i-1], l.Path[i])
		}
	}
	state := map[string]int{} // 1 on the stack, 2 done
	var stack []string
	var visit func(string) []string
	visit = func(n string) []string {
		state[n] = 1
		stack = append(stack, n)
		for _, to := range next[n] {
			switch state[to] {
			case 1:
				return append(slices.Clone(stack[slices.Index(stack, to):]), to)
			case 0:
				if c := visit(to); c != nil {
					return c
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[n] = 2
		return nil
	}
	for _, n := range slices.Sorted(maps.Keys(next)) {
		if state[n] == 0 {
			if c := visit(n); c != nil {
				return c
			}
		}
	}
	return nil
}

// LadderSubject is what an assignment rule matches a service by: the name
// of the golden path it was created from, its domain and team, and its
// labels (nil when they were not read, so a label rule is unknown, never
// a miss).
type LadderSubject struct {
	Origin, Domain, Team string
	Labels               map[string]string
}

// LadderSubjectOf is the subject of the service s describes: its labels
// unread. The origin is the last path element of its golden path's
// reference, without tag or digest.
func LadderSubjectOf(s contract.Service) LadderSubject {
	out := LadderSubject{Domain: s.Domain, Team: s.Owner.Team}
	if s.Origin != nil {
		name := s.Origin.Ref[strings.LastIndex(s.Origin.Ref, "/")+1:]
		name, _, _ = strings.Cut(name, "@")
		out.Origin, _, _ = strings.Cut(name, ":")
	}
	return out
}

// LadderOf is the ladder s follows and the rule that chose it: the first
// rule that matches, by kind in the order origin, domain, team, label,
// default (rules of one kind in the map's order); with none, the map's
// only ladder, then its ladder "default". With no ladder, the reason says
// why: a label rule over labels not read leaves it unknown.
func (m PlatformMap) LadderOf(s LadderSubject) (MapLadder, string) {
	match := []func(MapAssignment) (bool, string){
		func(a MapAssignment) (bool, string) {
			return a.Origin != "" && a.Origin == s.Origin, "origin " + a.Origin
		},
		func(a MapAssignment) (bool, string) {
			return a.Domain != "" && a.Domain == s.Domain, "domain " + a.Domain
		},
		func(a MapAssignment) (bool, string) { return contract.SameTeam(a.Team, s.Team), "team " + a.Team },
		func(a MapAssignment) (bool, string) {
			k, v, _ := strings.Cut(a.Label, "=")
			got, ok := s.Labels[k]
			return a.Label != "" && ok && got == v, "label " + a.Label
		},
	}
	for _, rule := range match {
		for _, a := range m.Assignments {
			if ok, why := rule(a); ok {
				return m.ladder(a.Ladder, why)
			}
		}
	}
	if s.Labels == nil && slices.ContainsFunc(m.Assignments, func(a MapAssignment) bool { return a.Label != "" }) {
		return MapLadder{}, "a label rule may match, and the service's labels were not read"
	}
	if i := slices.IndexFunc(m.Assignments, func(a MapAssignment) bool { return a.Default }); i >= 0 {
		return m.ladder(m.Assignments[i].Ladder, "default")
	}
	if len(m.Ladders) == 1 {
		return m.Ladders[0], "the only ladder"
	}
	if l, _ := m.ladder("default", ""); l.Name != "" {
		return l, "the ladder default"
	}
	return MapLadder{}, "no rule matches, and the platform map holds " + words.Count(len(m.Ladders), "ladder", "ladders") + ", none named default"
}

// FirstEnvironment is the first rung of the ladder s follows (LadderOf):
// where a published service with no Stage is delivered first (#706 B8),
// "" when no ladder applies or it has no path.
func (m PlatformMap) FirstEnvironment(s LadderSubject) string {
	if l, _ := m.LadderOf(s); len(l.Path) > 0 {
		return l.Path[0]
	}
	return ""
}

// ladder is m's ladder name, chosen by why; none, and why not, when m
// holds no such ladder.
func (m PlatformMap) ladder(name, why string) (MapLadder, string) {
	if i := slices.IndexFunc(m.Ladders, func(l MapLadder) bool { return l.Name == name }); i >= 0 {
		return m.Ladders[i], why
	}
	return MapLadder{}, why + " names ladder " + name + ", which the platform map does not hold"
}

// GateUses is each ladder step of m that lists gate, as the place
// ladders.<ladder>.gates.<from>><to>, in ladder and step order.
func (m PlatformMap) GateUses(gate string) []Use {
	var out []Use
	for _, l := range m.Ladders {
		for _, seg := range slices.Sorted(maps.Keys(l.Gates)) {
			if slices.Contains(l.Gates[seg], gate) {
				out = append(out, Use{Place: "ladders." + l.Name + ".gates." + seg})
			}
		}
	}
	return out
}

// MapReference is one block the platform map references: a gate on a
// ladder step or an offering (an interface's serving offering included)
// in an environment, At its field path.
type MapReference struct {
	Kind Kind   `json:"kind"`
	Name string `json:"name"`
	At   string `json:"at"`
}

// References is every block m references, sorted by path.
func (m PlatformMap) References() []MapReference {
	var out []MapReference
	for _, e := range m.Environments {
		for _, o := range e.Offerings {
			out = append(out, MapReference{KindOffering, o, "environments." + e.Name + ".offerings"})
		}
		for _, i := range slices.Sorted(maps.Keys(e.Interfaces)) {
			out = append(out, MapReference{KindOffering, e.Interfaces[i], "environments." + e.Name + ".interfaces." + i})
		}
	}
	for _, l := range m.Ladders {
		for _, seg := range slices.Sorted(maps.Keys(l.Gates)) {
			for _, g := range l.Gates[seg] {
				out = append(out, MapReference{KindPolicy, g, "ladders." + l.Name + ".gates." + seg})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b MapReference) int { return cmp.Compare(a.At+"\x00"+a.Name, b.At+"\x00"+b.Name) })
	return out
}

// ReferenceChanges are the references now adds and removes against was
// (unified audit W26): a plan lists every one, so no change drops a gate
// or an offering silently.
func ReferenceChanges(was, now PlatformMap) (added, removed []MapReference) {
	a, b := was.References(), now.References()
	for _, r := range b {
		if !slices.Contains(a, r) {
			added = append(added, r)
		}
	}
	for _, r := range a {
		if !slices.Contains(b, r) {
			removed = append(removed, r)
		}
	}
	return added, removed
}

// ladderFix is r with the one runnable next step its cause takes (R17-29, RC18): the same plan with the edit that fixes it
// (the missing environment added, the step before added to the upstreams, the gate on a step the ladder does not take
// dropped with null), as a CLI --set and an MCP edit alike.
func ladderFix(r *refusal.Refusal, path string, value any) *refusal.Refusal {
	enc := func(v any) string { // as written: a > in a gate segment and the <name> placeholder stay readable
		var b strings.Builder
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		_ = e.Encode(v) // a string list, null or a map of them always encodes
		return strings.TrimSpace(b.String())
	}
	return r.WithCLI("pacto block plan ladder/<name> --set '" + path + "=" + enc(value) + "'").
		WithMCP("pacto_block_plan " + enc(map[string]any{"kind": "ladder", "name": "<name>", "edit": map[string]any{path: value}}))
}
