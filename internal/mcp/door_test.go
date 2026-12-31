package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// freeRecipe is a recipe with one target, generic, priced at 0 USD.
func freeRecipe(context.Context) ([]block.Block, error) {
	return []block.Block{{Ref: block.Ref{Repo: "reg.io/acme/adapters/recipe", Version: "1.0.0", Digest: "sha256:abc"}, Name: "recipe", Kind: block.KindAdapter,
		Files: map[string][]byte{
			"docs/setup/generic.md": []byte("1. Install\n\n   ```bash\n   install\n   ```\n"),
			"producers.yaml": []byte("producer: oci://reg.io/acme/crossplane/recipe:1.0.0\ntarget: {apiVersion: x.io/v1, kind: X}\nclasses:\n  default: recipe\n" +
				"cost:\n  targets:\n    generic: {monthly: 0, currency: USD, source: https://example.com/price, checked: \"2026-12-20\"}\n"),
		}}}, nil
}

// TestCapabilitiesDoorWhenNoInstallationReachable: a server that reaches
// no installation answers the door for every Where at 0 USD, and an agent
// that follows it only plans: no primary action runs a plan.
func TestCapabilitiesDoorWhenNoInstallationReachable(t *testing.T) {
	got := capabilitiesOf(t, Authoring{}, Modes{Transport: "stdio", Door: freeRecipe})
	answers, _ := got["door"].([]any)
	if len(answers) != 3 {
		t.Fatalf("door = %#v", got["door"])
	}
	recipeDoors := 0
	for _, a := range answers {
		for _, d := range a.(map[string]any)["doors"].([]any) {
			door := d.(map[string]any)
			primary := door["primary"].(string)
			if strings.Contains(primary, "--apply") {
				t.Errorf("an agent is pointed at running a plan: %q", primary)
			}
			if door["target"] != nil {
				recipeDoors++
				if primary != "pacto bootstrap generic --plan plan.json" {
					t.Errorf("recipe door primary %q", primary)
				}
			}
		}
	}
	if recipeDoors != 1 {
		t.Errorf("%d recipe doors, want generic under free-cloud only: it costs nothing", recipeDoors)
	}
}

func TestCapabilitiesNoDoorWithAnInstallation(t *testing.T) {
	m := composedModes(t, false)
	m.Door = freeRecipe
	if got := capabilitiesOf(t, Authoring{}, m); got["door"] != nil || got["doorError"] != nil {
		t.Fatalf("door %#v, doorError %#v", got["door"], got["doorError"])
	}
}

func TestCapabilitiesDoorErrorWhenTheRecipeDoesNotRead(t *testing.T) {
	m := Modes{Transport: "stdio", Door: func(context.Context) ([]block.Block, error) { return nil, errors.New("no registry") }}
	if got := capabilitiesOf(t, Authoring{}, m); got["door"] != nil || got["doorError"] != "no registry" {
		t.Fatalf("door %#v, doorError %#v", got["door"], got["doorError"])
	}
}
