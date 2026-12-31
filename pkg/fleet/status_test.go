package fleet

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/finding"
	"github.com/trianalab/pacto/v5/pkg/readiness"
)

// stripFix is a hand-built snapshot for the status strip: every service
// starts valid, ready, healthy and compliant, and each test spoils one fact.
type stripFix struct{ snap *FleetSnapshot }

func newStripFix() stripFix {
	return stripFix{&FleetSnapshot{GeneratedAt: fixedNow(), Services: map[ServiceKey]*ServiceRecord{},
		Revisions: map[RevisionKey]*ContractRevision{}, Targets: map[TargetKey]*TargetRecord{}}}
}

// svc adds service name with one valid, ready revision and one compliant,
// healthy target.
func (f stripFix) svc(name string) (*ServiceRecord, *ContractRevision, *TargetRecord) {
	s := &ServiceRecord{Key: ServiceKey(name), Name: name, Declaration: DeclarationDeclared}
	r := &ContractRevision{Key: RevisionKey(name + "@sha256:1"), ServiceKey: s.Key, Service: name, Version: "1.0.0",
		validated: true, Valid: true,
		Contract: &contract.Contract{Service: contract.Service{Name: name, Owner: contract.Owner{Team: "pay"}},
			Capabilities: []contract.Capability{{Type: contract.CapabilityHealth}}},
		Readiness: &readiness.Result{Score: 90, MinScore: 80, Passing: true}}
	at := fixedNow().Add(-time.Minute)
	t := &TargetRecord{Key: NewTargetKey("shop", SourceKindKubernetes, name), Name: name, Scope: "shop", Kind: SourceKindKubernetes,
		ServiceKey: s.Key, ContractRevision: r.Key, Compliance: StatusCompliant, EvidenceAt: &at, Coverage: &Coverage{Evaluated: 1, Required: 1},
		Owner: contract.Owner{Team: "pay"}}
	s.Revisions, s.Targets = []RevisionKey{r.Key}, []TargetKey{t.Key}
	f.snap.Services[s.Key], f.snap.Revisions[r.Key], f.snap.Targets[t.Key] = s, r, t
	return s, r, t
}

// dep adds a declared dependency of r on to.
func (f stripFix) dep(r *ContractRevision, to string, mut func(*Relationship)) {
	rel := Relationship{FromService: r.ServiceKey, FromRevision: r.Key, To: to, ToService: ServiceKey(to), Type: RelationshipDependency,
		Provenance: ProvenanceDeclared, Resolved: true, Compatibility: "^1.0", RangeStatus: RangeSatisfied}
	if mut != nil {
		mut(&rel)
	}
	f.snap.Relationships = append(f.snap.Relationships, rel)
}

