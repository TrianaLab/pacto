package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Scenario is one declarative kind scenario: what it installs (a profile and
// its own setup), the steps that prove its claims, the cleanup it asserts
// and what it dumps when a step fails. A file names everything it does; the
// runner decides nothing on its own.
type Scenario struct {
	Name    string `yaml:"name"`
	Summary string `yaml:"summary"`
	// Profile names tests/acceptance/kind/scenarios/profiles/<profile>.yaml,
	// whose vars, harness, templates, macros, setup, diagnostics and
	// teardown come before the scenario's own.
	Profile string `yaml:"profile,omitempty"`
	// Budget bounds the whole run, setup to cleanup: past it the step that
	// is running fails, named, before CI's step timeout kills the run.
	Budget Duration `yaml:"budget"`
	// Vars are expanded when used, so a var may name a value a later action
	// saves. The process environment is the fallback.
	Vars Vars `yaml:"vars,omitempty"`
	// Clusters name, per cluster, the kubeconfig an action with that
	// cluster reads (KUBECONFIG); an action without one reads the default.
	Clusters  map[string]string   `yaml:"clusters,omitempty"`
	Harness   Harness             `yaml:"harness,omitempty"`
	Templates map[string]string   `yaml:"templates,omitempty"`
	Macros    map[string][]Action `yaml:"macros,omitempty"`

	Setup       []Step   `yaml:"setup,omitempty"`
	Steps       []Step   `yaml:"steps"`
	Cleanup     []Step   `yaml:"cleanup,omitempty"`
	Diagnostics []Action `yaml:"diagnostics,omitempty"`
	Teardown    []Action `yaml:"teardown,omitempty"`

	file string
}

// Vars keep their declaration order: a var may refer to one declared before.
type Vars struct {
	Keys   []string
	Values map[string]string
}

// UnmarshalYAML reads a mapping of strings in order.
func (v *Vars) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: vars is a mapping of names to strings", n.Line)
	}
	v.Values = map[string]string{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, val := n.Content[i].Value, n.Content[i+1]
		if val.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: var %s is not a string", val.Line, k)
		}
		v.set(k, val.Value)
	}
	return nil
}

func (v *Vars) set(k, val string) {
	if v.Values == nil {
		v.Values = map[string]string{}
	}
	if _, ok := v.Values[k]; !ok {
		v.Keys = append(v.Keys, k)
	}
	v.Values[k] = val
}

// Harness is the transitional bridge to the bash toolbox: a harness action
// sources Libs (relative to tests/acceptance/kind) and runs one line, and
// the variables named in Exports flow back into the scenario's vars.
type Harness struct {
	Libs    []string `yaml:"libs,omitempty"`
	Exports []string `yaml:"exports,omitempty"`
}

// Step is one named claim. Its context (offering, environment, ...) and its
// name are printed with every failure inside it.
type Step struct {
	Name    string            `yaml:"name"`
	Title   string            `yaml:"title,omitempty"`
	Context map[string]string `yaml:"context,omitempty"`
	Do      []Action          `yaml:"do"`
}

// Action is one typed thing a step does. Exactly one kind field is set; the
// common fields below it qualify it.
type Action struct {
	Harness     string       `yaml:"harness,omitempty"`
	Run         []string     `yaml:"run,omitempty"`
	Pacto       []string     `yaml:"pacto,omitempty"`
	Get         *Get         `yaml:"get,omitempty"`
	Apply       *Apply       `yaml:"apply,omitempty"`
	Write       *Write       `yaml:"write,omitempty"`
	Artifact    *Artifact    `yaml:"artifact,omitempty"`
	Sign        *Sign        `yaml:"sign,omitempty"`
	Deliver     *Deliver     `yaml:"deliver,omitempty"`
	Pod         *Pod         `yaml:"pod,omitempty"`
	Kill        []KillTarget `yaml:"kill,omitempty"`
	PortForward *PortForward `yaml:"portForward,omitempty"`
	Retired     *Retired     `yaml:"retired,omitempty"`
	DeleteKept  *DeleteKept  `yaml:"deleteKept,omitempty"`
	Wait        *Wait        `yaml:"wait,omitempty"`
	Always      *Wait        `yaml:"always,omitempty"`
	Check       *Check       `yaml:"check,omitempty"`
	Use         string       `yaml:"use,omitempty"`
	Pass        string       `yaml:"pass,omitempty"`
	// Stop ends a named background process or port-forward.
	Stop string `yaml:"stop,omitempty"`
	// Parallel starts every branch together and waits for all of them
	// (parallel.go): a race between two agents, two people.
	Parallel []Action          `yaml:"parallel,omitempty"`
	With     map[string]string `yaml:"with,omitempty"`
	Dir      string            `yaml:"dir,omitempty"`
	As       string            `yaml:"as,omitempty"`
	Cluster  string            `yaml:"cluster,omitempty"`
	Env      map[string]string `yaml:"env,omitempty"`
	Expect   *Expect           `yaml:"expect,omitempty"`
	Save     *Save             `yaml:"save,omitempty"`
	Because  string            `yaml:"because,omitempty"`
	// Stdin feeds a run or pacto action.
	Stdin string `yaml:"stdin,omitempty"`
	// Timeout bounds a run or pacto action (default 10m).
	Timeout Duration `yaml:"timeout,omitempty"`
	// Infra marks the action an infrastructure step named so: it is tried
	// three times, 10s then 20s apart, and when it never works the run
	// prints INFRASTRUCTURE FAILED and exits 75 (a pull, a third-party
	// install), as lib.sh infra did.
	Infra string `yaml:"infra,omitempty"`

	// Typed is a registered step (registry.go); TypedKind its key.
	Typed     Typed  `yaml:"-"`
	TypedKind string `yaml:"-"`
}

