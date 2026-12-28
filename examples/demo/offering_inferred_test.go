package main

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// demoXBucketKey is the key of the contributed s3-bucket.
var demoXBucketKey = fleet.NewServiceKeyDomain("ghcr.io/acme/pacto-inferred/"+demoOfferingProducer, "s3-bucket")

func offeringList(t *testing.T, q *fleet.Query, d string) *fleet.EntityList {
	t.Helper()
	res, err := q.Entities(fleet.EntityFilter{Kinds: []fleet.EntityKind{fleet.KindOffering}, Declaration: d})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestDemoOfferingBundlesValid: every inferred record is a valid
// contribution, and the declared objectstore a valid contract.
func TestDemoOfferingBundlesValid(t *testing.T) {
	for _, r := range demoInferredOfferings() {
		data, _ := fs.ReadFile(r.Bundle.FS, contract.InferredRecordFile)
		rec, err := contract.ParseInferredRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		if why := contract.ContributionRefusal(r.Bundle, rec); why != "" {
			t.Errorf("%s refused: %s", r.RequestedRef, why)
		}
	}
	rev, b := demoDeclaredObjectstore()
	if res := validation.Validate(b.Contract, b.RawYAML, b.FS); !res.IsValid() {
		t.Fatalf("objectstore 1.0.0 invalid: %+v", res.Errors)
	}
	if rev.Digest == demoObjectstore4.digest() || demoObjectstore3.digest() == demoObjectstore4.digest() {
		t.Fatal("the accepted and the newest record share a digest")
	}
}

// TestDemoInferredOfferingListed: declaration=inferred lists s3-bucket,
// objectstore and the four XRDs nobody offers yet, s3-bucket and objectstore with their source object, generation and classes; objectstore
// names the declared offering it was accepted as. The declared list counts
// them apart.
func TestDemoInferredOfferingListed(t *testing.T) {
	q := fleet.NewQuery(demoFleet(t))
	res := offeringList(t, q, fleet.DeclarationInferred)
	got := map[string]*fleet.InferredOfferingFacts{}
	for _, e := range res.Entities {
		got[e.InferredOffering.Offering] = e.InferredOffering
	}
	x, o := got["s3-bucket"], got["objectstore"]
	if res.Total != len(demoFoundXRDs()) || x == nil || o == nil || got["rds-postgres"] == nil {
		t.Fatalf("inferred offerings = %+v", res.Entities)
	}
	if x.Producer != demoOfferingProducer || x.From != "CompositeResourceDefinition xbuckets.storage.acme.io" || x.Generation != 2 ||
		!slices.Equal(x.Classes, []string{"large", "small"}) || x.AsOf == nil || x.AcceptedAs != nil {
		t.Errorf("s3-bucket = %+v", x)
	}
	if o.Generation != 4 || o.AcceptedAs == nil || o.AcceptedAs.Label != "objectstore" {
		t.Errorf("objectstore = %+v", o)
	}
	testDeclaredListCountsApart(t, q)
}

// testDeclaredListCountsApart: the declared list holds no inferred offering
// and counts them apart.
func testDeclaredListCountsApart(t *testing.T, q *fleet.Query) {
	t.Helper()
	declared := offeringList(t, q, "")
	if declared.InferredTotal != len(demoFoundXRDs()) {
		t.Errorf("declared list inferredTotal = %d", declared.InferredTotal)
	}
	for _, e := range declared.Entities {
		if e.Key == "s3-bucket" {
			t.Error("the declared list holds the inferred s3-bucket")
		}
	}
}

// TestDemoOfferingDriftShown: objectstore 1.0.0 was accepted from the
// generation 3 record and the XRD is now at generation 4: it drifted, on the
// service and on the offering page's provider block.
func TestDemoOfferingDriftShown(t *testing.T) {
	snap := demoFleet(t)
	s := snap.Services[fleet.NewServiceKey("objectstore")]
	if s == nil || s.Inferred() {
		t.Fatalf("objectstore = %+v", s)
	}
	d := s.OfferingDrift
	if d == nil || d.State != fleet.DriftDrifted || d.Producer != demoOfferingProducer || d.AcceptedDigest != demoObjectstore3.digest() ||
		!strings.Contains(d.Reason, "now generation 4") || d.NewestVersion != demoObjectstore4.version() {
		t.Fatalf("drift = %+v", d)
	}
	det, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "objectstore")
	if err != nil {
		t.Fatal(err)
	}
	if p := det.Offering.Providers.Items; len(p) != 1 || p[0].Drift == nil || p[0].Drift.State != fleet.DriftDrifted {
		t.Fatalf("providers = %+v", det.Offering.Providers.Items)
	}
}

