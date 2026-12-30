package block

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"gopkg.in/yaml.v3"
)

const lifecycleContract = `pactoVersion: "2.2"
service:
  name: pay
  version: 1.4.2 # current
dependencies:
  - name: ledger
    ref: oci://r/ledger
    compatibility: ^1.0.0
  - name: postgresql
    ref: oci://r/postgresql
`

func TestLifecycleDraft(t *testing.T) {
	day := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	retire, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Action: ActionRetire, Version: "1.4.2"}, day)
	if err != nil {
		t.Fatal(err)
	}
	got := string(retire.Declarations)
	for _, want := range []string{"version: 1.5.0 # current", "lifecycle:\n    deprecated: \"2026-12-03\"\n    sunset: \"2026-12-03\"", "name: postgresql", `pactoVersion: "2.4"`} {
		if !strings.Contains(got, want) {
			t.Errorf("retire draft lacks %q:\n%s", want, got)
		}
	}
	if retire.IntentDigest == "" || retire.Files[contractFile] == nil {
		t.Errorf("a draft names its intent and file: %+v", retire)
	}
	edit, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: map[string]any{"service.lifecycle.deprecated": "2026-12-01", "dependencies.postgresql": nil}}}, day)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(edit.Declarations); strings.Contains(got, "postgresql") || !strings.Contains(got, "deprecated: \"2026-12-01\"") || strings.Contains(got, "sunset") {
		t.Errorf("deprecate and drop draft:\n%s", got)
	}
	for _, set := range []map[string]any{{"dependencies.ghost": nil}, {"dependencies.ledger": "x"}, {"service.lifecycle.sunset": 3}} {
		if _, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: set}}, day); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: want ArgumentInvalid, got %v", set, err)
		}
	}
	if !LifecycleChange(Change{Action: ActionRetire}) || LifecycleChange(Change{Edit: &Edit{Values: map[string]any{"a": 1}}}) {
		t.Error("LifecycleChange: a retire or a set path, never values")
	}
}

// TestLifecycleChangeTakesOnlyLifecyclePaths: a set path outside
// ServiceLifecyclePaths, such as a pacto_edit field, is the revision edit's.
func TestLifecycleChangeTakesOnlyLifecyclePaths(t *testing.T) {
	set := func(m map[string]any) Change { return Change{Edit: &Edit{Set: m}} }
	if !LifecycleChange(set(map[string]any{"service.owner.team": "a", "dependencies.ledger": nil})) ||
		LifecycleChange(set(map[string]any{"summary": "x"})) || LifecycleChange(set(map[string]any{"service.summary": "x", "summary": "x"})) {
		t.Error("LifecycleChange: only lifecycle paths; a pacto_edit field is the revision edit's")
	}
}

// TestLifecycleDraftOwner: a published service's next version reassigns its
// owner (team, dri) and adds, changes or removes its contact routes
// (service.owner.contacts, the whole list), null dropping a field and an
// owner left with none dropped whole.
func TestLifecycleDraftOwner(t *testing.T) {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	draft := func(set map[string]any) (string, error) {
		p, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: set}}, day)
		return string(p.Declarations), err
	}
	got, err := draft(map[string]any{"service.owner.team": "billing", "service.owner.contacts": []any{map[string]any{"type": "chat", "value": "#billing", "purpose": "oncall"}}})
	if err != nil || !strings.Contains(got, "    team: billing\n") || !strings.Contains(got, "    contacts:\n      - type: chat\n        value: '#billing'\n        purpose: oncall") || !strings.Contains(got, "version: 1.5.0") {
		t.Fatalf("reassign and route:\n%s %v", got, err)
	}
	if !slices.Contains(ServiceLifecyclePaths, "service.owner.team") || !slices.Contains(ServiceLifecyclePaths, "service.owner.contacts") {
		t.Fatalf("the owner paths are edit paths: %v", ServiceLifecyclePaths)
	}
	if got, err := draft(map[string]any{"service.summary": "Card payments"}); err != nil || !strings.Contains(got, "  summary: Card payments\n") {
		t.Fatalf("summary:\n%s %v", got, err)
	}
	owned := strings.Replace(lifecycleContract, "  version: 1.4.2 # current\n", "  version: 1.4.2 # current\n  owner:\n    team: pay\n    dri: ana\n", 1)
	p, err := LifecycleDraft([]byte(owned), Change{Name: "pay", Edit: &Edit{Set: map[string]any{"service.owner.dri": nil}}}, day)
	if got := string(p.Declarations); err != nil || strings.Contains(got, "dri") || !strings.Contains(got, "team: pay") {
		t.Fatalf("drop the dri:\n%s %v", got, err)
	}
	p, err = LifecycleDraft([]byte(owned), Change{Name: "pay", Edit: &Edit{Set: map[string]any{"service.owner.dri": nil, "service.owner.team": nil}}}, day)
	if got := string(p.Declarations); err != nil || strings.Contains(got, "owner") {
		t.Fatalf("an owner with no field left goes:\n%s %v", got, err)
	}
}

