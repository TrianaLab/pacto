package refusal

import (
	"fmt"
	"strings"
	"testing"
)

// TestEveryEntryIsOneRecord (unified audit R5-35, RC18): every catalog
// entry says one step on both surfaces. A Next that is the caller's own
// command corrected has an MCP step that is the caller's own call
// corrected, and back; a parameter refusal a caller fixes itself says the
// corrected call, the step every live answer gives, never a check tool the
// live answer never names; a person's publish is the one command a plan's
// next step names; the registry has one placeholder.
func TestEveryEntryIsOneRecord(t *testing.T) {
	for _, e := range catalog {
		for _, why := range entryRecordDefects(e) {
			t.Errorf("%s: %s", e.Code, why)
		}
	}
}

// saysOneCorrectedStep reports whether e's Next is the caller's own command
// corrected exactly when its MCP step is the caller's own call corrected.
func saysOneCorrectedStep(e Entry) bool {
	corrects, prose := strings.Contains(e.Next, sameCommand), !strings.Contains(e.Next, "pacto ")
	toolCorrects := strings.Contains(e.MCP, sameTool)
	return corrects == toolCorrects || toolCorrects && prose
}

// entryRecordDefects lists how catalog entry e says more than one step.
func entryRecordDefects(e Entry) []string {
	var out []string
	if !saysOneCorrectedStep(e) {
		out = append(out, fmt.Sprintf("Next %q and MCP %q do not say the same corrected step", e.Next, e.MCP))
	}
	if e.Family == FamilyParameters && !e.Person && !strings.HasPrefix(e.Next, "pacto ") && !strings.Contains(e.MCP, sameTool) && e.MCP == "pacto_check" {
		out = append(out, fmt.Sprintf("a parameter refusal the caller fixes names %s, not the corrected call", e.MCP))
	}
	if e.Person && strings.Contains(e.Next, "pacto block publish") && !strings.Contains(e.Next, PersonPublishCommand) {
		out = append(out, fmt.Sprintf("a person's publish %q is not %s", e.Next, PersonPublishCommand))
	}
	if strings.Contains(e.Next+e.MCP, "<registry>") || strings.Contains(e.Next+e.MCP, "--intent <digest>") {
		out = append(out, fmt.Sprintf("a placeholder other than the one record's: %q %q", e.Next, e.MCP))
	}
	return out
}

// TestForCommandIsTheCorrectedCommand (R5-35, RC18): the CLI's next step
// is the caller's own command with the flag the refusal names, at the
// placeholder MCP's corrected call uses, only when the caller left it out
// and the command takes it; a corrected or unrelated refusal keeps its own.
func TestForCommandIsTheCorrectedCommand(t *testing.T) {
	takes := func(f string) string {
		if f == "registry" || f == "on-behalf-of" {
			return f
		}
		return ""
	}
	argv := []string{"block", "plan", "service/payments", "--set", "summary=a b"}
	for path, want := range map[string]string{
		"--registry":   "pacto block plan service/payments --set 'summary=a b' --registry '<host/path>'",
		"registry":     "pacto block plan service/payments --set 'summary=a b' --registry '<host/path>'",
		"on_behalf_of": "pacto block plan service/payments --set 'summary=a b' --on-behalf-of '<ask the person>'",
		"--version":    "the same command with --registry <host/path>",
		"":             "the same command with --registry <host/path>",
	} {
		if got := New(NoRegistry, path, "m").ForCommand(argv, takes).CLI; got != want {
			t.Errorf("at %q: %q, want %q", path, got, want)
		}
	}
	if got := New(NoRegistry, "--registry", "m").ForCommand(append(argv, "--registry=r"), takes).CLI; got != "the same command with --registry <host/path>" {
		t.Errorf("a flag the caller passed: %q", got)
	}
	r := New(NoRegistry, "--registry", "m")
	r.CLI, r.Corrected = "pacto block plan x --registry '<host/path>'", true
	if r.ForCommand(argv, takes).CLI != "pacto block plan x --registry '<host/path>'" {
		t.Error("a corrected call was replaced")
	}
}