// TestDemoInferredOfferingNeverConsumable: the contributed s3-bucket is an
// inferred service with no offering of its own: nothing consumes it.
func TestDemoInferredOfferingNeverConsumable(t *testing.T) {
	snap := demoFleet(t)
	s := snap.Services[demoXBucketKey]
	if s == nil || !s.Inferred() || s.Contribution == nil || s.Contribution.Cluster != prodClusterID || s.Contribution.KeyID == "" {
		t.Fatalf("s3-bucket = %+v", s)
	}
	if _, err := fleet.NewQuery(snap).EntityDetail(fleet.KindOffering, "s3-bucket"); err == nil {
		t.Error("s3-bucket is an offering a consumer can name")
	}
	if s := snap.Services[fleet.NewServiceKey("s3-bucket")]; s != nil {
		t.Errorf("s3-bucket joined the installation domain: %+v", s)
	}
}

// planOfferingIn asks the demo to plan accepting the offering key names.
func planOfferingIn(t *testing.T, key fleet.ServiceKey, in dashboard.OfferingInput) dashboard.DeclareAnswer {
	t.Helper()
	who := "system:serviceaccount:pacto:agent"
	var a dashboard.DeclareAnswer
	post(t, declareDemo(t, &who), "/api/fleet/declare", dashboard.DeclareInput{ServiceKey: string(key), OfferingAcceptance: &in}, &a)
	return a
}

// TestDemoAcceptOfferingPlan: accepting s3-bucket plans a declared offering
// that names its inferred record, signed by nobody, with no draft.
func TestDemoAcceptOfferingPlan(t *testing.T) {
	a := planOfferingIn(t, demoXBucketKey, dashboard.OfferingInput{Version: "1.0.0", Owner: "team-storage"})
	if a.Refusal != nil || a.Plan == nil {
		t.Fatalf("answer = %+v", a)
	}
	p := a.Plan
	want := contract.OfferingInferredFrom(demoOfferingProducer, "s3-bucket", demoXBucket.digest())
	if p.InferredFrom != want || p.Version != "1.0.0" || p.Owner != "team-storage" || p.BundleRepo != demoDeclareRegistry+"/s3-bucket" ||
		!strings.Contains(p.Contract.Text, "offering: s3-bucket") || !strings.Contains(p.Record.Text, want) {
		t.Errorf("plan = %+v", p)
	}
	if a.Signing.Mode != "none" || a.NoDraft != "" || !strings.HasPrefix(a.Command, "pacto block publish offering/s3-bucket --start inferred:"+demoOfferingRepository+"@") ||
		!strings.HasSuffix(a.Command, "--intent "+p.IntentDigest) {
		t.Errorf("answer = %+v", a)
	}
}

// TestDemoAcceptOfferingRefusals: a missing version or owner, a version not
// above the declared one and another offering's name are refused, each with
// the command.
func TestDemoAcceptOfferingRefusals(t *testing.T) {
	objectstore := fleet.NewServiceKeyDomain("ghcr.io/acme/pacto-inferred/"+demoOfferingProducer, "objectstore")
	for _, c := range []struct {
		key  fleet.ServiceKey
		in   dashboard.OfferingInput
		want string
	}{
		{demoXBucketKey, dashboard.OfferingInput{}, "VersionRequired"},
		{demoXBucketKey, dashboard.OfferingInput{Version: "1.0"}, "VersionConflict"},
		{demoXBucketKey, dashboard.OfferingInput{Version: "1.0.0-rc.1"}, "VersionConflict"},
		{demoXBucketKey, dashboard.OfferingInput{Version: "1.0.0"}, "OwnerRequired"},
		{demoXBucketKey, dashboard.OfferingInput{Name: "queue", Version: "1.0.0"}, "OfferingMismatch"},
		{objectstore, dashboard.OfferingInput{Version: "1.0.0"}, "VersionConflict"},
	} {
		a := planOfferingIn(t, c.key, c.in)
		if code(a.Refusal) != c.want || a.Refusal.Command == "" || a.Plan != nil {
			t.Errorf("%s %+v: refusal %+v, want %s", c.key, c.in, a.Refusal, c.want)
		}
	}
	// A re-acceptance names no owner.
	if a := planOfferingIn(t, objectstore, dashboard.OfferingInput{Version: "1.1.0"}); a.Refusal != nil || a.Plan.Owner != "" {
		t.Errorf("re-acceptance = %+v", a)
	}
}

