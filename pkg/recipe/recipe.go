// Package recipe turns a block's setup steps for one target into an ordered
// plan a person reviews, and runs it only once they confirm. It holds no
// provider code: every command comes from the signed block's setup file.
//
// The setup file is a numbered list whose items each hold at most one
// fenced bash block, plus an optional "## Risks" section. A fence tagged
// "bash no-run" is a manual step: shown, never run. Any other fence, or a
// second fence, in an item is ArgumentInvalid. Any other heading ends the list, so
// the "## Check the setup" commands are never steps. In a command, ${NAME}
// is an input from the block's configuration schema; a recipe uses $NAME
// for its own shell variables.
package recipe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
)

// Step is one numbered item of a setup file: the list item text and the
// fence body with the inputs filled in. A NoRun step is shown, never run.
type Step struct {
	N       int    `json:"n"`
	Title   string `json:"title"`
	Command string `json:"command"`
	NoRun   bool   `json:"noRun,omitempty"`
}

// Plan is what a person reviews before a recipe runs. Inputs holds a
// secret as "<from env NAME>", never its value.
type Plan struct {
	Block     string            `json:"block"`
	Digest    string            `json:"digest"`
	Provider  string            `json:"provider"`
	Inputs    map[string]string `json:"inputs"`
	Steps     []Step            `json:"steps"`
	Estimate  *block.Estimate   `json:"estimate,omitempty"` // what the target costs a month, nil when the caller priced nothing
	Risks     []string          `json:"risks,omitempty"`
	Readiness []string          `json:"readiness,omitempty"`
}

var (
	itemRE  = regexp.MustCompile(`^\d+\.\s+(.*)$`)
	fenceRE = regexp.MustCompile("^(\\s*)```(.*)$")
	varRE   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	// ponytail: a filled-in value is limited to characters with no shell
	// meaning, so an input never injects a command; quote per use if a
	// recipe ever needs more.
	safeRE = regexp.MustCompile(`^[A-Za-z0-9 ._,/:@=+%-]*$`)
)

// Parse reads doc's steps into a plan, filling each ${NAME} from inputs or
// the schema's default. A ${NAME} with neither, an input the schema does
// not name, a value with shell syntax and a secret passed by value (a
// secret comes from the environment) are ArgumentInvalid. A secret stays
// ${NAME}: Parse never reads the environment, so a planner that holds no
// secrets can still plan, and Run checks each one is set.
func Parse(doc block.SetupDoc, schema []byte, inputs map[string]string) (Plan, error) {
	props, err := properties(schema)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Provider: doc.Provider, Inputs: map[string]string{}, Readiness: slices.Clone(doc.Readiness)}
	secret := map[string]bool{}
	for name, node := range props {
		switch {
		case schemax.SecretNode(node):
			secret[name] = true
		case node["default"] != nil:
			p.Inputs[name] = fmt.Sprint(node["default"])
		}
	}
	for name, v := range inputs {
		switch {
		case props[name] == nil:
			return Plan{}, invalid(name, "the recipe has no input "+name)
		case secret[name]:
			return Plan{}, invalid(name, "The input "+name+" is a secret: set it in the environment, never as an input")
		case !safeRE.MatchString(v):
			return Plan{}, invalid(name, "the value of "+name+" holds a character with a shell meaning")
		}
		p.Inputs[name] = v
	}
	if p.Steps, p.Risks, err = scan(doc.Steps); err != nil {
		return Plan{}, err
	}
	for i := range p.Steps {
		if p.Steps[i].Command, err = fill(p.Steps[i].Command, p.Inputs, secret); err != nil {
			return Plan{}, err
		}
	}
	for name := range secret {
		p.Inputs[name] = fromEnv + name + ">"
	}
	return p, nil
}

// Risks is the "## Risks" lines of doc's setup file, read with no input,
// so a target's risks show before a person picks it.
func Risks(doc block.SetupDoc) ([]string, error) {
	_, risks, err := scan(doc.Steps)
	return risks, err
}

// fromEnv opens a secret's Inputs value, "<from env NAME>".
const fromEnv = "<from env "

func invalid(path, msg string) error { return refusal.New(refusal.ArgumentInvalid, path, msg) }

