package mcp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/internal/testutil"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/impact"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// publishedInvoices is a folder holding invoices 0.3.0 as published.
func publishedInvoices(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "invoices")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	raw := "pactoVersion: \"2.6\"\nservice:\n  name: invoices\n  version: 0.3.0\n  owner: {team: billing}\n"
	if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// preview is the edit that declares pr-482, expiring tomorrow.
func preview() map[string]any {
	return map[string]any{"add_environments": []any{map[string]any{"name": "pr-482", "lifetime": "temporary", "expires": "2026-12-08T12:00:00Z"}}}
}

// TestRevisionEditorEditsThePublishedFolder: the editor runs pacto_edit's
// engine on the revision's folder with the edit's typed fields, writes the
// edited files there and answers the changes; with no snapshot the impact
// is unknown, never none.
func TestRevisionEditorEditsThePublishedFolder(t *testing.T) {
	dir := publishedInvoices(t)
	got, err := RevisionEditor(nil, nil)(t.Context(), dir, preview(), nil)
	if err != nil {
		t.Fatal(err)
	}
	r := got.(RevisionEdit)
	if len(r.Changes) == 0 || !strings.Contains(strings.Join(r.Changes, "\n"), "pr-482") || r.Impact != nil || r.ImpactUnknown != noSnapshot {
		t.Fatalf("%+v", r)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "pacto.yaml"))
	if !strings.Contains(string(raw), "pr-482") || !strings.Contains(string(raw), "2026-12-08T12:00:00Z") {
		t.Fatalf("the folder was not edited:\n%s", raw)
	}
	if _, err := RevisionEditor(nil, nil)(t.Context(), dir, preview(), nil); err == nil || !strings.Contains(err.Error(), "already declared") {
		t.Fatalf("an environment declared twice: %v", err)
	}
}

// TestRevisionEditorImpact: with a snapshot the edit's impact is analysed
// over it between the published folder and the edited one; an analysis that
// fails says why the impact is unknown.
func TestRevisionEditorImpact(t *testing.T) {
	q := testutil.HandoverQuery(t)
	snap := q.SnapshotForSerialization()
	held, err := q.GetService("invoices")
	if err != nil {
		t.Fatal(err)
	}
	var asked ImpactRequest
	analyse := func(_ context.Context, s *fleet.FleetSnapshot, req ImpactRequest) (*impact.Result, error) {
		if s != snap {
			t.Errorf("analysed over %p, want %p", s, snap)
		}
		asked = req
		return &impact.Result{Service: "invoices", Classification: "NON_BREAKING"}, nil
	}
	dir := publishedInvoices(t)
	got, err := RevisionEditor(nil, analyse)(t.Context(), dir, preview(), snap)
	if r, _ := got.(RevisionEdit); err != nil || r.Impact == nil || r.Impact.Classification != "NON_BREAKING" || r.ImpactUnknown != "" ||
		asked.OldRef != dir || asked.NewRef == dir || asked.NewDirName != "invoices" || asked.Domain != held.Service.Domain {
		t.Fatalf("%+v %v %+v", got, err, asked)
	}
	fails := func(context.Context, *fleet.FleetSnapshot, ImpactRequest) (*impact.Result, error) {
		return nil, errors.New("no consumers read")
	}
	got, err = RevisionEditor(nil, fails)(t.Context(), publishedInvoices(t), preview(), &fleet.FleetSnapshot{})
	if r, _ := got.(RevisionEdit); err != nil || r.Impact != nil || !strings.Contains(r.ImpactUnknown, "no consumers read") {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestRevisionEditorRefusals: a field of another type is ArgumentInvalid at
// its key, one pacto_edit does not take ArgumentInvalid at edit, and a
// contract reached by a local reference ExecuteNeedsStdio at its field.
func TestRevisionEditorRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		set  map[string]any
		code refusal.Code
		path string
	}{
		"string array": {map[string]any{"add_environments": `[{"name":"x"}]`}, refusal.ArgumentInvalid, "edit.add_environments"},
		"unknown key":  {map[string]any{"path": "/etc"}, refusal.ArgumentInvalid, "edit"},
		"configuration": {map[string]any{"add_configuration_refs": []any{map[string]any{"ref": "../pg"}}},
			refusal.ExecuteNeedsStdio, "edit.add_configuration_refs[0].ref"},
		"dependency": {map[string]any{"add_dependencies": []any{map[string]any{"name": "a", "ref": "oci://r/a"}, map[string]any{"ref": "file://../b"}}},
			refusal.ExecuteNeedsStdio, "edit.add_dependencies[1].ref"},
		"policy":      {map[string]any{"add_policy_refs": []any{map[string]any{"ref": "policies/p"}}}, refusal.ExecuteNeedsStdio, "edit.add_policy_refs[0].ref"},
		"environment": {map[string]any{"add_environments": []any{map[string]any{"name": "e", "offering": map[string]any{"ref": "../vc"}}}}, refusal.ExecuteNeedsStdio, "edit.add_environments[0].offering.ref"},
	} {
		_, err := RevisionEditor(nil, nil)(t.Context(), publishedInvoices(t), tc.set, nil)
		if r, ok := refusal.As(err); !ok || r.Code != tc.code || r.Path != tc.path {
			t.Errorf("%s: %v", name, err)
		}
	}
	// An external dependency with no ref and an empty ref reach validation,
	// which refuses the edited contract as ContractInvalid.
	_, err := RevisionEditor(nil, nil)(t.Context(), publishedInvoices(t), map[string]any{"add_configuration_refs": []any{map[string]any{"name": "db"}}}, nil)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ContractInvalid || !strings.Contains(r.Message, "edited contract fails validation") {
		t.Fatalf("an empty ref: %v", err)
	}
}

