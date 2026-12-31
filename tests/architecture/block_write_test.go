package architecture

import (
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// blockWrites are the calls that write a block: a bundle and its drafts
// (publish.Apply, publish.ApplyDraft) and an acceptance and its drafts
// (delivery.SignAcceptance, delivery.SignAcceptanceDraft).
var blockWrites = map[string][]string{"publish": {"Apply", "ApplyDraft"}, "delivery": {"SignAcceptance", "SignAcceptanceDraft"}}

// legacyWrites are the engine entry points of internal/app a surface
// called before the kernel, to plan and write a declaration, an acceptance
// or a folder's bundle (pacto push and pacto publish, now PushBlock and
// PublishBlock).
var legacyWrites = []string{"Declare", "PlanDeclare", "Accept", "AcceptPlan", "Push", "Publish"}

// legacyWriteCallers are the surfaces that still call those entry points
// directly, each with why it may until the story named removes it.
var legacyWriteCallers = map[string]string{
	"internal/cli/dashboard_declare.go": "the dashboard Declare panel's routes; they leave this list when the " +
		"panel plans and publishes through /api/block/plan and /api/block/publish (#649 phase M15s)",
	"internal/cli/dashboard_accept.go": "the dashboard Accept panel's routes; they leave this list when the " +
		"panel plans and publishes through /api/block/plan and /api/block/publish (#649 phase M15s)",
	"internal/cli/dashboard_create_service.go": "the dashboard Create service panel's routes; they leave this " +
		"list when the panel plans and publishes through /api/block/plan and /api/block/publish (#649 phase M15s)",
}

// blockFile says rel is the kernel or one of its planners.
func blockFile(rel string) bool {
	return strings.HasPrefix(rel, "pkg/block/") || strings.HasPrefix(rel, "internal/app/block")
}

// signerFree are the surfaces that hand every block write to the kernel
// and so sign nothing themselves: the MCP tools and the dashboard routes.
// They import no pkg/signing at all.
var signerFree = []string{"internal/mcp/", "pkg/dashboard/"}

// surfaces are every file that serves an MCP tool or a dashboard route,
// the commands of internal/cli that wire them included: they may verify a
// signature (pkg/signing's verifiers) but make no signer and write no
// registry.
var surfaces = append([]string{"internal/cli/dashboard", "internal/cli/mcp"}, signerFree...)

// signerMakers are the pkg/signing calls that make a key or a signer: what
// a surface would need to sign anything itself.
var signerMakers = []string{"Keyed", "Keyless", "LoadKey", "KMS", "FromPrivateKey", "NewKeypair"}

// registryWrites are the oras calls that write a registry.
var registryWrites = map[string][]string{"oras": {"Copy", "Tag", "PushBytes", "TagBytes", "TagN", "ExtendedCopy"}}

// signerCallers are the files outside pkg/signing, internal/app and cmd/
// that make a signer, each with why. Each signs an artifact that is no
// block (a bundle push, a targets snapshot, an inferred contract, a
// person's keyless approval) and is a command a person runs.
var signerCallers = map[string]string{
	"internal/cli/push.go":                     "pacto push --sign-key signs the bundle digest it pushes",
	"internal/cli/key.go":                      "pacto key generate reads the algorithm of the key it wrote; it signs nothing",
	"internal/cli/delivery_targets.go":         "pacto delivery targets publish signs the targets snapshot with the operator's key",
	"internal/cli/fleet_publish_inferred.go":   "pacto fleet publish-inferred signs an inferred contract for an installation without an operator",
	"internal/cli/delivery_approve_keyless.go": "pacto delivery approve signs a person's decision keyless, with that person's own login",
	"internal/cli/fleet_audit.go":              "pacto dashboard --audit-checkpoint-key signs the Audit log index checkpoints with the installation's key",
	"internal/sandbox/sandbox.go":              "pacto sandbox (and cmd/seedregistry) signs the starter catalog and the seed's platform documents with throwaway keys it generates for an in-memory registry",
}

// signerHome says rel may make a signer by its place: the signing package,
// the kernel's planners and engine, the build tools, and the operator,
// which signs what it publishes with its own key on reconcile, for no
// caller.
func signerHome(rel string) bool {
	return slices.ContainsFunc([]string{"pkg/signing/", "internal/app/", "cmd/", "integrations/kubernetes/"}, func(p string) bool { return strings.HasPrefix(rel, p) })
}

// TestEveryWritePathGoesThroughBlock: no block write leaves Pacto but
// through the kernel. The write calls live only in pkg/block and the
// planners (internal/app/block*.go), the MCP tools and the dashboard
// routes import no signer, and outside internal/app only the listed
// surfaces still call the engine entry points the planners wrap; an entry
// that no longer applies fails too.
func TestEveryWritePathGoesThroughBlock(t *testing.T) {
	fset, files := refusalFiles(t)
	seen, signers := map[string]bool{}, map[string]bool{}
	for _, f := range files {
		surface := slices.ContainsFunc(surfaces, func(p string) bool { return strings.HasPrefix(f.rel, p) })
		for _, imp := range f.file.Imports {
			if strings.HasSuffix(strings.Trim(imp.Path.Value, `"`), "/pkg/signing") && slices.ContainsFunc(signerFree, func(p string) bool { return strings.HasPrefix(f.rel, p) }) {
				t.Errorf("%s: imports pkg/signing: a block tool or route signs nothing itself, the kernel's planners do", fset.Position(imp.Pos()))
			}
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, isIdent := sel.X.(*ast.Ident); isIdent && slices.Contains(blockWrites[x.Name], sel.Sel.Name) && !blockFile(f.rel) {
				t.Errorf("%s: %s.%s writes a block outside the kernel: move the write into internal/app/block*.go behind a planner", fset.Position(n.Pos()), x.Name, sel.Sel.Name)
			}
			if x, isIdent := sel.X.(*ast.Ident); isIdent && surface && slices.Contains(registryWrites[x.Name], sel.Sel.Name) {
				t.Errorf("%s: %s.%s writes a registry from an MCP tool or a dashboard route: the kernel's planners push", fset.Position(n.Pos()), x.Name, sel.Sel.Name)
			}
			if x, isIdent := sel.X.(*ast.Ident); isIdent && x.Name == "signing" && slices.Contains(signerMakers, sel.Sel.Name) && !signerHome(f.rel) {
				signers[f.rel] = true
				if surface || signerCallers[f.rel] == "" {
					t.Errorf("%s: signing.%s makes a signer outside the kernel: sign through internal/app, or list a command a person runs in signerCallers", fset.Position(n.Pos()), sel.Sel.Name)
				}
			}
			if slices.Contains(legacyWrites, sel.Sel.Name) && legacyCaller(sel) && !strings.HasPrefix(f.rel, "internal/app/") {
				seen[f.rel] = true
				if legacyWriteCallers[f.rel] == "" {
					t.Errorf("%s: %s plans or writes a block around the kernel: call app.Service.BlockKernel", fset.Position(n.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
	for rel := range signerCallers {
		if !signers[rel] {
			t.Errorf("%s no longer makes a signer: drop it from signerCallers", rel)
		}
	}
	for rel := range legacyWriteCallers {
		if !seen[rel] {
			t.Errorf("%s no longer calls the engine entry points: drop it from legacyWriteCallers", rel)
		}
	}
}

// legacyCaller says sel reaches an app.Service method: a method expression
// on (*app.Service), or a call on a value named svc (svc, m.svc, d.svc).
func legacyCaller(sel *ast.SelectorExpr) bool {
	switch x := sel.X.(type) {
	case *ast.ParenExpr:
		star, ok := x.X.(*ast.StarExpr)
		return ok && typeName(star.X) == "Service"
	case *ast.Ident:
		return x.Name == "svc"
	case *ast.SelectorExpr:
		return x.Sel.Name == "svc"
	}
	return false
}
