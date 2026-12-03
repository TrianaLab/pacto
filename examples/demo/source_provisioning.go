package main

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/dashboard"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/lock"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Provisioning in the browser demo, with no new bundle: gift-cards 0.1.0
// asks the postgresql offering for a small database through its database
// configuration. The provider's adapter reports the production database
// Ready and says it reports no usage; gift-cards' new test Stage holds the
// provision Operation that would create the test one, planned by
// delivery.PlanFor over the real bundles; and one provision refusal shows a
// value the offering does not allow.

// demoProvisionEnv is the namespace and environment of gift-cards' new
// Stage: test, so the board keeps the story's environments.
const demoProvisionEnv = story.Test

// demoAdapter is the producer id the provider's adapter signs as.
const demoAdapter = "crossplane-adapter"

// demoAdapterProvisioning is the adapter's signed report on gift-cards
// 0.1.0's database in production: Ready, no usage reported by design, so
// the consumption line names the adapter instead of a gap. It is marked
// Verified because the WASM demo stands in for the Evidence Server, which
// accepts only signed reports.
func demoAdapterProvisioning(src *EmbedSource) fleet.RawProvisioning {
	name := delivery.ResourceName("commerce", "gift-cards", "database", "production")
	return fleet.RawProvisioning{Service: "gift-cards", Digest: demoDigest(src, "gift-cards", "0.1.0"), Kind: "configuration", Name: "database",
		Environment: "production", Provider: "postgresql", ExternalRef: fleet.ManagedObjectRef("PostgreSQLInstance", "prod", name),
		Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed), Producer: demoAdapter, ProducerKeyID: demoAdapter + "-4b2a9c1e",
		ObservedAt: demoNow().Add(-2 * time.Minute), Verified: true, UsageNotReported: true}
}

// ResolveBundle resolves a configuration ref to the embedded bundle of the
// same name and version, whatever registry it names: the demo serves every
// bundle from one place.
func (s *EmbedSource) ResolveBundle(_ context.Context, ref string) (*contract.Bundle, error) {
	repo, tag, _ := contract.SplitOCIRef(ref)
	if e := s.byName[path.Base(repo)][tag]; e != nil {
		return e.bundle, nil
	}
	return nil, fmt.Errorf("no embedded bundle %s", ref)
}

// lockedRevision is the embedded revision service version as delivery reads
// it: its contract reference, its bundle and its configuration refs
// resolved, each pinned to the digest its pacto.lock records.
func lockedRevision(src *EmbedSource, service, version string) delivery.Revision {
	return locked(src, src.byName[service][version], service)
}

// locked is the revision of e, a version of service, with its configuration
// refs resolved from src and pinned as lockedRevision pins them.
func locked(src *EmbedSource, e *versionEntry, service string) delivery.Revision {
	ref := demoRegistry + service + "@sha256:" + e.hash
	refs, _ := validation.ResolveConfigRefs(context.Background(), e.bundle.Contract, e.bundle.FS, validation.ConfigRefOptions{Resolver: src})
	if l, err := lock.ReadFS(e.bundle.FS); err == nil {
		for _, r := range l.References {
			if c, ok := refs[r.Name]; ok && r.Kind == "config" && r.From == "" {
				c.Ref = r.Ref + "@" + r.Digest
				refs[r.Name] = c
			}
		}
	}
	return delivery.Revision{Digest: "sha256:" + e.hash, ContractRef: ref, Bundle: e.bundle, ConfigRefs: refs}
}

