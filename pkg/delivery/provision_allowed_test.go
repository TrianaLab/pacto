package delivery

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// exposureSchema is a route offering: a contract-tier host under the
// installation's domains, an issuer from its list and a certificate named
// by another configuration.
const exposureSchema = `{"type":"object","additionalProperties":false,"properties":{
  "host":{"type":"string","x-pacto-allowed":"domains","x-pacto-tier":"contract"},
  "issuer":{"type":"string","x-pacto-allowed":"issuers","x-pacto-tier":"contract"},
  "certificate":{"type":"string","x-pacto-dependency":"certificate","x-pacto-tier":"contract"}}}`

// exposureRef is configuration route resolved to the http-route offering.
func exposureRef() validation.ResolvedConfigRef {
	o := &contract.Contract{Service: contract.Service{Name: "http-route", Version: "1.0.0", Offering: "http-route"}}
	fsys := fstest.MapFS{"configuration/schema.json": {Data: []byte(exposureSchema)}}
	ref := "oci://reg.example/offerings/http-route@" + c3
	return validation.ResolvedConfigRef{Name: "route", Ref: ref, OfferingRef: ref,
		Provider: o, Offering: o, OfferingFS: fsys, ProviderFS: fsys, SchemaPath: "configuration/schema.json", Schema: compileSchema(exposureSchema)}
}

// exposureIn provisions invoices' route with values in staging against
// lists.
func exposureIn(values map[string]any, lists *validation.AllowedLists) PlanInput {
	to := consumer(c2, "", exposureRef())
	to.Bundle.Contract.Configurations[0].Values = values
	in := provisionIn(Revision{}, to)
	in.Allowed = lists
	return in
}

var acmeLists = &validation.AllowedLists{Domains: []string{"apps.acme.io"}, Issuers: []string{"letsencrypt"}, IdentityProviders: []string{"corp"}}

func parametersOf(t *testing.T, in PlanInput) Verdict {
	t.Helper()
	return verdictOf(t, planOf(in), GateParameters)
}

func TestGateRefusesHostNotAllowed(t *testing.T) {
	v := parametersOf(t, exposureIn(map[string]any{"host": "invoices.example.com"}, acmeLists))
	if v.Result != Fail || v.Citation["code"] != string(refusal.HostNotAllowed) || !strings.Contains(v.Message, "invoices.example.com is outside") {
		t.Fatalf("got %+v", v)
	}
	if v := parametersOf(t, exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)); v.Result != Pass {
		t.Fatalf("a host under the domains: %+v", v)
	}
}

func TestGateRefusesIssuerNotAllowed(t *testing.T) {
	v := parametersOf(t, exposureIn(map[string]any{"issuer": "self-signed"}, acmeLists))
	if v.Result != Fail || v.Citation["code"] != string(refusal.IssuerNotAllowed) {
		t.Fatalf("got %+v", v)
	}
}

func TestGateEmptyListsRefuse(t *testing.T) {
	empty := &validation.AllowedLists{Domains: []string{}, Issuers: []string{}, IdentityProviders: []string{}}
	v := parametersOf(t, exposureIn(map[string]any{"host": "invoices.apps.acme.io", "issuer": "letsencrypt"}, empty))
	if v.Result != Fail || v.Citation["code"] != string(refusal.HostNotAllowed)+","+string(refusal.IssuerNotAllowed) {
		t.Fatalf("got %+v", v)
	}
}

// TestGateUncheckedListIsUnknown: with no lists read the gate asks a
// person, never refuses and never passes; so does a field naming a
// configuration that did not resolve.
func TestGateUncheckedListIsUnknown(t *testing.T) {
	v := parametersOf(t, exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, nil))
	if v.Result != Unknown || !strings.Contains(v.Message, "the Stage gate checks it") {
		t.Fatalf("got %+v", v)
	}
	in := exposureIn(map[string]any{"certificate": "tls"}, acmeLists)
	in.To.ConfigRefs["tls"] = validation.ResolvedConfigRef{Name: "tls", Err: errFake("registry down")}
	if v := parametersOf(t, in); v.Result != Unknown {
		t.Fatalf("unresolved dependency: %+v", v)
	}
	// Read, a field naming no certificate configuration is refused.
	if v := parametersOf(t, exposureIn(map[string]any{"certificate": "tls"}, acmeLists)); v.Result != Fail || v.Citation["code"] != string(refusal.ParameterOutOfRange) {
		t.Fatalf("no such configuration: %+v", v)
	}
}

