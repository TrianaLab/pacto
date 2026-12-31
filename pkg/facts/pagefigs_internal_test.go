package facts

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/internal/fleetgen"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/vuln"
)

// TestPagePartsOverDetails runs every page part over a detail that carries
// each list a page draws: each counts the rows of its own list, its filter
// keeps exactly its rows, and an absent list counts none.
func TestPagePartsOverDetails(t *testing.T) {
	claim := func(req bool, rs string) fleet.DeclaredClaimsPreview {
		return fleet.DeclaredClaimsPreview{Items: []fleet.DeclaredClaim{{Required: req, RangeStatus: rs}}}
	}
	r := &fleet.RevisionDetailData{
		ContractCompleteness: &fleet.ServiceCompleteness{Sections: []fleet.CompletenessSection{{CompletenessSection: contract.CompletenessSection{Section: "interfaces", State: "declared"}}, {CompletenessSection: contract.CompletenessSection{Section: "state", State: "missing"}}}},
		Interfaces:           fleet.InterfacesPreview{Items: []fleet.InterfaceSummary{{Name: "api", OperationsKnown: true, Operations: fleet.ToolsPreview{Total: 2}}, {Name: "events"}}},
		Dependencies: fleet.RelationshipsPreview{Items: []fleet.NeighborhoodEdge{{To: fleet.EntityRef{Key: "a"}, DeclaredClaims: claim(true, "satisfied")}, {To: fleet.EntityRef{Key: "b", Label: "b"}, DeclaredClaims: claim(false, "unsatisfied")},
			{To: fleet.EntityRef{Key: "pg", Offering: "postgres"}}}},
		UnresolvedDependencies: fleet.UnresolvedDependenciesPreview{Items: []fleet.UnresolvedDependency{{Ref: "oci://x"}}},
		Configurations: fleet.ConfigurationsPreview{Items: []fleet.ConfigurationSummary{{Name: "app", Values: fleet.RuntimePreview{Items: []fleet.RuntimeFact{{Key: "LOG", Value: "info"}, {Key: "KEY", Value: "${SECRET}"}, {Key: "EXTRA", Value: "vault://s/x"}}},
			Content: &fleet.SchemaContent{Properties: []schemax.Property{{Key: "LOG", Required: true}, {Key: "KEY"}}}}}},
		Policies:     fleet.PoliciesPreview{Items: []fleet.PolicySummary{{Name: "p"}}},
		Environments: fleet.EnvironmentsPreview{Items: []fleet.EnvironmentResult{{Name: "prod", Lifetime: "persistent"}, {Name: "pr-1", Lifetime: "temporary", Expired: true}}},
		Checks:       []contract.Check{{Name: "smoke"}},
		Validation:   fleet.FindingsPreview{Items: []fleet.ProductFinding{{Code: "X", Severity: "error"}, {Code: "Y", Severity: "warning"}}},
		Metadata:     fleet.RuntimePreview{Items: []fleet.RuntimeFact{{Key: "tier"}}},
		Limitations:  fleet.LimitationsPreview{Items: []fleet.Limitation{{Code: "NO_SBOM", Message: "no SBOM"}}},
		Declaration:  &fleet.DeclarationView{Accepted: []string{"dependencies[a].compatibility"}},
		Ownership:    &fleet.OwnershipInfo{Owner: "team-payments"},
		Provenance: fleet.RevisionProvenance{Bundle: &fleet.BundleProvenance{Acceptances: &fleet.RevisionAcceptances{Ranges: []fleet.RevisionAcceptance{{Fields: []string{"dependencies[b].compatibility"}}},
			Breaks: []fleet.RevisionAcceptance{{Provider: "ledger", Version: "3.0.0"}}}}},
	}
	want := map[string]int{"sections": 2, "sectionsDeclared": 1, "interfaces": 2, "operations": 2, "dependencies": 3, "dependenciesOptional": 1, "dependenciesUnresolved": 1,
		"dependenciesInRange": 1, "dependenciesOutOfRange": 1, "dependenciesRangeUnknown": 1, "needs": 2, "needsOptional": 1, "configurations": 1, "keys": 3, "secrets": 2,
		"props": 3, "propsRequired": 1, "propsSecret": 2, "policies": 1, "environments": 2, "environmentsPersistent": 1, "environmentsTemporary": 1, "environmentsExpired": 1,
		"checks": 1, "findings": 2, "errors": 1, "metadata": 1, "limitations": 1, "accepted": 2}
	wantPartCounts(t, "contract", contractParts, r, want)
	if len(want) != len(contractParts) {
		t.Errorf("%d contract parts, %d checked", len(contractParts), len(want))
	}
	empty := &fleet.RevisionDetailData{}
	for k, p := range contractParts {
		if n := len(p.rows(empty)); n != 0 {
			t.Errorf("contract.%s over nothing = %d", k, n)
		}
	}
	if rows, known := acceptedBreaks(r); !known || !slices.Equal(rows, []string{"ledger@3.0.0"}) {
		t.Errorf("acceptedBreaks = %v %v", rows, known)
	}
	if _, known := acceptedBreaks(empty); known {
		t.Error("unread acceptances are unknown")
	}
	// the fields: the pacto.yaml's own (owner, each dependency), accepted where a record names one; the service's
	// provenance when the revision is its current one
	if got := contractFields(r, "accepted"); !slices.Equal(got, []string{"dependencies[b].compatibility"}) {
		t.Errorf("accepted fields = %v", got)
	}
	if got := fieldRows(nil, "k", r, ""); len(got) != 4 {
		t.Errorf("fields = %v", got)
	}
	sd := &fleet.ServiceDetailData{CurrentRevision: &fleet.EntityRef{Key: "k"}, Fields: &fleet.FieldsPreview{Items: []fleet.FieldProvenance{{Field: "service.owner", Provenance: "attested"}, {Field: "x", Provenance: "inferred"}}}}
	if got := fieldRows(sd, "k", r, "attested"); !slices.Equal(got, []string{"service.owner"}) {
		t.Errorf("attested fields = %v", got)
	}
	if got := fieldRows(sd, "other", r, "attested"); len(got) != 0 {
		t.Errorf("an earlier revision reads its own pacto.yaml: %v", got)
	}
	// a service page
	p := &svcPage{d: &fleet.ServiceDetailData{Deployments: fleet.RefPreview{Items: []fleet.EntityRef{{Key: "t1", Status: "NonCompliant", Environment: "prod"}, {Key: "t2"}, {Key: "t3", Status: "Warning", Environment: "prod"}}},
		ContractCompleteness: r.ContractCompleteness, Sources: fleet.RefPreview{Items: []fleet.EntityRef{{Key: "s"}}}, Capabilities: fleet.StringsPreview{Items: []string{"c"}},
		Limitations:            fleet.AttributedLimitationsPreview{Items: []fleet.AttributedLimitation{{Limitation: fleet.Limitation{Code: "L"}}}},
		Relationships:          fleet.RelationshipsPreview{Items: []fleet.NeighborhoodEdge{{Relation: "dependency", To: fleet.EntityRef{Key: "a"}}, {Relation: "runs", To: fleet.EntityRef{Key: "x"}}}},
		UnresolvedDependencies: r.UnresolvedDependencies}, rv: r}
	swant := map[string]int{"targets": 3, "targetsNonCompliant": 1, "targetsUnknown": 1, "targetsWarning": 1, "sections": 2, "sectionsDeclared": 1, "sources": 1, "capabilities": 1, "limitations": 1,
		"dependencies": 2, "environmentsObserved": 1, "targetsNoEnvironment": 1, "environmentsDeclared": 2, "environmentsPersistent": 1, "environmentsTemporary": 1, "environmentsExpired": 1}
	wantPartCounts(t, "service", serviceParts, p, swant)
	pl := placementRows([]placed{{t: fleet.EntityRef{Key: "c/a/Deployment/x", Environment: "prod", Status: "NonCompliant"}, cluster: "c", ns: "a"}, {t: fleet.EntityRef{Key: "c/b/Deployment/x", Environment: "prod", Status: "Warning"}, cluster: "c", ns: "b"},
		{t: fleet.EntityRef{Key: "c/n/Deployment/y"}, cluster: "c", ns: "n"}, {t: fleet.EntityRef{Key: "c/n/Deployment/z", Status: "Compliant"}, cluster: "c", ns: "n"}})
	if want := []string{"prod\t\tc\tc/a/Deployment/x\t2\t1\t1\t0", "\tn\tc\tc/n/Deployment/y\t2\t0\t0\t1"}; !slices.Equal(pl, want) {
		t.Errorf("placements group by environment, else namespace, and cluster: %q", pl)
	}
	if got := serviceParts["environmentsObserved"].rows(p); !slices.Equal(got, []string{"prod\tNonCompliant\tt1"}) {
		t.Errorf("observed environments name the worst target of each: %q", got)
	}
	if n := len(serviceParts["environmentsExpired"].rows(&svcPage{d: &fleet.ServiceDetailData{}})); n != 0 {
		t.Errorf("no page revision: %d", n)
	}
	// a target
	td := &fleet.TargetDetailData{Findings: fleet.FindingsPreview{Items: []fleet.ProductFinding{{Code: "A", Severity: "error"}, {Code: "A", Severity: "warning"}, {Code: "B", Severity: "warning"}}},
		Limitations: fleet.LimitationsPreview{Items: []fleet.Limitation{{Code: "L"}}}}
	twant := map[string]int{"findings": 3, "errors": 1, "warnings": 2, "findingKinds": 2, "limitations": 1}
	wantPartCounts(t, "target", targetParts, td, twant)
	if got := findingsOfCode(td, "A"); len(got) != 2 {
		t.Errorf("findings of A = %v", got)
	}
}

