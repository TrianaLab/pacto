package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"github.com/Masterminds/semver/v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/wrapgen"
)

// This file holds the inferred offerings the production cluster's operator
// maps from its Crossplane XRDs (515-S4): signed with the installation key,
// pushed to the installation's own contribution repository and read through
// the cluster's detection, as fleetsrc.DetectionSource reads them. s3-bucket
// is inferred only; objectstore was accepted at generation 3 as the declared
// objectstore 1.0.0 and its XRD has since changed, so that offering drifts.
// Nothing here is a published bundle: every revision is built in memory.

const (
	demoOfferingProducer = "crossplane-" + prodClusterID
	// demoOfferingRepository is the installation's own repository, under
	// the registry its detection advertises.
	demoOfferingRepository = "ghcr.io/acme/" + contract.InferredRepository + "/" + demoOfferingProducer + "/" + contract.ContributionsRepository
	// demoOfferingKeyID is the installation key detected.json advertises.
	demoOfferingKeyID   = "339e2ff917630507b6a423b5ce084e285d1fa65d93b3e27a6195d3bbebc9ae23"
	demoOfferingSchema  = "configuration/provisioning.schema.json"
	demoOfferingObject  = "source/object.yaml"
	demoOfferingClasses = "source/classes.yaml"
	// demoOfferingNoDraft is why the demo saves no offering draft (R7-12): a person who may accept it signs it with the
	// simulated sign-in, so the reason never claims that nobody signs here
	demoOfferingNoDraft = "the demo saves no draft of an offering: a person on its owning team accepts it with their sign-in"
	// demoObjectstoreAsker is the person who accepted objectstore.
	demoObjectstoreAsker = "dana@acme.example"
)

// demoXRD is one XRD as the operator mapped it.
type demoXRD struct {
	slug, kind, name, summary string
	generation                int64
	classes                   []string // sorted Composition names
	properties                string   // the JSON of the spec's properties, closed
}

var (
	demoXBucket = demoXRD{slug: "s3-bucket", kind: "CompositeResourceDefinition", name: "xbuckets.storage.acme.io", generation: 2,
		summary: "S3 bucket, policy and IAM role", classes: []string{"large", "small"},
		properties: `"region": {"type": "string", "enum": ["eu-west-1", "us-east-1"], "x-pacto-tier": "contract"},
    "storageGB": {"type": "integer", "minimum": 1, "maximum": 500, "x-pacto-tier": "contract"}`}
	demoObjectstore3 = demoXRD{slug: "objectstore", kind: "CompositeResourceDefinition", name: "xobjectstores.storage.acme.io", generation: 3,
		summary: "A shared object store.", classes: []string{"archive", "standard"},
		properties: `"region": {"type": "string", "enum": ["eu-west-1"], "x-pacto-tier": "contract"}`}
	// The other XRDs the operator found on the hub, offered by nobody yet:
	// the Found in your clusters candidates of Create an offering.
	demoXPostgres = demoXRD{slug: "rds-postgres", kind: "CompositeResourceDefinition", name: "xpostgresinstances.db.acme.io", generation: 3,
		summary: "RDS PostgreSQL with backups", classes: []string{"production", "standard"},
		properties: `"region": {"type": "string", "enum": ["eu-west-1", "us-east-1"], "x-pacto-tier": "contract"},
    "storageGB": {"type": "integer", "minimum": 20, "maximum": 1000, "x-pacto-tier": "contract"}`}
	demoXGCSBucket = demoXRD{slug: "gcs-bucket", kind: "CompositeResourceDefinition", name: "xgcsbuckets.storage.acme.io", generation: 1,
		summary: "GCS bucket and service account", classes: []string{"standard"},
		properties: `"region": {"type": "string", "enum": ["europe-west1"], "x-pacto-tier": "contract"}`}
	demoXRedis = demoXRD{slug: "elasticache-redis", kind: "CompositeResourceDefinition", name: "xredis.cache.acme.io", generation: 1,
		summary: "Redis replication group", classes: []string{"small"},
		properties: `"region": {"type": "string", "enum": ["eu-west-1"], "x-pacto-tier": "contract"}`}
	demoXQueue = demoXRD{slug: "sqs-queue", kind: "CompositeResourceDefinition", name: "xqueues.messaging.acme.io", generation: 1,
		summary: "SQS queue and its policy", classes: []string{"standard"},
		properties: `"region": {"type": "string", "enum": ["eu-west-1"], "x-pacto-tier": "contract"}`}
	// demoObjectstore4 is the XRD after a region was added: what drifted.
	demoObjectstore4 = demoXRD{slug: "objectstore", kind: demoObjectstore3.kind, name: demoObjectstore3.name, generation: 4,
		summary: demoObjectstore3.summary, classes: demoObjectstore3.classes,
		properties: `"region": {"type": "string", "enum": ["eu-west-1", "us-east-1"], "x-pacto-tier": "contract"}`}
)