// properties is the top-level properties of a JSON Schema; none for an
// empty schema.
func properties(schema []byte) (map[string]map[string]any, error) {
	var s struct {
		Properties map[string]map[string]any `json:"properties"`
	}
	if len(schema) > 0 {
		if err := json.Unmarshal(schema, &s); err != nil {
			return nil, refusal.New(refusal.ContractInvalid, "configuration", "the recipe's input schema is not JSON: "+err.Error())
		}
	}
	return s.Properties, nil
}

// fill replaces each ${NAME} in cmd with its input. A secret stays a
// ${NAME} the shell reads from the environment at run time.
func fill(cmd string, inputs map[string]string, secret map[string]bool) (string, error) {
	var err error
	out := varRE.ReplaceAllStringFunc(cmd, func(m string) string {
		name := varRE.FindStringSubmatch(m)[1]
		if secret[name] {
			return m
		}
		v, ok := inputs[name]
		if !ok && err == nil {
			err = invalid(name, "the recipe needs input "+name+" and it has no default: pass --input "+name+"=<value>")
		}
		return v
	})
	return out, err
}

// scan splits a setup file into its numbered steps and its Risks lines.
func scan(md string) ([]Step, []string, error) {
	var sc scanner
	for line := range strings.SplitSeq(md, "\n") {
		sc.line(line)
	}
	if sc.err != nil {
		return nil, nil, sc.err
	}
	// A list item with no fence is a manual step.
	for i := range sc.steps {
		sc.steps[i].NoRun = sc.steps[i].NoRun || sc.steps[i].Command == ""
	}
	return sc.steps, sc.risks, nil
}

// scanner is the state of scan between two lines.
type scanner struct {
	steps                    []Step
	risks                    []string
	inList, inRisks, inFence bool
	fenced                   bool // the current step already has its fence
	indent                   string
	body                     []string
	err                      error
}

// last is the step a fence or a continuation line belongs to, nil outside
// the list.
func (sc *scanner) last() *Step {
	if !sc.inList || len(sc.steps) == 0 {
		return nil
	}
	return &sc.steps[len(sc.steps)-1]
}

func (sc *scanner) line(line string) {
	if sc.inFence {
		sc.inside(line)
		return
	}
	t := strings.TrimSpace(line)
	if m := fenceRE.FindStringSubmatch(line); m != nil {
		sc.inFence, sc.indent, sc.body = true, m[1], nil
		if s := sc.last(); s != nil {
			tag := strings.TrimSpace(m[2])
			switch {
			case tag != "bash" && tag != "bash no-run":
				sc.fail(s, fmt.Sprintf("step %d has a %q fence: a step runs only a bash fence, or shows a bash no-run one", s.N, tag))
			case sc.fenced:
				sc.fail(s, fmt.Sprintf("step %d has a second fence: a step holds one bash fence", s.N))
			}
			sc.fenced = true
			s.NoRun = tag == "bash no-run"
		}
		return
	}
	switch m := itemRE.FindStringSubmatch(line); {
	case strings.HasPrefix(line, "#"):
		sc.inList = false
		sc.inRisks = strings.TrimSpace(strings.TrimLeft(line, "#")) == "Risks"
	case sc.inRisks:
		if t != "" {
			sc.risks = append(sc.risks, t)
		}
	case m != nil:
		sc.inList, sc.fenced = true, false
		sc.steps = append(sc.steps, Step{N: len(sc.steps) + 1, Title: m[1]})
	case t != "":
		if s := sc.last(); s != nil && s.Command == "" {
			s.Title += " " + t
		}
	}
}

// fail keeps the first refusal of the setup file.
func (sc *scanner) fail(s *Step, msg string) {
	if sc.err == nil {
		sc.err = invalid(fmt.Sprintf("steps[%d]", s.N), msg)
	}
}

// inside takes one line inside a fence: the body, or the closing fence that
// hands the body to the current step.
func (sc *scanner) inside(line string) {
	if strings.TrimSpace(line) != "```" {
		sc.body = append(sc.body, strings.TrimPrefix(line, sc.indent))
		return
	}
	sc.inFence = false
	if s := sc.last(); s != nil {
		s.Command = strings.Join(sc.body, "\n")
	}
}