// wantPartCounts holds the rows each part of a page counts over v to want.
func wantPartCounts[T any](t *testing.T, page string, parts map[string]part[T], v *T, want map[string]int) {
	t.Helper()
	for k, p := range parts {
		if got := len(p.rows(v)); got != want[k] {
			t.Errorf("%s.%s = %d, want %d", page, k, got, want[k])
		}
	}
}

// TestAdvisoryAndOfferingParts: an advisory's populations, its owners and
// production (unknown when no target names its environment), and an
// offering's environments, over the items the fleet's answers carry.
func TestAdvisoryAndOfferingParts(t *testing.T) {
	items := []fleet.AffectedItem{
		{Service: "a", ServiceKey: "a", Status: "affected", Owner: "pay", RunsIn: []fleet.AffectedTarget{{Environment: "prod"}}, Production: true},
		{Service: "a", ServiceKey: "a", Status: "affected"},
		{Service: "b", ServiceKey: "b", Status: "underInvestigation", Owner: "pay", RunsIn: []fleet.AffectedTarget{{Environment: "staging"}}},
		{Service: "c", ServiceKey: "c", Status: "affected"},
		{Service: "d", ServiceKey: "d", Status: "notAffected"},
		{Service: "e", ServiceKey: "e", Status: "notFound"},
		{Service: "f", ServiceKey: "f", Status: "unknown"},
	}
	want := map[string][]string{"affected": {"a", "b", "c"}, "running": {"a", "b"}, "runningElsewhere": {"b"}, "idle": {"c"}, "vex": {"d"}}
	for k, keep := range cveParts {
		if got := cvePick(items, keep); !slices.Equal(got, want[k]) {
			t.Errorf("cve.%s = %v, want %v", k, got, want[k])
		}
	}
	if got := noSBOMOf(append(items, fleet.AffectedItem{ServiceKey: "g", Status: "unknown", Reason: vuln.ReasonNoSbom}, fleet.AffectedItem{ServiceKey: "g", Status: "unknown", Reason: vuln.ReasonNoSbom})); !slices.Equal(got, []string{"g"}) {
		t.Errorf("missing SBOM = %v", got)
	}
	if got := ownersOf(items); !slices.Equal(got, []string{"pay"}) {
		t.Errorf("owners = %v", got)
	}
	if rows, known := productionOf(items); !known || !slices.Equal(rows, []string{"a"}) {
		t.Errorf("production = %v %v", rows, known)
	}
	if _, known := productionOf([]fleet.AffectedItem{{Service: "x", ServiceKey: "x", Status: "affected", RunsIn: []fleet.AffectedTarget{{}}}}); known {
		t.Error("no environment named is unknown")
	}
	d := &fleet.EntityDetail{Offering: &fleet.OfferingDetailData{Availability: fleet.Availability{ByEnvironment: []fleet.EnvironmentAvailability{{Environment: "prod", State: fleet.AvailabilityAvailable},
		{Environment: "staging", State: fleet.AvailabilityDegraded, Partial: true}, {State: fleet.AvailabilityAvailable}, {Environment: "dev", State: fleet.AvailabilityUnknown}}}}}
	owant := map[string][]string{"runsIn": {"prod", "staging"}, "uncertain": {"staging", "unnamed #3", "dev"}, "unplaced": {"unnamed #3"}}
	for k, keep := range offeringParts {
		if got := availRows(d, keep); !slices.Equal(got, owant[k]) {
			t.Errorf("offering.%s = %v, want %v", k, got, owant[k])
		}
	}
	if availRows(nil, offeringParts["runsIn"]) != nil || availRows(&fleet.EntityDetail{}, offeringParts["runsIn"]) != nil {
		t.Error("no offering detail is no environment")
	}
	if got := byCount(map[string]int{"b": 1, "a": 1, "c": 3}); !slices.Equal(got, []string{"c", "a", "b"}) {
		t.Errorf("byCount = %v", got)
	}
	if rangeOf(fleet.NeighborhoodEdge{}) != "unknown" || !required(fleet.NeighborhoodEdge{}) {
		t.Error("a dependency with no declared claim is unknown and required")
	}
}

