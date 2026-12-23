package refusal

import (
	"strings"
	"testing"
)

// TestEveryNextIsSafeForEachActor is the class detector of unified audit
// R6-17 (RC18): for every catalog code, for each actor and each surface
// (the catalog row, a refusal's CLI text, its MCP text), no agent is
// handed a command that opens a person's login, the agent form drafts
// with its own key, a code only a person clears by publishing ends with
// HandToPerson over MCP, and the refusal carries the catalog's own record.
func TestEveryNextIsSafeForEachActor(t *testing.T) {
	for _, e := range Catalog() {
		checkEntryIsSafeForEachActor(t, e)
		if e.Family != FamilyInfo {
			checkRefusalCarriesTheRecord(t, e)
		}
	}
}

// checkEntryIsSafeForEachActor checks catalog entry e's own steps.
func checkEntryIsSafeForEachActor(t *testing.T, e Entry) {
	t.Helper()
	for _, actor := range []Actor{ActorPerson, ActorAgent} {
		step := e.Next
		if actor == ActorAgent && e.Agent != "" {
			step = e.Agent
		}
		if actor == ActorAgent && OpensLogin(step) {
			t.Errorf("%s: the agent's next step opens a person's login: %q", e.Code, step)
		}
	}
	if OpensLogin(e.Next) && e.Agent != HandToPerson && !strings.Contains(e.Agent, AgentDraftFlags) {
		t.Errorf("%s: the agent form of %q is %q, not a draft signed by the agent's key", e.Code, e.Next, e.Agent)
	}
	if strings.Contains(e.Next, PersonPublishCommand) && (e.MCP != PersonHandoffMCP || !strings.HasSuffix(e.MCP, HandToPerson)) {
		t.Errorf("%s: a code a person clears by publishing hands the plan over on MCP, got %q", e.Code, e.MCP)
	}
}

// checkRefusalCarriesTheRecord checks a refusal raised for e carries the
// catalog's agent step and names it on both surfaces.
func checkRefusalCarriesTheRecord(t *testing.T, e Entry) {
	t.Helper()
	r := New(e.Code, "x", "why")
	if r.Agent != e.Agent {
		t.Errorf("%s: the refusal's agent step %q is not the catalog's %q", e.Code, r.Agent, e.Agent)
	}
	for surface, text := range map[string]string{"cli": r.Text(), "mcp": r.MCPText()} {
		if OpensLogin(r.CLI) && !strings.Contains(text, AgentStep(r.CLI)) {
			t.Errorf("%s on %s: the text never names the agent's step:\n%s", e.Code, surface, text)
		}
	}
}

func TestAgentStep(t *testing.T) {
	cases := map[string]string{
		PersonPublishCommand:                           "pacto block publish " + AgentDraftFlags + " --plan plan.json",
		"pacto block preview --plan plan.json":         "pacto block preview " + AgentDraftFlags + " --plan plan.json",
		"pacto block publish --pending 1 --registry r": HandToPerson,
		"pacto block publish --plan p --draft":         "",
		"pacto block plan service/x --registry r":      "",
		"pacto block publish --plan p --sign-key k":    "",
	}
	for in, want := range cases {
		if got := AgentStep(in); got != want {
			t.Errorf("AgentStep(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestUnreadableNextIsOneRecord pins RegistryUnreadable's next step to the
// one record on the catalog, a refusal at a registry and the corrected
// call: the same listing on both surfaces, saying to check the address
// and the credentials, never the unreachable call repeated bare.
func TestUnreadableNextIsOneRecord(t *testing.T) {
	e, _ := Lookup(RegistryUnreadable)
	cli, mcp := UnreadableNext(RegistryPlaceholder, "")
	if e.Next != cli || e.MCP != mcp {
		t.Fatalf("catalog %q / %q is not UnreadableNext %q / %q", e.Next, e.MCP, cli, mcp)
	}
	r := New(RegistryUnreadable, "registry", "down").AtRegistry("reg.io/acme")
	cli, mcp = UnreadableNext("reg.io/acme", "")
	if r.CLI != cli || r.MCP != mcp {
		t.Fatalf("refusal %q / %q is not UnreadableNext %q / %q", r.CLI, r.MCP, cli, mcp)
	}
	for _, s := range []string{cli, mcp} {
		if !strings.Contains(s, "check its address and your credentials") {
			t.Errorf("%q never says to check the address and the credentials", s)
		}
	}
}

// TestUnreadableNextNamesTheKind keeps a kind filter on both surfaces, so
// the listing a person runs is the one the agent calls.
func TestUnreadableNextNamesTheKind(t *testing.T) {
	cli, mcp := UnreadableNext("reg.io/acme", "gate")
	if !strings.Contains(cli, "--kind gate") || !strings.Contains(mcp, `"kind":"gate"`) {
		t.Fatalf("the kind is lost: %q / %q", cli, mcp)
	}
}

// TestCorrectsIsTheOneSetter pins the corrected call: both surfaces set,
// marked corrected, and the agent form derived from the CLI step.
func TestCorrectsIsTheOneSetter(t *testing.T) {
	cli, mcp := "pacto block publish x", `pacto_block_publish {"ref":"x"}`
	r := New(RegistryUnreadable, "registry", "down").Corrects(cli, mcp)
	if r.CLI != Redact(cli) || r.MCP != Redact(mcp) || r.Agent != AgentStep(cli) || !r.Corrected {
		t.Fatalf("Corrects set %+v", r)
	}
}