// holder is billing's current report of its own route in staging, its
// revision carrying values.
func holder(in *PlanInput, values map[string]any) {
	rep := reportOf("billing", "team-billing/billing-route-staging")
	rep.Environment, rep.Kind, rep.Name, rep.Provider, rep.Digest = "staging", "configuration", "route", "http-route", c1
	in.Snapshot.Provisioning = append(in.Snapshot.Provisioning, rep)
	in.Snapshot.Services[rep.ServiceKey] = &fleet.ServiceRecord{Key: rep.ServiceKey, Name: "billing"}
	in.Snapshot.Revisions = map[fleet.RevisionKey]*fleet.ContractRevision{"billing@" + c1: {ServiceKey: rep.ServiceKey, Digest: c1,
		Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "route", Values: values}}}}}
}

func TestGateRefusesHostHeldByAnotherService(t *testing.T) {
	in := exposureIn(map[string]any{"host": "Invoices.apps.acme.io."}, acmeLists)
	holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
	v := parametersOf(t, in)
	if v.Result != Fail || v.Citation["code"] != string(refusal.HostHeld) || !strings.Contains(v.Message, "is held by billing in staging") {
		t.Fatalf("got %+v", v)
	}
	// Another host, or the same host in a report of another offering: no hold.
	in = exposureIn(map[string]any{"host": "orders.apps.acme.io"}, acmeLists)
	holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
	if v := parametersOf(t, in); v.Result != Pass {
		t.Fatalf("free host: %+v", v)
	}
	in = exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
	in.Snapshot.Provisioning[0].Provider = "postgresql"
	if v := parametersOf(t, in); v.Result != Pass {
		t.Fatalf("another offering: %+v", v)
	}
}

// onClusters places the Stage's staging and every environment of envs on
// the cluster each names, by a target of each service there, in a snapshot
// that knows those clusters.
func onClusters(in *PlanInput, envs map[string]string) {
	if in.Snapshot.Targets == nil {
		in.Snapshot.Targets = map[fleet.TargetKey]*fleet.TargetRecord{}
	}
	seen := map[string]bool{}
	for env, cl := range envs {
		for _, svc := range []string{"invoices", "billing"} {
			in.Snapshot.Targets[fleet.TargetKey(svc+"/"+env)] = &fleet.TargetRecord{Service: svc, ServiceKey: fleet.NewServiceKey(svc), Environment: env, Cluster: cl}
		}
		if !seen[cl] {
			seen[cl] = true
			in.Snapshot.Clusters = append(in.Snapshot.Clusters, fleet.ClusterRecord{Cluster: fleet.Cluster{ID: cl}})
		}
	}
}

