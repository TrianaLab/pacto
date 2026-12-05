package block

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

const (
	rdsRepo   = "reg.io/acme/adapters/postgresql/aws-rds"
	rdsDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
	forkRepo  = "reg.io/fork/aws-rds"
	forkDig   = "sha256:3333333333333333333333333333333333333333333333333333333333333333"
)

// implementingFiles is an offering of the postgresql interface binding
// adapters through producers.
func implementingFiles(t *testing.T, producers string) map[string][]byte {
	return map[string][]byte{
		"pacto.yaml": []byte("pactoVersion: \"2.6\"\nservice:\n  name: postgresql\n  version: 1.1.0\n  offering: postgresql\n  implements: {ref: \"oci://" + ifaceRepo + "@" + ifaceDigest + "\"}\n" +
			"configurations:\n  - {name: provisioning, schema: configuration/provisioning.schema.json}\n"),
		"configuration/provisioning.schema.json": ifaceBlock(t, "").Files["configuration/provisioning.schema.json"],
		ProducersFile:                            []byte(producers),
	}
}

func refusalsAt(rs []refusal.Refusal) []string {
	var out []string
	for _, r := range rs {
		out = append(out, string(r.Code)+"@"+r.Path)
	}
	return out
}

// TestImplementingRequirements: an implementing offering requires each
// adapter it binds, per binding path, the environment-scoped ones in their
// environment.
func TestImplementingRequirements(t *testing.T) {
	reqs, err := ReadProducers([]byte("adapter: " + rdsRepo + "@" + rdsDigest + "\nadapters: {production: {classes: {large: " + forkRepo + "@" + forkDig + "}}}\ncost: none\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Requirement{
		{Kind: string(KindAdapter), Name: "adapter", Ref: rdsRepo + "@" + rdsDigest, Cost: CostNone},
		{Kind: string(KindAdapter), Name: "adapters.production.classes.large", Ref: forkRepo + "@" + forkDig, Cost: CostNone, Environments: []string{"production"}},
	}
	if len(reqs) != 2 || reqs[0].Name != want[0].Name || reqs[1].Name != want[1].Name || !slices.Equal(reqs[1].Environments, want[1].Environments) || reqs[0].Environments != nil {
		t.Fatalf("%+v", reqs)
	}
	if !costsNothing(Block{Requires: reqs}) {
		t.Fatal("cost none on an implementing offering costs nothing")
	}
}

// TestAdaptersOf: the plan reads each bound adapter by digest and judges
// the platform values, one key per repository and the interface each
// implements.
func TestAdaptersOf(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{Repo: rdsRepo, Digest: rdsDigest})
	fork := kitBlock(t, "aws-rds", Ref{Repo: forkRepo, Digest: forkDig})
	other := kitBlock(t, "aws-rds", Ref{Repo: "reg.io/x/other", Digest: "sha256:4444444444444444444444444444444444444444444444444444444444444444"})
	other.Files = maps.Clone(other.Files)
	other.Files["pacto.yaml"] = []byte("pactoVersion: \"2.6\"\nservice:\n  name: bucket-x\n  version: 1.0.0\n  implements: {ref: \"oci://reg.io/x/interfaces/bucket@sha256:5e1c\", adapter: awsRds}\n")
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(rds).add(fork).add(other).add(ifaceBlock(t, ""))})
	run := func(producers string) []string {
		b, err := producer.ParseBinding([]byte(producers))
		if err != nil {
			t.Fatal(err)
		}
		files := implementingFiles(t, producers)
		refused, _ := k.adaptersOf(t.Context(), files, b, []string{"staging", "production"})
		return refusalsAt(append(producer.CheckBinding(b, []string{"staging", "production"}, offeringClasses(files)), refused...))
	}
	rdsRef := rdsRepo + "@" + rdsDigest
	if got := run("adapter: " + rdsRef + "\n"); !slices.Equal(got, []string{"ParameterRequired@adapterValues.region"}) {
		t.Fatal(got)
	}
	if got := run("adapter: " + rdsRef + "\nadapterValues: {region: eu-west-1}\n"); len(got) != 0 {
		t.Fatal(got)
	}
	got := run("adapter: " + rdsRef + "\nadapterValues: {region: eu-west-1}\nadapters: {production: {ref: " + forkRepo + "@" + forkDig + ", values: {region: eu-west-1}}}\n")
	if !slices.Equal(got, []string{"AdapterKeyConflict@adapters.production.ref"}) {
		t.Fatal(got)
	}
	if got := run("adapter: " + other.Ref.Repo + "@" + other.Ref.Digest + "\n"); !slices.Equal(got, []string{"AdapterInterfaceMismatch@adapter"}) {
		t.Fatal(got)
	}
	if got := run("adapter: reg.io/none@sha256:5555555555555555555555555555555555555555555555555555555555555555\n"); len(got) != 1 || got[0] == "" {
		t.Fatal(got)
	}
	// A vendored core one byte off the interface's is another interface.
	files := implementingFiles(t, "adapter: "+rdsRef+"\nadapterValues: {region: eu-west-1}\n")
	files["configuration/provisioning.schema.json"] = append(files["configuration/provisioning.schema.json"], ' ')
	b, _ := producer.ParseBinding(files[ProducersFile])
	if refused, _ := k.adaptersOf(t.Context(), files, b, nil); !slices.Equal(refusalsAt(refused), []string{"AdapterInterfaceMismatch@configuration/provisioning.schema.json"}) {
		t.Fatal(refused)
	}
	if got := offeringClasses(implementingFiles(t, "")); !slices.Equal(got, []string{"small", "medium", "large"}) {
		t.Fatal(got)
	}
}

