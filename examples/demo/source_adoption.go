package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/trianalab/pacto/v5/examples/story"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
)

// Declarative adoption in the browser demo, with no new bundle: one Argo CD
// Application declares the impact gate (the operator's signed adoptions
// statement reads it clear), and one declares delivery: oci, so the operator
// placed a Stage beside it and raised the adopt Operation that switches its
// source from Git to its signed bundle, waiting for a person. The switch is
// planned by delivery.PlanAdoption over the Application, its live objects and
// the bundle's manifests, and its Operation by delivery.PlanFor. The second
// demo cluster (?cluster=observe) runs profile observe: no delivery, the
// declared gate, and the Overview's First value card.

// demoObserveCluster is the ?cluster= value of the second demo cluster.
const demoObserveCluster = "observe"

// demoAdoptService is the service whose Application declares delivery: oci.
const demoAdoptService = "loyalty-service"

var (
	// demoGateObject declares pacto.trianalab.io/gate: impact.
	demoGateObject = delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: story.Prod, Name: "payments-service"}
	// demoAdoptObject declares pacto.trianalab.io/delivery: oci.
	demoAdoptObject = delivery.DeclaredObject{Kind: delivery.KindApplication, Namespace: story.Test, Name: demoAdoptService}
)

// demoAdoptBundle is what loyalty-service's signed deploy bundle applies:
// the same objects Git applies, with the log level Git still carries from a
// hand edit.
var demoAdoptBundle = map[string]string{"deploy.yaml": `apiVersion: apps/v1
kind: Deployment
metadata:
  name: loyalty-service
spec:
  replicas: 2
---
apiVersion: v1
kind: Service
metadata:
  name: loyalty-service
spec:
  ports:
  - port: 8080
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: loyalty-service
data:
  LOG_LEVEL: info
`}

// demoAdoptLive is what Argo CD applies now from Git, as its status lists it.
var demoAdoptLive = map[delivery.ManifestObject]map[string]any{
	{Kind: "Deployment", Namespace: story.Test, Name: demoAdoptService}: {"apiVersion": "apps/v1", "kind": "Deployment",
		"metadata": map[string]any{"name": demoAdoptService, "namespace": story.Test}, "spec": map[string]any{"replicas": int64(2)}},
	{Kind: "Service", Namespace: story.Test, Name: demoAdoptService}: {"apiVersion": "v1", "kind": "Service",
		"metadata": map[string]any{"name": demoAdoptService, "namespace": story.Test}, "spec": map[string]any{"ports": []any{map[string]any{"port": int64(8080)}}}},
	{Kind: "ConfigMap", Namespace: story.Test, Name: demoAdoptService}: {"apiVersion": "v1", "kind": "ConfigMap",
		"metadata": map[string]any{"name": demoAdoptService, "namespace": story.Test}, "data": map[string]any{"LOG_LEVEL": "debug"}},
}

// adoption places the Stage the operator creates beside the declared
// Application and the adopt Operation it raised there, held for a person.
func (d *demoDelivery) adoption() {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	p := delivery.PlanAdoption(demoAdoptInput(now))
	s := newStage(demoAdoptService, story.Test)
	s.Metadata.Name, s.Metadata.UID = p.Stage, "stage-"+p.Stage
	s.Spec.ApplyRef.Kind = delivery.ApplierArgoCD
	managedStage(s)
	s.Status.Conditions = []delivery.Condition{ready}
	d.stages = append(d.stages, s)

	spec := delivery.OperationSpec{Type: delivery.TypeAdopt, Stage: s.Metadata.Name, Facet: delivery.FacetSource, Source: p.Source,
		Params: delivery.Params{To: p.Source.To.Revision}, Actor: delivery.Actor{User: story.Promoter.User}, Reason: p.Declaration}
	spec.IntentDigest = delivery.IntentDigest(spec, s.Spec)
	plan := delivery.PlanFor(context.Background(), delivery.PlanInput{Spec: spec, Stage: s.Spec, Status: s.Status, Namespace: story.Test,
		Class: delivery.ClassController, AdoptionObjects: p.Objects, Production: []string{story.Prod}})
	at := stamp(now.Add(-3 * time.Minute))
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: story.Test, UID: "op-adopt-" + demoAdoptService, CreationTimestamp: at,
		Name: s.Metadata.Name + "-adopt-" + strings.TrimPrefix(spec.IntentDigest, "sha256:")[:10]}, Spec: spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Plan, o.Status.Times.Admitted, o.Status.Phase, o.Status.Question = &plan, at, delivery.PhaseHeld, plan.Question
	d.ops = append(d.ops, o)
	d.changed()
}