// Get reads Kubernetes objects as JSON (kubectl get -o json).
type Get struct {
	Kind          string `yaml:"kind"`
	Name          string `yaml:"name,omitempty"`
	Namespace     string `yaml:"namespace,omitempty"`
	Selector      string `yaml:"selector,omitempty"`
	AllNamespaces bool   `yaml:"allNamespaces,omitempty"`
}

// Apply applies a manifest (kubectl apply -f -): inline, or a template.
type Apply struct {
	Manifest string `yaml:"manifest,omitempty"`
	Template string `yaml:"template,omitempty"`
}

// Write writes a file: inline content, or a template.
type Write struct {
	Path     string `yaml:"path"`
	Content  string `yaml:"content,omitempty"`
	Template string `yaml:"template,omitempty"`
}

// Artifact pushes a deploy artifact: Files as one gzipped tar layer of
// MediaType, with Annotations, to Ref in the forwarded registry (oras).
// Saves its digest.
type Artifact struct {
	Ref         string            `yaml:"ref"`
	MediaType   string            `yaml:"mediaType"`
	Files       map[string]string `yaml:"files"`
	Annotations map[string]string `yaml:"annotations,omitempty"`
}

// Sign has the organization's CI sign, in one run, the copied Offerings
// with the canonical interfaces and adapters that bind them, plus Refs
// (REPO@DIGEST), and the installation trust that run (trustCI).
type Sign struct {
	Offerings []string `yaml:"offerings,omitempty"`
	Refs      []string `yaml:"refs,omitempty"`
}

// Deliver runs Version of Service in Environment through its Stage: the
// artifact is tagged, the Stage publishes it, the promote concludes
// Succeeded (Approver answering each hold) and, unless NoProvision, the
// provision Operation concludes Succeeded/Unverified. Saves the provision
// (or the promote) Operation. LeaveProvisions answers the promote's holds
// but no provision's: it ends once the promote waits for its resources and
// a provision of its Stage is held for a person, saving that provision. The
// action's cluster runs it on that cluster.
type Deliver struct {
	Service     string `yaml:"service"`
	Environment string `yaml:"environment"`
	Namespace   string `yaml:"namespace"`
	Version     string `yaml:"version"`
	Artifact    string `yaml:"artifact"`
	Contract    string `yaml:"contract,omitempty"`
	Repository  string `yaml:"repository"`
	Approver    string `yaml:"approver,omitempty"`
	NoProvision bool   `yaml:"noProvision,omitempty"`
	// LeaveProvisions leaves a held provision for a person (see above).
	LeaveProvisions bool `yaml:"leaveProvisions,omitempty"`
}

// Pod runs Script once in a pod (a data-path probe) and reads its log; the
// probe succeeds when the pod does.
type Pod struct {
	Namespace string   `yaml:"namespace"`
	Name      string   `yaml:"name"`
	Image     string   `yaml:"image"`
	EnvFrom   []string `yaml:"envFrom,omitempty"`
	Script    string   `yaml:"script"`
}

// KillTarget deletes pods without waiting (a failure injection): by label
// selector, by a name regex, in one namespace or all.
type KillTarget struct {
	Namespace     string `yaml:"namespace,omitempty"`
	Selector      string `yaml:"selector,omitempty"`
	Names         string `yaml:"names,omitempty"`
	AllNamespaces bool   `yaml:"allNamespaces,omitempty"`
}