func part(t *testing.T, st *EntityStatus, name string) StatusPart {
	t.Helper()
	if st == nil {
		t.Fatal("no status")
	}
	for _, p := range st.Parts {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no %s part in %+v", name, st)
	return StatusPart{}
}

func wantPart(t *testing.T, st *EntityStatus, name, state, code, reason string) {
	t.Helper()
	p := part(t, st, name)
	if p.State != state || p.Code != code || !strings.Contains(p.Reason, reason) {
		t.Errorf("%s = %+v, want %s %q containing %q", name, p, state, code, reason)
	}
}

// TestStatusFiveParts: a healthy service has five ok parts in strip order.
func TestStatusFiveParts(t *testing.T) {
	f := newStripFix()
	_, r, _ := f.svc("ok")
	f.svc("prov")
	f.dep(r, "prov", nil)
	st := NewQuery(f.snap).StatusOf(KindService, "ok")
	for i, name := range []string{PartContract, PartRuntime, PartDependencies, PartHealth, PartReadiness} {
		if p := st.Parts[i]; p.Name != name || p.State != PartOK {
			t.Errorf("part %d = %+v, want %s ok", i, p, name)
		}
	}
	if st.Worst != 0 || st.Reason != "the contract is valid" || st.Services != nil {
		t.Errorf("worst = %d %q services %v", st.Worst, st.Reason, st.Services)
	}
	wantPart(t, st, PartDependencies, PartOK, "", "every declared dependency resolves")
}

// TestStatusUnknownNeverOk: an unreadable contract, no targets, an
// unreachable cluster's stale evidence and no readiness each give unknown.
func TestStatusUnknownNeverOk(t *testing.T) {
	f := newStripFix()
	_, unread, _ := f.svc("unread")
	unread.Contract = nil
	lone, _, lt := f.svc("lone")
	delete(f.snap.Targets, lt.Key)
	lone.Targets = nil
	_, _, stale := f.svc("stale")
	stale.Stale = true
	_, bare, _ := f.svc("bare")
	bare.Readiness = nil
	_, unval, _ := f.svc("unval")
	unval.validated = false
	q := NewQuery(f.snap)

	st := q.StatusOf(KindService, "unread")
	wantPart(t, st, PartContract, PartUnknown, "", "cannot read the contract")
	wantPart(t, st, PartDependencies, PartUnknown, "", "cannot read the contract")
	wantPart(t, st, PartReadiness, PartUnknown, "", "cannot read the contract")
	st = q.StatusOf(KindService, "lone")
	// a service no target reports is published and not running yet (cold test 3, C3)
	wantPart(t, st, PartRuntime, PartUnknown, "", "published, not running yet: no operational target reports")
	wantPart(t, st, PartHealth, PartUnknown, "", "no operational target reports")
	wantPart(t, q.StatusOf(KindService, "stale"), PartRuntime, PartUnknown, "STALE_EVIDENCE", "older than the freshness window")
	wantPart(t, q.StatusOf(KindService, "bare"), PartReadiness, PartUnknown, "MISSING_READINESS", "declares no readiness")
	wantPart(t, q.StatusOf(KindService, "unval"), PartContract, PartUnknown, "", "has not validated")
}

// TestStatusRuntimeStates: each target compliance maps to one runtime state.
func TestStatusRuntimeStates(t *testing.T) {
	f := newStripFix()
	cases := []struct {
		name, state, code, reason string
		mut                       func(*TargetRecord)
	}{
		{"drift", PartErr, "NON_COMPLIANT", "confirmed compliance drift", func(t *TargetRecord) { t.Compliance = StatusNonCompliant }},
		{"invalid", PartErr, "", "runs an invalid contract", func(t *TargetRecord) { t.Compliance = StatusInvalid }},
		{"unknown", PartUnknown, "UNKNOWN", "evidence is insufficient", func(t *TargetRecord) { t.Compliance = StatusUnknown }},
		{"warning", PartWarn, "", "reports a warning", func(t *TargetRecord) { t.Compliance = StatusWarning }},
		{"unevaluated", PartUnknown, "", "no source evaluated", func(t *TargetRecord) { t.Compliance = StatusNotEvaluated }},
		{"quarantined", PartUnknown, "", "identity claims conflict", func(t *TargetRecord) { t.Quarantined = true }},
	}
	for _, c := range cases {
		_, _, tg := f.svc(c.name)
		c.mut(tg)
	}
	contributed, _, _ := f.svc("contributed")
	contributed.Contribution = &ServiceContribution{}
	q := NewQuery(f.snap)
	for _, c := range cases {
		key := string(f.snap.Services[ServiceKey(c.name)].Targets[0])
		wantPart(t, q.StatusOf(KindTarget, key), PartRuntime, c.state, c.code, c.reason)
	}
	// A quarantined target never drives its service: no target is left.
	wantPart(t, q.StatusOf(KindService, "quarantined"), PartRuntime, PartUnknown, "", "no operational target reports")
	wantPart(t, q.StatusOf(KindService, "contributed"), PartRuntime, PartUnknown, "", "contributed service")
}

// TestStatusHealthStates: a failing check warns, an unreadable one is
// unknown, an undeclared one is unknown and a passing one is ok.
func TestStatusHealthStates(t *testing.T) {
	f := newStripFix()
	_, _, failing := f.svc("failing")
	failing.Findings = []finding.Finding{{Code: finding.CodeHealthFailing, Subject: finding.SubjectRef{Kind: "capability", Name: contract.CapabilityHealth}, Message: "probe failing"}}
	_, _, unread := f.svc("unreadhealth")
	unread.Coverage = nil
	_, undeclared, _ := f.svc("undeclared")
	undeclared.Contract.Capabilities = nil
	// Two targets, one passing and one failing: the failing one is the worse.
	two, tr, _ := f.svc("two")
	at := fixedNow().Add(-time.Minute)
	t2 := &TargetRecord{Key: NewTargetKey("shop", SourceKindKubernetes, "two-b"), Name: "two-b", Scope: "shop", ServiceKey: two.Key, ContractRevision: tr.Key,
		Compliance: StatusCompliant, EvidenceAt: &at, Coverage: &Coverage{}, Findings: failing.Findings}
	f.snap.Targets[t2.Key], two.Targets = t2, append(two.Targets, t2.Key)
	q := NewQuery(f.snap)
	wantPart(t, q.StatusOf(KindService, "failing"), PartHealth, PartWarn, string(finding.CodeHealthFailing), "probe failing")
	wantPart(t, q.StatusOf(KindService, "unreadhealth"), PartHealth, PartUnknown, "", "cannot tell what its health check reports")
	wantPart(t, q.StatusOf(KindService, "undeclared"), PartHealth, PartUnknown, "", "declares no health check")
	wantPart(t, q.StatusOf(KindService, "two"), PartHealth, PartWarn, string(finding.CodeHealthFailing), "two-b")
}

// TestStatusDependencyStates: unresolved and an unreadable range are
// unknown, an unsatisfied range warns, none declared is ok.
func TestStatusDependencyStates(t *testing.T) {
	f := newStripFix()
	_, unres, _ := f.svc("unres")
	f.dep(unres, "ghost", func(r *Relationship) { r.Resolved, r.ToService = false, "" })
	_, out, _ := f.svc("out")
	f.dep(out, "prov", func(r *Relationship) { r.RangeStatus = RangeUnsatisfied })
	_, unk, _ := f.svc("unk")
	f.dep(unk, "prov", func(r *Relationship) { r.RangeStatus = RangeUnknown })
	_, ext, _ := f.svc("ext")
	f.dep(ext, "stripe", func(r *Relationship) { r.External = true })
	hid, _, _ := f.svc("hid")
	hid.HiddenDependencies = 1
	f.svc("prov")
	q := NewQuery(f.snap)
	wantPart(t, q.StatusOf(KindService, "unres"), PartDependencies, PartUnknown, "UNRESOLVED_DEPENDENCY", "ghost is not resolved")
	wantPart(t, q.StatusOf(KindService, "out"), PartDependencies, PartWarn, LimitationRangeUnsatisfied, "out accepts prov ^1.0")
	wantPart(t, q.StatusOf(KindService, "unk"), PartDependencies, PartUnknown, "", "the fleet has no single version of prov to check against the range ^1.0")
	wantPart(t, q.StatusOf(KindService, "ext"), PartDependencies, PartOK, "", "declares no dependencies")
	wantPart(t, q.StatusOf(KindService, "hid"), PartDependencies, PartUnknown, "", "hidden from you")
}

// TestStatusWorstReason: the worst part leads, its reason is the strip's,
// and on a tie the first part wins.
// badFieldReason: cold test 11 B2: the reason names the first error's field
// and message, in the plan's words, and the block and field a person's
// editor opens; the attention item says the same.
func badFieldReason(t *testing.T, q *Query, bad *ContractRevision) {
	t.Helper()
	bad.Contract.Configurations = []contract.Configuration{{Name: "web"}}
	bad.Validation = []finding.Finding{{Severity: finding.SeverityWarning, ContractPath: "x", Message: "a warning"},
		{Severity: finding.SeverityError, ContractPath: "configurations[0].values.host", Message: "host is required"}}
	cp := part(t, q.StatusOf(KindService, "bad"), PartContract)
	if cp.Reason != "the contract bad 1.0.0 is not valid at configurations[0].values.host: host is required" || cp.Field != "web.host" {
		t.Errorf("contract part = %+v", cp)
	}
	for _, it := range q.revisionAttention(bad) {
		if it.Code == "INVALID_CONTRACT" && (it.Reason != cp.Reason || it.Field != cp.Field) {
			t.Errorf("the attention item says %q at %q, the status %q at %q", it.Reason, it.Field, cp.Reason, cp.Field)
		}
	}
}

func TestStatusWorstReason(t *testing.T) {
	f := newStripFix()
	_, bad, tg := f.svc("bad")
	bad.Valid = false
	tg.Compliance = StatusNonCompliant
	_, low, _ := f.svc("low")
	low.Readiness = &readiness.Result{Score: 50, MinScore: 80, Checks: []readiness.CheckResult{
		{ID: "runbook", Status: contract.StatusNotDone}, {ID: "slo", Status: contract.StatusPartial},
		{ID: "dr", Status: contract.StatusDone}, {ID: "later", Status: contract.StatusDeferred, Excluded: true}}}
	_, zero, _ := f.svc("zero")
	zero.Readiness = &readiness.Result{MinScore: 80}
	_, exp, _ := f.svc("exp")
	exp.Readiness = &readiness.Result{Expires: "2026-07-26", Expired: true}
	q := NewQuery(f.snap)

	st := q.StatusOf(KindService, "bad")
	if st.Worst != 0 || !strings.Contains(st.Reason, "bad 1.0.0 is not valid") || part(t, st, PartContract).Code != "INVALID_CONTRACT" {
		t.Errorf("bad = %+v", st)
	}
	badFieldReason(t, q, bad)
	st = q.StatusOf(KindService, "low")
	p := part(t, st, PartReadiness)
	if st.Worst != 4 || p.State != PartWarn || p.Code != codeReadinessBelow || !slices.Equal(p.Checks, []string{"runbook", "slo"}) ||
		p.Reason != "readiness scores 50, below its minimum of 80; checks without full credit: runbook and slo" || st.Reason != p.Reason {
		t.Errorf("low = %+v", st)
	}
	wantPart(t, q.StatusOf(KindService, "zero"), PartReadiness, PartWarn, codeReadinessBelow, "scores 0, below its minimum of 80")
	if p := part(t, q.StatusOf(KindService, "zero"), PartReadiness); strings.Contains(p.Reason, "checks") {
		t.Errorf("zero names checks: %q", p.Reason)
	}
	wantPart(t, q.StatusOf(KindService, "exp"), PartReadiness, PartWarn, codeReadinessExpired, "expired 3 days ago")
}

// TestStatusKinds: a revision judges its own targets, a target its own
// revision, an inferred service is never ok, and an unknown key or kind has
// no strip.
func TestStatusKinds(t *testing.T) {
	f := newStripFix()
	_, r, tg := f.svc("svc")
	tg.Compliance = StatusNonCompliant
	old := &ContractRevision{Key: "svc@sha256:0", ServiceKey: "svc", Service: "svc", Version: "0.9.0", validated: true, Valid: true, Contract: r.Contract}
	f.snap.Revisions[old.Key] = old
	f.snap.Services["svc"].Revisions = append(f.snap.Services["svc"].Revisions, old.Key)
	_, _, orphan := f.svc("orphan")
	orphan.ContractRevision = "missing"
	inf, _, _ := f.svc("inf")
	inf.Declaration = DeclarationInferred
	f.svc("gone")
	delete(f.snap.Revisions, "gone@sha256:1")
	f.snap.Services["gone"].Revisions = nil
	q := NewQuery(f.snap)

	wantPart(t, q.StatusOf(KindRevision, string(r.Key)), PartRuntime, PartErr, "NON_COMPLIANT", "svc")
	wantPart(t, q.StatusOf(KindRevision, string(old.Key)), PartRuntime, PartUnknown, "", "no operational target reports")
	st := q.StatusOf(KindTarget, string(orphan.Key))
	wantPart(t, st, PartContract, PartUnknown, "", "cannot tell which contract revision")
	wantPart(t, st, PartReadiness, PartUnknown, "", "cannot tell which contract revision")
	st = q.StatusOf(KindService, "inf")
	for _, name := range []string{PartContract, PartDependencies, PartReadiness} {
		wantPart(t, st, name, PartUnknown, "", "only an inferred contract")
	}
	wantPart(t, q.StatusOf(KindService, "gone"), PartContract, PartUnknown, "", "knows no contract revision")
	for _, c := range []struct {
		kind EntityKind
		key  string
	}{{KindService, "nope"}, {KindRevision, "nope"}, {KindTarget, "nope"}, {KindSource, "k8s"}, {KindOwner, "team:nobody"}, {KindDomain, ""}, {KindOffering, ""}} {
		if st := q.StatusOf(c.kind, c.key); st != nil {
			t.Errorf("%s %q = %+v, want none", c.kind, c.key, st)
		}
	}
}

// TestStatusGroups: an owner's, a domain's and an offering's parts are the
// worst over their services, naming the service, with how many share it.
func TestStatusGroups(t *testing.T) {
	f := newStripFix()
	for _, n := range []string{"a", "b", "c", "d"} {
		s, _, _ := f.svc(n)
		s.BusinessDomain, s.Offering = "payments", "postgresql"
	}
	f.snap.Targets[f.snap.Services["b"].Targets[0]].Compliance = StatusNonCompliant
	f.snap.Targets[f.snap.Services["c"].Targets[0]].Compliance = StatusNonCompliant
	f.snap.Targets[f.snap.Services["d"].Targets[0]].Compliance = StatusWarning
	tmpl, _, _ := f.svc("tmpl")
	tmpl.Template, tmpl.BusinessDomain = true, "payments"
	q := NewQuery(f.snap)
	owner := q.ownerClaimsOf(f.snap.Services["a"]).soleKey()
	for _, c := range []struct {
		kind EntityKind
		key  string
	}{{KindOwner, owner}, {KindDomain, "payments"}, {KindOffering, "postgresql"}} {
		st := q.StatusOf(c.kind, c.key)
		p := part(t, st, PartRuntime)
		if p.State != PartErr || p.Count != 2 || !strings.HasPrefix(p.Reason, "b: ") || st.Worst != 1 || st.Reason != p.Reason {
			t.Errorf("%s runtime = %+v", c.kind, p)
		}
		if *st.Services != (StatusTally{OK: 1, Warn: 1, Err: 2}) {
			t.Errorf("%s services = %+v", c.kind, *st.Services)
		}
		if p := part(t, st, PartContract); p.State != PartOK || p.Count != 4 {
			t.Errorf("%s contract = %+v", c.kind, p)
		}
	}
	var tally StatusTally
	tally.add(PartUnknown)
	if tally.Unknown != 1 {
		t.Errorf("tally = %+v", tally)
	}
}

func TestJoinWordsAndDays(t *testing.T) {
	for in, want := range map[string]string{"": "", "a": "a", "a,b": "a and b", "a,b,c": "a, b and c"} {
		if got := joinWords(strings.FieldsFunc(in, func(r rune) bool { return r == ',' })); got != want {
			t.Errorf("joinWords(%q) = %q, want %q", in, got, want)
		}
	}
	if itoaDays(1) != "1 day" || itoaDays(4) != "4 days" {
		t.Error("itoaDays")
	}
}