// TestGateRefusesHostHeldOnTheSameCluster (R15-hosts): a gateway on one
// cluster serves a host once, and environments may share a cluster: a host
// another service, or the same service, holds in another environment on the
// Stage's cluster is refused, naming the holder; the same host on another
// cluster is free; a holder whose cluster Pacto cannot tell is Unknown.
func TestGateRefusesHostHeldOnTheSameCluster(t *testing.T) {
	const host = "invoices.apps.acme.io"
	for _, svc := range []string{"billing", "invoices"} {
		in := exposureIn(map[string]any{"host": host}, acmeLists)
		holder(&in, map[string]any{"host": host})
		rep := &in.Snapshot.Provisioning[0]
		rep.Environment, rep.Service, rep.ServiceKey = "production", svc, fleet.NewServiceKey(svc)
		in.Snapshot.Services[rep.ServiceKey] = &fleet.ServiceRecord{Key: rep.ServiceKey, Name: svc}
		in.Snapshot.Revisions["billing@"+c1].ServiceKey = rep.ServiceKey
		onClusters(&in, map[string]string{"staging": "hub", "production": "hub"})
		if v := parametersOf(t, in); v.Result != Fail || v.Citation["code"] != string(refusal.HostHeld) ||
			!strings.Contains(v.Message, "host "+host+" is held by "+svc+" in production, which shares a cluster with staging") {
			t.Fatalf("%s in production on staging's cluster: %+v", svc, v)
		}
		in.Snapshot.Targets, in.Snapshot.Clusters = nil, nil
		onClusters(&in, map[string]string{"staging": "hub", "production": "eu"})
		if v := parametersOf(t, in); v.Result != Pass {
			t.Fatalf("%s in production on another cluster: %+v", svc, v)
		}
		// The Stage's own cluster, as a merging reader read it, decides.
		in.Cluster = "eu"
		if v := parametersOf(t, in); v.Result != Fail {
			t.Fatalf("%s: the Stage on production's cluster: %+v", svc, v)
		}
	}
	// Several clusters, and nothing places the holder's environment: Unknown.
	in := exposureIn(map[string]any{"host": host}, acmeLists)
	holder(&in, map[string]any{"host": host})
	in.Snapshot.Provisioning[0].Environment = "production"
	onClusters(&in, map[string]string{"staging": "hub", "qa": "eu"})
	if v := parametersOf(t, in); v.Result != Unknown || !strings.Contains(v.Message, "or on its cluster") {
		t.Fatalf("an unplaced holder: %+v", v)
	}
}

// TestGateHeldHostReadsTheHoldersEnvironment: host is tunable, so billing's
// staging file may serve its own host there: the gate holds the host billing
// serves in staging, read from its revision's bundle, and leaves its
// contract default free in staging.
func TestGateHeldHostReadsTheHoldersEnvironment(t *testing.T) {
	b := bundle("billing", "1.0.0")
	b.Contract.PactoVersion = "2.6"
	b.Contract.Configurations = []contract.Configuration{{Name: "route", Ref: "oci://reg.example/offerings/http-route@" + c3, Values: map[string]any{"host": "billing.apps.acme.io"}}}
	b.Contract.Environments = []contract.Environment{{Name: "staging", File: "environments/staging.yaml"}}
	b.FS = fstest.MapFS{"environments/staging.yaml": {Data: []byte("route:\n  host: billing-staging.apps.acme.io\n")}}
	snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
		fleet.NewMemorySource("test", "memory", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: b, Digest: c1}}}))
	if err != nil {
		t.Fatal(err)
	}
	// The report names the revision the snapshot holds, or an earlier one no
	// later provision changed: the revision held sets its values.
	for _, reported := range []string{c1, c2} {
		for host, held := range map[string]bool{"billing-staging.apps.acme.io": true, "billing.apps.acme.io": false} {
			in := exposureIn(map[string]any{"host": host}, acmeLists)
			holder(&in, nil)
			in.Snapshot.Revisions, in.Snapshot.Provisioning[0].Digest = snap.Revisions, reported
			v := parametersOf(t, in)
			if got := v.Result == Fail && strings.Contains(v.Message, "host "+host+" is held by billing in staging"); got != held || !held && v.Result != Pass {
				t.Errorf("%s reported under %s: held %v, got %+v", host, reported, held, v)
			}
		}
	}
}