// version is the inferred version of x, 0.0.0-inferred.<generation>.0.
func (x demoXRD) version() string { return fmt.Sprintf("0.0.0-inferred.%d.0", x.generation) }

// schema is x's provisioning schema: its properties plus the class enum,
// every object closed. It is built as a value and marshalled, never spliced
// into a JSON string.
func (x demoXRD) schema() string {
	props := map[string]any{}
	_ = json.Unmarshal([]byte("{"+x.properties+"}"), &props) // constants above
	props["class"] = map[string]any{"type": "string", "enum": x.classes, "x-pacto-tier": "contract"}
	out, _ := json.MarshalIndent(map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"region", "class"}, "properties": props,
	}, "", "  ")
	return string(out) + "\n"
}

// files are x's bundle in the public inferred-offering format: pacto.yaml
// with the offering section, the schema, the source object and classes and
// the record citing them.
func (x demoXRD) files() fstest.MapFS {
	pacto := fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  offering: %s\n  summary: %s\nconfigurations:\n- name: provisioning\n  schema: %s\n  required: true\n",
		contract.Current(), x.slug, x.version(), x.slug, x.summary, demoOfferingSchema)
	object := fmt.Sprintf("apiVersion: apiextensions.crossplane.io/v1\nkind: %s\nmetadata:\n  name: %s\n  generation: %d\n", x.kind, x.name, x.generation)
	var classes strings.Builder
	classes.WriteString("compositions:\n")
	for _, c := range x.classes {
		fmt.Fprintf(&classes, "- apiVersion: apiextensions.crossplane.io/v1\n  kind: Composition\n  name: %s\n", c)
	}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Inputs: contract.InferredInputs{Pacto: "6.5.0", Discovery: "xrdoffering/1", Sources: []contract.InferredSourceFile{
			{Path: demoOfferingClasses, Digest: digestOf(classes.String())}, {Path: demoOfferingObject, Digest: digestOf(object)}}},
		Fields: []contract.Inferred{
			{Field: "service.offering", Value: x.slug, Source: demoOfferingObject, Confidence: contract.ConfidenceLikely},
			{Field: "configurations[provisioning]", Value: demoOfferingSchema, Source: demoOfferingObject, Confidence: contract.ConfidenceLikely},
			{Field: "configurations[provisioning].class", Value: strings.Join(x.classes, ", "), Source: demoOfferingClasses, Confidence: contract.ConfidenceLikely},
		}}
	return fstest.MapFS{"pacto.yaml": {Data: []byte(pacto)}, demoOfferingSchema: {Data: []byte(x.schema())},
		demoOfferingObject: {Data: []byte(object)}, demoOfferingClasses: {Data: []byte(classes.String())},
		contract.InferredRecordFile: {Data: rec.Marshal()}}
}

// bundle is fsys as a bundle with its content digest.
func offeringBundle(fsys fstest.MapFS) (*contract.Bundle, *contract.Document, string) {
	raw := fsys["pacto.yaml"].Data
	c, doc, err := contract.ParseDocument(raw)
	if err != nil {
		panic(err) // the constants above
	}
	h, err := lock.HashFS(fsys)
	if err != nil {
		panic(err) // an in-memory FS
	}
	return &contract.Bundle{Contract: c, RawYAML: raw, FS: fsys}, doc, h
}

// digest is the content digest of x's bundle.
func (x demoXRD) digest() string {
	_, _, h := offeringBundle(x.files())
	return h
}

// revision is x as the detection's contribution reader returns it once its
// signature verified with the installation key, made recorded.
func (x demoXRD) revision(recorded time.Time) fleet.RawRevision {
	b, doc, h := offeringBundle(x.files())
	resolved := contract.OCIScheme + demoOfferingRepository + "@" + h
	return fleet.RawRevision{Bundle: b, Document: doc, Domain: contract.OCIDomain(resolved),
		RequestedRef: contract.OCIScheme + demoOfferingRepository + ":" + x.slug + "_" + x.version(), ResolvedRef: resolved, Digest: h,
		Contributor: &fleet.Contributor{Producer: demoOfferingProducer, KeyID: demoOfferingKeyID, Cluster: prodClusterID, ReadAt: demoNow(), AsOf: recorded}}
}

// demoOfferingTimes are when the operator pushed its newest record and when
// its last complete run finished.
func demoOfferingTimes() (recorded, observed time.Time) {
	return demoNow().Add(-40 * time.Minute), demoNow().Add(-2 * time.Minute)
}

// demoInferredOfferings are the operator's newest records: s3-bucket,
// objectstore at generation 4 and the XRDs nobody offers yet.
func demoInferredOfferings() []fleet.RawRevision {
	recorded, _ := demoOfferingTimes()
	var out []fleet.RawRevision
	for _, x := range demoFoundXRDs() {
		out = append(out, x.revision(recorded))
	}
	return out
}

