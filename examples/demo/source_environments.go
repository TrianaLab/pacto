package main

import (
	"context"
	"fmt"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/examples/story"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/evidence"
	"github.com/trianalab/pacto/v4/pkg/fleet"
)

// Environments as offerings in the browser demo, with no new bundle: the
// platform accepted environment-vcluster, an offering that produces a
// cluster inside the hub, and environment-cloud, whose prod-eu target maps
// to a ProviderConfig the installation does not have. checkout-web 0.9.0
// asks environment-vcluster for the preview environment pr-482, which the
// adapter reports Ready; its cluster joined the hub as a member with no
// manual step and runs two targets. Every revision is built in memory and
// never published.

// demoPreviewEnv is the preview environment checkout-web declares.
const demoPreviewEnv = "pr-482"

// demoPreviewClusterUID is the kube-system UID of pr-482's produced cluster.
const demoPreviewClusterUID = "5b8e2d47-1c9a-4f3e-8d60-2a7f9b4c1e58"

// demoEnvironmentSchema closes the vcluster offering's target to
// in-cluster, which needs no ProviderConfig.
const demoEnvironmentSchema = `{"type":"object","additionalProperties":false,"properties":{"target":{"type":"string","enum":["in-cluster"],"default":"in-cluster"}}}` + "\n"

// demoCloudSchema closes the cloud offering's target to prod-eu and dev-eu,
// each a ProviderConfig of aws.upbound.io/v1beta1.
const demoCloudSchema = `{"type":"object","additionalProperties":false,"required":["target"],"properties":{"target":{"type":"string","enum":["prod-eu","dev-eu"],` +
	`"x-pacto-provider-config":{"apiVersion":"aws.upbound.io/v1beta1","kind":"ProviderConfig"}}}}` + "\n"

// demoEnvOfferingPacto is an environment offering named %[1]s with summary
// %[2]s: it produces a cluster through the cluster interface.
const demoEnvOfferingPacto = `pactoVersion: "2.6"
service:
  name: %[1]s
  version: 1.0.0
  offering: %[1]s
  summary: %[2]s
  owner:
    team: platform
capabilities:
- type: extension
  ref: ` + envoffering.Capability + `
configurations:
- name: environment
  schema: configuration/environment.schema.json
  required: true
`

// demoPreviewPacto is checkout-web 0.9.0, which declares pr-482 on the
// offering revision %[2]s, expiring at %[1]s, and pr-479, whose preview
// expires at %[3]s, within the day: one temporary environment that expires
// soon and one later.
const demoPreviewPacto = `pactoVersion: "2.6"
service:
  name: checkout-web
  version: 0.9.0
  owner:
    team: payments
  summary: The checkout pages, previewed per pull request
environments:
- name: ` + demoPreviewEnv + `
  lifetime: temporary
  expires: "%[1]s"
  owner:
    team: payments
  offering:
    ref: %[2]s
    compatibility: ^1.0.0
- name: pr-479
  lifetime: temporary
  expires: "%[3]s"
  owner:
    team: payments
`

// demoEnvOffering is the environment offering name as a revision whose
// configuration schema is schema.
func demoEnvOffering(name, summary, schema string) fleet.RawRevision {
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: fmt.Appendf(nil, demoEnvOfferingPacto, name, summary)},
		"configuration/environment.schema.json": {Data: []byte(schema)}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, name, "1.0.0"),
		ResolvedRef: demoRegistry + name + "@" + h, Digest: h}
}

// demoEnvironmentRevisions are the two environment offerings and the
// revision that declares pr-482 on the vcluster one.
func demoEnvironmentRevisions() []fleet.RawRevision {
	vcluster := demoEnvOffering("environment-vcluster", "A temporary cluster inside the hub, with no cloud account", demoEnvironmentSchema)
	cloud := demoEnvOffering("environment-cloud", "A cluster in the organization's cloud account", demoCloudSchema)
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: fmt.Appendf(nil, demoPreviewPacto,
		demoNow().Add(26*time.Hour).UTC().Format(time.RFC3339), vcluster.ResolvedRef, demoNow().Add(6*time.Hour).UTC().Format(time.RFC3339))}})
	preview := fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "checkout-web", "0.9.0"),
		ResolvedRef: demoRegistry + "checkout-web@" + h, Digest: h}
	return []fleet.RawRevision{vcluster, cloud, preview}
}

// demoPreviewProvisioning is the adapter's signed report of pr-482: Ready,
// with the cluster it produced.
func demoPreviewProvisioning(preview, vcluster fleet.RawRevision) fleet.RawProvisioning {
	return fleet.RawProvisioning{Service: "checkout-web", Digest: preview.Digest, Kind: "configuration", Name: fleet.EnvironmentUse,
		Environment: demoPreviewEnv, Provider: vcluster.Bundle.Contract.Service.Offering, ExternalRef: demoPreviewEnv,
		Phase: string(evidence.PhaseReady), Outcome: string(evidence.Observed), Producer: demoAdapter, ProducerKeyID: demoAdapter + "-4b2a9c1e",
		ObservedAt: demoNow().Add(-6 * time.Minute), Verified: true,
		Cluster: &evidence.ProducedCluster{UID: demoPreviewClusterUID, OIDCIssuer: "https://pr-482.environments.northwind.example",
			MemberKeyID: "sha256:6d1f0a9c", KubeconfigSecret: "pacto-environments/pr-482-kubeconfig"}}
}