// TestGateHeldHostReportedUnderAnEarlierRevision: billing moved to a new
// revision whose provision left its route alone, so the route's report names
// the earlier revision, which the snapshot does not hold (it drops the
// report); the host is still held, with the values the running revision sets.
func TestGateHeldHostReportedUnderAnEarlierRevision(t *testing.T) {
	in := exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
	rep := in.Snapshot.Provisioning[0]
	in.Snapshot.Provisioning = nil
	in.Provisioned = []fleet.RawProvisioning{{Service: rep.Service, Digest: c3, Kind: rep.Kind, Name: rep.Name, Environment: rep.Environment,
		Provider: rep.Provider, ExternalRef: rep.ExternalRef, Outcome: rep.Outcome, ObservedAt: rep.ObservedAt, Verified: true}}
	v := parametersOf(t, in)
	if v.Result != Fail || v.Citation["code"] != string(refusal.HostHeld) || !strings.Contains(v.Message, "is held by billing in staging") {
		t.Fatalf("got %+v", v)
	}
	// The running revision's Pacto status sets the values, and a report the
	// snapshot already holds is read once.
	in.StatusValues = map[string]map[string]map[string]any{c1: {"route": {"host": "invoices.apps.acme.io"}}}
	in.Snapshot.Revisions["billing@"+c1].Contract.Configurations[0].Values = nil
	in.Snapshot.Provisioning = []fleet.ProvisioningRecord{rep}
	in.Provisioned = append(in.Provisioned, fleet.RawProvisioning{Service: rep.Service, Digest: rep.Digest, Kind: rep.Kind, Name: rep.Name,
		Environment: rep.Environment, Provider: rep.Provider, ExternalRef: rep.ExternalRef, Outcome: rep.Outcome, ObservedAt: rep.ObservedAt, Verified: true})
	if v := parametersOf(t, in); v.Result != Fail || !strings.Contains(v.Message, "is held by billing in staging") {
		t.Fatalf("status values: %+v", v)
	}
	in.Snapshot.Provisioning = nil
	in.Provisioned = in.Provisioned[:1]
	// An unverified report holds nothing.
	in.Provisioned[0].Verified = false
	if v := parametersOf(t, in); v.Result != Pass {
		t.Fatalf("unverified: %+v", v)
	}
}

// TestGateHeldHostNeverNamesAHiddenHolder: a holder outside the caller's
// view or the Stage's namespace refuses unnamed, one whose values cannot be
// read or whose report is stale is Unknown, and unread evidence is Unknown.
func TestGateHeldHostNeverNamesAHiddenHolder(t *testing.T) {
	var in PlanInput
	// A holder outside the caller's view, or in another namespace of a
	// snapshot holding every Pacto, refuses without its name: neither the
	// verdict nor the provision-refusal record names it.
	for _, hide := range []func(*PlanInput){
		func(in *PlanInput) { in.Snapshot.Services = map[fleet.ServiceKey]*fleet.ServiceRecord{} },
		func(in *PlanInput) { in.Namespace = "team-orders" },
	} {
		in = exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
		holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
		hide(&in)
		p := planOf(in)
		v := verdictOf(t, p, GateParameters)
		op := OperationObject{Spec: OperationSpec{Type: TypeProvision, Stage: "invoices-staging", Params: Params{To: "oci://reg.example/pactos/invoices@" + c2}}}
		op.Status.Outcome, op.Status.Verdicts = Rejected, p.Verdicts
		r, _ := ProvisionRefusalOf(ServiceRef{Name: "invoices"}, op)
		if v.Result != Fail || !strings.Contains(v.Message, "held by another service in staging") || strings.Contains(v.Message, "billing") || strings.Contains(strings.Join(r.Refused, " "), "billing") {
			t.Fatalf("hidden holder: %+v %+v", v, r.Refused)
		}
	}
	// The holder's values cannot be read: Unknown, counted, never named.
	in = exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	holder(&in, nil)
	for _, revs := range []map[fleet.RevisionKey]*fleet.ContractRevision{nil, {"billing@" + c1: {ServiceKey: fleet.NewServiceKey("billing"), Digest: c1,
		Contract: &contract.Contract{Configurations: []contract.Configuration{{Name: "edge"}}}}, "orders@" + c2: {ServiceKey: fleet.NewServiceKey("orders"), Digest: c2}}} {
		in.Snapshot.Revisions = revs
		if v := parametersOf(t, in); v.Result != Unknown || !strings.Contains(v.Message, "cannot read which host 1 other service holds in staging") || strings.Contains(v.Message+v.Citation["next"], "billing") {
			t.Fatalf("unreadable holder: %+v", v)
		}
	}
	// A stale report of the same host: Pacto cannot tell whether it still
	// holds it, so Unknown, never a free host.
	in = exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	holder(&in, map[string]any{"host": "invoices.apps.acme.io"})
	in.Snapshot.Provisioning[0].ObservedAt = now.Add(-30 * 24 * time.Hour)
	if v := parametersOf(t, in); v.Result != Unknown || !strings.Contains(v.Message, "last report of it is stale") {
		t.Fatalf("stale holder: %+v", v)
	}
	// The environment's provisioning evidence is unread: Unknown.
	in = exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	in.ProvisionedWhy = "the Evidence Server is down"
	if v := parametersOf(t, in); v.Result != Unknown || !strings.Contains(v.Message, "whether another service holds its host") {
		t.Fatalf("unread evidence: %+v", v)
	}
	in.ProvisionedWhy, in.Snapshot = "", nil
	if v := parametersOf(t, in); v.Result != Unknown {
		t.Fatalf("no graph: %+v", v)
	}
}