// demoFoundXRDs are the XRDs the operator's newest records cite.
func demoFoundXRDs() []demoXRD {
	return []demoXRD{demoXBucket, demoObjectstore4, demoXGCSBucket, demoXPostgres, demoXRedis, demoXQueue}
}

// demoOfferingObservation is what the installation advertised it observed.
func demoOfferingObservation() fleet.OfferingObservation {
	_, observed := demoOfferingTimes()
	return fleet.OfferingObservation{Producer: demoOfferingProducer, Cluster: prodClusterID, Observed: []string{"elasticache-redis", "gcs-bucket", "objectstore", "rds-postgres", "s3-bucket", "sqs-queue"}, AsOf: &observed}
}

// demoOfferingRow is the producer row of the installation's offerings.
func demoOfferingRow() fleet.Provider {
	recorded, _ := demoOfferingTimes()
	row, _ := fleet.ProducerRow(fleet.ProducerFacts{Producer: demoOfferingProducer, Repository: demoOfferingRepository,
		Read: 2, NewestContribution: &recorded}, demoNow(), demoFreshness)
	row.Cluster, row.ClusterID = demoHubName, prodClusterID
	return row
}

// demoObjectstorePacto is objectstore 1.0.0 as dana accepted it, at the
// current pactoVersion.
var demoObjectstorePacto = `pactoVersion: "` + contract.Current() + `"
service:
  name: objectstore
  version: 1.0.0
  domain: platform
  offering: objectstore
  summary: A shared object store.
  owner:
    team: team-storage
configurations:
- name: provisioning
  schema: configuration/provisioning.schema.json
  required: true
`

// demoDeclaredObjectstore is objectstore 1.0.0, which dana accepted from
// the generation 3 record, signed with her own identity. Built in memory
// and never published.
func demoDeclaredObjectstore() (fleet.RawRevision, *contract.Bundle) {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:        contract.InferredSigner{Subject: demoObjectstoreAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman},
			InferredFrom: contract.OfferingInferredFrom(demoOfferingProducer, "objectstore", demoObjectstore3.digest())}}
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: []byte(demoObjectstorePacto)},
		demoOfferingSchema: {Data: []byte(demoObjectstore3.schema())}, contract.InferredRecordFile: {Data: rec.Marshal()}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "objectstore", "1.0.0"),
		ResolvedRef: demoRegistry + "objectstore@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: demoObjectstoreAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()}}, b
}

// demoStatusPage is status-page 1.0.0, an offering whose provider fixes every
// value: its provisioning schema is closed and declares no field, so a block of
// it says it has no settings (cold test 3 M17). dana accepted it from the XRD
// the operator found, as she accepted objectstore.
var demoStatusPage = demoXRD{slug: "status-page", kind: "CompositeResourceDefinition", name: "xstatuspages.ops.acme.io", generation: 1,
	summary: "A public status page entry for the service, with every value fixed by the platform."}

var demoStatusPagePacto = `pactoVersion: "` + contract.Current() + `"
service:
  name: status-page
  version: 1.0.0
  domain: platform
  offering: status-page
  summary: ` + demoStatusPage.summary + `
  owner:
    team: team-storage
configurations:
- name: provisioning
  schema: configuration/provisioning.schema.json
  required: true
`

// demoStatusPageSchema is a closed schema with no field: nothing to set.
const demoStatusPageSchema = "{\n  \"additionalProperties\": false,\n  \"properties\": {},\n  \"type\": \"object\"\n}\n"

// demoDeclaredStatusPage is status-page 1.0.0 as dana accepted it, built in
// memory as demoDeclaredObjectstore is.
func demoDeclaredStatusPage() (fleet.RawRevision, *contract.Bundle) {
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared,
			Asker:        contract.InferredSigner{Subject: demoObjectstoreAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman},
			InferredFrom: contract.OfferingInferredFrom(demoOfferingProducer, "status-page", demoStatusPage.digest())}}
	b, doc, h := offeringBundle(fstest.MapFS{"pacto.yaml": {Data: []byte(demoStatusPagePacto)},
		demoOfferingSchema: {Data: []byte(demoStatusPageSchema)}, contract.InferredRecordFile: {Data: rec.Marshal()}})
	return fleet.RawRevision{Bundle: b, Document: doc, RequestedRef: requestedRef(demoRegistry, "status-page", "1.0.0"),
		ResolvedRef: demoRegistry + "status-page@" + h, Digest: h,
		Provenance: &fleet.BundleProvenance{Signature: fleet.BundleSignature{Status: fleet.SignatureUnverified},
			Signers: []fleet.VerifiedSigner{{Subject: demoObjectstoreAsker, Issuer: handoverIssuer, Class: contract.SignerClassHuman}},
			Source:  "local", CheckedAt: demoNow()}}, b
}

// demoDeclaredOfferings are the offerings already declared, by name, with
// their version: a later acceptance must be above it and names no owner.
var demoDeclaredOfferings = map[string]string{"objectstore": "1.0.0"}