// TestLiveParts: a Stage's promotions, the changes waiting at a ladder step,
// a data box's asks and the step and ladder figures over Live, with every
// reader failing or answering nothing.
func TestLiveParts(t *testing.T) {
	boom := errors.New("down")
	stages := []Stage{{Service: "a", Environment: "prod", Namespace: "ns", Name: "st"}}
	l := &Live{Offers: func(string) ([]Stage, error) { return stages, nil },
		History: func(string, string, string) ([]Change, error) {
			return []Change{{Operation: "1", Type: "promote", Refused: true}, {Operation: "2"}, {Operation: "3", Type: "freeze"}}, nil
		}}
	in := Input{Live: l}
	checkStagePromotions(t, l, in, boom)
	checkStepWaiting(t, l, in, boom, stages)
	checkBoxAsked(t, l, in, boom)
	checkStepAndLadderReads(t, l, in, boom)
}

// checkStagePromotions: a Stage's promotions and those refused, with the history reader failing or absent.
func checkStagePromotions(t *testing.T, l *Live, in Input, boom error) {
	t.Helper()
	if rows, known, _ := stagePromotions(false)(in, Scope{Object: "a/prod"}); !known || len(rows) != 2 {
		t.Errorf("promotions = %v %v", rows, known)
	}
	if rows, _, _ := stagePromotions(true)(in, Scope{Object: "a/prod"}); len(rows) != 1 {
		t.Errorf("refused = %v", rows)
	}
	if rows, known, _ := stagePromotions(false)(in, Scope{Object: "a/dev"}); !known || rows != nil {
		t.Errorf("no Stage there: %v %v", rows, known)
	}
	l.History = func(string, string, string) ([]Change, error) { return nil, boom }
	if _, _, err := stagePromotions(false)(in, Scope{Object: "a/prod"}); err == nil {
		t.Error("a failing history is an error")
	}
	l.History = nil
	if _, known, _ := stagePromotions(false)(in, Scope{Object: "a/prod"}); known {
		t.Error("no history reader is unknown")
	}
}

