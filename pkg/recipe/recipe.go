// Package recipe turns a block's setup steps for one target into an ordered
// plan a person reviews, and runs it only once they confirm. It holds no
// provider code: every command comes from the signed block's setup file.
//
// The setup file is a numbered list whose items each hold at most one
// fenced bash block, plus optional "## Creates" and "## Risks" sections:
// what the steps create, as a short list the plan shows before the steps,
// and what can go wrong. A fence tagged
// "bash no-run" is a manual step: shown, never run. A fence tagged
// "when=NAME" (or "when=!NAME") is a step that runs only when the input NAME
// is set (or unset): the plan leaves it out otherwise, keeps every step's
// number in the file and asks only for the inputs and secrets the kept steps
// read. Any other fence, or a second fence, in an item is ArgumentInvalid. Any other heading ends the list, so
// the "## Check the setup" commands are never steps: the plan shows them as
// what to run once it is done. In a command, ${NAME}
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
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// Step is one numbered item of a setup file: the list item text and the
// fence body with the inputs filled in. A NoRun step is shown, never run.
type Step struct {
	N       int    `json:"n"`
	Title   string `json:"title"`
	Command string `json:"command"`
	NoRun   bool   `json:"noRun,omitempty"`
	When    string `json:"when,omitempty"` // the input the step needs set (NAME) or unset (!NAME)
}

// Plan is what a person reviews before a recipe runs. Inputs holds a
// secret as "<from env NAME>", never its value.
type Plan struct {
	Block     string            `json:"block"`
	Digest    string            `json:"digest"`
	Provider  string            `json:"provider"`
	Inputs    map[string]string `json:"inputs"`
	Steps     []Step            `json:"steps"`
	Dropped   []Step            `json:"dropped,omitempty"`  // the steps whose input condition is false: number, title and condition only
	Estimate  *block.Estimate   `json:"estimate,omitempty"` // what the target costs a month, nil when the caller priced nothing
	Creates   []string          `json:"creates,omitempty"`  // the "## Creates" lines: what the steps create, shown before them
	Risks     []string          `json:"risks,omitempty"`
	Readiness []string          `json:"readiness,omitempty"`
	Check     string            `json:"check,omitempty"` // the "## Check the setup" commands, inputs filled in: what a person runs once every step is done
}

var (
	itemRE  = regexp.MustCompile(`^\d+\.\s+(.*)$`)
	fenceRE = regexp.MustCompile("^(\\s*)```(.*)$")
	varRE   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	whenRE  = regexp.MustCompile(`^when=(!?)([A-Za-z_][A-Za-z0-9_]*)$`)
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
	defaults, secret := split(props)
	p := Plan{Provider: doc.Provider, Inputs: defaults, Readiness: slices.Clone(doc.Readiness)}
	for name, v := range inputs {
		if err := checkInput(props[name], secret[name], name, v); err != nil {
			return Plan{}, err
		}
		p.Inputs[name] = v
	}
	sc, err := scan(doc.Steps)
	if err != nil {
		return Plan{}, err
	}
	p.Risks, p.Creates = sc.risks, sc.creates
	steps := sc.steps
	if p.Check, err = fill(sc.check, p.Inputs, secret); err != nil {
		return Plan{}, err
	}
	for _, s := range steps {
		name := strings.TrimPrefix(s.When, "!")
		switch {
		case s.When == "":
		case props[name] == nil || secret[name]:
			return Plan{}, invalid(fmt.Sprintf("steps[%d]", s.N), fmt.Sprintf("step %d is kept when=%s, and %s is no input of the recipe: a condition names an input, never a secret", s.N, s.When, name))
		case !kept(s, p.Inputs):
			p.Dropped = append(p.Dropped, Step{N: s.N, Title: s.Title, When: s.When})
			continue
		}
		if s.Command, err = fill(s.Command, p.Inputs, secret); err != nil {
			return Plan{}, err
		}
		// Only the secrets a kept step reads are asked for.
		for _, m := range varRE.FindAllStringSubmatch(s.Command, -1) {
			if secret[m[1]] {
				p.Inputs[m[1]] = fromEnv + m[1] + ">"
			}
		}
		p.Steps = append(p.Steps, s)
	}
	return p, nil
}

// checkInput refuses an input the schema does not name (node nil), a
// secret passed by value, a value with shell syntax and a value the
// schema does not accept.
func checkInput(node map[string]any, secret bool, name, v string) error {
	switch {
	case node == nil:
		return invalid(name, "the recipe has no input "+name)
	case secret:
		return invalid(name, "The input "+name+" is a secret: set it in the environment, never as an input")
	case !safeRE.MatchString(v):
		return invalid(name, "the value of "+name+" holds a character with a shell meaning")
	case !validation.ValueAccepted(node, typed(node, v)):
		return invalid(name, fmt.Sprintf("The recipe takes no %s=%s. %v", name, v, node["description"]))
	}
	return nil
}