// TestResolveInterface: interface and environment to the offering the
// platform map names, then to the adapter that offering binds for the
// class.
func TestResolveInterface(t *testing.T) {
	m := PlatformMap{Environments: []MapEnvironment{
		{Name: "staging", Interfaces: map[string]string{"postgresql": "postgresql-shared"}},
		{Name: "production", Offerings: []string{"postgresql-dedicated"}, Interfaces: map[string]string{"postgresql": "postgresql-shared"}},
		{Name: "dev"},
	}}
	bindings := func(o string) (producer.Binding, error) {
		if o != "postgresql-shared" {
			return producer.Binding{}, errors.New("not found")
		}
		return producer.Binding{Adapter: "cnpg@sha256:1", AdapterByClass: map[string]string{"large": "rds@sha256:2"}}, nil
	}
	if r, re := ResolveInterface(m, "staging", "postgresql", "large", bindings); re != nil || r.Offering != "postgresql-shared" || r.Adapter != "rds@sha256:2" || r.AdapterAt != "adapterByClass.large" {
		t.Fatalf("%+v %v", r, re)
	}
	for env, code := range map[string]refusal.Code{"dev": refusal.InterfaceNotServed, "qa": refusal.InterfaceNotServed, "production": refusal.OfferingNotAccepted} {
		if _, re := ResolveInterface(m, env, "postgresql", "", bindings); re == nil || re.Code != code || re.Path != "environments."+env+".interfaces.postgresql" {
			t.Errorf("%s: %v", env, re)
		}
	}
	m.Environments[0].Interfaces["bucket"] = "bucket"
	if _, re := ResolveInterface(m, "staging", "bucket", "", bindings); re == nil || re.Code != refusal.RegistryUnreadable {
		t.Fatal(re)
	}
	none := func(string) (producer.Binding, error) { return producer.Binding{}, nil }
	if _, re := ResolveInterface(m, "staging", "postgresql", "", none); re == nil || re.Code != refusal.OfferingWithoutProducer {
		t.Fatal(re)
	}
}

func TestInterfaceOf(t *testing.T) {
	for ref, want := range map[string]string{"oci://ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:1": "postgresql", "reg.io/acme/interfaces/bucket:1.0.0": "bucket"} {
		if got, ok := InterfaceOf(ref); !ok || got != want {
			t.Errorf("%s: %s %v", ref, got, ok)
		}
	}
	if _, ok := InterfaceOf("oci://reg.io/acme/postgresql:1.1.0"); ok {
		t.Fatal("an offering ref is no interface ref")
	}
}

