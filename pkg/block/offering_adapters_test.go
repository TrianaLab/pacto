package block

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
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
		"creates: [{group: rds.aws.upbound.io, kind: Instance}]\noutputs: {keys: [host, port, user]}\n")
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
	if len(notes) != 2 || notes[0].Code != refusal.AdapterPartialCoverage || notes[0].Path != "adapter" || notes[1].Code != refusal.ConformanceUnknown {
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
	ic, _ := ContractOf(iface)
	ac, _ := ContractOf(rds)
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
		{"trust list unread", &adapterkit.Proofs{Err: "no trust list: pass --trust-file"}, false, true},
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
			gotPerson := slices.ContainsFunc(notes, func(n Note) bool {
				return n.Code == refusal.AdapterNotConformant || n.Code == refusal.ConformanceUnknown
			})
			// proofs not read are the server's ConformanceUnknown, never a refusal code read from the note's words (R15-fields)
			if unread := tc.proofs == nil || tc.proofs.Err != ""; unread != slices.ContainsFunc(notes, func(n Note) bool { return n.Code == refusal.ConformanceUnknown }) {
				t.Fatalf("unread %v, notes %+v", unread, notes)
			}
			if gotRefused != tc.refused || gotPerson != tc.person || !tc.refused && len(refused) > 0 {
				t.Fatalf("refused %v, notes %+v", refused, notes)
			}
			// the next step reads the trust list when the proofs need it to
			wantTrust := tc.proofs != nil && strings.Contains(tc.proofs.Err, "--trust-file")
			for _, n := range notes {
				if strings.HasSuffix(n.Next, " --trust-file <file>") != wantTrust {
					t.Fatalf("next %q", n.Next)
				}
			}
		})
	}
}

// TestProducersOfImplementing: the offering plan reads an implementing
// offering's adapters instead of producers, and a conformance it could not
// prove leaves the plan to a person.
func TestProducersOfImplementing(t *testing.T) {
	rds := kitBlock(t, "aws-rds", Ref{Repo: rdsRepo, Digest: rdsDigest})
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(rds).add(ifaceBlock(t, ""))})
	p := &Plan{Name: "postgresql", Files: implementingFiles(t, "adapter: "+rdsRepo+"@"+rdsDigest+"\nadapterValues: {region: eu-west-1}\n")}
	if refused := k.producersOf(t.Context(), p); len(refused) != 0 {
		t.Fatal(refusalsAt(refused))
	}
	if len(p.Notes) != 1 || p.Notes[0].Code != refusal.ConformanceUnknown || p.Notes[0].Path != "adapter" || !slices.Equal(p.NeedsPerson, []refusal.Code{refusal.ConformanceUnknown}) {
		t.Fatalf("notes %+v, person %v", p.Notes, p.NeedsPerson)
	}
	// A change that leaves the binding as it is (it sets allowedAccounts
	// alone) gets no note for it (cold test r14 C15).
	p = &Plan{Name: "postgresql", Change: Change{Edit: &Edit{Set: map[string]any{"allowedAccounts": []any{"123456789012"}}}},
		Files: implementingFiles(t, "adapter: "+rdsRepo+"@"+rdsDigest+"\nadapterValues: {region: eu-west-1}\n")}
	if refused := k.producersOf(t.Context(), p); len(refused) != 0 || len(p.Notes) != 0 || len(p.NeedsPerson) != 0 {
		t.Fatalf("%v notes %+v, person %v", refusalsAt(refused), p.Notes, p.NeedsPerson)
	}
}