// planOffering is what accepting the inferred offering w as a declared
// offering would publish: planned in the tab through the block kernel with
// demoOfferingPlanner, signed by nobody.
func planOffering(w dashboard.DeclareWorkload, in *dashboard.OfferingInput) *dashboard.DeclareAnswer {
	in = cmp.Or(in, &dashboard.OfferingInput{})
	name := cmp.Or(in.Name, w.Offering)
	registry := cmp.Or(in.Registry, demoDeclareRegistry)
	command := func(intent string) string {
		verb := "plan"
		if intent != "" {
			verb = "publish"
		}
		parts := []string{"pacto block " + verb, "offering/" + name, "--start", "inferred:" + w.From,
			"--detected", "k8s:pacto-system/pacto-operator-detected", "--registry", registry, "--version", cmp.Or(in.Version, "<version>")}
		if in.Owner != "" {
			parts = append(parts, "--owner", in.Owner)
		}
		if intent != "" {
			parts = append(parts, "--intent", intent)
		}
		return strings.Join(parts, " ")
	}
	ans := &dashboard.DeclareAnswer{Signing: demoSigning(), Write: dashboard.DeclareWrite{Available: true}}
	from := block.ParseRef(w.From)
	k := demoBlocks(nil)
	planned, err := k.PlanChange(context.Background(), block.Change{Kind: block.KindOffering, Name: name, Registry: registry, Version: in.Version, Owner: in.Owner,
		Start: &block.Start{Inferred: &from}})
	if r, ok := refusal.As(err); ok {
		ans.Refusal = dashboard.Refused(r.WithCLI(command("")))
		return ans
	}
	x := demoOfferingSources()[w.From]
	producer, _ := contract.ContributionRef(from.Repo)
	inferredFrom := contract.OfferingInferredFrom(producer, name, from.Digest)
	p := &dashboard.DeclarePlan{Service: name, Version: in.Version, BundleRepo: registry + "/" + name, State: contract.DeclarationDeclared,
		InferredFrom: inferredFrom, Cluster: w.Cluster, Deploy: "none", Ranges: []dashboard.DeclareRange{}, Owner: in.Owner,
		Signer:   dashboard.DeclareSigner{Class: contract.SignerClassAgent, Source: "none", Why: demoNoSignIn},
		Contract: dashboard.NewDeclareText(planned.Declarations), Record: dashboard.NewDeclareText(offeringRecord(inferredFrom)),
		// the producer is named by its kind: its id carries the cluster uid, never a label
		Notes: []string{"Accepted from " + x.kind + " " + x.name + " generation " + fmt.Sprint(x.generation) + ", signed by its " + strings.SplitN(producer, "-", 2)[0] + " producer"}}
	p.IntentDigest = planned.IntentDigest
	ans.Plan, ans.Command = p, command(p.IntentDigest)
	return ans
}

// offeringRecord is the inferred record of an offering accepted from
// inferredFrom, asked by nobody.
func offeringRecord(inferredFrom string) []byte {
	return (&contract.InferredRecord{Format: contract.InferredRecordFormat, Inputs: contract.InferredInputs{Pacto: "4.6.0"},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: unsignedAsker, InferredFrom: inferredFrom}}).Marshal()
}

// demoOfferingPlanner plans, for the block kernel, the acceptance of an
// inferred offering the tab read: the checks pacto block plan offering/<name>
// runs, in its order (a release version, a contribution, the name it
// offers, a closed schema, a version above the declared one, an owner the
// first time), with the tab's inferred offerings as the source.
// TestDemoAcceptMatchesApp pins its codes and their order to the app's
// planner. It signs nothing. A retire is the offering's next version,
// drafted from the fleet's current revision as a service's (svc).
type demoOfferingPlanner struct{ life demoServicePlanner }

// Plan is the declared offering c accepts, or the first check it fails.
func (o demoOfferingPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	switch {
	case c.Start == nil && block.LifecycleChange(c):
		return o.life.Plan(ctx, c)
	case startsFromStarter(c):
		return planStarter(c)
	}
	if c.Start != nil && c.Start.Wrap != nil {
		p, err := planWrap(c)
		// a wrapped draft is a new offering unless the tab holds a release of its name: its first version names its owner,
		// as the app's planner refuses it (firstOfferingOwner)
		if err == nil && c.Owner == "" && o.life.bundle(block.Change{Kind: block.KindOffering, Name: p.Name}) == nil {
			err = block.OwnerRequiredFirst(p.Name, "offered")
		}
		return p, err
	}
	return planInferred(c)
}