// TestGateRecordCarriesRuleCode: a provision the lists refuse owes a
// signed provision-refusal/v1 naming the rule's code and its next step.
func TestGateRecordCarriesRuleCode(t *testing.T) {
	p := planOf(exposureIn(map[string]any{"host": "invoices.example.com"}, acmeLists))
	op := OperationObject{Spec: OperationSpec{Type: TypeProvision, Stage: "invoices-staging", Params: Params{To: "oci://reg.example/pactos/invoices@" + c2}}}
	op.Status.Outcome, op.Status.Verdicts = Rejected, p.Verdicts
	r, ok := ProvisionRefusalOf(ServiceRef{Name: "invoices"}, op)
	if !ok || len(r.Codes) != 1 || r.Codes[0] != refusal.HostNotAllowed || !strings.Contains(r.Refused[0], "use a host under apps.acme.io") || r.Next == "" {
		t.Fatalf("refusal %+v %v", r, ok)
	}
	b, _, err := SignProvisionRefusal(t.Context(), plainSigner{}, NewProvisionRefusalStatement(r))
	if err != nil {
		t.Fatal(err)
	}
	if st, _, err := OpenProvisionRefusal(b, func([]byte) error { return nil }); err != nil || st.Predicate.Codes[0] != refusal.HostNotAllowed {
		t.Fatalf("open %+v %v", st, err)
	}
}

