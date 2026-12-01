package app

import (
	"testing"

	"github.com/trianalab/pacto/v4/internal/ci"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const suggestYAML = "service:\n  name: web\ndependencies:\n  - name: payments\n    required: true\nbreaks:\n  - consumers: [checkout]\n    reason: drop v1\n"

func TestSuggestionForProposedRange(t *testing.T) {
	t.Parallel()
	p := contract.Inferred{Field: "dependencies[payments].compatibility", Declare: `compatibility: "^3.0.0"`, Source: "snapshot:r.example/s@sha256:1"}
	got := rowSuggestions([]byte(suggestYAML), "web/pacto.yaml", []contract.Inferred{p}, nil)
	want := ci.Suggestion{File: "web/pacto.yaml", Line: 4, EndLine: 4, Replace: "  - compatibility: \"^3.0.0\"\n    name: payments",
		Message: "inferred from snapshot:r.example/s@sha256:1: accept it by declaring it in pacto.yaml"}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSuggestionForUndatedBreak(t *testing.T) {
	t.Parallel()
	p := contract.Inferred{Field: "breaks[0].expires", Declare: `expires: "2026-12-14"`, Source: "commit:0123456789ab +30d"}
	got := rowSuggestions([]byte(suggestYAML), "web/pacto.yaml", []contract.Inferred{p}, nil)
	if len(got) != 1 || got[0].Line != 7 || got[0].Replace != "  - expires: \"2026-12-14\"\n    consumers: [checkout]" {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestSuggestionFromClosest(t *testing.T) {
	t.Parallel()
	r := *refusal.New(refusal.EnvironmentNotDeclared, "service.name", "web is not a name the path declares").WithClosest("web-api")
	got := rowSuggestions([]byte(suggestYAML), "web/pacto.yaml", nil, []refusal.Refusal{r})
	want := ci.Suggestion{File: "web/pacto.yaml", Line: 2, EndLine: 2, Code: string(refusal.EnvironmentNotDeclared), Message: r.Message, Replace: `  name: "web-api"`}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("suggestions = %+v", got)
	}
	// No closest, or a path ending in a sequence item, suggests nothing.
	plain := *refusal.New(refusal.EnvironmentNotDeclared, "service.name", "m")
	item := *refusal.New(refusal.EnvironmentNotDeclared, "dependencies[payments]", "m").WithClosest("x")
	if got := rowSuggestions([]byte(suggestYAML), "f", nil, []refusal.Refusal{plain, item}); got != nil {
		t.Fatalf("suggestions = %+v", got)
	}
}

func TestNoSuggestionWhenPathDoesNotLocate(t *testing.T) {
	t.Parallel()
	proposed := []contract.Inferred{
		{Field: "dependencies[ledger].compatibility", Declare: "compatibility: x"}, // no such dependency
		{Field: "dependencies[payments].ref", Declare: ""},                         // nothing to declare
		{Field: "service.name", Declare: "name: x"},                                // unparsable file below
	}
	for _, raw := range []string{suggestYAML, "a: [\n"} {
		if got := rowSuggestions([]byte(raw), "f", proposed[:2], nil); got != nil {
			t.Fatalf("suggestions = %+v", got)
		}
	}
	if got := rowSuggestions([]byte("a: [\n"), "f", proposed[2:], nil); got != nil {
		t.Fatalf("suggestions = %+v", got)
	}
	// A field inside a flow collection is never cut by a line replacement.
	flow := "dependencies:\n  - {name: payments, compatibility: unknown}\n"
	if got := rowSuggestions([]byte(flow), "f", []contract.Inferred{{Field: "dependencies[payments].compatibility", Declare: "compatibility: x"}}, nil); got != nil {
		t.Fatalf("flow suggestions = %+v", got)
	}
	// A refusal never inserts a key that is absent.
	r := *refusal.New(refusal.EnvironmentNotDeclared, "service.owner", "m").WithClosest("x")
	if got := rowSuggestions([]byte(suggestYAML), "f", nil, []refusal.Refusal{r}); got != nil {
		t.Fatalf("refusal insert = %+v", got)
	}
}

func TestSuggestionKeepsIndentation(t *testing.T) {
	t.Parallel()
	raw := "dependencies:\n    -   compatibility: unknown\n        name: payments\n"
	p := contract.Inferred{Field: "dependencies[payments].compatibility", Declare: `compatibility: "^3.0.0"`}
	got := rowSuggestions([]byte(raw), "f", []contract.Inferred{p}, nil)
	if len(got) != 1 || got[0].Line != 2 || got[0].Replace != `    -   compatibility: "^3.0.0"` {
		t.Fatalf("suggestions = %+v", got)
	}
}