// checkStepWaiting: the changes waiting at a ladder step: the decisions into its last environment of the ladder's services.
func checkStepWaiting(t *testing.T, l *Live, in Input, boom error, stages []Stage) {
	t.Helper()
	pm := map[string]any{"ladders": []any{map[string]any{"name": "main", "path": []any{"staging", "prod"}}}}
	l.Blocks = func(string) ([]Block, error) { return []Block{{Name: "platform-map", Values: pm}}, nil }
	l.Stages = func() ([]Stage, error) { return stages, nil }
	l.Decisions = func() ([]Decision, error) {
		return []Decision{{Service: "a", Environment: "prod", Name: "op"}, {Service: "b", Environment: "prod"}, {Service: "a", Environment: "staging"}}, nil
	}
	if rows, known, err := stepWaiting(in, Scope{Object: "main/staging>prod"}); err != nil || !known || len(rows) != 1 {
		t.Errorf("waiting = %v %v %v", rows, known, err)
	}
	// under a Showing, the services that scope holds (R17-01): a read of them that fails is no answer
	ek := entityKeys
	entityKeys = func(*fleet.Query, fleet.EntityFilter) ([]string, error) { return nil, boom }
	inQ := in
	inQ.Q = fleet.NewQuery(&fleet.FleetSnapshot{})
	if _, _, err := stepWaiting(inQ, Scope{Object: "main/staging>prod", Team: "team:x"}); err == nil {
		t.Error("a Showing whose services could not be read is no answer")
	}
	entityKeys = ek
	l.Decisions = func() ([]Decision, error) { return nil, boom }
	if _, known, _ := stepWaiting(in, Scope{Object: "main/staging>prod"}); known {
		t.Error("failing decisions are no answer")
	}
}