// planWrap drafts an offering from the running release c's wrap start names,
// as a live host's planner does (pkg/wrapgen), from the values the start
// carries: the tab reads no release's values itself, so a wrap that carries
// none drafts the parameters it can close without them, or says which.
func planWrap(c block.Change) (block.Plan, error) {
	w := c.Start.Wrap
	choices := make([]wrapgen.Choice, len(w.Choices))
	for i, x := range w.Choices {
		choices[i] = wrapgen.Choice{Path: x.Path, Tier: x.Tier, Minimum: x.Minimum, Maximum: x.Maximum, Enum: x.Enum, Sensitive: x.Sensitive}
	}
	d, findings := wrapgen.Generate(wrapgen.Source{Kind: w.Kind, Name: w.Name, Namespace: w.Namespace, Chart: w.Chart, ChartVersion: w.ChartVersion,
		Repository: w.Repository, Values: w.Values, Objects: w.Objects}, choices)
	p := block.Plan{Name: cmp.Or(c.Name, w.Name)}
	for _, f := range findings {
		p.Refusals = append(p.Refusals, *refusal.Recorded(string(f.Code), refusal.FamilyParameters, f.Path, f.Message))
	}
	if d.Files == nil {
		return p, &p.Refusals[0]
	}
	p.Declarations, p.Files, p.IntentDigest = d.Files[contractFile], d.Files, filesDigest(d.Files)
	if len(p.Refusals) > 0 {
		return p, &p.Refusals[0]
	}
	return p, nil
}

// planInferred is the declared offering c accepts from an inferred
// offering the tab read, or the first check it fails.
func planInferred(c block.Change) (block.Plan, error) {
	refuse := func(code refusal.Code, msg string) (block.Plan, error) {
		return block.Plan{}, refusal.New(code, dashboard.RequestPath, msg)
	}
	declared := demoDeclaredOfferings[c.Name]
	v, verr := semver.StrictNewVersion(c.Version)
	from := inferredStart(c)
	x, ok := demoOfferingSources()[from]
	var doc any
	_ = json.Unmarshal([]byte(x.schema()), &doc) // a constant above
	open := schemax.OpenPaths(doc)
	switch {
	case c.Version == "":
		return refuse(refusal.VersionRequired, "set the version the declared offering is published at")
	case verr != nil || v.Prerelease() != "":
		return refuse(refusal.VersionConflict, "The version "+c.Version+" is no release version: set MAJOR.MINOR.PATCH")
	case from == "":
		return block.Plan{}, refusal.New(refusal.OfferingSourceInvalid, "start", "the demo plans an offering only from one Pacto found running, as start inferred, from a running release, or from the starter catalog")
	case !ok:
		return block.Plan{}, refusal.New(refusal.OfferingSourceInvalid, "start.inferred", "The tab read no inferred offering "+from)
	case c.Name != x.slug:
		return refuse(refusal.OfferingMismatch, "the inferred offering offers "+x.slug+", not "+c.Name)
	case len(open) > 0:
		return refuse(refusal.OfferingSchemaOpen, "the offering's parameters are not a closed space, open at provisioning: "+strings.Join(open, ", provisioning: ")+
			": close each path in a folder (additionalProperties: false, a type, a class enum) and accept it with --dir")
	case declared != "" && !v.GreaterThan(semver.MustParse(declared)):
		return block.Plan{}, refusal.New(refusal.VersionConflict, "version", "The version "+c.Version+" is no release version above "+declared)
	case c.Owner == "" && declared == "":
		return block.Plan{}, block.OwnerRequiredFirst(c.Name, "accepted")
	}
	text := fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  offering: %s\n  summary: %s\n", contract.Current(), c.Name, c.Version, c.Name, x.summary)
	if c.Owner != "" {
		text += "  owner:\n    team: " + c.Owner + "\n"
	}
	text += "configurations:\n- name: provisioning\n  schema: " + demoOfferingSchema + "\n  required: true\n"
	producer, _ := contract.ContributionRef(c.Start.Inferred.Repo)
	record := offeringRecord(contract.OfferingInferredFrom(producer, c.Name, c.Start.Inferred.Digest))
	// The producer is the installation the detection observed, as the app's
	// planner names it; the kernel refuses an offering with none.
	producers := fmt.Appendf(nil, "observed:\n  name: %q\n  detection: %q\n", c.Name, c.Start.Inferred.String())
	return block.Plan{Name: c.Name, Declarations: []byte(text), IntentDigest: digestOf(text + string(record)),
		Files: map[string][]byte{block.ProducersFile: producers}}, nil
}

// inferredStart is the inferred offering c starts from, or "": a start other
// than an inferred offering (a starter, a catalog of your own, a running
// release) names no source this tab read.
func inferredStart(c block.Change) string {
	if c.Start != nil && c.Start.Inferred != nil {
		return c.Start.Inferred.String()
	}
	return ""
}

// Publish writes nothing: the tab signs nothing, and a retire is published
// from the offering's folder.
func (o demoOfferingPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if p.Change.Start == nil && block.LifecycleChange(p.Change) {
		return o.life.Publish(ctx, p, a)
	}
	return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoOfferingNoDraft)
}

// demoOfferingSources are the inferred offerings the tab read, by the
// repository@digest the fleet shows.
func demoOfferingSources() map[string]demoXRD {
	out := map[string]demoXRD{}
	for _, x := range demoFoundXRDs() {
		out[demoOfferingRepository+"@"+x.digest()] = x
	}
	return out
}