// demoPreviewMember is pr-482's produced cluster as a member source: joined
// automatically, fresh, running checkout-web 0.9.0 and catalog-service
// 1.3.0 in pr-482.
func demoPreviewMember(src *EmbedSource, preview, vcluster fleet.RawRevision) fleet.Source {
	at := demoNow().Add(-3 * time.Minute)
	cl := &fleet.Cluster{ID: demoPreviewClusterUID, Name: demoPreviewEnv, NameSource: fleet.ClusterNameFromApproval,
		ProducedBy: &fleet.EnvironmentRef{Name: demoPreviewEnv, Offering: vcluster.Bundle.Contract.Service.Offering, Revision: vcluster.Digest}}
	target := func(scope, service, digest string) fleet.RawTarget {
		return fleet.RawTarget{Scope: scope, Kind: "Deployment", Name: service, Service: service, Digest: digest,
			Compliance: fleet.StatusCompliant, Coverage: &fleet.Coverage{Evaluated: 5, Required: 5}, EvidenceAt: &at, ReconciledAt: &at,
			Labels: map[string]string{fleet.TargetEnvironmentLabel: demoPreviewEnv, "app.kubernetes.io/name": service}}
	}
	st := &fleet.SourceState{Status: fleet.SourceAvailable, Ref: demoTargetsRepository + "@sha256:" + vcluster.Digest[len("sha256:"):],
		Signer: "member:" + demoPreviewEnv, Cluster: cl, LastSuccessfulSync: &at}
	return fleet.NewMemorySource("targets-"+demoPreviewClusterUID, fleet.SourceKindTargetSnapshot, &fleet.Collection{Cluster: cl, State: st,
		Targets: []fleet.RawTarget{target("pr-482-checkout", "checkout-web", preview.Digest),
			target("pr-482-catalog", "catalog-service", demoDigest(src, "catalog-service", "1.3.0"))}})
}

// demoProviderConfigs is what the hub's operator read of the ProviderConfigs
// environment-cloud's targets map to: dev-eu with federated identity, and no
// prod-eu.
func demoProviderConfigs(cluster string) []fleet.ProviderConfigObservation {
	row := envoffering.ProviderConfigRow{APIVersion: "aws.upbound.io/v1beta1", Kind: "ProviderConfig", Name: "dev-eu", Source: "IRSA"}
	row.Federation = envoffering.FederationOf(row.Source)
	return []fleet.ProviderConfigObservation{{Cluster: cluster, AsOf: demoNow().Add(-2 * time.Minute), Platform: true,
		Kinds: []string{envoffering.KindOf(row.APIVersion, row.Kind)}, Rows: []envoffering.ProviderConfigRow{row}}}
}

// demoRetiredEnv is the persistent environment checkout-web 0.8.0 declared
// and its newest accepted revision no longer does.
const demoRetiredEnv = "pr-301"

// demoDeliveryNamespace is where the promoter raises environment
// operations, which have no Stage.
const demoDeliveryNamespace = "pacto-system"

// heldEnvironmentDelete raises the delete of pr-301 the promoter planned
// when no accepted revision declared it any more: pr-301 was created
// persistent, so the delete is no declared expiry and waits for a person
// (EnvironmentDeleteNeedsPerson). Planned with delivery.PlanFor, as the
// promoter's EnvironmentReconciler plans it.
func (d *demoDelivery) heldEnvironmentDelete() {
	in := delivery.EnvironmentInput{Name: demoRetiredEnv, Now: d.clock(), Created: &delivery.EnvironmentCreation{
		Lifetime: contract.EnvironmentPersistent, OfferingDigest: "sha256:4b2a9c1e6d0f7a3b8c5e2d9f1a4b7c0e3d6f9a2b5c8e1d4f7a0b3c6e9d2f5a8b"}}
	spec := delivery.OperationSpec{Type: delivery.TypeProvision, Environment: demoRetiredEnv, Facet: delivery.FacetProvision,
		Actor: delivery.Actor{User: story.Promoter.User}}
	p := delivery.PlanFor(context.Background(), delivery.PlanInput{Spec: spec, Class: delivery.ClassController, Environment: &in, Now: in.Now})
	spec.Params.PlanDigest = delivery.ProvisionPlanDigest(p.Provision.Changes)
	spec.Reason = p.Provision.Changes[0].Action + " environment " + demoRetiredEnv + ": " + p.Provision.Changes[0].Reason
	spec.IntentDigest = delivery.IntentDigest(spec, delivery.StageSpec{})
	p.IntentDigest = spec.IntentDigest
	at := stamp(d.clock())
	o := &delivery.OperationObject{Metadata: delivery.ObjectMeta{Namespace: demoDeliveryNamespace, Name: demoRetiredEnv + "-provision-7f3c1",
		UID: "op-env-" + demoRetiredEnv, CreationTimestamp: at, Labels: map[string]string{delivery.EnvironmentOperationLabel: demoRetiredEnv}}, Spec: spec}
	o.Status.Plan, o.Status.Verdicts, o.Status.Times.Admitted, o.Status.Phase, o.Status.Question = &p, p.Verdicts, at, delivery.PhaseHeld, p.Question
	d.ops = append(d.ops, o)
}