// TestOfferingPlanRerunsStaticLeg: the offering plan runs the conformance
// kit's static leg over every bound adapter again: a refusal of the leg
// sits at the binding path and a partial class coverage is a plan note.
func TestOfferingPlanRerunsStaticLeg(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{Repo: rdsRepo, Digest: rdsDigest})
	rds.Files = maps.Clone(rds.Files)
	rds.Files[ProducersFile] = []byte("producer: oci://reg.io/x/crossplane/postgresql-aws-rds@" + rdsDigest + "\n" +
		"target: {apiVersion: catalog.pacto.trianalab.io/v1, kind: PostgreSQL}\nclasses: {small: postgresql-aws-rds-small, large: postgresql-aws-rds-large}\n" +
		"creates: [{group: rds.aws.upbound.io, kind: Instance}, {group: \"\", kind: Secret}]\noutputs: {keys: [host, port, user]}\n")
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(rds).add(ifaceBlock(t, ""))})
	producers := "adapter: " + rdsRepo + "@" + rdsDigest + "\nadapterValues: {region: eu-west-1}\n"
	b, err := producer.ParseBinding([]byte(producers))
	if err != nil {
		t.Fatal(err)
	}
	refused, notes := k.adaptersOf(t.Context(), implementingFiles(t, producers), b, []string{"staging"})
	if got := refusalsAt(refused); !slices.Equal(got, []string{"AdapterOutputMissing@adapter"}) {
		t.Fatal(got)
	}
	if len(notes) != 2 || notes[0].Code != refusal.AdapterPartialCoverage || notes[0].Path != "adapter" || notes[1].Code != refusal.AdapterNotConformant {
		t.Fatalf("the partial coverage, then the proofs this kernel reads none of: %+v", notes)
	}
}

// TestOfferingPlanNeedsAdapterProof: D13, the offering plan refuses to
// bind an adapter no current proof by a trusted attester proves against
// the core the offering pins; proofs not read, or one only its own
// publisher attests, leave the binding to a person.
func TestOfferingPlanNeedsAdapterProof(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{Repo: rdsRepo, Digest: rdsDigest})
	iface := ifaceBlock(t, "")
	ic, _ := contractOf(iface)
	ac, _ := contractOf(rds)
	rep := adapterkit.Static(adapterkit.Bundle{Ref: iface.Ref.String(), Contract: ic, Files: iface.Files}, adapterkit.Bundle{Ref: rds.Ref.String(), Contract: ac, Files: rds.Files})
	good := adapterkit.Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter, Kit: "v1"}
	stale := good
	stale.Core = "sha256:old"
	producers := "adapter: " + rdsRepo + "@" + rdsDigest + "\nadapterValues: {region: eu-west-1}\n"
	b, err := producer.ParseBinding([]byte(producers))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		proofs  *adapterkit.Proofs // nil: no reader
		refused bool
		person  bool
	}{
		{"no reader", nil, false, true},
		{"read failed", &adapterkit.Proofs{Err: "registry down"}, false, true},
		{"missing", &adapterkit.Proofs{}, true, false},
		{"stale core digest", &adapterkit.Proofs{Proofs: []adapterkit.SignedProof{{Proof: stale, Signer: "release", Attests: true}}}, true, false},
		{"untrusted signer", &adapterkit.Proofs{Proofs: []adapterkit.SignedProof{{Proof: good}}}, true, false},
		{"self-attested", &adapterkit.Proofs{Publisher: "release", Proofs: []adapterkit.SignedProof{{Proof: good, Signer: "release", Attests: true}}}, false, true},
		{"current and trusted", &adapterkit.Proofs{Publisher: "acme", Proofs: []adapterkit.SignedProof{{Proof: good, Signer: "release", Attests: true}}}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := Options{Registry: (&fakeRegistry{}).add(rds).add(iface)}
			if tc.proofs != nil {
				o.AdapterProofs = func(_ context.Context, ref string) adapterkit.Proofs {
					p := *tc.proofs
					p.Ref = ref
					return p
				}
			}
			refused, notes := NewKernel(o).adaptersOf(t.Context(), implementingFiles(t, producers), b, []string{"staging"})
			gotRefused := slices.Equal(refusalsAt(refused), []string{"AdapterNotConformant@adapter"})
			gotPerson := slices.ContainsFunc(notes, func(n Note) bool { return n.Code == refusal.AdapterNotConformant })
			if gotRefused != tc.refused || gotPerson != tc.person || !tc.refused && len(refused) > 0 {
				t.Fatalf("refused %v, notes %+v", refused, notes)
			}
		})
	}
}