// TestGateReadsHolderFromPactoStatus: the promoter's snapshot rebuilds
// another service's revision from its Pacto status, with no
// configurations; the host it holds is read from the values that status
// records, so the held-host refusal fires on the production path.
func TestGateReadsHolderFromPactoStatus(t *testing.T) {
	var p PactoView
	raw := `{"metadata":{"namespace":"team-billing","name":"billing"},"status":{"contract":{"serviceName":"billing","version":"1.0.0"},
"evaluatedRevision":{"contractDigest":"` + c1 + `"},
"configurations":[{"name":"route","valueKeys":["host"],"properties":[{"key":"host","value":"invoices.apps.acme.io","type":"string"}]},
{"name":"nested","valueKeys":["tls"],"properties":[{"key":"tls","value":"map[host:x]","type":"object"}]},
{"name":"schema-only","properties":[{"key":"host","type":"string"}]}]}}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	vals := StatusValues([]PactoView{p, {}})
	if len(vals[c1]) != 2 || vals[c1]["route"]["host"] != "invoices.apps.acme.io" || vals[c1]["nested"]["tls"] != (omittedObject{}) {
		t.Fatalf("status values = %+v", vals)
	}
	in := exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
	holder(&in, nil)
	in.Snapshot.Revisions, in.StatusValues = nil, vals
	if v := parametersOf(t, in); v.Result != Fail || !strings.Contains(v.Message, "is held by billing in staging") {
		t.Fatalf("got %+v", v)
	}
	// An object beside the host (the route's tls) leaves the host readable.
	vals[c1]["route"]["tls"] = omittedObject{}
	if v := parametersOf(t, in); v.Result != Fail || !strings.Contains(v.Message, "is held by billing in staging") {
		t.Fatalf("beside an object: %+v", v)
	}
	// A host inside an object the status omits is unknown, never free.
	if !hidesHost([]validation.AllowedValue{{Path: []string{"tls", "host"}, Value: "x"}}, vals[c1]["nested"]) {
		t.Fatal("a host inside an omitted object reads as known")
	}
}

// TestContractHostRefusal (R15-hosts): the block plan of a contract asks
// HostsHeld for each environment it declares: a host its production file
// sets, held on production's cluster, is refused at the field with the
// holder named for a requester whose own view shows it; a contract that
// declares no environment is judged in the default one; an unresolved
// configuration, an unreadable environment file and an Unknown refuse
// nothing.
func TestContractHostRefusal(t *testing.T) {
	const host = "invoices.apps.acme.io"
	in := exposureIn(map[string]any{"host": "invoices-staging.apps.acme.io"}, acmeLists)
	holder(&in, map[string]any{"host": host})
	in.Snapshot.Provisioning[0].Environment = "production"
	in.Snapshot.Provisioning[0].ExternalRef = fleet.ManagedObjectRef("HTTPRoute", "team-other", "billing-route")
	in.Snapshot.Targets = map[fleet.TargetKey]*fleet.TargetRecord{"billing/production": {Service: "billing", Environment: "production", Cluster: "hub"}}
	ct := in.To.Bundle.Contract
	ct.Environments = append(ct.Environments, contract.Environment{Name: "production", File: "production.yaml"})
	fsys := fstest.MapFS{"staging.yaml": {Data: []byte("{}\n")}, "production.yaml": {Data: []byte("route:\n  host: " + host + "\n")}}
	claim := HostClaim{Service: "invoices", Viewer: true, Snapshot: in.Snapshot}
	r := ContractHostRefusal(claim, ct, fsys, in.To.ConfigRefs)
	// one cause in the message, one next step (the catalog's): never the two glued (R16-10)
	if r == nil || r.Code != refusal.HostHeld || r.Path != "configurations.route.values.host" ||
		r.Message != "The host "+host+" is held by billing in production." || r.CLI != "use another host, or release it where it is served now: the message names that service and environment, your own included" {
		t.Fatalf("got %+v", r)
	}
	if r := ContractHostRefusal(HostClaim{Service: "invoices", Snapshot: in.Snapshot}, ct, fsys, in.To.ConfigRefs); r == nil || !strings.Contains(r.Message, "held by another service") {
		t.Fatalf("outside the requester's view: %+v", r)
	}
	// The default environment: a contract with none, its host held there.
	bare := &contract.Contract{Configurations: []contract.Configuration{{Name: "route", Ref: ct.Configurations[0].Ref, Values: map[string]any{"host": host}}}}
	in.Snapshot.Provisioning[0].Environment = ""
	if r := ContractHostRefusal(claim, bare, fstest.MapFS{}, in.To.ConfigRefs); r == nil || !strings.Contains(r.Message, "held by billing in the default environment") {
		t.Fatalf("default environment: %+v", r)
	}
	refs := validation.ConfigRefs{"route": {Name: "route", Err: errFake("registry down")}}
	unread := fstest.MapFS{"staging.yaml": {Data: []byte("[")}, "production.yaml": fsys["production.yaml"]}
	if ContractHostRefusal(claim, bare, fstest.MapFS{}, refs) != nil || ContractHostRefusal(claim, ct, unread, in.To.ConfigRefs) != nil ||
		ContractHostRefusal(HostClaim{Service: "invoices"}, bare, fstest.MapFS{}, in.To.ConfigRefs) != nil {
		t.Fatal("an unresolved configuration, an unreadable file or no graph refuses")
	}
}

// TestGateRefusesHostHeldByAnotherRouteOffering (sec-c SEC-C3-SUPPLY-02): a
// host another service's grpc-route serves on the Stage's cluster is held
// for an http-route request too: both offerings are of the route family, so
// one gateway serves both, and the holder's own schema names the host at its
// own field. A holder of another family (a certificate) holds nothing here.
func TestGateRefusesHostHeldByAnotherRouteOffering(t *testing.T) {
	const cg = "sha256:4444444444444444444444444444444444444444444444444444444444444444"
	grpcSchema := `{"type":"object","properties":{"hostname":{"type":"string","x-pacto-allowed":"domains"}}}`
	for family, held := range map[string]bool{"route": true, "certificate": false} {
		off := bundle("grpc-route", "1.0.0")
		off.Contract.Service.Offering = "grpc-route"
		off.Contract.Interface = &contract.CanonicalInterface{Family: family}
		off.Contract.Configurations = []contract.Configuration{{Name: "grpc", Schema: "configuration/schema.json"}}
		off.FS = fstest.MapFS{"configuration/schema.json": {Data: []byte(grpcSchema)}}
		b := bundle("billing", "1.0.0")
		b.Contract.PactoVersion = "2.6"
		b.Contract.Configurations = []contract.Configuration{{Name: "grpc", Ref: "oci://reg.example/offerings/grpc-route@" + cg, Values: map[string]any{"hostname": "invoices.apps.acme.io"}}}
		b.FS = fstest.MapFS{}
		snap, err := fleet.Build(context.Background(), fleet.BuildOptions{Now: func() time.Time { return now }},
			fleet.NewMemorySource("test", "memory", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: b, Digest: c1},
				{Bundle: off, Digest: cg, ResolvedRef: "oci://reg.example/offerings/grpc-route@" + cg}}}))
		if err != nil {
			t.Fatal(err)
		}
		in := exposureIn(map[string]any{"host": "invoices.apps.acme.io"}, acmeLists)
		r := in.To.ConfigRefs["route"]
		r.Interface = &adapterkit.Bundle{Contract: &contract.Contract{Interface: &contract.CanonicalInterface{Family: "route"}}}
		in.To.ConfigRefs["route"] = r
		holder(&in, nil)
		in.Snapshot.Revisions = snap.Revisions
		in.Snapshot.Provisioning[0].Provider, in.Snapshot.Provisioning[0].Name = "grpc-route", "grpc"
		v := parametersOf(t, in)
		if got := v.Result == Fail && v.Citation["code"] == string(refusal.HostHeld) && strings.Contains(v.Message, "is held by billing in staging"); got != held || !held && v.Result != Pass {
			t.Errorf("a %s holder: held %v, got %+v", family, held, v)
		}
	}
}

// TestContractHostRefusalJudgesItsOwnEnvironments (R16-08): a contract asks
// for its hosts in each environment it runs in, those it declares, else
// those the fleet runs it in (never a preview's), and one host asked for in
// two of them that share a cluster is HostHeld at the later one's field;
// on clusters of their own, or with no graph, it plans.
func TestContractHostRefusalJudgesItsOwnEnvironments(t *testing.T) {
	const host = "invoices.apps.acme.io"
	in := exposureIn(map[string]any{"host": host}, acmeLists)
	ct := in.To.Bundle.Contract
	bare := &contract.Contract{Configurations: []contract.Configuration{{Name: "route", Ref: ct.Configurations[0].Ref, Values: map[string]any{"host": host}}}}
	claim := HostClaim{Service: "invoices", Viewer: true, Snapshot: in.Snapshot}
	if got := claim.EnvironmentsOf(bare); !slices.Equal(got, []string{""}) {
		t.Fatalf("no environment declared or run: %v", got)
	}
	onClusters(&in, map[string]string{"staging": "hub", "production": "hub", "dev": "eu", "preview-1a2b": "hub"})
	if got := claim.EnvironmentsOf(bare); !slices.Equal(got, []string{"dev", "production", "staging"}) {
		t.Fatalf("the environments it runs in, never a preview's: %v", got)
	}
	r := ContractHostRefusal(claim, bare, fstest.MapFS{}, in.To.ConfigRefs)
	if r == nil || r.Code != refusal.HostHeld || r.Path != "configurations.route.values.host" ||
		r.Message != "The host "+host+" is asked for in both production and staging, which share a cluster: each environment of invoices serves its own host." {
		t.Fatalf("got %+v", r)
	}
	// one cluster known in the fleet: shared whatever the targets say
	one := in
	one.Snapshot = &fleet.FleetSnapshot{Targets: in.Snapshot.Targets, GeneratedAt: in.Snapshot.GeneratedAt}
	if r := ContractHostRefusal(HostClaim{Service: "invoices", Snapshot: one.Snapshot}, bare, fstest.MapFS{}, in.To.ConfigRefs); r == nil || r.Code != refusal.HostHeld {
		t.Fatalf("one cluster: %+v", r)
	}
	in.Snapshot.Targets, in.Snapshot.Clusters = nil, nil
	onClusters(&in, map[string]string{"staging": "hub", "production": "eu"})
	if r := ContractHostRefusal(claim, bare, fstest.MapFS{}, in.To.ConfigRefs); r != nil {
		t.Fatalf("each on a cluster of its own: %+v", r)
	}
	// declared environments, each with its own file: one host apart from the other plans
	ct.Environments = []contract.Environment{{Name: "staging", File: "staging.yaml"}, {Name: "production", File: "production.yaml"}}
	in.Snapshot.Targets, in.Snapshot.Clusters = nil, nil
	onClusters(&in, map[string]string{"staging": "hub", "production": "hub"})
	apart := fstest.MapFS{"staging.yaml": {Data: []byte("{}\n")}, "production.yaml": {Data: []byte("route:\n  host: invoices-prod.apps.acme.io\n")}}
	if r := ContractHostRefusal(claim, ct, apart, in.To.ConfigRefs); r != nil {
		t.Fatalf("a host of its own in each: %+v", r)
	}
	// a configuration whose offering schema cannot be read judges no host of its own
	unread := validation.ConfigRefs{"route": in.To.ConfigRefs["route"]}
	r0 := unread["route"]
	r0.Offering = nil
	unread["route"] = r0
	if r := ContractHostRefusal(claim, bare, fstest.MapFS{}, unread); r != nil {
		t.Fatalf("an unread schema: %+v", r)
	}
}

// TestHostRuleJudgesOnlyGatewayHosts (r16-builder B1): the host rule judges
// only a host a gateway serves publicly. A route's host, and a certificate's
// a route carries, shared by two environments on one cluster is HostHeld; a
// name inside the cluster, and a certificate on a block the app connects to
// or on none, refuses nothing, whatever both environments ask for.
func TestHostRuleJudgesOnlyGatewayHosts(t *testing.T) {
	const host = "invoices.apps.acme.io"
	in := exposureIn(map[string]any{"host": host}, acmeLists)
	onClusters(&in, map[string]string{"staging": "hub", "production": "hub"})
	ref := in.To.Bundle.Contract.Configurations[0].Ref
	claim := HostClaim{Service: "invoices", Viewer: true, Snapshot: in.Snapshot}
	cert := map[string]any{"host": host, "issuer": "letsencrypt"}
	for name, c := range map[string]struct {
		cfgs []contract.Configuration
		held bool
	}{
		"a route's host":                 {[]contract.Configuration{{Name: "route", Ref: ref, Values: map[string]any{"host": host}}}, true},
		"a certificate a route carries":  {[]contract.Configuration{{Name: "route", Ref: ref, Values: cert}, {Name: "web", Ref: ref, Values: map[string]any{"gateway": "public", "certificate": "route"}}}, true},
		"a name inside the cluster":      {[]contract.Configuration{{Name: "route", Ref: ref, Values: map[string]any{"host": "postgresql"}}}, false},
		"a certificate on a database":    {[]contract.Configuration{{Name: "route", Ref: ref, Values: cert}, {Name: "db", Ref: ref, Values: map[string]any{"tls": "route"}}}, false},
		"a certificate no block carries": {[]contract.Configuration{{Name: "route", Ref: ref, Values: cert}}, false},
		"a cluster name under svc":       {[]contract.Configuration{{Name: "route", Ref: ref, Values: map[string]any{"host": "db.payments.svc"}}}, false},
	} {
		r := ContractHostRefusal(claim, &contract.Contract{Configurations: c.cfgs}, fstest.MapFS{}, in.To.ConfigRefs)
		if got := r != nil && r.Code == refusal.HostHeld; got != c.held {
			t.Errorf("%s: held %v, got %+v", name, c.held, r)
		}
	}
}