// PortForward keeps a kubectl port-forward open for the rest of the run
// (or until a stop of its Name), unless the local port already answers.
type PortForward struct {
	Name      string `yaml:"name,omitempty"`
	Namespace string `yaml:"namespace"`
	Target    string `yaml:"target"`
	Local     string `yaml:"local"`
	Remote    string `yaml:"remote"`
}

// Retired: the retire Operation concluded and nothing of Service is left in
// Environment but what its plan lists as kept (and what that owns).
type Retired struct {
	Namespace   string `yaml:"namespace"`
	Service     string `yaml:"service"`
	Environment string `yaml:"environment"`
	Operation   string `yaml:"operation"`
	// Also are earlier Operations of Service whose Orphan deletes keep what
	// they list too, such as a head removed before the retire.
	Also []string `yaml:"also,omitempty"`
}

// DeleteKept: for each configuration, Proposer plans and proposes the
// delete-data of what the retire kept, Approver approves it, and in the end
// nothing of Service is left in Environment.
type DeleteKept struct {
	Namespace      string   `yaml:"namespace"`
	Service        string   `yaml:"service"`
	Environment    string   `yaml:"environment"`
	Configurations []string `yaml:"configurations"`
	Proposer       string   `yaml:"proposer"`
	Approver       string   `yaml:"approver"`
	EvidenceURL    string   `yaml:"evidenceURL"`
}

// Wait polls Check until it holds (wait) or for as long as it must keep
// holding (always). Budget names a time-to-Ready budget instead of Timeout.
// Timeout, For and Interval are Go durations ("90s") or a ${param} parsed
// when the wait runs.
type Wait struct {
	Timeout  string  `yaml:"timeout,omitempty"`
	For      string  `yaml:"for,omitempty"`
	Interval string  `yaml:"interval,omitempty"`
	Budget   *Budget `yaml:"budget,omitempty"`
	Check    Check   `yaml:"check"`
}

// Budget is one row of the budgets file (BUDGETS): offering, environment
// kind, seconds.
type Budget struct {
	Offering    string `yaml:"offering"`
	Environment string `yaml:"environment"`
}

// Check reads one thing and holds when Expect holds on it. Exactly one of
// the sources (or All/Any/Not) is set.
type Check struct {
	Run        []string    `yaml:"run,omitempty"`
	Pacto      []string    `yaml:"pacto,omitempty"`
	Get        *Get        `yaml:"get,omitempty"`
	Tags       string      `yaml:"tags,omitempty"`
	Digest     string      `yaml:"digest,omitempty"`
	File       string      `yaml:"file,omitempty"`
	Operations *Operations `yaml:"operations,omitempty"`
	HTTP       *HTTP       `yaml:"http,omitempty"`
	All        []Check     `yaml:"all,omitempty"`
	Any        []Check     `yaml:"any,omitempty"`
	Not        *Check      `yaml:"not,omitempty"`
	// Step is a registered step read as a source (StepSource).
	Step    *StepSource       `yaml:"step,omitempty"`
	As      string            `yaml:"as,omitempty"`
	Cluster string            `yaml:"cluster,omitempty"`
	Dir     string            `yaml:"dir,omitempty"`
	Env     map[string]string `yaml:"env,omitempty"`
	Stdin   string            `yaml:"stdin,omitempty"`
	Timeout Duration          `yaml:"timeout,omitempty"`
	Expect  *Expect           `yaml:"expect,omitempty"`
	// Save keeps what the source read once Expect holds: inside an all,
	// a later check of the same round reads it.
	Save    *Save  `yaml:"save,omitempty"`
	Because string `yaml:"because,omitempty"`
}

// Operations lists the Operations of Stage of one type moving to a digest
// (matched on To's digest, whatever scheme the promoter writes), one name a
// line.
type Operations struct {
	Namespace string `yaml:"namespace"`
	Stage     string `yaml:"stage"`
	Type      string `yaml:"type"`
	To        string `yaml:"to"`
}

// HTTP is one request (the dashboard API, /mcp): it holds when the status
// is Status (default 200, or a ${param} parsed when it runs); the body is
// its output.
type HTTP struct {
	Method  string            `yaml:"method,omitempty"`
	URL     string            `yaml:"url"`
	Headers map[string]string `yaml:"headers,omitempty"`
	Body    string            `yaml:"body,omitempty"`
	Status  string            `yaml:"status,omitempty"`
}

