package delivery

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// producersRef is the postgresql offering shipping producers as its
// producers file.
func producersRef(producers string) PlanInput {
	r := offeringRef(c3, pgSchema, false)
	fsys := r.OfferingFS.(fstest.MapFS)
	fsys["producers.yaml"] = &fstest.MapFile{Data: []byte(producers)}
	return provisionIn(Revision{}, consumer(c2, "", r))
}

const pgProducer = "oci://reg.example/platform/producers/provider-sql:1.0.0@" + c1

// TestProvisionChangeRendersOn: an offering that names its producers
// renders on the Stage's cluster, or on the hub for control-plane; one that
// names none leaves both fields empty, so its plan digest is unchanged.
func TestProvisionChangeRendersOn(t *testing.T) {
	place := RenderPlace{Cluster: "member-uid", Hub: "hub-uid"}
	for _, tc := range []struct{ file, rendersOn, cluster string }{
		{"producers: {staging: " + pgProducer + "}\n", "workload", "member-uid"},
		{"producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {identity: {serviceAccountField: sa}}\n", "control-plane", "hub-uid"},
	} {
		in := producersRef(tc.file)
		in.Place = place
		c := planOf(in).Provision.Changes[0]
		if c.RendersOn != tc.rendersOn || c.Cluster != tc.cluster {
			t.Errorf("%q: got %q on %q", tc.file, c.RendersOn, c.Cluster)
		}
	}
	in := createIn()
	in.Place = place
	if c := planOf(in).Provision.Changes[0]; c.RendersOn != "" || c.Cluster != "" {
		t.Errorf("no producers file: got %q on %q", c.RendersOn, c.Cluster)
	}
}

// TestProvisionProducerNotInstalledFails: a render cluster whose inventory
// was read and lacks the environment's producer fails pacto.offering with
// ProducerNotInstalled and the install detail as next; one that holds it
// passes.
func TestProvisionProducerNotInstalledFails(t *testing.T) {
	in := producersRef("producers: {staging: " + pgProducer + "}\n")
	in.Place = RenderPlace{Cluster: "c1", Producers: map[string][]block.InstalledProducer{"c1": {{Name: "provider-other"}}}}
	in.Place.Package = func(ref string) (string, error) {
		if ref != pgProducer {
			t.Fatalf("read package of %s", ref)
		}
		return c2, nil
	}
	v := verdictOf(t, planOf(in), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ProducerNotInstalled) || !strings.Contains(v.Citation["next"], "--detail install --cluster c1") {
		t.Fatalf("got %+v", v)
	}
	// A package producer counts by the package digest its artifact declares,
	// never by name: a same-named package at another digest, or a hosted
	// entry with no Source, is not it.
	for _, spoof := range []block.InstalledProducer{{Name: "provider-sql"}, {Name: "provider-sql", Package: "evil/provider-sql@" + c3, Digest: c3}} {
		in.Place.Producers["c1"] = []block.InstalledProducer{spoof}
		if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.ProducerNotInstalled) {
			t.Fatalf("same-named %+v: got %+v", spoof, v)
		}
	}
	in.Place.Producers["c1"] = []block.InstalledProducer{{Name: "anything", Digest: c2}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("installed: got %+v", v)
	}
	// A hosted producer whose objects match another artifact's content is not
	// the one the offering pins; one matching the pinned artifact is.
	in.Place.Producers["c1"] = []block.InstalledProducer{{Name: "provider-sql", Source: "reg.example/platform/producers/provider-sql@sha256:other"}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.ProducerNotInstalled) {
		t.Fatalf("another artifact: got %+v", v)
	}
	in.Place.Producers["c1"][0].Source = "reg.example/platform/producers/provider-sql@" + c1
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("hosted installed: got %+v", v)
	}
	// A package Pacto cannot read leaves a package producer Unknown.
	in.Place.Producers["c1"] = []block.InstalledProducer{{Name: "provider-sql", Digest: c2}}
	in.Place.Package = func(string) (string, error) { return "", errors.New("registry down") }
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "registry down") {
		t.Fatalf("package unread: got %+v", v)
	}
	in.Place.Package = nil
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown {
		t.Fatalf("no package reader: got %+v", v)
	}
}

// TestProvisionProducerIsThePackage: a producer ref that is itself the
// package (an adapter's producer names the Crossplane package) is
// installed when the cluster lists that very digest, with nothing read.
func TestProvisionProducerIsThePackage(t *testing.T) {
	in := producersRef("producers: {staging: " + pgProducer + "}\n")
	in.Place = RenderPlace{Cluster: "c1", Producers: map[string][]block.InstalledProducer{"c1": {{Name: "provider-sql", Digest: c1}}}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("the package itself installed: got %+v", v)
	}
}