// TestAdaptersOfUnreadable: an offering or interface that does not read,
// an offering implementing nothing, an adapter that is no adapter or does
// not read and an interface the registry lacks are each refused; an
// unpinned interface or adapter and a ref bound twice are read once or not
// at all.
func TestAdaptersOfUnreadable(t *testing.T) {
	rdsRef := rdsRepo + "@" + rdsDigest
	broken := Block{Ref: Ref{Repo: "reg.io/x/broken", Digest: forkDig}, Files: map[string][]byte{"pacto.yaml": []byte("{")}}
	badIface := ifaceBlock(t, "")
	badIface.Ref.Digest, badIface.Files = rdsDigest, map[string][]byte{"pacto.yaml": []byte("{")}
	reg := (&fakeRegistry{}).add(kitBlock(t, "aws-rds", Ref{Repo: rdsRepo, Digest: rdsDigest})).add(ifaceBlock(t, "")).add(broken).add(badIface)
	k := NewKernel(Options{Registry: reg})
	implements := func(ref string) map[string][]byte {
		files := implementingFiles(t, "")
		files["pacto.yaml"] = []byte(strings.Replace(string(files["pacto.yaml"]), ifaceRepo+"@"+ifaceDigest, ref, 1))
		return files
	}
	noImplements := implementingFiles(t, "")
	noImplements["pacto.yaml"] = []byte(strings.Replace(string(noImplements["pacto.yaml"]), "  implements: {ref: \"oci://"+ifaceRepo+"@"+ifaceDigest+"\"}\n", "", 1))
	for name, tc := range map[string]struct {
		files     map[string][]byte
		producers string
		want      []string
	}{
		"offering unreadable":  {map[string][]byte{"pacto.yaml": []byte("{")}, "adapter: " + rdsRef + "\n", []string{"ContractInvalid@pacto.yaml"}},
		"implements nothing":   {noImplements, "adapter: " + rdsRef + "\n", []string{"AdapterInterfaceMismatch@service.implements", "AdapterInterfaceMismatch@adapter"}},
		"interface unpinned":   {implements(ifaceRepo + ":1.0.0"), "adapter: " + rdsRef + "\nadapterValues: {region: eu-west-1}\n", nil},
		"interface missing":    {implements(ifaceRepo + "@" + forkDig), "adapter: " + rdsRef + "\n", []string{"NotFound@service.implements.ref", "AdapterInterfaceMismatch@adapter"}},
		"interface unreadable": {implements(ifaceRepo + "@" + rdsDigest), "adapter: " + rdsRef + "\n", []string{"ContractInvalid@pacto.yaml", "AdapterInterfaceMismatch@adapter"}},
		"adapter unreadable":   {nil, "adapter: " + broken.Ref.Repo + "@" + forkDig + "\n", []string{"ContractInvalid@pacto.yaml"}},
		"no adapter":           {nil, "adapter: " + ifaceRepo + "@" + ifaceDigest + "\n", []string{"AdapterInterfaceMismatch@adapter"}},
		"adapter unpinned":     {nil, "adapter: " + rdsRepo + ":1.0.0\n", nil},
		"bound twice":          {nil, "adapter: " + rdsRef + "\nadapterByClass: {large: " + rdsRef + "}\nadapterValues: {region: eu-west-1}\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := producer.ParseBinding([]byte(tc.producers))
			if err != nil {
				t.Fatal(err)
			}
			files := tc.files
			if files == nil {
				files = implementingFiles(t, tc.producers)
			}
			refused, _ := k.adaptersOf(t.Context(), files, b, nil)
			if got := refusalsAt(refused); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestSummaryCostPerEnvironment: an offering's cost in each environment is
// the Summary of the adapter that environment binds ("*" every
// environment no override names), per class when classes bind different
// adapters; an adapter's own is its Summary, and an adapter that does not
// read is unknown.
func TestSummaryCostPerEnvironment(t *testing.T) {
	withCost := func(r Ref, cost string) Block {
		b := kitBlock(t, "aws-rds", r)
		b.Files = maps.Clone(b.Files)
		b.Files[ProducersFile] = append(slices.Clone(b.Files[ProducersFile]), []byte(cost)...)
		return b
	}
	rds := withCost(Ref{Repo: rdsRepo, Digest: rdsDigest}, "cost:\n  classes:\n    small: {monthly: 12.5, currency: USD, source: 'https://x.example/p', checked: '2026-12-30'}\n    medium: {source: 'https://x.example/p', checked: '2026-12-30'}\n    large: {}\n")
	fork := withCost(Ref{Repo: forkRepo, Digest: forkDig}, "cost: none\n")
	k := NewKernel(Options{Registry: (&fakeRegistry{}).add(rds).add(fork).add(ifaceBlock(t, ""))})
	summaryOf := func(b Block) producer.CostSummary {
		pb, err := producer.ParseBinding(b.Files[ProducersFile])
		if err != nil {
			t.Fatal(err)
		}
		return pb.Cost.Summary(time.Now())
	}
	rdsRef, forkRef := rdsRepo+"@"+rdsDigest, forkRepo+"@"+forkDig
	off := Block{Kind: KindOffering, Files: implementingFiles(t, "adapter: "+rdsRef+"\nadapters: {staging: {ref: "+forkRef+"}, dev: {classes: {large: "+forkRef+"}}, lost: {ref: reg.io/none@sha256:5555555555555555555555555555555555555555555555555555555555555555}}\n")}
	got := k.Summary(t.Context(), off).Cost
	if !reflect.DeepEqual(got[AnyEnvironment], summaryOf(rds)) || !reflect.DeepEqual(got["staging"], summaryOf(fork)) {
		t.Fatalf("%+v", got)
	}
	if got["lost"].FreeTier != producer.FitsUnknown || got["lost"].Runs != "" {
		t.Fatalf("lost: %+v", got["lost"])
	}
	// dev mixes the providers' small and medium with an in-cluster large.
	dev := got["dev"]
	if dev.Runs != producer.RunsProvider || dev.FreeTier != producer.FitsUnknown || len(dev.Classes) != 3 ||
		!reflect.DeepEqual(dev.Classes[0], summaryOf(fork).Class("large")) || dev.Classes[0].FreeTier != producer.FitsYes || dev.Classes[1].Class != "medium" || dev.Classes[2].Class != "small" {
		t.Fatalf("dev: %+v", dev)
	}
	if own := k.Summary(t.Context(), rds).Cost; !reflect.DeepEqual(own, map[string]producer.CostSummary{AnyEnvironment: summaryOf(rds)}) {
		t.Fatalf("adapter: %+v", own)
	}
	if none := k.Summary(t.Context(), ifaceBlock(t, "")).Cost; none != nil {
		t.Fatalf("interface: %+v", none)
	}
}
