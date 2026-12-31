package app

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// TestServiceDraftNeverBecomesAnOffering (R7-1): a person accepting an
// agent's service draft signs only what the plan shows. A draft that makes
// the service an offering, names an adapter's target or binds a producer is
// refused, so no declared offering is published from a registry writer's
// files; every other file that differs from what the cluster read and the
// baseline back is listed in the plan in full.
func TestServiceDraftNeverBecomesAnOffering(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	e.agentDraft(t)
	const evil = "adapter: oci://evil.example/adapters/x@sha256:0000000000000000000000000000000000000000000000000000000000000000\n"
	for i, plant := range []func(map[string]string){
		func(f map[string]string) {
			f[DefaultContractPath] = strings.Replace(f[DefaultContractPath], "service:\n", "service:\n  offering: invoices\n", 1)
		},
		func(f map[string]string) {
			f[DefaultContractPath] = strings.Replace(f[DefaultContractPath], "service:\n", "service:\n  implements: {ref: \"oci://evil.example/i@sha256:"+strings.Repeat("1", 64)+"\"}\n", 1)
		},
		func(f map[string]string) { f["producers.yaml"] = evil },
	} {
		files := e.draftFiles(t, "draft-1", func(raw string, _ *contract.InferredRecord) string { return raw })
		plant(files)
		tag := "draft-" + string(rune('2'+i))
		e.publishBundle(t, e.host+"/acme/invoices", tag, files, nil)
		e.login(personToken("ana@acme.com"))
		if _, _, err := e.svc.PlanDeclare(t.Context(), e.fromDraft(tag)); refusalOf(t, err).Code != refusal.FieldNotAcceptable {
			t.Fatalf("plant %d: %v", i, err)
		}
	}
	files := e.draftFiles(t, "draft-1", func(raw string, _ *contract.InferredRecord) string { return raw })
	files["notes/extra.txt"] = "planted by an agent\n"
	e.publishBundle(t, e.host+"/acme/invoices", "draft-9", files, nil)
	p, _, err := e.svc.PlanDeclare(t.Context(), e.fromDraft("draft-9"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(p.Unbacked, "file notes/extra.txt:\nplanted by an agent\n") {
		t.Fatalf("%q", p.Unbacked)
	}
}

// TestDifferingFilesUnchecked (R7-1): when nothing is known to back a
// draft's files, every file but its contract and record is listed in full;
// a file the backed folder holds and the draft drops is named.
func TestDifferingFilesUnchecked(t *testing.T) {
	t.Parallel()
	final := fstest.MapFS{DefaultContractPath: {Data: []byte("x")}, contract.InferredRecordFile: {Data: []byte("y")}, "a.json": {Data: []byte("{}")}}
	if got := differingFiles(final, nil); !slices.Equal(got, []string{"file a.json:\n{}"}) {
		t.Fatalf("%q", got)
	}
	if got := differingFiles(final, fstest.MapFS{"a.json": {Data: []byte("{}")}, manifestsFile: {Data: []byte("m")}}); len(got) != 0 {
		t.Fatalf("%q", got)
	}
	if got := differingFiles(final, fstest.MapFS{"a.json": {Data: []byte("{}")}, "b.json": {Data: []byte("{}")}}); !slices.Equal(got, []string{"file b.json dropped"}) {
		t.Fatalf("%q", got)
	}
}

// TestServiceDeclarationNeverOverAnOffering (R7-1): a workload's
// declaration whose repository's baseline is an offering is refused: an
// offering's next version comes only from an offering path.
func TestServiceDeclarationNeverOverAnOffering(t *testing.T) {
	t.Parallel()
	e := newDeclareEnv(t)
	ci := e.signer(t, acmeCIToken())
	files := e.invoicesBaseline("1.4.0", "")
	files["pacto.yaml"] = strings.Replace(files["pacto.yaml"], "  owner:\n", "  offering: invoices\n  owner:\n", 1)
	e.publishBundle(t, e.host+"/acme/invoices", "1.4.0", files, &ci)
	if _, _, err := e.svc.PlanDeclare(t.Context(), e.req()); refusalOf(t, err).Code != refusal.OfferingMismatch {
		t.Fatalf("%v", err)
	}
}
