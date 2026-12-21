package block

import (
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestStateStillStateless (cold test r14 M26): a service that adds a
// database while it still declares stateless and ephemeral is noted, as a
// warning; one that says it keeps data, or claims nothing stateful, is not.
func TestStateStillStateless(t *testing.T) {
	db := Block{Ref: Ref{Repo: "reg.io/acme/postgresql", Digest: "sha256:pg"}, Kind: KindOffering, Name: "postgresql",
		Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: postgresql, version: 1.0.0}\nstate: {type: stateful, persistence: {scope: shared, durability: persistent}, dataCriticality: high}\n")}}
	cache := Block{Ref: Ref{Repo: "reg.io/acme/cache", Digest: "sha256:c"}, Kind: KindOffering, Name: "cache",
		Files: map[string][]byte{"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice: {name: cache, version: 1.0.0}\nstate: {type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}\n")}}
	reg := (&fakeRegistry{}).add(db).add(cache)
	svc := func(state, ref string) string {
		return "pactoVersion: \"2.6\"\nservice: {name: orders, version: 1.0.0}\nstate: " + state + "\nconfigurations:\n  - {name: db, ref: \"" + ref + "\", required: true}\n"
	}
	const stateless = "{type: stateless, persistence: {scope: local, durability: ephemeral}, dataCriticality: low}"
	notes := func(decl string) []Note {
		p, err := planRoute(t, reg, decl)
		if err != nil {
			t.Fatal(err)
		}
		return p.Notes
	}
	n := notes(svc(stateless, "oci://reg.io/acme/postgresql:1.0.0@sha256:pg"))
	if len(n) != 1 || n[0].Code != refusal.StateStillStateless || n[0].Path != "state.type" || n[0].Next == "" || !refusal.Warns(n[0].Code) {
		t.Fatalf("%+v", n)
	}
	if n := notes(svc("{type: stateful, persistence: {scope: local, durability: persistent}, dataCriticality: high}", "oci://reg.io/acme/postgresql:1.0.0@sha256:pg")); len(n) != 0 {
		t.Errorf("a stateful service: %+v", n)
	}
	if n := notes(svc(stateless, "oci://reg.io/acme/cache:1.0.0@sha256:c")); len(n) != 0 {
		t.Errorf("a stateless offering: %+v", n)
	}
	if n := notes(svc(stateless, "oci://reg.io/acme/missing:1.0.0@sha256:x")); len(n) != 0 {
		t.Errorf("an offering that does not resolve: %+v", n)
	}
	if !strings.Contains(n[0].Message, "which 1.0.0, a major, already allows") || !strings.Contains(n[0].Next, "next major") {
		t.Errorf("the note names the breaking major (cold test r15 M18): %+v", n[0])
	}
}

// TestStateNoteParts: an offering plan is never noted, Warns sorts the
// warning codes, and the note's major and name read as said.
func TestStateNoteParts(t *testing.T) {
	if (&Kernel{}).stateStillStateless(t.Context(), Plan{Kind: KindOffering}) != nil {
		t.Error("an offering plan")
	}
	if refusal.Warns(refusal.AllowedListUnchecked) || !refusal.Warns(refusal.AttachmentNotAccepted) {
		t.Error("Warns")
	}
	if got := majorAfter("1.9.0"); !strings.Contains(got, "publish as 2.0.0 instead of 1.9.0") || majorAfter("x") != "" {
		t.Errorf("majorAfter: %q", got)
	}
	if cmpName(Block{Kind: KindOffering}) != "offering" {
		t.Error("cmpName")
	}
}