// TestLifecycleDraftOwnerRefusals: an owner or summary edit of any other
// shape is ArgumentInvalid.
func TestLifecycleDraftOwnerRefusals(t *testing.T) {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	for _, set := range []map[string]any{{"service.owner.team": 3}, {"service.owner.contacts": "x"}, {"service.owner.contacts": []any{}},
		{"service.owner.contacts": []any{map[string]any{"type": "chat"}}}, {"service.owner.contacts": []any{map[string]any{"type": "chat", "value": "x", "extra": "y"}}}, {"service.owner.name": "x"},
		{"service.summary": 3}, {"service.summary": ""}} {
		if _, err := LifecycleDraft([]byte(lifecycleContract), Change{Name: "pay", Edit: &Edit{Set: set}}, day); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: want ArgumentInvalid, got %v", set, err)
		}
	}
}

// TestLifecycleDraftReplacesAndDrops: a set replaces what the contract
// declares where it is, a lifecycle left with no field goes, and a
// contract with no version Pacto can raise is ArgumentInvalid.
func TestLifecycleDraftReplacesAndDrops(t *testing.T) {
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	live := strings.Replace(lifecycleContract, "  version: 1.4.2 # current\n",
		"  version: 1.4.2 # current\n  summary: Pay\n  owner:\n    contacts:\n      - {type: chat, value: old}\n  lifecycle:\n    deprecated: \"2026-01-01\"\n    sunset: \"2027-01-01\"\n", 1)
	p, err := LifecycleDraft([]byte(live), Change{Name: "pay", Action: ActionRetire,
		Edit: &Edit{Set: map[string]any{"service.summary": nil, "service.owner.contacts": []any{map[string]any{"type": "chat", "value": "new"}}}}}, day)
	got := string(p.Declarations)
	if err != nil || strings.Contains(got, "summary") || strings.Contains(got, "old") || !strings.Contains(got, "value: new") ||
		!strings.Contains(got, `deprecated: "2026-01-01"`) || !strings.Contains(got, `sunset: "2026-12-05"`) {
		t.Fatalf("replace:\n%s %v", got, err)
	}
	p, err = LifecycleDraft([]byte(live), Change{Name: "pay", Edit: &Edit{Set: map[string]any{"service.lifecycle.deprecated": nil, "service.lifecycle.sunset": nil}}}, day)
	if got := string(p.Declarations); err != nil || strings.Contains(got, "lifecycle") {
		t.Fatalf("an empty lifecycle goes:\n%s %v", got, err)
	}
	for _, raw := range []string{"- a list", "pactoVersion: \"2.2\"\n", "service:\n  version: one\n", ":"} {
		if _, err := LifecycleDraft([]byte(raw), Change{Name: "pay", Action: ActionRetire}, day); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%q: want ArgumentInvalid, got %v", raw, err)
		}
	}
}