// TestProvisionProducerInventoryUnreadIsUnknown: an unread inventory, or a
// control-plane offering whose hub Pacto cannot tell, is Unknown, never a
// pass.
func TestProvisionProducerInventoryUnreadIsUnknown(t *testing.T) {
	in := producersRef("producers: {staging: " + pgProducer + "}\n")
	in.Place = RenderPlace{Cluster: "c1"}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "was not read") {
		t.Fatalf("unread: got %+v", v)
	}
	in = producersRef("producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {identity: {serviceAccountField: sa}}\n")
	in.Place = RenderPlace{Cluster: "c1", Producers: map[string][]block.InstalledProducer{"c1": {{Name: "provider-sql"}}}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "cannot tell the hub") {
		t.Fatalf("hub unknown: got %+v", v)
	}
	in = producersRef("producers: {staging: " + pgProducer + "}\n")
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "which cluster that is") {
		t.Fatalf("cluster unknown: got %+v", v)
	}
}

// TestProvisionControlPlaneKeysWithoutStoreRefused: a control-plane
// offering giving connection keys with no secrets-store is refused at the
// path; an environment with no producer is OfferingWithoutProducer; an
// observed producer is never judged.
func TestProvisionControlPlaneKeysWithoutStoreRefused(t *testing.T) {
	in := producersRef("producers: {staging: " + pgProducer + "}\nrendersOn: control-plane\noutputs: {keys: [host]}\n")
	in.Place = RenderPlace{Cluster: "h", Hub: "h", Producers: map[string][]block.InstalledProducer{"h": {{Name: "provider-sql"}}}}
	v := verdictOf(t, planOf(in), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ParameterRequired) || !strings.Contains(v.Message, "outputs.secretStore") {
		t.Fatalf("got %+v", v)
	}
	in = producersRef("producers: {production: " + pgProducer + "}\n")
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.OfferingWithoutProducer) {
		t.Fatalf("no producer for staging: got %+v", v)
	}
	in = producersRef("observed: {name: cnpg, detection: cnpg}\n")
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("observed: got %+v", v)
	}
	// A wrapped workload's draft carries its own XRD and Composition: no
	// producer is installed for it, so none is asked for, and it is kept on
	// delete.
	in = producersRef("adopts: true\ncreates: [{group: apps, kind: Deployment}]\n")
	p := planOf(in)
	if v := verdictOf(t, p, GateOffering); v.Result != Pass {
		t.Fatalf("adopted: got %+v", v)
	}
	if c := p.Provision.Changes[0]; c.DeletionPolicy != DeletionOrphan {
		t.Fatalf("adopted: deletion policy %s", c.DeletionPolicy)
	}
}

// TestProvisionProducersFileUnreadableIsUnknown: a producers file that does
// not parse makes the plan Unknown.
func TestProvisionProducersFileUnreadableIsUnknown(t *testing.T) {
	in := producersRef("rendersOn: elsewhere\n")
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Unknown || !strings.Contains(v.Message, "rendersOn") {
		t.Fatalf("got %+v", v)
	}
	if b, why := offeringBinding(nil); b != nil || why != "" {
		t.Fatalf("no bundle: got %v %q", b, why)
	}
	if _, why := offeringBinding(fstest.MapFS{"producers.yaml": {Mode: 0o20000000000}}); why == "" {
		t.Fatal("a producers file that cannot be read is no binding")
	}
}

// TestProvisionUnreadInventoryNamesWhoReadsIt: an inventory that was not
// read leaves the producer's presence Unknown, and the reader's reason is
// part of the message, so the caller learns who can read it.
func TestProvisionUnreadInventoryNamesWhoReadsIt(t *testing.T) {
	in := producersRef("producers: {staging: " + pgProducer + "}\n")
	in.Place = RenderPlace{Cluster: "c1", Unread: "the promoter reads it"}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.HasSuffix(v.Message, "whose producer inventory was not read: the promoter reads it") {
		t.Fatalf("%+v", v)
	}
	if v := verdictOf(t, planOf(in), GateOffering); v.Citation["next"] == ProposeNext {
		t.Fatalf("a reader the promoter does not follow keeps the CLI check: %+v", v)
	}
	in.Place.ReadOnPropose = true
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || v.Citation["next"] != ProposeNext {
		t.Fatalf("the promoter reads the inventory once proposed: %+v", v)
	}
}