// Render writes the text a person reviews before confirming.
func (p Plan) Render(w io.Writer) {
	pf := printer(w)
	pf("Recipe %s for %s\n", p.Block, p.Provider)
	if p.Digest != "" {
		pf("Digest: %s\n", p.Digest)
	}
	if len(p.Inputs) > 0 {
		pf("\nInputs:\n")
		names := make([]string, 0, len(p.Inputs))
		for n := range p.Inputs {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			pf("  %s = %s\n", n, p.Inputs[n])
		}
	}
	pf("\nSteps:\n")
	for _, s := range p.Steps {
		note := ""
		if s.NoRun {
			note = " (manual: you do this one, Pacto never runs it)"
		}
		pf("  %d. %s%s\n", s.N, s.Title, note)
		for l := range strings.SplitSeq(s.Command, "\n") {
			if l != "" {
				pf("       %s\n", l)
			}
		}
	}
	if e := p.Estimate; e != nil {
		pf("\n")
		RenderEstimate(w, "", *e)
	}
	for _, sec := range []struct {
		title string
		lines []string
	}{{"Risks", p.Risks}, {"Readiness claims checked once done", p.Readiness}} {
		if len(sec.lines) > 0 {
			pf("\n%s:\n", sec.title)
		}
		for _, l := range sec.lines {
			pf("  %s\n", l)
		}
	}
}

// RenderEstimate writes e as a person reads it, each line after indent:
// the known monthly total, each allowance's share and every unknown cost.
func RenderEstimate(w io.Writer, indent string, e block.Estimate) {
	pf := printer(w)
	pf("%sEstimate: %s %s a month\n", indent, num(e.Monthly), e.Currency)
	for _, a := range e.Allowances {
		pf("%s  %s %s: %s of %s a month (%s, checked %s)\n", indent, a.Provider, a.Metric, num(a.Used), num(a.Limit), a.Source, a.Checked)
	}
	for _, u := range e.Unknown {
		pf("%s  unknown cost: %s\n", indent, u)
	}
}

func num(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// printer writes formatted text to w. A failed write to the person's
// terminal has no one left to tell, so it is dropped.
func printer(w io.Writer) func(format string, a ...any) {
	return func(format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
}

// Runner runs a plan's commands through Exec, one shell script per step,
// and reports progress on Out.
type Runner struct {
	Exec func(ctx context.Context, shell string) error
	Out  io.Writer
}

// Run runs the steps from from (1-based) to the last, in order, skipping
// manual ones. It stops at the first failure and returns the steps done,
// with an error naming the --from that resumes; done is len(p.Steps) when
// every step ran.
func (r Runner) Run(ctx context.Context, p Plan, from int) (done int, err error) {
	if from < 1 || from > len(p.Steps) {
		return 0, invalid("from", fmt.Sprintf("The flag --from %d is outside steps 1 to %d", from, len(p.Steps)))
	}
	out := r.Out
	if out == nil {
		out = io.Discard
	}
	// Every secret is checked before the first step, so nothing is created
	// when one is missing.
	for _, name := range slices.Sorted(maps.Keys(p.Inputs)) {
		if env, ok := strings.CutPrefix(p.Inputs[name], fromEnv); ok && os.Getenv(strings.TrimSuffix(env, ">")) == "" {
			return 0, invalid(name, "secret "+name+" is not set in the environment: set it and run again")
		}
	}
	pf := printer(out)
	for _, s := range p.Steps[from-1:] {
		if s.NoRun {
			pf("==> %d. %s (manual: do it yourself before the next step)\n", s.N, s.Title)
			continue
		}
		pf("==> %d. %s\n", s.N, s.Title)
		if err := r.Exec(ctx, s.Command); err != nil {
			msg := fmt.Sprintf("step %d (%s) failed: %v. Nothing after it ran", s.N, s.Title, err)
			if s.N > 1 {
				msg += fmt.Sprintf("; steps 1 to %d are done", s.N-1)
			}
			return s.N - 1, fmt.Errorf("%s. Fix the cause and resume with --from %d", msg, s.N)
		}
	}
	return len(p.Steps), nil
}
