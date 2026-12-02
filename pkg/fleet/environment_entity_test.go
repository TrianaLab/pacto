package fleet

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/finding"
)

// vclusterRev is environment-vcluster 1.0.0: an offering whose contract
// produces a cluster.
func vclusterRev() RawRevision {
	c := svc24("env-vcluster", "1.0.0", "environment-vcluster")
	c.Capabilities = []contract.Capability{{Type: contract.CapabilityExtension, Ref: envoffering.Capability}}
	return ociRev(acme, c, nil)
}

// previewRev is payments 0.9.0 declaring pr-482 on environment-vcluster,
// signed by a person, and staging with no offering.
func previewRev() RawRevision {
	c := svc24("payments", "0.9.0", "")
	c.PactoVersion = "2.6"
	c.Environments = []contract.Environment{
		{Name: "pr-482", Lifetime: contract.EnvironmentTemporary, Expires: fixedNow().Add(24 * time.Hour).Format(time.RFC3339), Owner: &contract.Owner{Team: "team-payments"},
			Offering: &contract.EnvironmentOffering{Ref: "oci://" + acme + "/env-vcluster@" + testDigest(acme, "env-vcluster", "1.0.0"), Compatibility: "^1.0.0"}},
		{Name: "staging"},
	}
	r := ociRev(acme, c, nil)
	r.Provenance = &BundleProvenance{Signature: BundleSignature{Status: SignatureVerified, Signer: "dev@acme.io"}}
	return r
}

// previewTarget is a target of service in namespace ns of environment env.
func previewTarget(service, version, ns, env string) RawTarget {
	return RawTarget{Scope: ns, Kind: SourceKindKubernetes, Name: service, Service: service, Domain: acme, Digest: testDigest(acme, service, version),
		Compliance: StatusCompliant, EvidenceAt: new(fixedNow()), Labels: map[string]string{TargetEnvironmentLabel: env}}
}

// envReport is the adapter's signed report of pr-482 in phase.
func envReport(phase evidence.ProvisionPhase) RawProvisioning {
	return report(func(r *RawProvisioning) {
		r.Service, r.Digest, r.Name, r.Environment, r.Phase, r.ExternalRef = "payments", testDigest(acme, "payments", "0.9.0"), EnvironmentUse, "pr-482", string(phase), "pr-482"
		r.Cluster = &evidence.ProducedCluster{UID: clusterA, OIDCIssuer: "https://pr-482.example", MemberKeyID: "sha256:ab", KubeconfigSecret: "pacto-environments/pr-482-kubeconfig"}
	})
}