// TestServiceEditPathsArePactoEditArguments: every field a published
// service's edit sets but attach, which the service planner resolves, is an
// argument of pacto_edit's, and every argument of pacto_edit's but the
// folder, the dry run and the name is one.
func TestServiceEditPathsArePactoEditArguments(t *testing.T) {
	props := editTool().InputSchema.(map[string]any)["properties"].(map[string]any)
	paths := slices.DeleteFunc(slices.Clone(block.ServiceEditPaths), func(p string) bool { return p == block.AttachPath })
	for _, p := range paths {
		if _, ok := props[p]; !ok {
			t.Errorf("%s is no pacto_edit argument", p)
		}
	}
	if len(props)-3 != len(paths) {
		t.Errorf("pacto_edit takes %d arguments, the service edit %d (path, dry_run and name excluded)", len(props), len(paths))
	}
}

// TestCreatePromptOnADraftServer: a server that plans service drafts and
// serves no pacto_edit adds the offering as a draft of the published
// service, then plans the provision.
func TestCreatePromptOnADraftServer(t *testing.T) {
	served := func(name string) bool { return name != "pacto_edit" && name != "pacto_check" }
	text := strings.Join(flowPrompts[0].text(map[string]string{"service": "orders"}, served), "\n")
	if !strings.Contains(text, "pacto_block_plan with kind service, name orders and edit {add_configuration_refs") || strings.Contains(text, "pacto_edit") ||
		!strings.Contains(text, "Plan the provision") {
		t.Fatalf("%s", text)
	}
}

// TestAtRegistry: an unknown impact published to a registry names the step
// that answers it; a known impact, or no registry, stays as it is.
func TestAtRegistry(t *testing.T) {
	r := RevisionEdit{ImpactUnknown: noSnapshot}.AtRegistry("r/acme").(RevisionEdit)
	if r.ImpactNext == nil || r.ImpactNext.CLI != "pacto block list --registry r/acme --kind service" ||
		!strings.Contains(r.ImpactNext.MCP, "--index r/acme/pacto-index --registry r/acme") {
		t.Fatalf("%+v", r.ImpactNext)
	}
	if r := (RevisionEdit{ImpactUnknown: noSnapshot}).AtRegistry("").(RevisionEdit); r.ImpactNext != nil {
		t.Fatalf("no registry: %+v", r.ImpactNext)
	}
	if r := (RevisionEdit{}).AtRegistry("r/acme").(RevisionEdit); r.ImpactNext != nil {
		t.Fatalf("known impact: %+v", r.ImpactNext)
	}
}

// TestAtEditVersionLeavesWhatItCannotRaise: a stage whose contracts are
// missing or do not parse, a version the edit cannot take, or one already
// at the edit's version stays as staged.
func TestAtEditVersionLeavesWhatItCannotRaise(t *testing.T) {
	staged := func(raw string) string {
		dir := t.TempDir()
		if raw != "" {
			if err := os.WriteFile(filepath.Join(dir, "pacto.yaml"), []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	invoices := "pactoVersion: \"2.6\"\nservice:\n  name: invoices\n  version: 0.3.0\n  owner: {team: billing}\n"
	for name, tc := range map[string]struct {
		old, staged string
		set         any
	}{
		"missing":        {"", invoices, nil},
		"unparseable":    {"service: [", invoices, nil},
		"version down":   {invoices, invoices, "0.0.1"},
		"already raised": {invoices, strings.Replace(invoices, "0.3.0", "0.3.1", 1), nil},
	} {
		oldDir, newDir := staged(tc.old), staged(tc.staged)
		atEditVersion(t.Context(), oldDir, newDir, tc.set)
		if raw, _ := os.ReadFile(filepath.Join(newDir, "pacto.yaml")); string(raw) != tc.staged {
			t.Errorf("%s: the stage changed:\n%s", name, raw)
		}
	}
}
