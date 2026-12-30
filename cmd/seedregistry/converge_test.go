package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/trianalab/pacto/v5/internal/app"
	"github.com/trianalab/pacto/v5/internal/cli"
	"github.com/trianalab/pacto/v5/internal/sandbox"
	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// convergeSteps is how many next steps a refused call may take before it
// plans, reads or hands the change to a person.
const convergeSteps = 6

// personChoices are the placeholders that stand for a value only the
// person gives. Following a next step, the test is that person for the
// paths scripted here (the gate and the offering's owner the round could
// not reach); at any other a next step that asks the person ends the walk.
// Any other placeholder is one Pacto could have filled from the call and
// did not (a <ref>, a <name>, a <host/path>), which fails.
var personChoices = map[string]map[string]string{
	block.ValuePlaceholder: {"policy values.type": "approval", "policy values.approvers": "team:payments", "interface core.properties.maxConnections.x-pacto-tier": "tunable"},
	"<team>":               {"offering owner": "payments"},
	refusal.AskPerson:      {},
}

// personCodes are the codes whose next step names a choice only the person
// makes and Pacto cannot read from the call: which service declares a new
// environment, on which offering and class, is theirs (the step is the
// one plan that declares it, with each choice in angle brackets).
var personCodes = []refusal.Code{refusal.EnvironmentNotDeclared}

// kindIn is the kind a next step plans: kind/ on the CLI, "kind" over MCP.
var kindIn = regexp.MustCompile(`block (?:plan|get|test) ([a-z-]+)|"kind":"([a-z-]+)"`)

// outside are the codes whose next step is outside Pacto: a cluster or a
// registry the caller points at, a signer on their machine.
var outside = []refusal.Code{refusal.ClusterUnreachable, refusal.RegistryUnreadable, refusal.DeliveryNotInstalled,
	refusal.SignerUnavailable, refusal.PersonSigningUnavailable}

// placeholderIn matches a placeholder a next step may hold.
var placeholderIn = regexp.MustCompile(`<[a-zA-Z][a-zA-Z /._-]*>`)

// checkEveryNextConverges (unified audit R16-13, RC18): for every block kind
// and every way a call goes wrong (paths the kind does not take, no
// document, fields it does not declare, a block not yet published, a
// schema the package lacks), and for each loop the round found (adding a
// gate, an offering made available before it is published, an offering's
// owner, an interface field with no tier), following the next step on the CLI and over
// MCP reaches a plan, a read that answers or a step only a person takes
// within convergeSteps steps. No step repeats a refusal, answers NotFound,
// holds a placeholder Pacto could fill, drops a flag the caller set or
// carries prose after the command.
func checkEveryNextConverges(t *testing.T, registry string, cs *mcpsdk.ClientSession) {
	t.Helper()
	dir := t.TempDir()
	var lines []string
	for _, spec := range block.Kinds() {
		k := string(spec.Kind)
		out := " --registry " + registry + " --out " + dir + "/" + k + ".json"
		lines = append(lines,
			"pacto block plan "+k+"/r16 --set no.such.path=1 --set other.path=two"+out,
			"pacto block plan "+k+"/r16"+out,
			"pacto block plan "+k+`/r16 --values-json '{"nosuch":1}'`+out,
			"pacto block get "+k+"/r16 --detail schema --registry "+registry)
	}
	sd := seedCLI{t: t, registry: registry}
	iface, adapter := "oci://"+sd.refOf("interface", "postgresql"), "oci://"+sd.refOf("adapter", "postgresql-cloudnativepg")
	lines = append(lines,
		"pacto block plan policy/r16-gate --set statement.action=deny --set name=x --set rules=y --registry "+registry+" --out "+dir+"/gate.json",
		"pacto block plan ladder/"+sandbox.SeedLadder+` --set 'ladders.default.gates.staging>production=["r16-gate"]' --registry `+registry+" --out "+dir+"/ladder.json",
		"pacto block plan ladder/"+sandbox.SeedLadder+` --set 'environments.staging.offerings=["postgresql","r16-offering"]' --registry `+registry+" --out "+dir+"/ladder2.json",
		"pacto block get producer/"+sandbox.SeedProducer+" --detail schema --registry "+registry,
		"pacto block plan interface/postgresql --set 'core.properties.maxConnections={\"type\":\"integer\",\"default\":100}' --registry "+registry+" --out "+dir+"/interface-core.json",
		"pacto block plan offering/r16-pg --implements "+iface+" --set adapter="+adapter+" --registry "+registry+" --out "+dir+"/offering.json")
	codes := map[refusal.Code]bool{}
	for _, line := range lines {
		followCLI(t, line, codes)
	}
	for _, line := range lines {
		_, r := runLine(t, line)
		if r == nil || !strings.HasPrefix(r.MCP, "pacto_") || slices.Contains(outside, r.Code) || slices.Contains(personCodes, r.Code) {
			continue
		}
		if call, asks, why := runnable(r, r.MCP); why != "" {
			t.Errorf("%s: %s", line, why)
		} else if !asks {
			followMCP(t, cs, line, call, codes)
		}
	}
	// the same mistakes as an agent makes them over MCP, from its own call
	for _, spec := range block.Kinds() {
		k := string(spec.Kind)
		for _, call := range []string{
			`pacto_block_plan {"kind":"` + k + `","name":"r16","registry":"` + registry + `"}`,
			`pacto_block_plan {"kind":"` + k + `","name":"r16","registry":"` + registry + `","edit":{"no.such.path":1,"other.path":"two"}}`,
			`pacto_block_get {"ref":"` + k + `/r16","detail":"schema","registry":"` + registry + `"}`,
		} {
			followMCP(t, cs, call, call, codes)
		}
	}
	for _, want := range []refusal.Code{refusal.ArgumentInvalid, refusal.ParameterRequired, refusal.ParameterOutOfRange,
		refusal.NotPublished, refusal.NotFound, refusal.SchemaFileMissing, refusal.OwnerRequired, refusal.InterfaceInvalid} {
		if !codes[want] {
			t.Errorf("no call refused %s, so its next step was never followed: %v", want, slices.Sorted(maps.Keys(codes)))
		}
	}
}