// previewFleet is pr-482 reported phase, joined as clusterA when joined,
// with payments running there and orders running there too.
func previewFleet(t *testing.T, phase evidence.ProvisionPhase, joined bool, extra ...Source) *Query {
	t.Helper()
	member := clusterOf(clusterA, "pr-482", ClusterNameFromApproval)
	if joined {
		member.ProducedBy = &EnvironmentRef{Name: "pr-482", Revision: testDigest(acme, "env-vcluster", "1.0.0")}
	}
	orders := svc24("orders", "1.0.0", "")
	down := previewTarget("orders", "1.0.0", "orders", "pr-482")
	down.Findings = []finding.Finding{healthFinding(finding.CodeHealthFailing, "down")}
	snap, err := Build(context.Background(), BuildOptions{Now: fixedNow}, append([]Source{
		NewMemorySource("oci", "oci", &Collection{Revisions: []RawRevision{vclusterRev(), previewRev(), ociRev(acme, orders, nil)}}),
		NewMemorySource("evidence", "evidence-http", &Collection{Provisioning: []RawProvisioning{envReport(phase)}}),
		NewMemorySource("member", SourceKindTargetSnapshot, &Collection{Cluster: member, Targets: []RawTarget{
			previewTarget("payments", "0.9.0", "payments", "pr-482"), down,
		}})}, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return NewQuery(snap)
}

func environmentOf(t *testing.T, q *Query, name string) *EnvironmentDetailData {
	t.Helper()
	d, err := q.EntityDetail(KindEnvironment, name)
	if err != nil {
		t.Fatal(err)
	}
	if d.Entity.Kind != KindEnvironment || d.Entity.Key != name || d.Environment == nil {
		t.Fatalf("detail = %+v", d)
	}
	return d.Environment
}

func TestEnvironmentEntityDeclaredObservedInferredDistinct(t *testing.T) {
	q := previewFleet(t, evidence.PhaseReady, true)
	e := environmentOf(t, q, "pr-482")
	checkPreviewDeclaration(t, e)
	if e.Provisioning == nil || e.Provisioning.Provenance != ProvenanceObserved || e.Provisioning.Phase != string(evidence.PhaseReady) {
		t.Errorf("provisioning = %+v", e.Provisioning)
	}
	if !e.Preview || e.Offering == nil || e.Offering.Key != "environment-vcluster" {
		t.Errorf("preview %v offering %+v", e.Preview, e.Offering)
	}
	if e.Cluster == nil || e.Cluster.ID != clusterA || e.Join != JoinJoined || e.Ready != EnvironmentReady || e.ReadyReason != "" {
		t.Errorf("cluster %+v join %q ready %q (%s)", e.Cluster, e.Join, e.Ready, e.ReadyReason)
	}
	checkPreviewServices(t, e)
}

// TestEnvironmentEntityWithoutOffering: an environment no offering backs
// reads no provisioning, join or readiness.
func TestEnvironmentEntityWithoutOffering(t *testing.T) {
	staging := environmentOf(t, previewFleet(t, evidence.PhaseReady, true), "staging")
	if staging.Provisioning != nil || staging.Join != "" || staging.Ready != "" || staging.Preview {
		t.Errorf("staging = %+v", staging)
	}
}

// checkPreviewDeclaration: payments declares pr-482, temporary, on the
// resolved offering.
func checkPreviewDeclaration(t *testing.T, e *EnvironmentDetailData) {
	t.Helper()
	if len(e.Declarations) != 1 || e.Declarations[0].Provenance != ProvenanceDeclared || e.Declarations[0].Lifetime != contract.EnvironmentTemporary ||
		e.Declarations[0].OfferingDigest != testDigest(acme, "env-vcluster", "1.0.0") || e.Declarations[0].Owner.Team != "team-payments" {
		t.Errorf("declarations = %+v", e.Declarations)
	}
}

// checkPreviewServices: payments declares and runs in pr-482, orders only runs.
func checkPreviewServices(t *testing.T, e *EnvironmentDetailData) {
	t.Helper()
	if e.Running != 2 || e.Services == nil || e.Services.Total != 2 {
		t.Fatalf("running %d services %+v", e.Running, e.Services)
	}
	prov := map[string]string{}
	for _, it := range e.Services.Items {
		prov[it.Entity.Label] = it.Provenance
	}
	if prov["payments"] != ProvenanceDeclaredObserved || prov["orders"] != ProvenanceObserved {
		t.Errorf("service provenance = %v", prov)
	}
}

func TestEnvironmentEntityShowsDeclarer(t *testing.T) {
	e := environmentOf(t, previewFleet(t, evidence.PhaseReady, true), "pr-482")
	if d := e.Declarations[0]; d.Publisher != "dev@acme.io" || d.Service.Label != "payments" || d.Revision.Label != "payments 0.9.0" || d.Source != EnvironmentSourceContract {
		t.Errorf("declaration = %+v", d)
	}
}

func TestEnvironmentEntityNotReady(t *testing.T) {
	for _, c := range []struct {
		phase  evidence.ProvisionPhase
		joined bool
		ready  string
		join   string
	}{
		{evidence.PhaseProvisioning, false, EnvironmentUnknown, JoinUnknown},
		{evidence.PhaseReady, false, EnvironmentUnknown, JoinWaiting},
		{evidence.PhaseFailed, false, EnvironmentNotReady, JoinUnknown},
	} {
		e := environmentOf(t, previewFleet(t, c.phase, c.joined), "pr-482")
		if e.Ready != c.ready || e.Join != c.join || e.ReadyReason == "" {
			t.Errorf("%s joined=%v: ready %q join %q (%s)", c.phase, c.joined, e.Ready, e.Join, e.ReadyReason)
		}
	}
}

func TestEnvironmentEntityPartialIsUnknown(t *testing.T) {
	broken := withCollect(NewMemorySource("down", "oci", nil), func(context.Context) (*Collection, error) { return nil, errors.New("unreachable") })
	q := previewFleet(t, evidence.PhaseReady, true, broken)
	d, err := q.EntityDetail(KindEnvironment, "pr-482")
	if err != nil {
		t.Fatal(err)
	}
	if d.Meta.Completeness == CompletenessComplete || d.Environment.Ready != EnvironmentUnknown || d.Entity.Status != EnvironmentUnknown {
		t.Errorf("partial answer: completeness %s ready %q", d.Meta.Completeness, d.Environment.Ready)
	}
	// No report at all is Unknown, never Ready.
	snap := q.snap
	snap.Provisioning = nil
	if e := environmentOf(t, NewQuery(snap), "pr-482"); e.Provisioning.Phase != StatusUnknown || e.Provisioning.Reason == "" || e.Ready != EnvironmentUnknown {
		t.Errorf("no report: %+v ready %q", e.Provisioning, e.Ready)
	}
}

func TestEnvironmentEntityRestrictedCountsHidden(t *testing.T) {
	q := previewFleet(t, evidence.PhaseReady, true).Restrict(anyCluster(func(ns string) bool { return ns != "orders" }), anyClusterKind(nil))
	d, err := q.EntityDetail(KindEnvironment, "pr-482")
	if err != nil {
		t.Fatal(err)
	}
	e := d.Environment
	if e.Running != 1 || e.Hidden != 1 || e.Services.Total != 1 || e.Services.Hidden != 1 {
		t.Errorf("running %d hidden %d services %+v", e.Running, e.Hidden, e.Services)
	}
	raw, _ := json.Marshal(d)
	if strings.Contains(string(raw), `"orders"`) {
		t.Errorf("restricted detail names the hidden service: %s", raw)
	}
}

func TestEnvironmentEntityNotFound(t *testing.T) {
	_, err := previewFleet(t, evidence.PhaseReady, true).EntityDetail(KindEnvironment, "pr-999")
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Kind != string(KindEnvironment) {
		t.Errorf("err = %v", err)
	}
	if _, err := previewFleet(t, evidence.PhaseReady, true).Related(RelatedQuery{Kind: KindEnvironment, Key: "pr-999"}); !errors.As(err, &nf) {
		t.Errorf("related err = %v", err)
	}
}

func TestRelatedEnvironmentLists(t *testing.T) {
	q := previewFleet(t, evidence.PhaseFailed, true)
	r, err := q.Related(RelatedQuery{Kind: KindEnvironment, Key: "pr-482"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(RelatedLists(KindEnvironment), []string{RelatedServices, RelatedAttention}) || r.Entity.Kind != KindEnvironment {
		t.Fatalf("lists %v entity %+v", RelatedLists(KindEnvironment), r.Entity)
	}
	if l := r.Lists[RelatedServices]; l.Total != 2 {
		t.Errorf("services = %+v", l)
	}
	att := r.Lists[RelatedAttention]
	if att.Total != 1 || att.Items[0].Code != string(finding.CodeHealthFailing) || att.Items[0].Entity.Kind != KindTarget {
		t.Errorf("attention = %+v", att)
	}
	// A service's environments link to the environment entity.
	s, err := q.Related(RelatedQuery{Kind: KindService, Key: string(NewServiceKeyDomain(acme, "payments")), List: RelatedEnvironments})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(s.Lists[RelatedEnvironments].Items, func(it RelatedItem) bool {
		return it.Entity.Kind == KindEnvironment && it.Entity.Key == "pr-482"
	}) {
		t.Errorf("service environments = %+v", s.Lists[RelatedEnvironments])
	}
}

func TestExplainEnvironmentWithinBudget(t *testing.T) {
	q := previewFleet(t, evidence.PhaseProvisioning, false)
	for _, subject := range []string{"pr-482", EnvironmentSubjectPrefix + "pr-482"} {
		kind := KindEnvironment
		if subject != "pr-482" {
			kind = ""
		}
		res, err := q.ExplainWith(subject, kind, &RelatedQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Kind != string(KindEnvironment) || res.Environment == nil || res.Environment.Services != nil || res.Related == nil || res.Status != EnvironmentUnknown {
			t.Fatalf("explain %s = %+v", subject, res)
		}
		raw, _ := json.Marshal(res)
		if len(raw) > Budgets().Defaults.AnswerBytes {
			t.Errorf("explain %s is %d bytes", subject, len(raw))
		}
	}
	if _, err := q.Explain(EnvironmentSubjectPrefix + "pr-999"); err == nil {
		t.Error("an unknown environment explained")
	}
}

func TestEntityKindsAcceptEnvironment(t *testing.T) {
	if !validEntityKind(KindEnvironment) || validEntityKind("cluster") || !slices.Contains(EntityKinds(), string(KindEnvironment)) {
		t.Error("kind set")
	}
	q := previewFleet(t, evidence.PhaseReady, true)
	if _, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindEnvironment}}); err != nil {
		t.Errorf("environment rejected: %v", err)
	}
	var iq *InvalidQueryError
	if _, err := q.Entities(EntityFilter{Kinds: []EntityKind{"cluster"}}); !errors.As(err, &iq) {
		t.Errorf("unknown kind accepted: %v", err)
	}
}

func TestListEntitiesKindsEnvironment(t *testing.T) {
	q := previewFleet(t, evidence.PhaseReady, true)
	l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindEnvironment}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range l.Entities {
		got = append(got, e.Key+":"+e.Secondary+":"+e.Offering)
	}
	// An environment an offering produces names it, so the ladder marks it.
	if !slices.Equal(got, []string{"pr-482:preview:environment-vcluster", "staging::"}) {
		t.Errorf("environments = %v", got)
	}
	def, err := q.Entities(EntityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(def.Entities, func(e EntityRef) bool { return e.Kind == KindEnvironment }) {
		t.Error("a kind-less listing lists environments")
	}
}

func TestEnvironmentEntitySharedAndObservedOnly(t *testing.T) {
	cart := svc24("cart", "1.0.0", "")
	cart.Environments = []contract.Environment{{Name: "pr-482", Lifetime: contract.EnvironmentPersistent}}
	legacy := RawInferredService{Namespace: "legacy", Kind: "Deployment", Name: "legacy", ObservedAt: new(fixedNow())}
	q := previewFleet(t, evidence.PhaseReady, true,
		NewMemorySource("more", "oci", &Collection{Revisions: []RawRevision{ociRev(acme, cart, nil)}}),
		NewMemorySource("canary", SourceKindTargetSnapshot, &Collection{Targets: []RawTarget{previewTarget("cart", "1.0.0", "cart", "canary")}, InferredServices: []RawInferredService{legacy}}))
	e := environmentOf(t, q, "pr-482")
	if len(e.Declarations) != 2 || e.Declarations[0].Service.Label != "cart" || e.Preview {
		t.Errorf("declarations %+v preview %v", e.Declarations, e.Preview)
	}
	if c := environmentOf(t, q, "canary"); len(c.Declarations) != 0 || c.Running != 1 || c.Provisioning != nil {
		t.Errorf("canary = %+v", c)
	}
	if l, err := q.Entities(EntityFilter{Kinds: []EntityKind{KindEnvironment}}); err != nil || l.Total != 3 {
		t.Errorf("environments = %+v, %v", l, err)
	}
}

func TestJudgeEnvironment(t *testing.T) {
	ready := func() *EnvironmentDetailData {
		return &EnvironmentDetailData{Provisioning: &ProvisioningStatus{Phase: string(evidence.PhaseReady)}, Join: JoinJoined, Cluster: &ClusterSummary{Status: SourceAvailable}}
	}
	below := ready()
	below.Readiness = &ProductReadiness{Passing: false}
	stale := ready()
	stale.Cluster.Status = SourceStale
	for _, c := range []struct {
		d    *EnvironmentDetailData
		comp Completeness
		want string
	}{
		{ready(), CompletenessComplete, EnvironmentReady},
		{ready(), CompletenessPartial, EnvironmentUnknown},
		{below, CompletenessComplete, EnvironmentNotReady},
		{stale, CompletenessComplete, EnvironmentUnknown},
	} {
		if judgeEnvironment(c.d, c.comp); c.d.Ready != c.want {
			t.Errorf("%+v %s: %q, want %q", c.d, c.comp, c.d.Ready, c.want)
		}
	}
	q := previewFleet(t, evidence.PhaseReady, true)
	d := ready()
	d.Targets = &OfferingTargets{Completeness: CompletenessPartial}
	if m := q.environmentMeta(d); m.Completeness != CompletenessPartial || d.Ready != EnvironmentUnknown {
		t.Errorf("an unknown target left %s %q", m.Completeness, d.Ready)
	}
}