// SchemaFile is the file of a recipe block that names its inputs.
const SchemaFile = "configuration/extensions.schema.json"

// Needs is what a plan of doc with no input asks for, in the order the steps
// read them: each input a kept step reads that has no default, then each
// secret a kept step reads, as "<from env NAME>". An input only a condition
// reads (domain in when=domain) is no need, so a door shows what is
// optional by leaving it out. The conditions are those Parse applies.
func Needs(doc block.SetupDoc, schema []byte) ([]string, error) {
	props, err := properties(schema)
	if err != nil {
		return nil, err
	}
	sc, err := scan(doc.Steps)
	if err != nil {
		return nil, err
	}
	steps := sc.steps
	defaults, _ := split(props)
	var inputs, secrets []string
	for _, s := range steps {
		if !kept(s, defaults) {
			continue
		}
		for _, m := range varRE.FindAllStringSubmatch(s.Command, -1) {
			node := props[m[1]]
			switch {
			case node == nil:
			case schemax.SecretNode(node):
				if n := fromEnv + m[1] + ">"; !slices.Contains(secrets, n) {
					secrets = append(secrets, n)
				}
			case node["default"] == nil && !slices.Contains(inputs, m[1]):
				inputs = append(inputs, m[1])
			}
		}
	}
	return append(inputs, secrets...), nil
}

// split is a schema's inputs as a plan starts them: each non-secret
// input's default, and the set of secret inputs.
func split(props map[string]map[string]any) (map[string]string, map[string]bool) {
	defaults, secret := map[string]string{}, map[string]bool{}
	for name, node := range props {
		switch {
		case schemax.SecretNode(node):
			secret[name] = true
		case node["default"] != nil:
			defaults[name] = fmt.Sprint(node["default"])
		}
	}
	return defaults, secret
}

// kept is the one step-keep rule Parse and Needs share: a step with no
// condition runs, when=NAME runs when NAME is set and when=!NAME when it
// is not.
func kept(s Step, inputs map[string]string) bool {
	name, neg := strings.CutPrefix(s.When, "!")
	return s.When == "" || (inputs[name] != "") != neg
}