// checkBoxAsked: a data box asked on: every operation but a backup, in each environment its Stages deliver to.
func checkBoxAsked(t *testing.T, l *Live, in Input, boom error) {
	t.Helper()
	l.Box = func(svc, cfg, env string) (*fleet.BackupsView, error) {
		switch cfg {
		case "broken":
			return nil, boom
		case "none":
			return nil, nil
		}
		return &fleet.BackupsView{Pending: []fleet.PendingOperation{{Namespace: "ns", Name: "r", Type: "restore"}, {Type: "backup"}}}, nil
	}
	if rows, _, _ := boxAsked(true)(in, Scope{Object: "a/db"}); !slices.Equal(rows, []string{"prod"}) {
		t.Errorf("askedIn = %v", rows)
	}
	if rows, known, _ := boxAsked(false)(in, Scope{Object: "a/none"}); !known || rows != nil {
		t.Errorf("a box with no view asks nothing: %v %v", rows, known)
	}
	if _, _, err := boxAsked(false)(in, Scope{Object: "a/broken"}); err == nil {
		t.Error("a failing backups read is an error")
	}
	l.Offers = func(string) ([]Stage, error) { return nil, boom }
	if rows, _, _ := boxAsked(false)(in, Scope{Object: "a/db"}); len(rows) != 1 {
		t.Errorf("with no Stages read, the box's own environment: %v", rows)
	}
	offers := l.Offers
	l.Offers = nil
	if rows, _, _ := boxAsked(false)(in, Scope{Object: "a/db"}); len(rows) != 1 {
		t.Errorf("with no Stages reader, the box's own environment: %v", rows)
	}
	l.Offers = offers
}

