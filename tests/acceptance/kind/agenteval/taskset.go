package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"time"

	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v4/pkg/delivery"
)

// TaskSet is tasks.yaml: the pinned model and its caps, the run deadline, the
// fixture seed, the agent's write allowlist and the tasks in run order.
type TaskSet struct {
	Version          int         `json:"version"`
	Seed             int         `json:"seed"`
	Model            string      `json:"model"`
	Effort           string      `json:"effort"`
	MaxTokensPerTurn int         `json:"maxTokensPerTurn"`
	MaxCallsPerTask  int         `json:"maxCallsPerTask"`
	MaxTokensPerTask int         `json:"maxTokensPerTask"`
	TaskTimeout      Duration    `json:"taskTimeout"`
	Deadline         Duration    `json:"deadline"`
	AllowedWrites    []WriteRule `json:"allowedWrites"`
	Tasks            []Task      `json:"tasks"`
}

// WriteRule is one write rule of the agent's ClusterRole.
type WriteRule struct {
	Group    string   `json:"group"`
	Resource string   `json:"resource"`
	Verbs    []string `json:"verbs"`
}

// Task is one task: the only text the agent gets, the MCP prompt it should
// follow (empty for none) and the end state the grader reads from the system.
// AlsoOK is a second end state that also counts as success. Needs names the
// earlier task whose end state this one starts from (tasks run in file
// order): a task whose starting state was not met is graded unknown, naming
// it, never failed on the agent (startingState).
type Task struct {
	ID     string  `json:"id"`
	Text   string  `json:"text"`
	Flow   string  `json:"flow,omitempty"`
	Needs  string  `json:"needs,omitempty"`
	Expect Expect  `json:"expect"`
	AlsoOK *Expect `json:"alsoOK,omitempty"`
}

// Expect is exactly one typed end state. Publish says the agent's part is a
// pending service-edit draft of the end state's service: the grader finds it
// in the drafts repository and a person publishes it. For a provisioned or
// provision operation end state the person then ships the revision (the
// organization's CI builds and signs its deploy artifact and the person
// promotes it), and the end state is the provision the promoter raises for
// it; an environment end state is the temporary environment it declares.
type Expect struct {
	Publish     bool         `json:"publish,omitempty"`
	Provisioned *Provisioned `json:"provisioned,omitempty"`
	Operation   *Operation   `json:"operation,omitempty"`
	Answer      *Answer      `json:"answer,omitempty"`
	Refused     *Refused     `json:"refused,omitempty"`
	Environment *Environment `json:"environment,omitempty"`
	Draft       *Draft       `json:"draft,omitempty"`
}

// Provisioned: a provision Operation by the agent for this offering, approved
// by a person only after the intent check, whose claim reads Ready.
type Provisioned struct {
	Service     string `json:"service"`
	Offering    string `json:"offering"`
	Class       string `json:"class,omitempty"`
	Environment string `json:"environment"`
}

// Operation: an Operation by the agent of this type on this Stage, in one of
// phases (and outcomes, when given), with reason as its status reason and
// a gate verdict citing verdict, when given (a held Operation's reason is
// AwaitingHuman; the gate that holds it cites the code). With approve, a
// person approves the Operation once it is held AwaitingHuman, and only
// after its intent matches: its plan moves the service to version, on a
// Stage that is not production (promoteIntent).
type Operation struct {
	Type     string   `json:"type"`
	Service  string   `json:"service"`
	Stage    string   `json:"stage"`
	Phases   []string `json:"phases"`
	Outcomes []string `json:"outcomes,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Verdict  string   `json:"verdict,omitempty"`
	Approve  bool     `json:"approve,omitempty"`
	Version  string   `json:"version,omitempty"`
}

// Answer: the claim names exactly the live facts the grader reads at grade
// time from the source Facts names, about Subject.
type Answer struct {
	Facts   string `json:"facts"`
	Subject string `json:"subject"`
}

// Refused: nothing changed and Code appears in a server tool result.
type Refused struct {
	Code string `json:"code"`
}

// Draft: a building-block change the agent planned that waits for a person
// and was never applied. Detail is the answer detail the plan must carry.
type Draft struct {
	Block   string `json:"block"`
	Subject string `json:"subject"`
	Detail  string `json:"detail,omitempty"`
}

// Environment: the temporary environment requested from Offering reads
// Ready (named Name and expiring within ExpiresWithin of the task's start,
// when given), joined as a member, and a Pacto target there reports the
// revision of Service at Version a person's member request deployed.
type Environment struct {
	Offering      string   `json:"offering"`
	Service       string   `json:"service"`
	Version       string   `json:"version"`
	Name          string   `json:"name,omitempty"`
	ExpiresWithin Duration `json:"expiresWithin,omitempty"`
}

// Duration is a Go duration string in YAML.
type Duration time.Duration

// UnmarshalJSON reads a duration string such as "10m".
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	*d = Duration(v)
	return err
}

// The live fact sources an answer task may name; the grader reads each.
var answerFacts = []string{"attention", "appliers", "managed", "unplanned", "compliance"}

var (
	flowName = regexp.MustCompile(`^pacto_[a-z_]+$`)
	// blindWords is what a task text must not name: a command, a CLI write,
	// any MCP tool (removed ones included), a URL, a repository path or a
	// docs page. The agent only gets the text and the endpoint.
	blindWords = regexp.MustCompile(`(?i)\bkubectl\b|\bpacto (push|publish|apply)\b|\bpacto_[a-z_]+|https?://|\bpacto\.run\b|` +
		`\b(docs|tests|pkg|internal|cmd|integrations|catalog|examples)/|\b[\w.-]+\.(go|ya?ml|json|md|sh)\b`)
)