// Expect is what an output must show. Exit is success (the default),
// failure, any or one exit code ("3"). Contains, NotContains and Matches read stdout and stderr
// together; Equals and Lines read stdout; JSON reads stdout from its first
// line that opens an object or array.
type Expect struct {
	Exit        string       `yaml:"exit,omitempty"`
	Contains    []string     `yaml:"contains,omitempty"`
	NotContains []string     `yaml:"notContains,omitempty"`
	Matches     []string     `yaml:"matches,omitempty"`
	Equals      *string      `yaml:"equals,omitempty"`
	Lines       *int         `yaml:"lines,omitempty"`
	JSON        []JSONExpect `yaml:"json,omitempty"`
}

// JSONExpect evaluates a kubectl-style JSONPath on the output: its result
// (list items joined by spaces) must equal, match or be empty, and its items
// (words, or lines) contain or not contain values, number Count or hold
// none twice.
type JSONExpect struct {
	Path        string   `yaml:"path"`
	Equals      *string  `yaml:"equals,omitempty"`
	Contains    []string `yaml:"contains,omitempty"`
	NotContains []string `yaml:"notContains,omitempty"`
	Matches     string   `yaml:"matches,omitempty"`
	Empty       *bool    `yaml:"empty,omitempty"`
	Count       *int     `yaml:"count,omitempty"`
	Distinct    bool     `yaml:"distinct,omitempty"`
	// Lines makes each line one item instead of each word (values with
	// spaces: a range over a list with {"\n"} after each).
	Lines bool `yaml:"lines,omitempty"`
	// Inner is a JSONPath evaluated on the JSON value Path yields (a
	// document stored in a ConfigMap field).
	Inner string `yaml:"inner,omitempty"`
	// Where keeps only the items every one of these regexes matches, before
	// Contains, NotContains, Count and Distinct read them.
	Where []string `yaml:"where,omitempty"`
}

// Save names the var an action's output is saved to: its trimmed stdout,
// the first match of Regex (on stdout and stderr together), or the result
// of a JSONPath (and of Inner on the JSON value that yields), then put into
// Format where it reads {}. From reads stdout, stderr or combined instead.
// Every field expands vars.
type Save struct {
	Var    string `yaml:"var"`
	Regex  string `yaml:"regex,omitempty"`
	Path   string `yaml:"path,omitempty"`
	Inner  string `yaml:"inner,omitempty"`
	From   string `yaml:"from,omitempty"`
	Format string `yaml:"format,omitempty"`
}

// UnmarshalYAML takes a bare var name or the mapping.
func (s *Save) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		s.Var = n.Value
		return nil
	}
	type plain Save
	return n.Decode((*plain)(s))
}

// Duration reads "90s", "5m".
type Duration time.Duration

// UnmarshalYAML parses a Go duration.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	v, err := time.ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = Duration(v)
	return nil
}

// Load reads a scenario file and its profile and validates them.
func Load(path string) (*Scenario, error) {
	sc, err := decode(path)
	if err != nil {
		return nil, err
	}
	if sc.Profile != "" {
		p, err := decode(filepath.Join(filepath.Dir(path), "profiles", sc.Profile+".yaml"))
		if err != nil {
			return nil, fmt.Errorf("profile %s: %w", sc.Profile, err)
		}
		sc = merge(p, sc)
	}
	if err := sc.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return sc, nil
}

