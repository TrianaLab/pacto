package delivery

import (
	"context"
	"fmt"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// sandboxOffering is the postgresql offering contract at c3 as the
// registry answers it.
func sandboxOffering() Revision {
	o := &contract.Contract{PactoVersion: "2.4", Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql"},
		Configurations: []contract.Configuration{{Name: "default", Schema: "configuration/schema.json"}}}
	return Revision{ContractRef: "reg.example/offerings/postgresql@" + c3,
		Bundle: &contract.Bundle{Contract: o, FS: fstest.MapFS{"configuration/schema.json": {Data: []byte(pgSchema)}}}}
}

// sandboxIn is a person's sandbox of postgresql with values on the
// invoices Stage of env, expiring an hour after now, the offering accepted.
func sandboxIn(env string, values map[string]any) PlanInput {
	sb := &SandboxParams{Offering: "postgresql", OfferingRepository: "reg.example/offerings/postgresql", OfferingDigest: c3,
		Configuration: "sandbox-postgresql-x1", Values: values, Expires: now.Add(time.Hour).Format(time.RFC3339)}
	to := SandboxRevision(context.Background(), sb, sandboxOffering())
	in := provisionIn(Revision{}, to)
	in.Spec.Params, in.Running, in.LastProvisioned = Params{Sandbox: sb}, "", ""
	in.Spec.Actor, in.Class, in.Stage.Environment, in.Now = Actor{User: "ana"}, ClassHuman, env, now
	return in
}

func sandboxValues() map[string]any {
	return map[string]any{"class": "small", "storageGi": 5, "version": "16"}
}

// TestSandboxPlansOneCreateWithExpires: a sandbox plans one create of its
// own resource with the expiry, and reads no running revision.
func TestSandboxPlansOneCreateWithExpires(t *testing.T) {
	in := sandboxIn("staging", sandboxValues())
	in.RunningWhy = "the Pacto is re-evaluating" // a sandbox never waits on the running revision
	p := planOf(in)
	for _, v := range p.Verdicts {
		if v.Result != Pass {
			t.Errorf("%s = %s: %s", v.Gate, v.Result, v.Message)
		}
	}
	if p.Provision == nil || len(p.Provision.Changes) != 1 {
		t.Fatalf("got %+v", p.Provision)
	}
	c := p.Provision.Changes[0]
	if c.Action != ProvisionCreate || c.Expires != in.Spec.Params.Sandbox.Expires || c.OfferingDigest != c3 ||
		c.Name != ResourceName("", "invoices", "sandbox-postgresql-x1", "staging") || c.Class != "small" {
		t.Fatalf("change = %+v", c)
	}
	if p.Predicted == PredictWaits || p.Predicted == PredictRejected {
		t.Fatalf("predicted %s: %v", p.Predicted, p.Conflicts)
	}
}

// TestSandboxInProductionRefused: a sandbox never runs in production.
func TestSandboxInProductionRefused(t *testing.T) {
	p := planOf(sandboxIn("production", sandboxValues()))
	if v := verdictOf(t, p, GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.SandboxInProduction) {
		t.Fatalf("got %+v", v)
	}
	if p.Predicted != PredictRejected {
		t.Fatalf("predicted %s", p.Predicted)
	}
}

// TestSandboxExpiryBounded: an expiry that passed, lies past MaxSandboxTTL
// or is no time is refused; with no plan time it is unknown.
func TestSandboxExpiryBounded(t *testing.T) {
	for name, expires := range map[string]string{"passed": now.Add(-time.Minute).Format(time.RFC3339),
		"too far": now.Add(MaxSandboxTTL + time.Hour).Format(time.RFC3339), "not a time": "tomorrow"} {
		in := sandboxIn("staging", sandboxValues())
		in.Spec.Params.Sandbox.Expires = expires
		if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.ArgumentInvalid) {
			t.Errorf("%s: got %+v", name, v)
		}
	}
	in := sandboxIn("staging", sandboxValues())
	in.Now = time.Time{}
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Unknown {
		t.Errorf("no plan time: got %+v", v)
	}
}