// Risks is the "## Risks" lines of doc's setup file, read with no input,
// so a target's risks show before a person picks it.
func Risks(doc block.SetupDoc) ([]string, error) {
	sc, err := scan(doc.Steps)
	return sc.risks, err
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

// scan splits a setup file into its numbered steps, its Risks lines and its
// Check the setup commands.
func scan(md string) (scanner, error) {
	var sc scanner
	for line := range strings.SplitSeq(md, "\n") {
		sc.line(line)
	}
	if sc.err != nil {
		return scanner{}, sc.err
	}
	// A list item with no fence is a manual step.
	for i := range sc.steps {
		sc.steps[i].NoRun = sc.steps[i].NoRun || sc.steps[i].Command == ""
	}
	return sc, nil
}

// scanner is the state of scan between two lines.
type scanner struct {
	steps                    []Step
	risks, creates           []string
	check                    string // the first fence under "## Check the setup"
	inList, inRisks, inFence bool
	inCreates                bool
	inCheck                  bool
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
			noRun, when, ok := fenceTag(tag)
			switch {
			case !ok:
				sc.fail(s, fmt.Sprintf("step %d has a %q fence: a step runs only a bash fence, or shows a bash no-run one, either tagged when=NAME or when=!NAME at most once", s.N, tag))
			case sc.fenced:
				sc.fail(s, fmt.Sprintf("step %d has a second fence: a step holds one bash fence", s.N))
			}
			sc.fenced = true
			s.NoRun, s.When = noRun, when
		}
		return
	}
	switch m := itemRE.FindStringSubmatch(line); {
	case strings.HasPrefix(line, "#"):
		sc.inList = false
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		sc.inRisks, sc.inCreates, sc.inCheck = heading == "Risks", heading == "Creates", heading == "Check the setup"
	case sc.inRisks:
		if t != "" {
			sc.risks = append(sc.risks, t)
		}
	case sc.inCreates:
		if t != "" {
			sc.creates = append(sc.creates, t)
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

// fenceTag reads a step fence's info string: bash, then no-run and one
// when=NAME or when=!NAME, each at most once.
func fenceTag(tag string) (noRun bool, when string, ok bool) {
	f := strings.Fields(tag)
	if len(f) == 0 || f[0] != "bash" {
		return false, "", false
	}
	for _, t := range f[1:] {
		m := whenRE.FindStringSubmatch(t)
		switch {
		case t == "no-run" && !noRun:
			noRun = true
		case m != nil && when == "":
			when = m[1] + m[2]
		default:
			return false, "", false
		}
	}
	return noRun, when, true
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
	} else if sc.inCheck && sc.check == "" {
		sc.check = strings.Join(sc.body, "\n")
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
	section(pf, "Creates", p.Creates)
	p.renderSteps(pf)
	if e := p.Estimate; e != nil {
		pf("\n")
		RenderEstimate(w, "", *e)
	}
	section(pf, "Risks", p.Risks)
	p.RenderCheck(w)
}

// section writes a titled list, nothing when lines is empty.
func section(pf func(string, ...any), title string, lines []string) {
	if len(lines) > 0 {
		pf("\n%s:\n", title)
	}
	for _, l := range lines {
		pf("  %s\n", l)
	}
}

// renderSteps writes every step in file order: a kept one with its
// command, a dropped one as the input it waits for.
func (p Plan) renderSteps(pf func(string, ...any)) {
	pf("\nSteps:\n")
	dropped := map[int]bool{}
	for _, s := range p.Dropped {
		dropped[s.N] = true
	}
	all := append(slices.Clone(p.Steps), p.Dropped...)
	slices.SortStableFunc(all, func(a, b Step) int { return a.N - b.N })
	for _, s := range all {
		if dropped[s.N] {
			name, neg := strings.CutPrefix(s.When, "!")
			with := "with"
			if neg {
				with = "without"
			}
			pf("  (step %d is run only %s %s)\n", s.N, with, name)
			continue
		}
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
}

// RenderCheck writes what a person runs once every step is done: the
// setup check, which ends with how to sign in. pacto bootstrap --apply writes it again after the last step.
func (p Plan) RenderCheck(w io.Writer) {
	pf := printer(w)
	if p.Check != "" {
		pf("\nOnce every step is done, check the setup and sign in:\n")
		for l := range strings.SplitSeq(p.Check, "\n") {
			pf("  %s\n", l)
		}
	}
	// The readiness claim ids stay in the plan file for the agent that marks
	// them: a person reads that the setup is done (cold test W14).
	if p.Check != "" {
		pf("When the check answers, the setup is done.\n")
	}
}

// RenderEstimate writes e as a person reads it, each line after indent:
// the known monthly total, each allowance's share and every unknown cost.
func RenderEstimate(w io.Writer, indent string, e block.Estimate) {
	pf := printer(w)
	pf("%sEstimate: %s %s a month\n", indent, num(e.Monthly), e.Currency)
	for _, a := range e.Allowances {
		pf("%s  %s\n", indent, a.Text())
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

// Run runs the kept steps numbered from from (the step's number in the
// file) to the last, in order, skipping manual ones. It stops at the first
// failure and returns the number of the last step done, with an error naming
// the --from that resumes; done is the last kept step's number when every
// step ran.
func (r Runner) Run(ctx context.Context, p Plan, from int) (done int, err error) {
	last := 0
	if n := len(p.Steps); n > 0 {
		last = p.Steps[n-1].N
	}
	if from < 1 || from > last {
		return 0, invalid("from", fmt.Sprintf("The flag --from %d is outside steps 1 to %d", from, last))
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
	prev := 0 // the last kept step before the one running: a dropped step never ran, so it is never named done
	for _, s := range p.Steps {
		if s.N < from {
			prev = s.N
			continue
		}
		if s.NoRun {
			pf("==> %d. %s (manual: do it yourself before the next step)\n", s.N, s.Title)
			prev = s.N
			continue
		}
		pf("==> %d. %s\n", s.N, s.Title)
		if err := r.Exec(ctx, s.Command); err != nil {
			msg := fmt.Sprintf("step %d (%s) failed: %v. Nothing after it ran", s.N, s.Title, err)
			if s.N > from {
				msg += "; the steps before it are done"
			}
			return prev, fmt.Errorf("%s. Fix the cause and resume with --from %d", msg, s.N)
		}
		prev = s.N
	}
	return last, nil
}

// typed reads an input, always a string on the command line, as the JSON
// value its schema node's type asks for (--input instances=3 is the integer
// 3), so the schema judges the value and not its spelling. A value that does
// not parse stays a string and the schema refuses it.
func typed(node map[string]any, v string) any {
	switch node["type"] {
	case "integer", "number", "boolean":
		var x any
		if json.Unmarshal([]byte(v), &x) == nil {
			return x
		}
	}
	return v
}