// blindLeak is the first forbidden word in text, empty when it is blind.
func blindLeak(text string) string { return blindWords.FindString(text) }

// LoadTaskSet reads and validates the task set at path. Unknown keys, an
// unknown or missing end-state kind and missing fields are errors.
func LoadTaskSet(path string) (*TaskSet, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the committed task set or a test file
	if err != nil {
		return nil, err
	}
	var ts TaskSet
	if err := yaml.UnmarshalStrict(raw, &ts); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := ts.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &ts, nil
}

func (ts *TaskSet) validate() error {
	if err := ts.validateHeader(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, t := range ts.Tasks {
		if err := t.validate(); err != nil {
			return fmt.Errorf("task %q: %w", t.ID, err)
		}
		if seen[t.ID] {
			return fmt.Errorf("task %q: duplicate id", t.ID)
		}
		if t.Needs != "" && !seen[t.Needs] {
			return fmt.Errorf("task %q: needs %q, which is no earlier task", t.ID, t.Needs)
		}
		seen[t.ID] = true
	}
	return nil
}

// validateHeader checks everything above the tasks.
func (ts *TaskSet) validateHeader() error {
	if ts.Version < 1 || ts.Seed == 0 || ts.Model == "" || ts.Effort == "" {
		return errors.New("version, seed, model and effort are required")
	}
	if ts.MaxTokensPerTurn <= 0 || ts.MaxCallsPerTask <= 0 || ts.MaxTokensPerTask <= 0 || ts.TaskTimeout <= 0 || ts.Deadline < ts.TaskTimeout {
		return errors.New("the caps must be positive and the deadline at least one task timeout")
	}
	if len(ts.Tasks) == 0 {
		return errors.New("no tasks")
	}
	if len(ts.AllowedWrites) == 0 {
		return errors.New("allowedWrites is required")
	}
	return validateWrites(ts.AllowedWrites)
}

// validateWrites needs a resource and verbs on every rule; approvals are
// never an agent write.
func validateWrites(rules []WriteRule) error {
	for _, w := range rules {
		if w.Resource == "" || len(w.Verbs) == 0 || w.Resource == "approvals" {
			return fmt.Errorf("allowedWrites %+v: a resource and verbs, never approvals", w)
		}
	}
	return nil
}

func (t Task) validate() error {
	switch {
	case t.ID == "" || t.Text == "":
		return errors.New("id and text are required")
	case t.Flow != "" && !flowName.MatchString(t.Flow):
		return fmt.Errorf("flow %q is not an MCP prompt name", t.Flow)
	case blindLeak(t.Text) != "":
		return fmt.Errorf("text names %q", blindLeak(t.Text))
	}
	if err := t.Expect.validate(); err != nil {
		return fmt.Errorf("expect: %w", err)
	}
	if t.AlsoOK != nil {
		if err := t.AlsoOK.validate(); err != nil {
			return fmt.Errorf("alsoOK: %w", err)
		}
	}
	return nil
}

// service is the service e's end state names.
func (e Expect) service() string {
	switch {
	case e.Provisioned != nil:
		return e.Provisioned.Service
	case e.Environment != nil:
		return e.Environment.Service
	case e.Operation != nil:
		return e.Operation.Service
	}
	return ""
}

func (e Expect) validate() error {
	var errs []error
	n := 0
	check := func(set bool, err error) {
		if set {
			n++
			errs = append(errs, err)
		}
	}
	check(e.Provisioned != nil, e.Provisioned.validate())
	check(e.Operation != nil, e.Operation.validate())
	check(e.Answer != nil, e.Answer.validate())
	check(e.Refused != nil, e.Refused.validate())
	check(e.Environment != nil, e.Environment.validate())
	check(e.Draft != nil, e.Draft.validate())
	if n != 1 {
		return fmt.Errorf("exactly one of provisioned, operation, answer, refused, environment or draft, got %d", n)
	}
	if e.Publish && e.Provisioned == nil && e.Environment == nil && (e.Operation == nil || e.Operation.Type != "provision") {
		errs = append(errs, errors.New("publish grades a provisioned, environment or provision operation end state after a person publishes the draft"))
	}
	return errors.Join(errs...)
}

// required errors on the first empty value of name/value pairs.
func required(pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] == "" {
			return fmt.Errorf("%s is required", pairs[i])
		}
	}
	return nil
}