// TestSandboxKeepsOfferingAndParameterGates: a sandbox's values go through
// pacto.parameters and its offering through pacto.offering.
func TestSandboxKeepsOfferingAndParameterGates(t *testing.T) {
	bad := sandboxValues()
	bad["shards"] = 3
	if v := verdictOf(t, planOf(sandboxIn("staging", bad)), GateParameters); v.Result != Fail || v.Citation["code"] != string(refusal.ParameterNotDeclared) {
		t.Errorf("undeclared parameter: got %+v", v)
	}
	in := sandboxIn("staging", sandboxValues())
	in.Offerings = nil // nobody checked its signature
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown {
		t.Errorf("unchecked offering: got %+v", v)
	}
	in = sandboxIn("staging", sandboxValues())
	in.To = SandboxRevision(context.Background(), in.Spec.Params.Sandbox, Revision{Err: "registry down"})
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Unknown {
		t.Errorf("unread offering: got %+v", v)
	}
}

// TestSandboxIntentDigestCoversSandbox: the values and expiry a sandbox
// asks for are part of what an approval covers.
func TestSandboxIntentDigestCoversSandbox(t *testing.T) {
	in := sandboxIn("staging", sandboxValues())
	before := IntentDigest(in.Spec, in.Stage)
	in.Spec.Params.Sandbox.Values = map[string]any{"class": "large"}
	if IntentDigest(in.Spec, in.Stage) == before {
		t.Error("changing the values kept the intent digest")
	}
	values := IntentDigest(in.Spec, in.Stage)
	in.Spec.Params.Sandbox.Expires = now.Add(2 * time.Hour).Format(time.RFC3339)
	if IntentDigest(in.Spec, in.Stage) == values {
		t.Error("changing the expiry kept the intent digest")
	}
}