// checkStepAndLadderReads: the step and ladder figures with their readers failing, and a ladder step a change holds
// or Pacto cannot tell.
func checkStepAndLadderReads(t *testing.T, l *Live, in Input, boom error) {
	t.Helper()
	l.Steps = func(string) ([]Step, error) { return nil, boom }
	if _, _, err := stepChecks(func(StepGate) bool { return true })(in, Scope{Object: "a/prod"}); err == nil {
		t.Error("a failing step read is an error")
	}
	l.Ladders = func() ([]Ladder, error) { return nil, boom }
	if _, _, err := ladderChecks(func(LadderGate) bool { return true })(in, Scope{Object: "main/staging>prod"}); err == nil {
		t.Error("a failing ladders read is an error")
	}
	for gates, want := range map[string]string{"unknown": "unknown", "holding": "warn", "clear": "ok"} {
		l.Ladders = func() ([]Ladder, error) {
			return []Ladder{{Name: "main", Steps: []LadderStep{{From: "staging", To: "prod", Gates: []LadderGate{{Type: "check", State: gates}}}}}}, nil
		}
		if rows, _, _ := ladderTone(in, Scope{Object: "main/staging>prod"}); len(rows) != 1 || rows[0] != want {
			t.Errorf("%s: tone %v", gates, rows)
		}
	}
}

// TestDetailAndDrillReadsFail: a page fact over a detail the fleet refuses,
// and a drill whose findings read fails, are errors; stale or unknown
// evidence is a finding Pacto cannot tell, listed under evidence.
func TestDetailAndDrillReadsFail(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(20, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	var name, key string
	for _, sv := range q.SnapshotForSerialization().Services {
		if !sv.Template && !sv.Inferred() {
			name, key = sv.Name, string(sv.Key)
			break
		}
	}
	ed, ai := entityDetail, attentionItems
	defer func() { entityDetail, attentionItems = ed, ai }()
	entityDetail = func(*fleet.Query, fleet.EntityKind, string) (*fleet.EntityDetail, error) {
		return nil, errors.New("down")
	}
	if _, _, err := serviceDetail(q, name); err == nil {
		t.Error("a service detail that cannot be read is an error")
	}
	entityDetail = ed
	attentionItems = func(*fleet.Query, fleet.AttentionFilter) ([]fleet.AttentionItem, error) {
		return nil, errors.New("down")
	}
	if _, err := drillOf("error")(fleet.NewQuery(snap), Scope{Object: "checks:" + name + ":runtime"}); err == nil {
		t.Error("a drill whose findings cannot be read is an error")
	}
	attentionItems = func(*fleet.Query, fleet.AttentionFilter) ([]fleet.AttentionItem, error) {
		return []fleet.AttentionItem{{Service: key, Category: "stale", Severity: "warning", Summary: "a"}, {Service: key, Category: "unknown", Severity: "error", Summary: "b"},
			{Service: key, Category: "stale", Severity: "notice", Summary: "c"}}, nil
	}
	rows, err := drillOf("unknown")(fleet.NewQuery(snap), Scope{Object: "checks:" + name + ":evidence"})
	if err != nil || len(rows) != 3 {
		t.Errorf("stale and unknown evidence are findings Pacto cannot tell: %v %v", rows, err)
	}
}

// TestFoundRowNamesTheOnlyService (R11-01): the found-running row of todo.review names the service when it is the only
// one, so its link opens that service's declare door; several are counted, none is no row.
func TestFoundRowNamesTheOnlyService(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 40, 0, 0, time.UTC)
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }}, fleet.NewMemorySource("g", fleet.SourceKindKubernetes, fleetgen.Collection(20, 1, now)))
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	var sv *fleet.ServiceRecord
	for _, s := range q.SnapshotForSerialization().Services {
		sv = s
		break
	}
	if got := foundRow(q, []string{string(sv.Key)}); got != "review:found 1 "+string(sv.Key)+" "+sv.Name {
		t.Errorf("one: %q", got)
	}
	if got := foundRow(q, []string{"a", "b"}); got != "review:found 2" {
		t.Errorf("two: %q", got)
	}
	if got := foundRow(q, nil); got != "" {
		t.Errorf("none: %q", got)
	}
}