// TestLifecycleDraftAddDependency: a golden path's next version bundles one
// more offering (dependencies.<name> set to its ref and compatibility, #600
// M15l D4); a name it already declares, a ref that is no OCI reference and a
// service's own contract are refused.
func TestLifecycleDraftAddDependency(t *testing.T) {
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	gp := func(set map[string]any) (string, error) {
		p, err := LifecycleDraft([]byte(lifecycleContract), Change{Kind: KindGoldenPath, Name: "pay", Edit: &Edit{Set: set}}, day)
		return string(p.Declarations), err
	}
	got, err := gp(map[string]any{"dependencies.redis": map[string]any{"ref": "oci://r/redis", "compatibility": "^7.0.0"}})
	if err != nil || !strings.Contains(got, "  - name: redis\n    ref: oci://r/redis\n    required: true\n    compatibility: ^7.0.0") || !strings.Contains(got, "name: ledger") {
		t.Fatalf("add a bundled offering:\n%s %v", got, err)
	}
	for _, set := range []map[string]any{
		{"dependencies.ledger": map[string]any{"ref": "oci://r/ledger"}},
		{"dependencies.redis": map[string]any{"ref": "r/redis"}},
		{"dependencies.redis": map[string]any{"ref": "oci://r/redis", "compatibility": 7}},
	} {
		if _, err := gp(set); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: want ArgumentInvalid, got %v", set, err)
		}
	}
	if _, err := LifecycleDraft([]byte(lifecycleContract), Change{Kind: KindService, Name: "pay", Edit: &Edit{Set: map[string]any{"dependencies.redis": map[string]any{"ref": "oci://r/redis"}}}}, day); !isCode(err, refusal.ArgumentInvalid) {
		t.Errorf("a service adds a dependency through its own contract: want ArgumentInvalid, got %v", err)
	}
}

// TestLifecycleDraftCompatibility: a dependency's range is one line of the
// contract a published service's next version sets in place
// (dependencies.<name>.compatibility), so a Fix widens it without the
// folder; an empty or non-string range, or a dependency the contract does not
// declare, is refused.
func TestLifecycleDraftCompatibility(t *testing.T) {
	day := time.Date(2026, 12, 3, 22, 0, 0, 0, time.UTC)
	set := func(m map[string]any) Change { return Change{Kind: KindService, Name: "pay", Edit: &Edit{Set: m}} }
	if !LifecycleChange(set(map[string]any{"dependencies.ledger.compatibility": "^1.0.0 || ^2.0.0"})) {
		t.Fatal("a dependency's range is a lifecycle path")
	}
	got, err := LifecycleDraft([]byte(lifecycleContract), set(map[string]any{"dependencies.ledger.compatibility": "^1.0.0 || ^2.0.0", "dependencies.postgresql.compatibility": "^17.0.0"}), day)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"compatibility: ^1.0.0 || ^2.0.0", "ref: oci://r/postgresql\n    compatibility: ^17.0.0", "version: 1.5.0 # current"} {
		if !strings.Contains(string(got.Declarations), want) {
			t.Errorf("draft lacks %q:\n%s", want, got.Declarations)
		}
	}
	for _, m := range []map[string]any{{"dependencies.ghost.compatibility": "^1.0.0"}, {"dependencies.ledger.compatibility": ""}, {"dependencies.ledger.compatibility": 2}} {
		if _, err := LifecycleDraft([]byte(lifecycleContract), set(m), day); !isCode(err, refusal.ArgumentInvalid) {
			t.Errorf("%v: want ArgumentInvalid, got %v", m, err)
		}
	}
}

// TestAddDependencyStartsTheList: a contract with no dependencies gains the
// list with the bundled offering in it.
func TestAddDependencyStartsTheList(t *testing.T) {
	root := &yaml.Node{Kind: yaml.MappingNode}
	if err := addDependency(root, "bundles", "pg", map[string]any{"ref": "oci://reg.io/acme/pg"}); err != nil {
		t.Fatal(err)
	}
	if d := mapValue(root, "dependencies"); d == nil || len(d.Content) != 1 {
		t.Fatalf("dependencies = %+v", d)
	}
}

// TestRemovalAction: a delete always removes; a retire removes when it
// leaves no version and retires one otherwise.
func TestRemovalAction(t *testing.T) {
	for c, want := range map[struct {
		a    Action
		left bool
	}]string{{ActionDelete, true}: "removed", {ActionRetire, false}: "removed", {ActionRetire, true}: "retired"} {
		if got := RemovalAction(Change{Action: c.a}, c.left); got != want {
			t.Errorf("%s left=%v: %s, want %s", c.a, c.left, got, want)
		}
	}
}