// TestSandboxIntentOfCarriesExpiresAndValues: the intent of a succeeded
// sandbox carries its values, its expiry and the offering as revision.
func TestSandboxIntentOfCarriesExpiresAndValues(t *testing.T) {
	in := sandboxIn("staging", sandboxValues())
	p := planOf(in)
	op := OperationObject{Metadata: ObjectMeta{Name: "invoices-staging-provision-1", Namespace: "team-billing"}, Spec: in.Spec}
	op.Spec.Params.PlanDigest = ProvisionPlanDigest(p.Provision.Changes)
	op.Status.Plan = &p
	got, err := ProvisionIntentOf("c1", ServiceRef{Name: "invoices"}, op, in.To, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != in.Spec.Params.Sandbox.Ref() || len(got.Changes) != 1 || got.Changes[0].Expires != in.Spec.Params.Sandbox.Expires ||
		fmt.Sprint(got.Changes[0].Values["storageGi"]) != "5" {
		t.Fatalf("got %+v", got)
	}
	if err := got.Verify(); err != nil {
		t.Fatal(err)
	}
	if _, owes := ProvisionRefusalOf(ServiceRef{Name: "invoices"}, OperationObject{Spec: op.Spec, Status: OperationStatus{Outcome: Rejected}}); owes {
		t.Error("a rejected sandbox owes the consumer a provision refusal")
	}
}

// TestAssemblePlanInputSandboxReadsOnlyItsOffering: a sandbox reads its
// offering and no consumer revision, whatever runs in the environment.
func TestAssemblePlanInputSandboxReadsOnlyItsOffering(t *testing.T) {
	sb := sandboxIn("staging", sandboxValues()).Spec.Params.Sandbox
	stage := StageObject{Metadata: ObjectMeta{Namespace: "team-billing", Name: "invoices-staging"},
		Spec: StageSpec{Service: ServiceRef{Name: "invoices"}, Environment: "staging"}, Status: StageStatus{Pointer: dA}}
	src := &fakeSources{contracts: map[string]Revision{sb.Ref(): sandboxOffering()}}
	spec := OperationSpec{Type: TypeProvision, Facet: FacetProvision, Params: Params{Sandbox: sb}}
	in, err := AssemblePlanInput(context.Background(), src, spec, stage, ClassHuman, now, false)
	if err != nil || in.To.ContractRef != sb.Ref() || in.To.Bundle == nil || in.Running != "" || in.Snapshot == nil {
		t.Fatalf("got %+v %v", in, err)
	}
	if len(src.read) != 1 || src.read[0] != sb.Ref() {
		t.Fatalf("read %v", src.read)
	}
}

// TestSandboxStalePlanDigestRefused: a sandbox whose change differs from
// the one approved is refused as stale.
func TestSandboxStalePlanDigestRefused(t *testing.T) {
	in := sandboxIn("staging", sandboxValues())
	in.Spec.Params.PlanDigest = c1
	if v := verdictOf(t, planOf(in), GateProvisionTarget); v.Result != Fail || v.Citation["code"] != string(refusal.PlanStale) {
		t.Fatalf("got %+v", v)
	}
}

// TestPinnedBundleResolvesOnlyItsRef: with no resolver the offering was
// read with, a sandbox resolves no reference but its offering's.
func TestPinnedBundleResolvesOnlyItsRef(t *testing.T) {
	b := sandboxOffering().Bundle
	p := pinnedBundle{"oci://a", b, nil}
	if got, err := p.ResolveBundle(context.Background(), "oci://a"); err != nil || got != b {
		t.Fatalf("pinned: %v %v", got, err)
	}
	if _, err := p.ResolveBundle(context.Background(), "oci://b"); err == nil {
		t.Fatal("another reference resolved")
	}
}

// TestSandboxReadsTheAdaptersItsOfferingBinds: a sandbox of an implementing
// offering reads its interface and the adapters its producers file binds
// through the registry the offering was read from, so the adapter the
// sandbox renders through is bound, never "could not be read".
func TestSandboxReadsTheAdaptersItsOfferingBinds(t *testing.T) {
	iface, cnpg := kitFixture(t, "interface"), cnpgFixture(t)
	core := iface.Files["configuration/provisioning.schema.json"]
	o := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "postgresql", Version: "1.0.0", Offering: "postgresql",
		Implements: &contract.Implements{Ref: "oci://" + ifaceAt}}, Configurations: []contract.Configuration{{Name: "default", Schema: "configuration/schema.json"}}}
	reg := mapRegistry{
		"reg.example/offerings/postgresql@" + c3: {Contract: o, FS: fstest.MapFS{"configuration/schema.json": {Data: core},
			producer.OfferingFile: {Data: []byte("adapter: " + cnpgRepo + "@" + cnpgDigest + "\n")}}},
		ifaceAt:                     {Contract: iface.Contract, FS: filesMap(iface.Files)},
		cnpgRepo + "@" + cnpgDigest: {Contract: cnpg.Contract, FS: filesMap(cnpg.Files)},
	}
	sb := &SandboxParams{Offering: "postgresql", OfferingRepository: "reg.example/offerings/postgresql", OfferingDigest: c3,
		Configuration: "sandbox-postgresql-x1", Values: sandboxValues(), Expires: now.Add(time.Hour).Format(time.RFC3339)}
	to := SandboxRevision(t.Context(), sb, ResolveContract(t.Context(), reg, "oci://"+sb.Ref()))
	r := to.ConfigRefs[sb.Configuration]
	if r.Interface == nil || r.Adapters == nil || r.Adapters.Partial {
		t.Fatalf("interface %v, adapters %+v", r.Interface, r.Adapters)
	}
	if _, read := r.Adapters.ByRef[cnpgRepo+"@"+cnpgDigest]; !read {
		t.Fatalf("adapters %+v", r.Adapters.ByRef)
	}
}