// followCLI follows the CLI next steps of line.
func followCLI(t *testing.T, line string, codes map[refusal.Code]bool) {
	t.Helper()
	seen := map[string]bool{}
	cur, trail := line, []string{line}
	for range convergeSteps {
		out, r := runLine(t, cur)
		if r == nil {
			return
		}
		codes[r.Code] = true
		trail = append(trail, string(r.Code)+" at "+r.Path+" -> "+r.CLI)
		at := fmt.Sprintf("%s\n  %s", line, strings.Join(trail[1:], "\n  "))
		switch {
		case r.Code == refusal.NotFound && cur != line, r.Code == "error":
			t.Errorf("a next step answers %s: %s\n%s\n%s", r.Code, r.Message, at, out)
			return
		case seen[string(r.Code)+r.Path]:
			t.Errorf("a next step refuses %s at %s again:\n%s", r.Code, r.Path, at)
			return
		case personStep(r.CLI) || slices.Contains(outside, r.Code) || slices.Contains(personCodes, r.Code):
			return
		case r.CLI == cur:
			t.Errorf("the next step is the refused call:\n%s", at)
			return
		}
		seen[string(r.Code)+r.Path] = true
		next, asks, why := runnable(r, r.CLI)
		if why == "" {
			why = keepsFlags(cur, next)
		}
		if why != "" {
			t.Errorf("%s:\n%s", why, at)
			return
		}
		if asks {
			return // the person gives the value: the walk ends at a runnable step that names where
		}
		cur = next
	}
	t.Errorf("following the next steps does not converge in %d steps:\n%s\n  %s", convergeSteps, line, strings.Join(trail[1:], "\n  "))
}

// followMCP follows the MCP next steps from call, the first refusal of line.
func followMCP(t *testing.T, cs *mcpsdk.ClientSession, line, call string, codes map[refusal.Code]bool) {
	t.Helper()
	seen := map[string]bool{}
	trail := []string{call}
	for range convergeSteps {
		tool, raw, _ := strings.Cut(call, " ")
		args := map[string]any{}
		if err := json.Unmarshal([]byte(cmp.Or(raw, "{}")), &args); err != nil || strings.ContainsAny(tool, " ;,") {
			t.Errorf("the MCP next step %q is no tool call: %v\n%s\n  %s", call, err, line, strings.Join(trail, "\n  "))
			return
		}
		r, text := mcpRefusal(t, cs, tool, args)
		if r == nil {
			if strings.Contains(text, "unknown tool") {
				t.Errorf("the MCP next step %q names a tool the server does not serve:\n%s\n  %s", call, line, strings.Join(trail, "\n  "))
			}
			return
		}
		codes[r.Code] = true
		trail = append(trail, string(r.Code)+" at "+r.Path+" -> "+r.MCP)
		at := line + "\n  " + strings.Join(trail, "\n  ")
		if mcpWalkEnds(t, r, call, len(trail), seen, at) {
			return
		}
		seen[string(r.Code)+r.Path] = true
		next, asks, why := runnable(r, r.MCP)
		if why != "" {
			t.Errorf("%s:\n%s", why, at)
			return
		}
		if asks {
			return
		}
		call = next
	}
	t.Errorf("following the MCP next steps does not converge in %d steps:\n%s\n  %s", convergeSteps, line, strings.Join(trail, "\n  "))
}