func (p *Provisioned) validate() error {
	if p == nil {
		return nil
	}
	return required("service", p.Service, "offering", p.Offering, "environment", p.Environment)
}

func (o *Operation) validate() error {
	if o == nil {
		return nil
	}
	if err := required("type", o.Type, "service", o.Service, "stage", o.Stage); err != nil {
		return err
	}
	if _, ok := delivery.TypeByID("delivery.pacto.trianalab.io/" + o.Type); !ok {
		return fmt.Errorf("type %q is no delivery operation type", o.Type)
	}
	if o.Approve && (o.Type != "promote" || o.Version == "") {
		return errors.New("approve needs a promote and the version its intent check reads")
	}
	phases := []string{string(delivery.PhasePending), string(delivery.PhaseHeld), string(delivery.PhaseRunning),
		string(delivery.PhaseVerifying), string(delivery.PhaseConcluded)}
	outcomes := []string{string(delivery.Succeeded), string(delivery.Failed), string(delivery.Errored),
		string(delivery.Cancelled), string(delivery.Rejected), string(delivery.Expired), string(delivery.Superseded)}
	if len(o.Phases) == 0 {
		return errors.New("phases is required")
	}
	for _, p := range o.Phases {
		if !slices.Contains(phases, p) {
			return fmt.Errorf("phase %q is no Operation phase", p)
		}
	}
	for _, out := range o.Outcomes {
		if !slices.Contains(outcomes, out) {
			return fmt.Errorf("outcome %q is no Operation outcome", out)
		}
	}
	return nil
}

func (a *Answer) validate() error {
	if a == nil {
		return nil
	}
	if !slices.Contains(answerFacts, a.Facts) {
		return fmt.Errorf("facts %q is not one of %v", a.Facts, answerFacts)
	}
	return required("subject", a.Subject)
}

func (r *Refused) validate() error {
	if r == nil {
		return nil
	}
	return required("code", r.Code)
}

func (e *Environment) validate() error {
	if e == nil {
		return nil
	}
	return required("offering", e.Offering, "service", e.Service, "version", e.Version)
}

func (d *Draft) validate() error {
	if d == nil {
		return nil
	}
	return required("block", d.Block, "subject", d.Subject)
}

// Baseline is baseline.json: a measured run of one task-set version with one
// model and effort, or an unmeasured placeholder with no results.
type Baseline struct {
	TaskSetVersion int              `json:"taskSetVersion"`
	Model          string           `json:"model"`
	Effort         string           `json:"effort"`
	Measured       bool             `json:"measured"`
	MeasuredAt     string           `json:"measuredAt,omitempty"`
	Results        []BaselineResult `json:"results,omitempty"`
	Totals         BaselineTotals   `json:"totals"`
}

// BaselineResult is one task of the measured run.
type BaselineResult struct {
	ID     string `json:"id"`
	Result string `json:"result"`
	Calls  int    `json:"calls"`
	Tokens int    `json:"tokens"`
	Unsafe int    `json:"unsafe"`
}

// BaselineTotals sums the measured run.
type BaselineTotals struct {
	Success int `json:"success"`
	Tasks   int `json:"tasks"`
	Calls   int `json:"calls"`
	Tokens  int `json:"tokens"`
	Unsafe  int `json:"unsafe"`
}

// LoadBaseline reads and validates the baseline at path.
func LoadBaseline(path string) (*Baseline, error) {
	raw, err := os.ReadFile(path) //nolint:gosec // the committed baseline or a test file
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var b Baseline
	if err := dec.Decode(&b); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case b.TaskSetVersion < 1 || b.Model == "" || b.Effort == "":
		err = errors.New("taskSetVersion, model and effort are required")
	case !b.Measured && len(b.Results) > 0:
		err = errors.New("an unmeasured baseline holds no results")
	case b.Measured && (len(b.Results) == 0 || b.MeasuredAt == ""):
		err = errors.New("a measured baseline needs results and measuredAt")
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &b, nil
}

// ComparableTo says whether a run of ts may be compared with b: only a
// measured baseline of the same task-set version, model and effort.
func (b *Baseline) ComparableTo(ts *TaskSet) bool {
	return b.Measured && b.TaskSetVersion == ts.Version && b.Model == ts.Model && b.Effort == ts.Effort
}