// demoBlocks is the tab's block kernel: it plans the offering kind with
// demoOfferingPlanner, as the accept page does, and reads the bundles of
// the tab's fleet by their pinned reference (nil reads no registry), so
// POST /api/block/check judges a request's values as an installation does.
func demoBlocks(byRef map[string]*contract.Bundle) *block.Kernel {
	o := block.Options{Planners: map[block.Kind]block.Planner{block.KindOffering: demoOfferingPlanner{}}, Signer: demoKernelSigner}
	if byRef != nil {
		o.Registry = embedBlocks(byRef)
	}
	return block.NewKernel(o)
}

// embedBlocks reads the fleet's bundles as blocks, by repository and
// digest (the fleet's resolved references).
// ponytail: pinned reads only; it lists nothing and names no head, so a plan
// judges a new name free as it did with no registry.
type embedBlocks map[string]*contract.Bundle

func (g embedBlocks) Resolve(_ context.Context, r block.Ref) (block.Block, error) {
	b := g[contract.OCIScheme+r.Repo+"@"+r.Digest]
	if b == nil && r.Digest != "" {
		// a pinned reference is its content: a contract that names the bundle under the registry it was published to
		// (ghcr.io/trianalab/pacto/postgresql) reads the same bundle the demo fleet holds under its own (R17-08)
		for ref, x := range g {
			if strings.HasSuffix(ref, "@"+r.Digest) {
				b = x
				break
			}
		}
	}
	if b == nil {
		return block.Block{}, fmt.Errorf("%w: no bundle %s in the demo fleet", block.ErrNotFound, r)
	}
	files := map[string][]byte{}
	_ = fs.WalkDir(b.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[p], _ = fs.ReadFile(b.FS, p)
		}
		return nil
	})
	return block.FromBundle(r, b.Contract, files), nil
}

func (embedBlocks) List(context.Context, block.ListQuery) (block.ListPage, error) {
	return block.ListPage{}, errors.New("the demo lists no blocks")
}

// Head is the digest of the newest release the fleet holds of repo (the
// bookings stack's shared gateway, which a route names, is one), "" for none.
func (g embedBlocks) Head(_ context.Context, repo string) (string, error) {
	var digest string
	var top *semver.Version
	for k, b := range g {
		d, ok := strings.CutPrefix(k, contract.OCIScheme+repo+"@")
		if !ok || b == nil || b.Contract == nil {
			continue
		}
		if fleet.TriedVersion(b.Contract.Service.Version) {
			continue // a preview's prerelease is never a head (block.WithoutPreviews)
		}
		if v, err := semver.NewVersion(b.Contract.Service.Version); err == nil && (top == nil || v.GreaterThan(top)) {
			digest, top = d, v
		}
	}
	return digest, nil
}

func (embedBlocks) Previous(context.Context, block.Ref) (block.Ref, error) { return block.Ref{}, nil }

// demoBlockWriter serves POST /api/block/plan and /api/block/publish in the
// tab through demoBlocks: a plan is the kernel's, under the demo registry
// when the change names none, and a publish answers the planner's refusal,
// since the tab signs nothing.
// A person signs with the tab's simulated login (demoSigningFor): the plan's
// ticket is its intent and the publish answers the version it would write.
type demoBlockWriter struct {
	k   *block.Kernel
	who func(*http.Request) string
	// groups are the caller's groups; nil checks no team (a test's writer).
	groups func(*http.Request) []string
	// tab keeps what a person publishes of the platform map and its gate
	// blocks; nil keeps nothing (a test's writer).
	tab *tabPublished
}

// demoPlatformTeam is the group whose people remove platform objects.
const demoPlatformTeam = "team-platform"

// MayPublish implements dashboard.BlockPermissions, the one check of who
// publishes a change (cold test 12 B8): a person who is not on the platform
// team publishes no platform object (every kind but a service), as the
// dashboard turns those controls into a proposal for them (canChange); a
// publish forged past the page is refused here too. A new service from a
// golden path (kind golden-path with its start) is a service. An agent's
// change stays a draft a person publishes, and a test's writer (no groups)
// checks no team.
func (w demoBlockWriter) MayPublish(r *http.Request, c block.Change) error {
	if w.groups == nil || c.Kind == block.KindService || newService(c) || !w.person(r) || slices.ContainsFunc(w.groups(r), func(g string) bool { return contract.SameTeam(g, demoPlatformTeam) }) {
		return nil
	}
	return refusal.New(refusal.NotAllowed, "kind", "only team platform publishes "+kindNoun(c.Kind)+": your change goes to them as a draft they review")
}

// kindNoun names a kind with its article: "a golden path", "an offering",
// and the installation's settings, which take none (R11-16: "a settings").
func kindNoun(k block.Kind) string {
	w := strings.ReplaceAll(string(k), "-", " ")
	switch {
	case strings.HasSuffix(w, "settings"):
		return "the " + w
	case strings.ContainsAny(w[:1], "aeiou"):
		return "an " + w
	}
	return "a " + w
}