// TestDemoAcceptOfferingOpenAndUnknown: an open schema is refused naming
// each path, and a record the tab never read is refused.
func TestDemoAcceptOfferingOpenAndUnknown(t *testing.T) {
	open := demoXRD{slug: "xopen", classes: []string{"a"}, properties: `"extra": {}`}
	w := dashboard.DeclareWorkload{Offering: "xopen", From: demoOfferingRepository + "@" + open.digest()}
	if a := planOffering(w, &dashboard.OfferingInput{Version: "1.0.0"}); code(a.Refusal) != "OfferingSourceInvalid" {
		t.Fatalf("unknown source = %+v", a.Refusal)
	}
	saved := demoXBucket
	t.Cleanup(func() { demoXBucket = saved })
	demoXBucket = open
	a := planOffering(w, &dashboard.OfferingInput{Version: "1.0.0", Owner: "t"})
	if code(a.Refusal) != "OfferingSchemaOpen" || !strings.Contains(a.Refusal.Message, "open at provisioning: schema.properties.extra: close each path") {
		t.Fatalf("open = %+v", a.Refusal)
	}
}

// TestDemoAcceptOfferingSignsNothing: the demo carries out no acceptance.
func TestDemoAcceptOfferingSignsNothing(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	for _, in := range []dashboard.OfferingInput{{Version: "1.0.0", Owner: "team-storage"}, {}} {
		var a dashboard.DeclareAcceptAnswer
		post(t, h, "/api/fleet/declare/accept", dashboard.DeclareAcceptInput{ServiceKey: string(demoXBucketKey), Mode: "sign", IntentDigest: "sha256:x", OfferingAcceptance: &in}, &a)
		if a.Refusal == nil || a.Published != "" || a.Refusal.Command == "" {
			t.Errorf("%+v: answer = %+v", in, a)
		}
	}
}

// TestDemoOfferingPlanNoInferredStart: a create flow that starts from a
// starter or a catalog of your own sends no inferred start; the planner
// refuses it instead of dereferencing a nil start (build-01).
func TestDemoOfferingPlanNoInferredStart(t *testing.T) {
	for _, st := range []*block.Start{nil, {}} {
		_, err := demoOfferingPlanner{}.Plan(context.Background(), block.Change{Kind: block.KindOffering, Name: "postgres", Version: "0.1.0", Start: st})
		if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingSourceInvalid {
			t.Errorf("start %+v: err = %v", st, err)
		}
	}
}

// TestDemoOfferingPlanWrapsARelease: a running release the create flow
// picked is drafted as a live host drafts it (pkg/wrapgen), so the flow's
// review shows a plan instead of a refusal about the host (path-graph).
func TestDemoOfferingPlanWrapsARelease(t *testing.T) {
	st := &block.Start{Wrap: &block.WrapSource{Kind: "helm", Name: "postgres-legacy", Namespace: "data-ns"}}
	p, err := demoOfferingPlanner{}.Plan(context.Background(), block.Change{Kind: block.KindOffering, Name: "postgres", Version: "0.1.0", Owner: "platform", Start: st})
	if err != nil || p.IntentDigest == "" || len(p.Declarations) == 0 {
		t.Fatalf("wrap: plan = %+v, err = %v", p, err)
	}
	// a first version names its owner, as the hosts' planner refuses it (firstOfferingOwner)
	_, err = demoOfferingPlanner{}.Plan(context.Background(), block.Change{Kind: block.KindOffering, Name: "postgres", Version: "0.1.0", Start: st})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OwnerRequired || r.Path != "owner" {
		t.Errorf("a first wrapped offering with no owner: err = %v", err)
	}
}