// demoAdoptInput is what the operator's adoption pass reads about the
// declared Application: its Git source, the AppProject's source repos, the
// signed bundle of the version it runs and the objects it applies now.
func demoAdoptInput(now time.Time) delivery.AdoptionInput {
	bundle := delivery.InspectArtifact(delivery.ArgoCDContentMediaType, tgzOf(demoAdoptBundle), delivery.ManifestTarget{Namespace: story.Test}, delivery.BuiltinScope)
	live := slices.SortedFunc(maps.Keys(demoAdoptLive), func(a, b delivery.ManifestObject) int { return strings.Compare(a.Kind, b.Kind) })
	return delivery.AdoptionInput{Object: demoAdoptObject, Step: delivery.AdoptionOCI,
		Obj: map[string]any{"metadata": map[string]any{"annotations": map[string]any{delivery.AnnotationGate: delivery.DeclaredGateImpact, delivery.AnnotationDelivery: delivery.DeliveryOCI}},
			"spec": map[string]any{"project": "loyalty", "source": map[string]any{"repoURL": "https://git.example/loyalty/deploy.git", "targetRevision": "main", "path": "deploy/"}}},
		Service: demoAdoptService, StageNamespace: story.Test, Environment: story.Test, ProjectRead: true,
		ProjectSourceRepos: []string{"https://git.example/loyalty/*", "oci://" + demoPublishers.Registry + "/*"},
		Candidate: &delivery.AdoptionCandidate{URL: demoPublishers.Registry + "/" + demoAdoptService + "-deploy", Digest: recordID(demoAdoptService + "-deploy:2.0.0"),
			Version: "2.0.0", Publisher: "publish.yml on main", Signed: true},
		Live: live, LiveDocs: func(o delivery.ManifestObject) (map[string]any, bool) { doc, ok := demoAdoptLive[o]; return doc, ok },
		Bundle: &bundle, DeliveryOn: true, Now: now}
}

// tgzOf is files as the gzipped tar layer an Argo CD OCI source pulls.
func tgzOf(files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		// Writing to a bytes.Buffer cannot fail.
		_ = tw.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(files[name]))})
		_, _ = tw.Write([]byte(files[name]))
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

// adoptions is the declared objects as the operator's list answers them:
// the gate verdict from its signed adoptions statement (simulated: the demo
// signs none), and, with delivery on, the Stage beside the delivery: oci
// Application and its open source switch.
func (d *demoDelivery) adoptions(deliveryOn bool) func(*http.Request, string) (*delivery.AdoptionList, error) {
	return func(_ *http.Request, ns string) (*delivery.AdoptionList, error) {
		d.mu.Lock()
		defer d.mu.Unlock()
		now := stamp(d.now())
		reconciled := stamp(d.now().Add(-4 * time.Minute))
		rows := []delivery.AdoptionRow{
			{Adoption: delivery.Adoption{Object: demoGateObject, Step: delivery.AdoptionGate, DeclaredBy: delivery.DeclaredByAnnotation,
				Gate: delivery.GateVerdictClear, ReconciledAt: reconciled, AsOf: now}, Revert: "remove the annotation; the gate stops"},
		}
		if deliveryOn {
			row := delivery.AdoptionRow{Adoption: delivery.Adoption{Object: demoAdoptObject, Step: delivery.AdoptionOCI, DeclaredBy: delivery.DeclaredByAnnotation,
				Gate: delivery.GateVerdictClear, ReconciledAt: reconciled, AsOf: now}, Revert: "remove the annotation; Pacto plans the return to the git source"}
			for _, o := range d.ops {
				if o.Metadata.Namespace != demoAdoptObject.Namespace || o.Spec.Facet != delivery.FacetSource {
					continue
				}
				row.Stage, row.Service = o.Spec.Stage, demoAdoptService
				if o.Status.Phase != delivery.PhaseConcluded {
					row.Operation = o.Metadata.Name
				}
				if o.Status.Phase == delivery.PhaseHeld {
					row.Approval = "a person approves the source switch" // the floor of adopt and release is always a person
				}
			}
			rows = append(rows, row)
		}
		rows = slices.DeleteFunc(rows, func(r delivery.AdoptionRow) bool { return ns != "" && r.Object.Namespace != ns })
		slices.SortFunc(rows, func(a, b delivery.AdoptionRow) int { return strings.Compare(a.Object.Namespace, b.Object.Namespace) })
		return &delivery.AdoptionList{Adoptions: rows, AsOf: now, Completeness: string(fleet.CompletenessComplete)}, nil
	}
}

// wireObserve serves the second demo cluster from opts: profile observe
// serves no delivery, only the simulated session and the declared gate.
func (d *demoDelivery) wireObserve(opts *dashboard.Options) {
	opts.Auth = &dashboard.Auth{Login: true, State: d.State}
	opts.Adoptions = d.adoptions(false)
}

// wireFor serves cluster from opts: the observe cluster gets wireObserve,
// every other one the full delivery of wire.
func (d *demoDelivery) wireFor(cluster string, opts *dashboard.Options) {
	if cluster == demoObserveCluster {
		d.wireObserve(opts)
	} else {
		d.wire(opts)
	}
	if opts.Stats != nil { // the run records join what the tab's promoter concludes (runrecord.FromOperation)
		opts.Stats = d.runs.over(opts.Stats)
	}
}

// switchSource is what the promoter does once a person approved an adopt:
// it switches the Application's source to the bundle digest, and Argo CD
// keeps applying.
func (d *demoDelivery) switchSource(o *delivery.OperationObject) {
	o.Status.Question, o.Status.Phase, o.Status.Times.Started = "", delivery.PhaseRunning, stamp(d.clock())
	o.Status.Applied, o.Status.Times.Applied = true, o.Status.Times.Started
	d.conclude(o, delivery.Succeeded, "")
}