// mayRemove is MayPublish for a delete or retire, checked when it is
// planned: a person off team platform asks for it instead.
func (w demoBlockWriter) mayRemove(r *http.Request, c block.Change) error {
	if c.Action != block.ActionDelete && c.Action != block.ActionRetire {
		return nil
	}
	return w.MayPublish(r, c)
}

// fixesRange says c sets only dependency ranges of a published service:
// what Fix on Home publishes (dependencies.<name>.compatibility).
func fixesRange(c block.Change) bool {
	if c.Kind != block.KindService || c.Start != nil || (c.Action != "" && c.Action != block.ActionEdit) || c.Edit == nil || len(c.Edit.Set) == 0 {
		return false
	}
	for k, v := range c.Edit.Set {
		if _, isString := v.(string); !isString || !strings.HasPrefix(k, "dependencies.") || !strings.HasSuffix(k, ".compatibility") {
			return false
		}
	}
	return true
}

func (w demoBlockWriter) person(r *http.Request) bool { return w.who != nil && person(w.who(r)) }

// WritesSettings implements dashboard.SettingsWriter: every identified
// caller plans the installation's settings in the tab; an agent's publish is
// a draft and a person's is signed, as for every other kind.
func (w demoBlockWriter) WritesSettings(r *http.Request) bool { return w.who != nil && w.who(r) != "" }

func (w demoBlockWriter) Plan(r *http.Request, _ *dashboard.DeclareWorkload, c block.Change) (block.Plan, string, error) {
	c.Registry = cmp.Or(c.Registry, demoDeclareRegistry)
	if err := w.mayRemove(r, c); err != nil {
		return block.Plan{Kind: c.Kind, Name: c.Name, Change: c}, "", err
	}
	p, err := w.k.PlanChange(reqContext(r), c)
	if err == nil && w.person(r) {
		return p, p.IntentDigest, nil
	}
	return p, "", err
}

// reqContext is r's context; the tab's handler hands the writer no request
// (no middleware records it), so a nil one is the background.
func reqContext(r *http.Request) context.Context {
	if r == nil {
		return context.Background()
	}
	return r.Context()
}

// Publish plans the change again and publishes it only when it is still the
// plan the person reviewed, under the change set changeSet names.
func (w demoBlockWriter) Publish(r *http.Request, s *dashboard.DeclareWorkload, p block.Plan, changeSet string) (block.Ref, bool, error) {
	now, _, err := w.Plan(r, s, p.Change)
	if err != nil {
		return block.Ref{}, false, err
	}
	if now.IntentDigest != p.IntentDigest {
		return block.Ref{}, false, refusal.New(refusal.PlanStale, "intentDigest", "the change moved since the plan you reviewed (now "+now.IntentDigest+"): plan it again")
	}
	if w.person(r) {
		return w.personPublish(w.who(r), now)
	}
	ref, err := w.k.Publish(reqContext(r), now, block.Approval{ChangeSet: changeSet})
	if err == nil { // an agent's publish is a draft it sent: the Audit log names it as proposed (R10-09)
		who := ""
		if w.who != nil {
			who = w.who(r)
		}
		ref, err = w.tab.wrote(who, now, ref, true)
	}
	return ref, true, err
}

// personPublish is publishAs and its one Audit log record (R10-09, RC33): every publish a person signs passes here.
func (w demoBlockWriter) personPublish(who string, now block.Plan) (block.Ref, bool, error) {
	ref, draft, err := w.publishAs(who, now)
	if err != nil {
		return ref, draft, err
	}
	ref, err = w.tab.wrote(who, now, ref, draft)
	return ref, draft, err
}

// publishAs publishes the plan now a person who signed: a ladder or gate
// the tab keeps; a request from Offerings, or a Fix of a dependency's range,
// as the service's next revision, read by every page at once (the promoter
// carries it up the service's Stages, the demo story's chapters 2 and 3); a
// new offering from the starter catalog or one that implements an interface,
// listed in Offerings at once (the "Offer something to teams" demo); any
// other edit of a service (its owner, its summary) as its next revision too,
// so the page, every view and the Audit log read it (unified audit round 1,
// U03); anything else the tab keeps as the newest block of its kind, so the
// block list reads it back.
func (w demoBlockWriter) publishAs(who string, now block.Plan) (block.Ref, bool, error) {
	folds := w.tab != nil && w.tab.onRevision != nil
	if gone, err := w.retireOwn(now.Change, who); gone || err != nil {
		return block.Ref{Repo: now.Change.Registry + "/" + now.Change.Name, Version: now.Change.Version}, false, err
	}
	if e := now.Change.Edit; now.Change.Start == nil && e != nil && e.Vulnerability != nil && w.tab != nil && w.tab.onException != nil {
		ref, err := w.tab.except(now, who)
		return ref, false, err
	}
	if w.tab.stores(now) {
		return w.tab.publish(now, who), false, nil
	}
	if folds {
		if ref, draft, ok, err := w.publishFolded(who, now); ok {
			return ref, draft, err
		}
	}
	return w.tab.keep(now, who), false, nil
}