// mcpWalkEnds reports whether the MCP walk ends at refusal r of call, the
// trailLen-th step: an error where it answers NotFound past the first step,
// refuses the same code at the same path again or names the refused call
// itself; no error where the step is a person's (the CLI names it).
func mcpWalkEnds(t *testing.T, r *refusal.Refusal, call string, trailLen int, seen map[string]bool, at string) bool {
	t.Helper()
	switch {
	case r.Code == refusal.NotFound && trailLen > 2:
		t.Errorf("an MCP next step answers NotFound: %s\n%s", r.Message, at)
	case seen[string(r.Code)+r.Path]:
		t.Errorf("an MCP next step refuses %s at %s again:\n%s", r.Code, r.Path, at)
	case r.MCP == "" || personStep(r.CLI) || strings.HasPrefix(r.MCP, "pacto_block_publish") || slices.Contains(outside, r.Code) || slices.Contains(personCodes, r.Code):
		// a person's step: the CLI names it
	case r.MCP == call:
		t.Errorf("the MCP next step is the refused call:\n%s", at)
	default:
		return false
	}
	return true
}

// personStep reports whether cli is a step only a person takes: publishing.
func personStep(cli string) bool { return strings.HasPrefix(cli, "pacto block publish ") }

// runnable is next with the person's scripted choices filled, whether it
// still asks the person for a value, and why it does not run as written:
// a placeholder Pacto could fill, or a CLI step that is no command of
// pacto whose flags parse, with nothing after it.
func runnable(r *refusal.Refusal, next string) (string, bool, string) {
	asks := false
	for _, p := range placeholderIn.FindAllString(next, -1) {
		byPath, ok := personChoices[p]
		if !ok {
			return "", false, fmt.Sprintf("the next step holds %s, which the call could fill", p)
		}
		m := kindIn.FindStringSubmatch(next)
		if m == nil {
			m = []string{"", "", ""}
		}
		if v, ok := byPath[m[1]+m[2]+" "+r.Path]; ok {
			next = strings.ReplaceAll(next, p, v)
		} else {
			asks = true
		}
	}
	if strings.HasPrefix(next, "pacto_") {
		return next, asks, ""
	}
	words := testutil.ShellWords(next)
	if len(words) < 3 || words[0] != "pacto" {
		return "", false, fmt.Sprintf("the next step %q is no pacto command", next)
	}
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{})
	cmd, rest, err := root.Find(words[1:])
	if err != nil || cmd.ParseFlags(rest) != nil || len(cmd.Flags().Args()) > 1 {
		return "", false, fmt.Sprintf("the next step %q does not parse as one command: %v", next, err)
	}
	return next, asks, ""
}

// mcpRefusal calls tool with args and answers the refusal its structured
// content carries (nil for none) and its text.
func mcpRefusal(t *testing.T, cs *mcpsdk.ClientSession, tool string, args map[string]any) (*refusal.Refusal, string) {
	t.Helper()
	res, err := cs.CallTool(t.Context(), &mcpsdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return nil, err.Error()
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var ans struct {
		Refusal *refusal.Refusal `json:"refusal"`
	}
	_ = json.Unmarshal(raw, &ans)
	if !res.IsError {
		return nil, string(raw)
	}
	return ans.Refusal, string(raw)
}

// keepsFlags is why next drops a flag cur set that says where the
// command runs or where its plan is saved, "" when it keeps each.
func keepsFlags(cur, next string) string {
	words, got := testutil.ShellWords(cur), testutil.ShellWords(next)
	same := len(words) > 3 && len(got) > 3 && words[2] == got[2] && words[3] == got[3]
	for i, w := range words[:len(words)-1] {
		keep := w == "--registry" || w == "--trust-file" || (w == "--out" && same && got[1] == "block")
		if keep && !slices.Contains(got, words[i+1]) && (w != "--registry" || takesRegistry(got)) {
			return fmt.Sprintf("the next step %q drops %s %s", next, w, words[i+1])
		}
	}
	return ""
}

// takesRegistry reports whether the command of words takes --registry.
func takesRegistry(words []string) bool {
	root := cli.NewRootCommand(app.NewService(nil, nil), cli.VersionInfo{})
	cmd, _, err := root.Find(words[1:])
	return err == nil && cmd.Flags().Lookup("registry") != nil
}