// provisioning adds gift-cards' test Stage, the provision Operation the
// promoter raised there and one refused provision. snap is the narrative
// fleet, whose adapter reports give the plan its kind and impact.
func (d *demoDelivery) provisioning(src *EmbedSource, snap *fleet.FleetSnapshot) {
	d.mu.Lock()
	defer d.mu.Unlock()
	at := stamp(d.now().Add(-5 * time.Minute))
	s := newStage("gift-cards", demoProvisionEnv)
	s.Spec.Service.Domain = "commerce"
	s.Status.Conditions = []delivery.Condition{ready}
	d.stages = append(d.stages, s)

	to := lockedRevision(src, "gift-cards", "0.1.0")
	in := delivery.PlanInput{Spec: delivery.OperationSpec{Type: delivery.TypeProvision, Stage: s.Metadata.Name, Facet: delivery.FacetProvision,
		Reason: "gift-cards 0.1.0 runs in test", Params: delivery.Params{To: to.ContractRef}, Actor: delivery.Actor{User: story.Promoter.User}},
		Stage: s.Spec, Status: s.Status, Namespace: s.Metadata.Namespace, To: to, Running: to.ContractRef, Snapshot: snap,
		Class: delivery.ClassController, Production: []string{story.Prod}}
	changes := delivery.PlanProvision(delivery.ProvisionInput{Environment: demoProvisionEnv, Namespace: demoProvisionEnv, Service: s.Spec.Service, To: to, Snapshot: snap}).Changes
	in.Spec.Params.PlanDigest = delivery.ProvisionPlanDigest(changes)
	in.Spec.IntentDigest = delivery.IntentDigest(in.Spec, s.Spec)
	p := delivery.PlanFor(context.Background(), in)
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: demoProvisionEnv, Name: s.Metadata.Name + "-provision-" + strings.TrimPrefix(in.Spec.Params.PlanDigest, "sha256:")[:10],
		UID: "op-provision-gift-cards", CreationTimestamp: at}, Spec: in.Spec}
	o.Status.ActorClass, o.Status.ActorClassifiedBy = story.Policy.ClassifyBy(delivery.Identity{User: story.Promoter.User})
	o.Status.Plan, o.Status.Times.Admitted, o.Status.Times.Held, o.Status.Phase, o.Status.Question = &p, at, at, delivery.PhaseHeld, p.Question
	d.ops = append(d.ops, o)
	d.provisionRefused = []dashboard.ProvisionRefusal{d.refusedProvision(src)}
	d.changed()
}

// refusedProvision is one provision the parameters gate refused: someone
// asked 2000 GiB for catalog-service's database in test, and the
// postgresql offering allows at most 1000. The request is simulated; the
// code and the message are block.Check's, the parameter check every surface
// runs (ParameterOutOfRange, tiered offering or not), and the record is
// signed with the tab's key and read back as a cluster reads it.
func (d *demoDelivery) refusedProvision(src *EmbedSource) dashboard.ProvisionRefusal {
	rev := lockedRevision(src, "catalog-service", "1.3.0")
	cfg := rev.Bundle.Contract.Configurations[0]
	var codes []refusal.Code
	var refused []string
	schema, _ := validation.OfferingSchema(rev.ConfigRefs[cfg.Name]) // the locked demo offering always reads
	in := block.Input{Block: block.Block{Kind: block.KindOffering, Name: "postgresql", Params: schema}, Values: cfg.Values,
		Environments: map[string]map[string]any{demoProvisionEnv: {"storageGi": 2000}}}
	for _, f := range block.Check(context.Background(), in) {
		codes, refused = append(codes, f.Code), append(refused, delivery.GateParameters+": configuration "+cfg.Name+": "+f.Error())
	}
	r := delivery.ProvisionRefusal{Service: delivery.ServiceRef{Name: "catalog-service"}, Stage: "catalog-service", Namespace: demoProvisionEnv,
		Environment: demoProvisionEnv, Revision: rev.ContractRef, Codes: codes, Refused: refused,
		Next:    "change the values of configuration database in environment test",
		Message: "a gate refused it: the values are outside the offering's parameters", Operation: "catalog-service-provision-3f9a1c7e20",
		At: stamp(d.now().Add(-40 * time.Minute))}
	// ed25519 signing cannot fail, and the tab's own key verifies its record.
	bundle, _, _ := delivery.SignProvisionRefusal(context.Background(), edSigner{d.key}, delivery.NewProvisionRefusalStatement(r))
	st, id, _ := delivery.OpenProvisionRefusal(bundle, func(b []byte) error { return d.verifier("", 0, b) })
	st.Predicate.Record = id
	return dashboard.ProvisionRefusal{ProvisionRefusal: st.Predicate, Verified: true}
}