// publishFolded publishes now as a revision the fleet the tab reads folds
// (a preview, a new service, a request or range fix, a starter or interface
// offering, a service edit); ok is false for any other change.
func (w demoBlockWriter) publishFolded(who string, now block.Plan) (ref block.Ref, draft, ok bool, err error) {
	fix := fixesRange(now.Change)
	switch {
	case now.Change.Preview != "":
		ref, draft, err = w.previewRevision(now, who)
	case newService(now.Change):
		ref, draft, err = w.foldNew(requestRevision(now, who))(who)
	case fix || isRequest(now.Change):
		ref, draft, err = w.nextRevision(now, who, !fix)
	// R17-12 (RC101): an offering offered from what Pacto found (the offer wizard's inferred start) is declared as the
	// declarer accepts one, the fleet refolded, as a live host's declaration of it is
	case offersFound(now.Change) && w.tab.onFound != nil:
		producer, _ := contract.ContributionRef(now.Change.Start.Inferred.Repo)
		record := offeringRecord(contract.OfferingInferredFrom(producer, now.Change.Name, now.Change.Start.Inferred.Digest))
		ref, err = w.tab.onFound(now.Change.Name, string(now.Declarations), string(record), who)
	case startsFromStarter(now.Change) || implementsInterface(now.Change):
		if ref, draft, err = w.foldNew(starterRevision(now, who))(who); err == nil {
			w.tab.listed(now, ref, who)
		}
	case editsService(now):
		ref, draft, err = w.nextRevision(now, who, false)
	default:
		return block.Ref{}, false, false, nil
	}
	return ref, draft, true, err
}

// offersFound reports whether c offers an offering from what Pacto found (an inferred start).
func offersFound(c block.Change) bool {
	return c.Kind == block.KindOffering && c.Start != nil && c.Start.Inferred != nil
}

// editsService reports whether p is the next revision of a service the fleet
// holds: an edit whose plan carries the whole contract.
func editsService(p block.Plan) bool {
	return p.Change.Kind == block.KindService && p.Change.Start == nil && (p.Change.Action == "" || p.Change.Action == block.ActionEdit) && p.Files[contractFile] != nil
}

// retireOwn drops from the fleet the tab reads a service version the tab
// published itself, which nothing else holds, reporting whether it did.
func (w demoBlockWriter) retireOwn(c block.Change, who string) (bool, error) {
	if w.tab == nil || w.tab.onRetire == nil || c.Kind != block.KindService || c.Action != block.ActionRetire {
		return false, nil
	}
	return w.tab.onRetire(c, who)
}

// foldNew folds rev, a block's first revision who published, into the
// fleet the tab reads and answers its reference; err, from drafting it,
// folds nothing.
func (w demoBlockWriter) foldNew(rev fleet.RawRevision, err error) func(who string) (block.Ref, bool, error) {
	return func(who string) (block.Ref, bool, error) {
		if err == nil {
			err = w.tab.fold(rev, who)
		}
		if err != nil {
			return block.Ref{}, false, err
		}
		return refOf(rev), false, nil
	}
}

// nextRevision folds the service's next revision, a Fix, an edit or a
// request from Offerings (request), published by who: the provider creates
// what a request asks for and the promoter carries every published version
// up the service's Stages.
func (w demoBlockWriter) nextRevision(now block.Plan, who string, request bool) (block.Ref, bool, error) {
	rev, err := requestRevision(now, who)
	if err == nil {
		err = w.tab.fold(rev, who)
	}
	if err == nil && request && w.tab.onRequest != nil {
		w.tab.onRequest(rev, now.Change)
	}
	if err == nil && w.tab.onRelease != nil { // the promoter carries every published version up the service's Stages
		w.tab.onRelease(rev, who)
	}
	return refOf(rev), false, err
}

// PlanPending plans a pending agent draft's change again for the person,
// as Plan plans any change in the tab.
func (w demoBlockWriter) PlanPending(r *http.Request, c block.Change) (block.Plan, string, error) {
	return w.Plan(r, nil, c)
}

// PublishPending publishes a pending draft's plan as Publish does: planned
// again and refused when it moved.
func (w demoBlockWriter) PublishPending(r *http.Request, p block.Plan) (block.Ref, bool, error) {
	return w.Publish(r, nil, p, "")
}

// Test runs the conformance suite on the draft plan p would publish,
// planned again in the tab as Plan plans it; it writes nothing.
func (w demoBlockWriter) Test(r *http.Request, s *dashboard.DeclareWorkload, p block.Plan) (block.Report, error) {
	now, _, err := w.Plan(r, s, p.Change)
	if err != nil {
		return block.Report{}, err
	}
	return w.k.TestPlan(reqContext(r), now, block.TestOptions{}), nil
}
