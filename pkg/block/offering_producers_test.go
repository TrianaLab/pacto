package block

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// planWithFacts plans the offering pg drafting files against reg, with
// the installation facts f.
func planWithFacts(t *testing.T, reg Resolver, files map[string][]byte, f Facts) (Plan, error) {
	t.Helper()
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: &fakePlanner{files: files}}, Registry: reg,
		Facts: func(context.Context) Facts { return f }})
	return k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
}

// TestOfferingProducersFallbackWithoutAvailability: with the availability
// unread the plan says availability unread and only asks for a producer
// at all; read, every environment the offering is available in needs its
// own producer, at producers.<environment>.
func TestOfferingProducersFallbackWithoutAvailability(t *testing.T) {
	aws := pinned("reg.io/acme/aws")
	reg := (&fakeRegistry{}).add(Block{Ref: aws})
	p, err := planWithFacts(t, reg, producers(aws.String()), Facts{})
	if err != nil || !slices.Contains(p.Gates, GateResult{Gate: "producers", Verdict: availabilityUnread}) {
		t.Fatalf("%+v %v", p.Gates, err)
	}
	p, err = planWithFacts(t, reg, producers(aws.String()), Facts{Availability: map[string][]string{"pg": {"staging", "production"}}})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingWithoutProducer || r.Path != "producers.production" || slices.ContainsFunc(p.Gates, func(g GateResult) bool { return g.Gate == "producers" }) {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := planWithFacts(t, reg, producers(aws.String()), Facts{Availability: map[string][]string{"other": {"production"}}}); err != nil {
		t.Fatal(err)
	}
}

// accessComposition is a hosted Composition composing a ClusterRole inside
// a provider-kubernetes Object.
const accessComposition = "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nspec:\n  resources:\n" +
	"    - base:\n        apiVersion: kubernetes.crossplane.io/v1alpha2\n        kind: Object\n" +
	"        spec: {forProvider: {manifest: {apiVersion: rbac.authorization.k8s.io/v1, kind: ClusterRole}}}\n      patches: [{fromFieldPath: spec.size}]\n"

// TestOfferingInventoryAtPlanAndPublish: a hosted Composition, or one a
// named producer's artifact holds, that can create a kind outside creates
// is ProducerResourceNotAllowed at plan, and again at publish.
func TestOfferingInventoryAtPlanAndPublish(t *testing.T) {
	creates := "creates: [{group: kubernetes.crossplane.io, kind: Object}]\n"
	_, err := planOffering(t, nil, map[string][]byte{"composition.yaml": []byte(accessComposition), ProducersFile: []byte(creates)})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerResourceNotAllowed || r.Path != "composition.yaml:spec.resources[0].base.spec.forProvider.manifest" {
		t.Fatal(err)
	}
	hosted := Block{Ref: pinned("reg.io/acme/platform/producers/access"), Files: map[string][]byte{"composition.yaml": []byte(accessComposition)}}
	reg := (&fakeRegistry{}).add(hosted)
	files := map[string][]byte{ProducersFile: []byte("producers: {staging: " + hosted.Ref.String() + "}\n" + creates)}
	_, err = planOffering(t, reg, files)
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerResourceNotAllowed || !strings.HasPrefix(r.Path, "producers/staging/composition.yaml:") {
		t.Fatal(err)
	}
	ok := Block{Ref: hosted.Ref}
	pl := &fakePlanner{files: files}
	reg = (&fakeRegistry{}).add(ok)
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Registry: reg})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
	if err != nil {
		t.Fatal(err)
	}
	reg.blocks[ok.Ref.Repo+"@"+ok.Ref.Digest] = hosted
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.ProducerResourceNotAllowed || len(pl.approvals) != 0 {
		t.Fatalf("%v %d", err, len(pl.approvals))
	}
}

// secretComposition composes a Secret inside a provider-kubernetes Object,
// named from the composite, holding key.
func secretComposition(key string) string {
	return "apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nspec:\n  resources:\n" +
		"    - base:\n        apiVersion: kubernetes.crossplane.io/v1alpha2\n        kind: Object\n" +
		"        spec: {forProvider: {manifest: {apiVersion: v1, kind: Secret, metadata: {name: x}, stringData: {" + key + ": x}}}}\n" +
		"      patches: [{fromFieldPath: metadata.name, toFieldPath: spec.forProvider.manifest.metadata.name}]\n"
}

