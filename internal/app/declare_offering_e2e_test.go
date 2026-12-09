package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"testing/fstest"

	"github.com/google/go-containerregistry/pkg/authn"

	"github.com/trianalab/pacto/v4/internal/fleetsrc"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

// declaredXbucket is the declared xbucket in a fleet that reads the
// installation's advertised offerings through its key and the declared
// versions published (repo@digest), with the installation observing
// xbucket a minute ago.
func (w *offeringWorld) declaredXbucket(t *testing.T, published ...string) *fleet.ServiceRecord {
	t.Helper()
	for _, s := range w.xbucketFleet(t, published).Services {
		if s.Name == "xbucket" && s.Contribution == nil {
			return s
		}
	}
	t.Fatalf("no declared xbucket")
	return nil
}

// xbucketFleet is the fleet declaredXbucket reads, with extra declared
// revisions beside the published ones.
func (w *offeringWorld) xbucketFleet(t *testing.T, published []string, extra ...fleet.RawRevision) *fleet.FleetSnapshot {
	t.Helper()
	res := offeringDetection(t, w.host+"/acme", w.kp)
	res.Installation.Offerings.Observed = []string{"xbucket"}
	src := fleetsrc.NewDetectionResultSource("detection", res, readNow)
	src.Freshness = 24 * time.Hour
	src.Contributions = &contributionReader{Store: oci.NewClient(authn.NewMultiKeychain(), oci.WithInsecureRegistries(w.host)), Registry: w.reg,
		Roots: []string{w.host + "/acme"}, Now: readNow}
	var declared []fleet.RawRevision
	for _, ref := range published {
		b, err := w.reg.Pull(t.Context(), ref)
		if err != nil {
			t.Fatal(err)
		}
		_, digest, _ := strings.Cut(ref, "@")
		declared = append(declared, fleet.RawRevision{Bundle: b, Domain: w.host + "/acme/offerings", ResolvedRef: "oci://" + ref, Digest: digest})
	}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: readNow, FreshnessWindow: 24 * time.Hour},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: append(declared, extra...)}), src)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

// TestAdapterPlanListsTheOfferingItRetires: mapping an inferred offering a
// person already accepted as an offering to an interface lists, in the
// adapter plan's impact, each consumer of that offering with where it
// moves; a source no offering was accepted from lists none.
func TestAdapterPlanListsTheOfferingItRetires(t *testing.T) {
	t.Parallel()
	w := newOfferingWorld(t)
	w.withOwnerPolicy(t)
	first := w.accepted(t, 2, "1.0.0")
	shop := fleet.RawRevision{Bundle: &contract.Bundle{Contract: &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "shop", Version: "1.0.0"},
		Configurations: []contract.Configuration{{Name: "bucket", Ref: "oci://" + first.Published}}}, FS: fstest.MapFS{}},
		Domain: w.host + "/acme", ResolvedRef: "oci://" + w.host + "/acme/shop:1.0.0", Digest: "sha256:" + strings.Repeat("5", 64)}
	snap := w.xbucketFleet(t, []string{first.Published}, shop)
	// The world's fleet reads no owner rule; the retire reads a whole one.
	snap.Completeness, snap.Limitations = fleet.CompletenessComplete, nil
	pl := adapterPlanner{NewService(nil, nil)}
	ctx := WithBlockCaller(t.Context(), BlockCaller{Declare: DeclareRequest{Fleet: snap}})
	from := contract.OfferingInferredFrom(offeringProducer, "xbucket", "sha256:"+strings.Repeat("a", 64))
	got, gates := pl.retires(ctx, w.host+"/acme/adapters/acme-xbucket", from, nil, nil)
	if len(gates) > 0 || len(got) != 1 || !strings.Contains(got[0].Service, "shop") || !strings.Contains(got[0].Why, "which this adapter retires") {
		t.Fatalf("impact = %+v, gates = %+v", got, gates)
	}
	if got, _ := pl.retires(ctx, w.host+"/acme/adapters/acme-xbucket", contract.OfferingInferredFrom(offeringProducer, "xother", "sha256:1"), nil, nil); len(got) > 0 {
		t.Fatalf("a source no offering was accepted from: %+v", got)
	}
}

// TestDeclareOfferingE2E: a person accepts the installation's inferred
// xbucket; a newer contribution makes the declared offering drift; the
// person's re-acceptance at 1.1.0 from it clears the drift.
func TestDeclareOfferingE2E(t *testing.T) {
	t.Parallel()
	w := newOfferingWorld(t)
	w.withOwnerPolicy(t)
	first := w.accepted(t, 2, "1.0.0")
	if s := w.declaredXbucket(t, first.Published); s.OfferingDrift != nil {
		t.Fatalf("drift right after the acceptance: %+v", s.OfferingDrift)
	}
	w.xbucket(t, 3)
	s := w.declaredXbucket(t, first.Published)
	if d := s.OfferingDrift; d == nil || d.State != fleet.DriftDrifted || d.Producer != offeringProducer || d.NewestVersion != "0.0.0-inferred.3.0" {
		t.Fatalf("drift = %+v", d)
	}
	again := w.accepted(t, 3, "1.1.0")
	if again.Tag != "1.1.0" {
		t.Fatalf("%+v", again)
	}
	if s := w.declaredXbucket(t, first.Published, again.Published); s.OfferingDrift != nil {
		t.Fatalf("drift after the re-acceptance: %+v", s.OfferingDrift)
	}
}