// TestDemoAcceptOfferingFoldsForAPerson: a person who signs s3-bucket with
// the plan they reviewed publishes its first revision into the fleet the tab
// reads: the declared list then holds s3-bucket, accepted from its inferred
// record, so Offerings lists it at once (the "Offer something to teams" demo).
func TestDemoAcceptOfferingFoldsForAPerson(t *testing.T) {
	who := "alice@example.com"
	var claims []fleet.RawRevision
	h, _ := claimDemo(t, &who, &claims)
	in := dashboard.OfferingInput{Version: "1.0.0", Owner: "team-storage"}
	var p dashboard.DeclareAnswer
	post(t, h, "/api/fleet/declare", dashboard.DeclareInput{ServiceKey: string(demoXBucketKey), OfferingAcceptance: &in}, &p)
	if p.Plan == nil {
		t.Fatalf("plan = %+v", p)
	}
	var a dashboard.DeclareAcceptAnswer
	post(t, h, "/api/fleet/declare/accept", dashboard.DeclareAcceptInput{ServiceKey: string(demoXBucketKey), Mode: "sign", IntentDigest: p.Plan.IntentDigest, OfferingAcceptance: &in}, &a)
	if a.Refusal != nil || !a.Signed || len(claims) != 1 {
		t.Fatalf("accept = %+v (%d revisions)", a, len(claims))
	}
	// the answer names the revision the fleet serves, so the dashboard's read-back finds it (never a digest of the plan text)
	if a.Published != claims[0].ResolvedRef {
		t.Errorf("published %q, the fleet serves %q", a.Published, claims[0].ResolvedRef)
	}
	partners, err := NewEmbedSource(os.DirFS("partners"))
	if err != nil {
		t.Fatal(err)
	}
	snap, _, err := buildDemoFleet(bundlesFS(t), partners, claims...)
	if err != nil {
		t.Fatal(err)
	}
	q := fleet.NewQuery(snap)
	found := false
	for _, e := range offeringList(t, q, "").Entities {
		found = found || e.Key == "s3-bucket"
	}
	if !found {
		t.Errorf("the declared list misses s3-bucket after a person signed it: %+v", snap.Limitations)
	}
}

// TestDemoOfferingDraftIsSaved (R8-11, RC02): the pre-check and the send are one answer. The plan offers a draft (no
// noDraft), so a person off the owning team sends the acceptance as a draft its team reviews, and the demo saves it: a
// stale plan is refused with PlanStale, the plan reviewed is saved once, and sending it again names the same draft.
func TestDemoOfferingDraftIsSaved(t *testing.T) {
	who := "alice@example.com"
	h := declareDemo(t, &who)
	in := dashboard.OfferingInput{Version: "1.0.0", Owner: "team-storage"}
	var p dashboard.DeclareAnswer
	post(t, h, "/api/fleet/declare", dashboard.DeclareInput{ServiceKey: string(demoXBucketKey), OfferingAcceptance: &in}, &p)
	if p.NoDraft != "" || p.Plan == nil {
		t.Fatalf("the plan refuses a draft the send would save: %+v", p)
	}
	var stale dashboard.DeclareAcceptAnswer
	post(t, h, "/api/fleet/declare/accept", dashboard.DeclareAcceptInput{ServiceKey: string(demoXBucketKey), Mode: "draft", IntentDigest: "sha256:x", OfferingAcceptance: &in}, &stale)
	if code(stale.Refusal) != "PlanStale" {
		t.Fatalf("stale draft = %+v", stale.Refusal)
	}
	var a, again dashboard.DeclareAcceptAnswer
	post(t, h, "/api/fleet/declare/accept", dashboard.DeclareAcceptInput{ServiceKey: string(demoXBucketKey), Mode: "draft", IntentDigest: p.Plan.IntentDigest, OfferingAcceptance: &in}, &a)
	if a.Refusal != nil || !a.Draft || a.Tag == "" {
		t.Fatalf("draft = %+v", a)
	}
	post(t, h, "/api/fleet/declare/accept", dashboard.DeclareAcceptInput{ServiceKey: string(demoXBucketKey), Mode: "draft", IntentDigest: p.Plan.IntentDigest, OfferingAcceptance: &in}, &again)
	if again.Tag != a.Tag {
		t.Errorf("the same draft sent twice saved two: %s, %s", a.Tag, again.Tag)
	}
}