// TestOfferingPublishBindsProducerSecretToOutputs: the pinned producer may
// compose only the connection Secret the offering's signed outputs declare;
// any other Secret is ProducerResourceNotAllowed, with its next step, at plan
// and again at publish, whatever the producer's own plan was told.
func TestOfferingPublishBindsProducerSecretToOutputs(t *testing.T) {
	ref := pinned("reg.io/acme/platform/producers/kube-secret")
	binding := func(keys string) map[string][]byte {
		return map[string][]byte{ProducersFile: []byte("producers: {staging: " + ref.String() + "}\n" +
			"creates: [{group: kubernetes.crossplane.io, kind: Object}]\noutputs: {keys: [" + keys + "], secret: \"{name}\"}\n")}
	}
	declared := (&fakeRegistry{}).add(Block{Ref: ref, Files: map[string][]byte{"composition.yaml": []byte(secretComposition("endpoint"))}})
	if _, err := planOffering(t, declared, binding("endpoint")); err != nil {
		t.Fatalf("the declared connection Secret was refused: %v", err)
	}
	noSecret := map[string][]byte{ProducersFile: []byte("producers: {staging: " + ref.String() + "}\n" +
		"creates: [{group: kubernetes.crossplane.io, kind: Object}]\noutputs: {keys: [endpoint]}\n")}
	for name, files := range map[string]map[string][]byte{"other key": binding("password"), "no keys": binding(""),
		"no outputs.secret": noSecret} {
		_, err := planOffering(t, declared, files)
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerResourceNotAllowed || !strings.HasPrefix(r.Path, "producers/staging/composition.yaml:") || !strings.Contains(r.CLI, "outputs.keys") {
			t.Fatalf("%s: an undeclared Secret was not refused with its next step: %v", name, err)
		}
	}
	// Planned against a producer whose Secret matched, published once the
	// pinned digest holds one that does not: refused at publish.
	pl := &fakePlanner{files: binding("endpoint")}
	reg := (&fakeRegistry{}).add(Block{Ref: ref, Files: map[string][]byte{"composition.yaml": []byte(secretComposition("endpoint"))}})
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}, Registry: reg})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
	if err != nil {
		t.Fatal(err)
	}
	reg.blocks[ref.Repo+"@"+ref.Digest] = Block{Ref: ref, Files: map[string][]byte{"composition.yaml": []byte(secretComposition("password"))}}
	if _, err := k.Publish(t.Context(), p, Approval{}); codeOf(err) != refusal.ProducerResourceNotAllowed || len(pl.approvals) != 0 {
		t.Fatalf("%v %d", err, len(pl.approvals))
	}
}

// TestOfferingChartReadByDigest: a Release's chart is read through the
// registry by digest; a chart ref with no digest, or with no registry, is
// read by nothing and refused.
func TestOfferingChartReadByDigest(t *testing.T) {
	chart := pinned("reg.io/acme/platform/charts/cache")
	release := func(url string) map[string][]byte {
		return map[string][]byte{ProducersFile: []byte("creates: [{group: helm.m.crossplane.io, kind: Release}]\n"),
			"composition.yaml": []byte("apiVersion: apiextensions.crossplane.io/v1\nkind: Composition\nspec:\n  resources:\n" +
				"    - base: {apiVersion: helm.m.crossplane.io/v1beta1, kind: Release, spec: {forProvider: {chart: {url: \"" + url + "\"}}}}\n      patches: [{fromFieldPath: spec.size}]\n")}
	}
	reg := (&fakeRegistry{}).add(Block{Ref: chart, Files: map[string][]byte{"templates/job.yaml": []byte("apiVersion: batch/v1\nkind: Job\n")}})
	_, err := planOffering(t, reg, release("oci://"+chart.Repo+"@"+chart.Digest))
	if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerResourceNotAllowed || !strings.Contains(r.Message, "batch/Job is not in the offering's creates list") {
		t.Fatal(err)
	}
	for _, c := range []struct {
		reg  Resolver
		url  string
		want string
	}{{reg, "oci://" + chart.Repo + ":1.0.0", "names no digest"}, {nil, "oci://" + chart.Repo + "@" + chart.Digest, "registry"}, {&fakeRegistry{err: errors.New("503")}, "oci://" + chart.Repo + "@" + chart.Digest, "503"}} {
		_, err := planOffering(t, c.reg, release(c.url))
		if r, ok := refusal.As(err); !ok || r.Code != refusal.ProducerResourceNotAllowed || !strings.Contains(r.Message, c.want) {
			t.Errorf("%s: %v", c.url, err)
		}
	}
}

// TestProducerPrivilegedFieldsLoaded: a parameter that sets a field the
// producer's privileged list names (an AWS resource's public reach) needs
// a person, as the shared classes do.
func TestProducerPrivilegedFieldsLoaded(t *testing.T) {
	b := boundBlock(t, `{"public":{"type":"boolean","const":false}}`, "{fromFieldPath: spec.public, toFieldPath: spec.forProvider.publiclyAccessible}")
	if refused, person := judge(t, b); len(refused) != 0 || !slices.Equal(person, []refusal.Code{refusal.ParameterPrivileged}) {
		t.Fatalf("%+v %v", refused, person)
	}
}

// claimPlanner is fakePlanner writing decl as the plan's declarations.
type claimPlanner struct {
	fakePlanner
	decl string
}

func (d *claimPlanner) Plan(ctx context.Context, c Change) (Plan, error) {
	p, err := d.fakePlanner.Plan(ctx, c)
	p.Declarations = []byte(d.decl)
	return p, err
}

// TestOfferingPlanRefusesDirectClaims: an offering draft that declares a
// configuration with a ref is refused with OfferingClaimsDirectly at the
// ref.
func TestOfferingPlanRefusesDirectClaims(t *testing.T) {
	pl := &claimPlanner{fakePlanner: fakePlanner{files: observed}, decl: "pactoVersion: \"2.6\"\nservice: {name: pg, version: 1.0.0, offering: postgresql}\n" +
		"configurations: [{name: db, ref: 'oci://reg.io/acme/postgresql:1.0.0'}]\n"}
	k := NewKernel(Options{Planners: map[Kind]Planner{KindOffering: pl}})
	p, err := k.PlanChange(t.Context(), Change{Kind: KindOffering, Name: "pg"})
	if r, ok := refusal.As(err); !ok || r.Code != refusal.OfferingClaimsDirectly || r.Path != "configurations[0].ref" || p.Refusals[0].Code != refusal.OfferingClaimsDirectly {
		t.Fatalf("%+v %v", p.Refusals, err)
	}
}
