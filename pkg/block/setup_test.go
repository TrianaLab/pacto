package block

import (
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

func setupBlock() Block {
	return Block{Name: "dns-record", Requires: []Requirement{{Kind: RequirementExternal, Name: "dns-provider", Readiness: "setup-dns-provider"}, {Kind: "configuration", Name: "c"}},
		Files: map[string][]byte{"docs/setup/aws.md": []byte("aws steps\n"), "docs/setup/agent-prompt.md": []byte("prompt\n"), "docs/overview.md": []byte("x")}}
}

// TestSetupClosedProviders: only the listed providers are read, each from
// its own file, with the agent prompt and the post-setup readiness claims.
func TestSetupClosedProviders(t *testing.T) {
	b := setupBlock()
	doc, err := Setup(b, "aws")
	if err != nil || doc.Provider != "aws" || doc.Steps != "aws steps\n" || doc.AgentPrompt != "prompt\n" || !slices.Equal(doc.Readiness, []string{"setup-dns-provider"}) {
		t.Fatalf("%v %+v", err, doc)
	}
	for _, p := range []string{"overview", "../aws", "AWS", ""} {
		if _, err := Setup(b, p); !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "aws, azure, cloudflare, gcp, generic, hetzner, oracle") {
			t.Errorf("%q: %v", p, err)
		}
	}
	if _, err := Setup(b, "gcp"); !isRefusal(err, refusal.ArgumentInvalid) || !strings.Contains(err.Error(), "docs/setup/gcp.md") {
		t.Fatal(err)
	}
	b.Files["docs/setup/agent-prompt.md"] = make([]byte, MaxSetupFile+1)
	if _, err := Setup(b, "aws"); !isRefusal(err, refusal.ContractInvalid) {
		t.Fatal(err)
	}
}

// TestSetupMissingProviderFailsSuite: an external requirement with no
// setup steps for its provider, or no agent prompt, fails check 6.
func TestSetupMissingProviderFailsSuite(t *testing.T) {
	b := setupBlock()
	if got := setupRefusals(b); len(got) != 1 || !strings.Contains(got[0].Error(), "docs/setup/generic.md") {
		t.Fatalf("%+v", got)
	}
	b.Requires[0].Provider = "aws"
	if got := setupRefusals(b); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	delete(b.Files, "docs/setup/agent-prompt.md")
	if got := setupRefusals(b); len(got) != 1 || got[0].Code != refusal.ContractInvalid || !strings.Contains(got[0].Error(), "agent-prompt.md") {
		t.Fatalf("%+v", got)
	}
}

func TestSetupProvider(t *testing.T) {
	for in, want := range map[string]string{"aws/rds/1/eu-west-1/db": "aws", "gcp": "gcp", "azure/x": "azure", "stripe": "generic", "host/aws": "generic", "": "generic"} {
		if got := SetupProvider(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func isRefusal(err error, code refusal.Code) bool {
	r, ok := refusal.As(err)
	return ok && r.Code == code
}