func decode(path string) (*Scenario, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	var sc Scenario
	if err := dec.Decode(&sc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var root yaml.Node
	_ = yaml.Unmarshal(b, &root) // it decoded above
	if err := flowComma(&root); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	sc.file = path
	return &sc, nil
}

// flowComma refuses a,b inside a [flow, sequence]: YAML splits it into two
// items, so [kubectl, delete, clusterrole,clusterrolebinding, x] deletes
// ClusterRoles named clusterrolebinding and x. Quote the one argument.
func flowComma(n *yaml.Node) error {
	if n.Kind == yaml.SequenceNode && n.Style == yaml.FlowStyle {
		for i := 0; i+1 < len(n.Content); i++ {
			a, b := n.Content[i], n.Content[i+1]
			if a.Kind == yaml.ScalarNode && a.Style == 0 && b.Line == a.Line && b.Column == a.Column+len(a.Value)+1 {
				return fmt.Errorf("line %d: %s,%s is two items of a flow sequence; quote it as one", a.Line, a.Value, b.Value)
			}
		}
	}
	for _, c := range n.Content {
		if err := flowComma(c); err != nil {
			return err
		}
	}
	return nil
}

// merge puts the profile first: its vars, templates, macros and setup come
// before the scenario's, which wins a name both declare; its diagnostics
// and teardown run after the scenario's.
func merge(p, sc *Scenario) *Scenario {
	out := *sc
	out.Vars = Vars{}
	for _, v := range []Vars{p.Vars, sc.Vars} {
		for _, k := range v.Keys {
			out.Vars.set(k, v.Values[k])
		}
	}
	out.Harness.Libs = appendNew(p.Harness.Libs, sc.Harness.Libs)
	out.Harness.Exports = appendNew(p.Harness.Exports, sc.Harness.Exports)
	out.Templates = mergeMap(p.Templates, sc.Templates)
	out.Macros = mergeMap(p.Macros, sc.Macros)
	out.Clusters = mergeMap(p.Clusters, sc.Clusters)
	out.Setup = append(append([]Step{}, p.Setup...), sc.Setup...)
	out.Diagnostics = append(append([]Action{}, sc.Diagnostics...), p.Diagnostics...)
	out.Teardown = append(append([]Action{}, sc.Teardown...), p.Teardown...)
	return &out
}

func appendNew(a, b []string) []string {
	out := append([]string{}, a...)
	for _, s := range b {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func mergeMap[V any](a, b map[string]V) map[string]V {
	out := map[string]V{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// Validate checks what can be checked before anything runs: names, that
// every action has one kind, that templates and macros it names exist and
// that every regex compiles.
func (sc *Scenario) Validate() error {
	var errs []error
	if !nameRe.MatchString(sc.Name) {
		errs = append(errs, fmt.Errorf("name %q is not a lowercase dashed name", sc.Name))
	}
	if sc.Budget <= 0 {
		errs = append(errs, errors.New("budget is required: the whole run's bound, under CI's step timeout"))
	}
	if len(sc.Steps) == 0 {
		errs = append(errs, errors.New("steps is empty: a scenario proves at least one claim"))
	}
	for name, body := range sc.Macros {
		errs = append(errs, sc.validateActions("macro "+name, body)...)
	}
	seen := map[string]bool{}
	for phase, steps := range map[string][]Step{"setup": sc.Setup, "steps": sc.Steps, "cleanup": sc.Cleanup} {
		for i, st := range steps {
			where := fmt.Sprintf("%s[%d] %s", phase, i, st.Name)
			if !nameRe.MatchString(strings.ReplaceAll(st.Name, "_", "-")) {
				errs = append(errs, fmt.Errorf("%s: a step needs a name", where))
			}
			if seen[phase+"/"+st.Name] {
				errs = append(errs, fmt.Errorf("%s: two steps of %s are named %s", where, phase, st.Name))
			}
			seen[phase+"/"+st.Name] = true
			if len(st.Do) == 0 {
				errs = append(errs, fmt.Errorf("%s: do is empty", where))
			}
			errs = append(errs, sc.validateActions(where, st.Do)...)
		}
	}
	if err := sc.checkRefs(); err != nil {
		errs = append(errs, err)
	}
	errs = append(errs, sc.validateActions("diagnostics", sc.Diagnostics)...)
	errs = append(errs, sc.validateActions("teardown", sc.Teardown)...)
	return errors.Join(errs...)
}

func (sc *Scenario) validateActions(where string, actions []Action) []error {
	var errs []error
	for i, a := range actions {
		w := fmt.Sprintf("%s action %d (%s)", where, i, a.kind())
		if n := a.kinds(); n != 1 {
			errs = append(errs, fmt.Errorf("%s: an action has exactly one kind, this one has %d", w, n))
			continue
		}
		errs = append(errs, sc.validateAction(w, a)...)
	}
	return errs
}

func (sc *Scenario) validateAction(w string, a Action) []error {
	errs := sc.validateKind(w, a)
	if a.As != "" && !validIdentity(a.As) {
		errs = append(errs, fmt.Errorf("%s: as %q is hand, break-glass or person:USER[:GROUP]", w, a.As))
	}
	errs = append(errs, sc.validateCluster(w, a.Cluster)...)
	if a.Use != "" && (a.Expect != nil || a.Save != nil) {
		errs = append(errs, fmt.Errorf("%s: a use takes no expect or save (put them on the macro's actions)", w))
	}
	if len(a.Parallel) > 0 {
		errs = append(errs, sc.validateParallel(w, a)...)
	}
	errs = append(errs, validateExpect(w, a.Expect)...)
	return append(errs, validateSave(w, a.Save)...)
}

func validateSave(w string, sv *Save) []error {
	if sv == nil {
		return nil
	}
	var errs []error
	if !strings.Contains(sv.Regex, "${") {
		errs = append(errs, validateRegex(w, sv.Regex)...)
	}
	if !contains([]string{"", "stdout", "stderr", "combined"}, sv.From) {
		errs = append(errs, fmt.Errorf("%s: save from %q is stdout, stderr or combined", w, sv.From))
	}
	return errs
}

// validateCluster: a cluster the scenario names, or one a ${param} names
// (checked when it runs).
// A nil scenario (a typed step's own checks) knows no clusters: it skips this.
func (sc *Scenario) validateCluster(w, cluster string) []error {
	if sc == nil {
		return nil
	}
	if _, ok := sc.Clusters[cluster]; cluster == "" || ok || strings.Contains(cluster, "${") {
		return nil
	}
	return []error{fmt.Errorf("%s: no cluster %s", w, cluster)}
}

// validateKind checks the fields of the action's one kind.
func (sc *Scenario) validateKind(w string, a Action) []error {
	var errs []error
	tmpl := ""
	switch {
	case a.Apply != nil:
		tmpl = a.Apply.Template
		if (a.Apply.Manifest == "") == (tmpl == "") {
			errs = append(errs, fmt.Errorf("%s: apply takes a manifest or a template", w))
		}
	case a.Write != nil:
		tmpl = a.Write.Template
		if a.Write.Path == "" || (a.Write.Content == "") == (tmpl == "") {
			errs = append(errs, fmt.Errorf("%s: write takes a path and content or a template", w))
		}
	case a.Use != "":
		if _, ok := sc.Macros[a.Use]; !ok {
			errs = append(errs, fmt.Errorf("%s: no macro %s", w, a.Use))
		}
	case a.Wait != nil:
		errs = append(errs, sc.validateWait(w, a.Wait, false)...)
	case a.Always != nil:
		errs = append(errs, sc.validateWait(w, a.Always, true)...)
	case a.Check != nil:
		errs = append(errs, sc.validateCheck(w, *a.Check)...)
	case a.Typed != nil:
		errs = append(errs, validateTyped(w, a.Typed)...)
	}
	if tmpl != "" {
		if _, ok := sc.Templates[tmpl]; !ok {
			errs = append(errs, fmt.Errorf("%s: no template %s", w, tmpl))
		}
	}
	return errs
}

func (sc *Scenario) validateWait(w string, wt *Wait, always bool) []error {
	var errs []error
	switch {
	case always && wt.For == "":
		errs = append(errs, fmt.Errorf("%s: always needs for, how long the check keeps holding", w))
	case !always && wt.Timeout == "" && wt.Budget == nil:
		errs = append(errs, fmt.Errorf("%s: wait needs a timeout or a budget", w))
	}
	for _, f := range []struct{ name, v string }{{"timeout", wt.Timeout}, {"for", wt.For}, {"interval", wt.Interval}} {
		if _, err := parseSpan(f.name, f.v); err != nil && !strings.Contains(f.v, "${") {
			errs = append(errs, fmt.Errorf("%s: %w", w, err))
		}
	}
	return append(errs, sc.validateCheck(w, wt.Check)...)
}

// parseSpan reads a wait's timeout, for or interval: "" is 0, anything
// else a positive Go duration.
func parseSpan(field, v string) (time.Duration, error) {
	if v == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s %q is not a positive duration (90s, 5m)", field, v)
	}
	return d, nil
}

// parseStatus reads an http check's status: "" is 200, anything else an
// HTTP status code.
func parseStatus(v string) (int, error) {
	if v == "" {
		return http.StatusOK, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 100 || n > 599 {
		return 0, fmt.Errorf("status %q is not an HTTP status code", v)
	}
	return n, nil
}

// validateCheck is a typed step's check validated on its own.
func validateCheck(w string, c Check) []error { return (*Scenario)(nil).validateCheck(w, c) }

func (sc *Scenario) validateCheck(w string, c Check) []error {
	var errs []error
	if n := c.sources(); n != 1 {
		return []error{fmt.Errorf("%s: a check has exactly one source, this one has %d", w, n)}
	}
	for _, sub := range append(append([]Check{}, c.All...), c.Any...) {
		errs = append(errs, sc.validateCheck(w, sub)...)
	}
	if c.Not != nil {
		errs = append(errs, sc.validateCheck(w, *c.Not)...)
	}
	if c.Step != nil {
		errs = append(errs, validateTyped(w, c.Step.Typed)...)
	}
	if c.HTTP != nil && !strings.Contains(c.HTTP.Status, "${") {
		if _, err := parseStatus(c.HTTP.Status); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", w, err))
		}
	}
	errs = append(errs, sc.validateCluster(w, c.Cluster)...)
	if c.As != "" && !validIdentity(c.As) {
		errs = append(errs, fmt.Errorf("%s: as %q is hand, break-glass or person:USER[:GROUP]", w, c.As))
	}
	errs = append(errs, validateSave(w, c.Save)...)
	return append(errs, validateExpect(w, c.Expect)...)
}

func validateExpect(w string, e *Expect) []error {
	if e == nil {
		return nil
	}
	var errs []error
	if !validExit(e.Exit) && !strings.Contains(e.Exit, "${") {
		errs = append(errs, fmt.Errorf("%s: exit %q is success, failure, any or an exit code", w, e.Exit))
	}
	for _, m := range e.Matches {
		errs = append(errs, validateRegex(w, m)...)
	}
	for _, j := range e.JSON {
		for _, re := range append([]string{j.Matches}, j.Where...) {
			errs = append(errs, validateRegex(w, re)...)
		}
		if _, err := newJSONPath(j.Path); err != nil {
			errs = append(errs, fmt.Errorf("%s: json path %q: %w", w, j.Path, err))
		}
	}
	return errs
}

func validateRegex(w, re string) []error {
	if _, err := regexp.Compile(re); err != nil {
		return []error{fmt.Errorf("%s: %w", w, err)}
	}
	return nil
}

func validIdentity(as string) bool {
	if as == "hand" || as == "break-glass" {
		return true
	}
	user, _, _ := strings.Cut(strings.TrimPrefix(as, "person:"), ":")
	return strings.HasPrefix(as, "person:") && user != ""
}

func (a Action) kindList() []string {
	var k []string
	add := func(set bool, name string) {
		if set {
			k = append(k, name)
		}
	}
	add(a.Harness != "", "harness")
	add(len(a.Run) > 0, "run")
	add(len(a.Pacto) > 0, "pacto")
	add(a.Get != nil, "get")
	add(a.Apply != nil, "apply")
	add(a.Write != nil, "write")
	add(a.Artifact != nil, "artifact")
	add(a.Sign != nil, "sign")
	add(a.Deliver != nil, "deliver")
	add(a.Pod != nil, "pod")
	add(len(a.Kill) > 0, "kill")
	add(a.PortForward != nil, "portForward")
	add(a.Retired != nil, "retired")
	add(a.DeleteKept != nil, "deleteKept")
	add(a.Wait != nil, "wait")
	add(a.Always != nil, "always")
	add(a.Check != nil, "check")
	add(a.Use != "", "use")
	add(a.Pass != "", "pass")
	add(a.Stop != "", "stop")
	add(len(a.Parallel) > 0, "parallel")
	add(a.Typed != nil, a.TypedKind)
	return k
}

func (a Action) kinds() int { return len(a.kindList()) }

// kind names the action for failures: its one kind, or what was wrong.
func (a Action) kind() string {
	if k := a.kindList(); len(k) == 1 {
		return k[0]
	}
	return "invalid"
}

func (c Check) sources() int {
	n := 0
	for _, set := range []bool{len(c.Run) > 0, len(c.Pacto) > 0, c.Get != nil, c.Tags != "", c.Digest != "", c.File != "",
		c.Operations != nil, c.HTTP != nil, len(c.All) > 0, len(c.Any) > 0, c.Not != nil, c.Step != nil} {
		if set {
			n++
		}
	}
	return n
}

var (
	// refRe finds ${NAME}, ${NAME:-d}, ${fn:arg} and a bare $NAME; $$ is
	// skipped first, so a literal $ written $$ is never a reference.
	refRe      = regexp.MustCompile(`\$\$|\$\{([A-Za-z_][A-Za-z0-9_]*)(\}|:-|:)|\$([A-Za-z_][A-Za-z0-9_]*)`)
	paramRe    = regexp.MustCompile(`\$\{[^}]*\}`)
	builtinVar = []string{"WORK", "SCENARIO", "ROOT", "rc"}
)

// checkRefs: every ${NAME} outside harness lines names a var, an export, a
// macro parameter, a saved value or a builtin, or has a default. A save
// name built from parameters (C_${svc}_${ver}, ${var}) defines the names
// the use sites' with values give it (savedNames).
func (sc *Scenario) checkRefs() error {
	var tree any
	b, _ := json.Marshal(sc)
	_ = json.Unmarshal(b, &tree)
	w := &refWalker{defined: map[string]bool{}, with: map[string][]string{}, memo: map[string][]string{}, seen: map[string]bool{}}
	for _, n := range append(append(append([]string{}, sc.Vars.Keys...), sc.Harness.Exports...), builtinVar...) {
		w.defined[n] = true
	}
	w.walk(tree, "")
	for _, t := range w.saves {
		w.savedNames(t)
	}
	var missing []string
	for _, r := range w.refs {
		if !w.known(r) && !contains(missing, r) {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("undefined variables (no var, export, parameter or save names them): %s", strings.Join(missing, ", "))
	}
	return nil
}

// refWalker collects, over a scenario as JSON, the names it defines (with
// keys, save vars), the values each with key is given, the save names built
// from ${...} and the names it refers to.
type refWalker struct {
	defined  map[string]bool
	with     map[string][]string
	saves    []string
	memo     map[string][]string
	seen     map[string]bool
	patterns []*regexp.Regexp
	refs     []string
}

func (w *refWalker) walk(v any, key string) {
	switch t := v.(type) {
	case map[string]any:
		for k, sub := range t {
			if k == "Harness" {
				continue
			}
			if with, ok := sub.(map[string]any); ok && k == "With" {
				for p, val := range with {
					w.defined[p] = true
					w.with[p] = append(w.with[p], fmt.Sprint(val))
				}
			}
			w.walk(sub, k)
		}
	case []any:
		for _, sub := range t {
			w.walk(sub, key)
		}
	case string:
		w.str(t, key)
	}
}

func (w *refWalker) str(t, key string) {
	if key == "Var" {
		if strings.Contains(t, "${") {
			w.saves = append(w.saves, t)
		}
		w.defined[t] = true
	}
	for _, m := range refRe.FindAllStringSubmatch(t, -1) {
		switch {
		case m[2] == "}":
			w.refs = append(w.refs, m[1])
		case m[3] != "":
			w.refs = append(w.refs, m[3])
		}
	}
}

// maxNames bounds the names one save template expands to.
const maxNames = 4096

// wildcard stands, in an alternative, for a part no with value gives.
const wildcard = "\x00"

// savedNames defines what a save name built from ${...} can be: each
// parameter takes every value a with gives it (and those values are
// expanded the same way); what no with gives (a saved value, a var) is a
// wildcard. A name with no literal left matches everything, so it defines
// nothing: a typo next to it is still caught.
func (w *refWalker) savedNames(t string) {
	for _, alt := range w.alternatives(t) {
		switch {
		case strings.ReplaceAll(alt, wildcard, "") == "":
		case !strings.Contains(alt, wildcard):
			w.defined[alt] = true
		case !w.seen[alt]:
			w.seen[alt] = true
			parts := strings.Split(alt, wildcard)
			for i := range parts {
				parts[i] = regexp.QuoteMeta(parts[i])
			}
			w.patterns = append(w.patterns, regexp.MustCompile("^"+strings.Join(parts, ".+")+"$"))
		}
	}
}

// alternatives are what t can expand to: each ${p} every alternative of
// every value p is given, anything else a wildcard.
func (w *refWalker) alternatives(t string) []string {
	out := []string{""}
	last := 0
	for _, loc := range append(paramRe.FindAllStringIndex(t, -1), []int{len(t), len(t)}) {
		alts := []string{""}
		if loc[1] > loc[0] {
			alts = w.paramAlternatives(t[loc[0]+2 : loc[1]-1])
		}
		out = product(out, t[last:loc[0]], alts)
		last = loc[1]
	}
	return out
}

// paramAlternatives, once per parameter: a parameter passed on to itself
// (var: ${var}) adds nothing while its own alternatives are being read.
func (w *refWalker) paramAlternatives(name string) []string {
	if alts, ok := w.memo[name]; ok {
		return alts
	}
	vals, ok := w.with[name]
	if !ok {
		return []string{wildcard}
	}
	w.memo[name] = nil
	seen := map[string]bool{}
	var alts []string
	for _, v := range vals {
		for _, a := range w.alternatives(v) {
			if !seen[a] && len(alts) < maxNames {
				seen[a] = true
				alts = append(alts, a)
			}
		}
	}
	w.memo[name] = alts
	return alts
}

// product appends lit and then each of alts to each prefix, at most
// maxNames of them (past that, one wildcard stands for the rest).
func product(prefixes []string, lit string, alts []string) []string {
	var out []string
	for _, p := range prefixes {
		for _, a := range alts {
			if len(out) == maxNames {
				return append(out[:maxNames-1], wildcard)
			}
			out = append(out, p+lit+a)
		}
	}
	return out
}

func (w *refWalker) known(name string) bool {
	known := w.defined[name]
	for _, p := range w.patterns {
		known = known || p.MatchString(name)
	}
	return known
}

// validateTyped runs a registered step's own checks, if it has any.
func validateTyped(w string, t Typed) []error {
	v, ok := t.(stepValidator)
	if !ok {
		return nil
	}
	var errs []error
	for _, err := range v.Validate() {
		errs = append(errs, fmt.Errorf("%s: %w", w, err))
	}
	return errs
}
