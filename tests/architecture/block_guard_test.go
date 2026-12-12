package architecture

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
)

// TestEveryKindIsAnAuditedBlock is the Lane G guard over the kernel's
// registry: every object a person or agent changes is a block kind whose
// publish writes a record to OCI (AuditPredicate), and no kind is left
// pending for a later story.
func TestEveryKindIsAnAuditedBlock(t *testing.T) {
	for _, k := range block.Kinds() {
		if k.AuditPredicate == "" {
			t.Errorf("kind %s records nothing when it publishes: set AuditPredicate in pkg/block/kinds.go", k.Kind)
		}
		if k.Pending != "" {
			t.Errorf("kind %s is still pending (story %s): every kind plans and publishes through the kernel", k.Kind, k.Pending)
		}
	}
}

// blockGuards are the objects a published block declares that admission
// holds to their reconciler: the chart template whose policy refuses a
// direct write and the detail that refusal opens with.
var blockGuards = []struct{ object, file, detail string }{
	{"Stage", "delivery/admission.yaml", "a Stage is written only by the promoter"},
	{"Pacto", "delivery/admission.yaml", "a Pacto resource ships inside a published service version"},
	{"catalog composite", "idp/composition-installer-admission.yaml", "a composite of the Pacto catalog is created only by"},
	{"block composite", "idp/composition-installer-admission.yaml", "a composite labelled pacto.trianalab.io/block"},
	{"agent-access binding", "agent-access.yaml", "only the operator writes a binding the agent-access block declares"},
	{"adoption annotations", "adoption-declarations.yaml", "only the operator writes pacto.trianalab.io/gate"},
}

// refusalInclude is an admission message rendered from the catalog: its
// code and its detail.
var refusalInclude = regexp.MustCompile(`pacto-operator\.refusal\.([A-Za-z_]+)" "([^"]+)"`)

// TestDirectWritesOfBlockObjectsAreWrittenOutsideBlock: every direct write
// of an object a block declares is refused with the one code,
// WrittenOutsideBlock. Each guarded object has its refusal, any refusal
// that sends the caller to a block plan carries that code, and the code it
// replaced is gone.
func TestDirectWritesOfBlockObjectsAreWrittenOutsideBlock(t *testing.T) {
	const dir = "integrations/kubernetes/charts/pacto-operator/templates/"
	root := filepath.Join(repoRoot(t), dir)
	found := map[string]string{} // file + detail prefix -> code
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // a chart template under the repository root
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for _, m := range refusalInclude.FindAllStringSubmatch(string(data), -1) {
			code, detail := m[1], m[2]
			if strings.Contains(detail, "pacto block plan") && code != "WrittenOutsideBlock" {
				t.Errorf("%s: %s sends the caller to a block plan, so it refuses a write outside a block: use WrittenOutsideBlock (%q)", rel, code, detail)
			}
			for _, g := range blockGuards {
				if filepath.ToSlash(rel) == g.file && strings.HasPrefix(detail, g.detail) {
					found[g.object] = code
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range blockGuards {
		switch code := found[g.object]; code {
		case "":
			t.Errorf("%s: no admission refusal of a direct %s write opens with %q", g.file, g.object, g.detail)
		case "WrittenOutsideBlock":
		default:
			t.Errorf("%s: a direct %s write is refused %s, not WrittenOutsideBlock", g.file, g.object, code)
		}
	}
	if strings.Contains(readRepoFile(t, "pkg", "refusal", "testdata", "codes.txt"), "ReconcilerOwned") {
		t.Error("ReconcilerOwned is back in the catalog: a write outside a block has one code, WrittenOutsideBlock")
	}
}

// legacyPhase is how a legacyWriteCallers entry names the #649 phase that
// retires it.
var legacyPhase = regexp.MustCompile(`#649 phase M\d+[a-z]*\b`)

// TestLegacyWriteCallersAreDashboardRoutesOf649: the only surfaces still
// allowed around the kernel are the dashboard routes #649 moves onto
// /api/block/plan and /api/block/publish, each naming its phase.
func TestLegacyWriteCallersAreDashboardRoutesOf649(t *testing.T) {
	for rel, why := range legacyWriteCallers {
		if !strings.HasPrefix(rel, "internal/cli/dashboard_") {
			t.Errorf("%s: only a dashboard route #649 retires may write around the kernel", rel)
		}
		if !legacyPhase.MatchString(why) {
			t.Errorf("%s: name the #649 phase that retires it (%q)", rel, why)
		}
	}
}
