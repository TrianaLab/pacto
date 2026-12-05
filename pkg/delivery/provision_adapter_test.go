package delivery

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

const (
	ifaceAt    = "ghcr.io/trianalab/pacto/catalog/interfaces/postgresql@sha256:5e1c000000000000000000000000000000000000000000000000000000000000"
	cnpgRepo   = "reg.example/adapters/postgresql/cloudnativepg"
	rdsRepo    = "reg.example/adapters/postgresql/aws-rds"
	cnpgDigest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	rdsDigest  = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

// kitFixture reads a bundle of the conformance kit's fixtures.
func kitFixture(t *testing.T, dir string) adapterkit.Bundle {
	t.Helper()
	root := filepath.Join("..", "adapterkit", "testdata", dir)
	files := map[string][]byte{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)], err = os.ReadFile(p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return bundleOf(t, files)
}

func bundleOf(t *testing.T, files map[string][]byte) adapterkit.Bundle {
	t.Helper()
	c, err := contract.Parse(strings.NewReader(string(files["pacto.yaml"])))
	if err != nil {
		t.Fatal(err)
	}
	return adapterkit.Bundle{Contract: c, Files: files}
}

// cnpgFixture is the kit's aws-rds fixture renamed into a cloudnativepg
// adapter serving classes (nil: all three).
func cnpgFixture(t *testing.T, classes ...string) adapterkit.Bundle {
	t.Helper()
	files := maps.Clone(kitFixture(t, "aws-rds").Files)
	for _, p := range []string{"pacto.yaml", "producers.yaml", "crossplane/compositions.yaml"} {
		s := strings.NewReplacer("aws-rds", "cloudnativepg", "awsRds", "cloudnativepg").Replace(string(files[p]))
		files[p] = []byte(s)
	}
	if classes != nil {
		var m []string
		for _, c := range classes {
			m = append(m, c+": postgresql-cloudnativepg-"+c)
		}
		files["producers.yaml"] = []byte(strings.Replace(string(files["producers.yaml"]),
			"{small: postgresql-cloudnativepg-small, medium: postgresql-cloudnativepg-medium, large: postgresql-cloudnativepg-large}", "{"+strings.Join(m, ", ")+"}", 1))
	}
	return bundleOf(t, files)
}

// bound is adapter b read at repo@digest as the offering's resolver
// reads it.
func bound(t *testing.T, b adapterkit.Bundle, repo, digest string) validation.OfferingAdapter {
	t.Helper()
	ad, _, err := validation.ReadOfferingAdapter(b.Contract, filesMap(b.Files))
	if err != nil {
		t.Fatal(err)
	}
	ad.Bundle.Ref = repo + "@" + digest
	return ad
}

func filesMap(files map[string][]byte) fstest.MapFS {
	out := fstest.MapFS{}
	for p, d := range files {
		out[p] = &fstest.MapFile{Data: d}
	}
	return out
}

// implementingOffering is the postgresql offering at digest implementing
// the kit's interface fixture, binding producers (its producers file) over
// the adapters given by ref.
func implementingOffering(t *testing.T, digest, producers string, adapters map[string]validation.OfferingAdapter) validation.ResolvedConfigRef {
	t.Helper()
	iface := kitFixture(t, "interface")
	iface.Ref = ifaceAt
	core := string(iface.Files["configuration/provisioning.schema.json"])
	r := offeringRef(digest, core, true)
	r.Offering.Service.Implements = &contract.Implements{Ref: "oci://" + ifaceAt}
	fsys := fstest.MapFS{"configuration/schema.json": {Data: []byte(core)}, producer.OfferingFile: {Data: []byte(producers)}}
	r.OfferingFS, r.ProviderFS = fsys, fsys
	b, err := producer.ParseBinding([]byte(producers))
	if err != nil {
		t.Fatal(err)
	}
	r.Interface, r.Adapters = &iface, &validation.OfferingAdapters{Binding: b, ByRef: adapters}
	return r
}

// cnpgByDefault binds cloudnativepg everywhere and aws-rds in production.
func cnpgByDefault(t *testing.T, digest string, cnpg adapterkit.Bundle) validation.ResolvedConfigRef {
	return implementingOffering(t, digest, "adapter: "+cnpgRepo+"@"+cnpgDigest+"\nadapterValues: {region: eu-west-1}\n"+
		"adapters: {production: {ref: "+rdsRepo+"@"+rdsDigest+", values: {region: us-east-1}}}\n",
		map[string]validation.OfferingAdapter{cnpgRepo + "@" + cnpgDigest: bound(t, cnpg, cnpgRepo, cnpgDigest), rdsRepo + "@" + rdsDigest: bound(t, kitFixture(t, "aws-rds"), rdsRepo, rdsDigest)})
}

// TestProvisionPicksTheAdapterPerEnvironment: staging renders through
// cloudnativepg and production through aws-rds; the class becomes the
// adapter's Composition, an extension of the adapter not bound in the
// environment is dropped and the binding's platform values land under
// the bound adapter's key.
func TestProvisionPicksTheAdapterPerEnvironment(t *testing.T) {
	to := consumer(c2, "database:\n  extensions: {awsRds: {instanceClass: db.r7g.2xlarge}}\n", cnpgByDefault(t, c3, cnpgFixture(t)))
	to.Bundle.Contract.Environments = append(to.Bundle.Contract.Environments, contract.Environment{Name: "production", File: "staging.yaml"})
	for env, want := range map[string]struct{ repo, digest, class, key string }{
		"staging":    {cnpgRepo, cnpgDigest, "postgresql-cloudnativepg-small", "cloudnativepg"},
		"production": {rdsRepo, rdsDigest, "postgresql-aws-rds-small", "awsRds"},
	} {
		p := PlanProvision(ProvisionInput{Environment: env, Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to})
		c := onlyChange(t, p)
		if c.Adapter != want.repo || c.AdapterDigest != want.digest || c.Class != want.class || c.RendersOn != producer.RendersOnWorkload {
			t.Fatalf("%s: %+v", env, c)
		}
		if dropped := slices.Equal(c.DroppedExtensions, []string{"awsRds"}); dropped != (env == "staging") {
			t.Fatalf("%s: the plan names the awsRds extension it drops only where aws-rds is not bound: %v", env, c.DroppedExtensions)
		}
		reqs, _ := provisionRequests(to, env)
		ext := reqs["database"].values["extensions"].(map[string]any)
		mine := ext[want.key].(map[string]any)
		if len(ext) != 1 || mine["region"] == nil {
			t.Fatalf("%s: values %v", env, reqs["database"].values)
		}
		if _, set := mine["instanceClass"]; set != (env == "production") {
			t.Fatalf("%s: the awsRds extension lands only where aws-rds is bound: %v", env, ext)
		}
	}
}

// TestProvisionClassLessPicksTheDefault: an interface with no class
// renders through the adapter's default Composition.
func TestProvisionClassLessPicksTheDefault(t *testing.T) {
	r := offeringRef(c3, `{"type":"object","additionalProperties":false,"properties":{"retentionHours":{"type":"integer","x-pacto-tier":"tunable"},"extensions":{"type":"object"}}}`, true)
	ref := "reg.example/adapters/queue/nats-jetstream@" + cnpgDigest
	r.Adapters = &validation.OfferingAdapters{Binding: producer.Binding{Adapter: ref},
		ByRef: map[string]validation.OfferingAdapter{ref: {Key: "natsJetstream", Classes: []string{producer.DefaultClass}, Binding: producer.Binding{Classes: map[string]string{producer.DefaultClass: "queue-nats-jetstream"}}}}}
	to := consumer(c2, "", r)
	to.Bundle.Contract.Configurations[0].Values = map[string]any{"retentionHours": 24}
	c := onlyChange(t, planProvision(Revision{}, to, nil))
	if c.Class != "queue-nats-jetstream" || c.Adapter != "reg.example/adapters/queue/nats-jetstream" {
		t.Fatalf("%+v", c)
	}
}

// adapterIn is a provision in staging of a consumer of the offering r,
// the cluster holding every adapter's producer package.
func adapterIn(t *testing.T, r validation.ResolvedConfigRef, staging string) PlanInput {
	t.Helper()
	in := provisionIn(Revision{}, consumer(c2, staging, r))
	var held []block.InstalledProducer
	for _, ad := range r.Adapters.ByRef {
		pr := block.ParseRef(ad.Binding.Producer)
		held = append(held, block.InstalledProducer{Source: pr.Repo + "@" + pr.Digest})
	}
	in.Place = RenderPlace{Cluster: "c1", Producers: map[string][]block.InstalledProducer{"c1": held}}
	return in
}

// proofOf is a proof of b against the interface fixture, as the kit finds
// it now.
func proofOf(t *testing.T, b adapterkit.Bundle) adapterkit.Proof {
	t.Helper()
	iface := kitFixture(t, "interface")
	iface.Ref = ifaceAt
	rep := adapterkit.Static(iface, b)
	if len(rep.Refusals) > 0 {
		t.Fatal(rep.Refusals)
	}
	return adapterkit.Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter, Kit: "v1", Serves: rep.Serves, Render: adapterkit.ResultPassed}
}

// TestAdapterProofGate: the offering gate passes an adapter only on a
// current proof a trusted attester signed (D14); everything else is
// AdapterNotConformant or, when Pacto could not read what it needs,
// Unknown.
func TestAdapterProofGate(t *testing.T) {
	cnpg := cnpgFixture(t)
	good := proofOf(t, cnpg)
	attester := block.Publisher{Identity: "release@acme", Issuer: "https://token.actions.githubusercontent.com", Kinds: []block.Kind{block.KindAdapter}, Attests: []block.Kind{block.KindAdapter}}
	kindLess := block.Publisher{Identity: "anyone@acme", Issuer: attester.Issuer}
	signed := func(p adapterkit.Proof, by block.Publisher) SignedProof {
		return SignedProof{Proof: p, Signer: by.Identity, Attests: by.AttestsFor(block.KindAdapter)}
	}
	with := func(f func(*adapterkit.Proof)) adapterkit.Proof {
		p := good
		f(&p)
		return p
	}
	bf := with(func(p *adapterkit.Proof) {
		p.Brownfield = &adapterkit.Brownfield{XRD: "sha256:x", Compositions: map[string]string{"postgresql-cloudnativepg-small": "sha256:s"}, Cluster: "c1"}
	})
	same := *bf.Brownfield
	edited := adapterkit.Brownfield{XRD: "sha256:x", Compositions: map[string]string{"postgresql-cloudnativepg-small": "sha256:edited"}, Cluster: "c1"}
	ref := cnpgRepo + "@" + cnpgDigest
	for _, tc := range []struct {
		name     string
		proofs   *AdapterProofs // nil: not read
		byPerson bool
		want     Result
	}{
		{"not read", nil, false, Unknown},
		{"read failed", &AdapterProofs{Ref: ref, Err: "registry down"}, false, Unknown},
		{"missing", &AdapterProofs{Ref: ref}, false, Fail},
		{"forged: names another adapter", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(with(func(p *adapterkit.Proof) { p.Adapter = "sha256:other" }), attester)}}, false, Fail},
		{"wrong interface", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(with(func(p *adapterkit.Proof) { p.Interface.Slug = "bucket" }), attester)}}, false, Fail},
		{"stale core digest", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(with(func(p *adapterkit.Proof) { p.Core = "sha256:old" }), attester)}}, false, Fail},
		{"failed live leg", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(with(func(p *adapterkit.Proof) { p.Live = adapterkit.ResultFailed }), attester)}}, false, Fail},
		{"untrusted signer", &AdapterProofs{Ref: ref, Proofs: []SignedProof{{Proof: good, Signer: "mallory@evil"}}}, false, Fail},
		{"kind-less signer", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(good, kindLess)}}, false, Fail},
		{"self-attested", &AdapterProofs{Ref: ref, Publisher: attester.Identity, Proofs: []SignedProof{signed(good, attester)}}, false, Fail},
		{"self-attested, a person signed the binding", &AdapterProofs{Ref: ref, Publisher: attester.Identity, Proofs: []SignedProof{signed(good, attester)}}, true, Pass},
		{"brownfield drift", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Cluster: &edited}, false, Fail},
		{"brownfield cluster not read", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}}, false, Unknown},
		{"brownfield unchanged", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Cluster: &same}, false, Pass},
		{"current and trusted", &AdapterProofs{Ref: ref, Proofs: []SignedProof{{Proof: good, Signer: "mallory@evil"}, signed(good, attester)}}, false, Pass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
			if tc.proofs != nil {
				in.Adapters = []AdapterProofs{*tc.proofs}
			}
			if tc.byPerson {
				in.Offerings[0].Signature.Signers = []fleet.VerifiedSigner{{Subject: "ana@acme", Class: string(ClassHuman)}}
			}
			v := verdictOf(t, planOf(in), GateOffering)
			if v.Result != tc.want || tc.want == Fail && v.Citation["code"] != string(refusal.AdapterNotConformant) {
				t.Fatalf("%+v", v)
			}
		})
	}
}

// TestAdapterGateRerunsTheStaticLeg: an adapter the kit refuses now is
// refused at the gate with the kit's code, whatever its proof says.
func TestAdapterGateRerunsTheStaticLeg(t *testing.T) {
	cnpg := cnpgFixture(t)
	good := proofOf(t, cnpg)
	cnpg.Files = maps.Clone(cnpg.Files)
	cnpg.Files["producers.yaml"] = []byte(strings.Replace(string(cnpg.Files["producers.yaml"]), "keys: [host, port, user, password,", "keys: [host, port, user,", 1))
	in := adapterIn(t, cnpgByDefault(t, c3, bundleOf(t, cnpg.Files)), "")
	in.Adapters = []AdapterProofs{{Ref: cnpgRepo + "@" + cnpgDigest, Proofs: []SignedProof{{Proof: good, Signer: "release@acme", Attests: true}}}}
	v := verdictOf(t, planOf(in), GateOffering)
	if v.Result != Fail || !strings.Contains(v.Citation["code"], string(refusal.AdapterOutputMissing)) || !strings.Contains(v.Citation["code"], string(refusal.AdapterNotConformant)) {
		t.Fatalf("%+v", v)
	}
}

// TestAdapterParametersPerEnvironment: the parameters gate judges the
// values against the adapter bound in the environment (D11): a class it
// does not serve and a platform-owned field are refused, an extension of
// an adapter bound only elsewhere is dropped, never refused.
func TestAdapterParametersPerEnvironment(t *testing.T) {
	cases := map[string]struct {
		staging string
		class   string
		want    []string
	}{
		"dropped elsewhere": {"database:\n  extensions: {awsRds: {instanceClass: db.r7g.2xlarge}}\n", "small", nil},
		"tunable extension": {"database:\n  extensions: {cloudnativepg: {instanceClass: db.large}}\n", "small", nil},
		"platform-owned":    {"database:\n  extensions: {cloudnativepg: {region: eu-west-2}}\n", "small", []string{string(refusal.ExtensionOwnerMismatch), string(refusal.TierNotTunable)}},
		"class not served":  {"", "medium", []string{string(refusal.ClassNotOffered)}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := adapterIn(t, cnpgByDefault(t, c3, cnpgFixture(t, "small", "large")), tc.staging)
			in.To.Bundle.Contract.Configurations[0].Values["class"] = tc.class
			v := verdictOf(t, planOf(in), GateParameters)
			if tc.want == nil && v.Result != Pass || tc.want != nil && (v.Result != Fail || !slices.Equal(strings.Split(v.Citation["code"], ","), tc.want)) {
				t.Fatalf("%+v", v)
			}
		})
	}
}

// TestRebindingNeedsAPerson: an offering version that binds another
// adapter never moves an existing resource silently: the change names the
// move, is destructive, and only a person approves it; an intent whose
// revision now renders through another adapter than the approved one is
// refused.
func TestRebindingNeedsAPerson(t *testing.T) {
	cnpg := cnpgFixture(t)
	from := consumer(c1, "", cnpgByDefault(t, c3, cnpg))
	rebound := implementingOffering(t, "sha256:4444444444444444444444444444444444444444444444444444444444444444", "adapter: "+rdsRepo+"@"+rdsDigest+"\nadapterValues: {region: eu-west-1}\n",
		map[string]validation.OfferingAdapter{rdsRepo + "@" + rdsDigest: bound(t, kitFixture(t, "aws-rds"), rdsRepo, rdsDigest)})
	to := consumer(c2, "", rebound)
	c := onlyChange(t, planProvision(from, to, nil))
	if c.Action != ProvisionReplace || !c.Destructive || c.Adapter != rdsRepo || !slices.Contains(c.Fields, "adapter") {
		t.Fatalf("%+v", c)
	}
	in := provisionIn(from, to)
	if v := verdictOf(t, planOf(in), GateDestructive); v.Result != Unknown || v.Citation["code"] != string(refusal.DestructiveNeedsPerson) {
		t.Fatalf("%+v", v)
	}
	if p := planOf(in); !p.Floor.Human {
		t.Fatalf("an adapter move asks a person: %+v", p.Floor)
	}

	// Approved for cloudnativepg; the revision now renders through aws-rds.
	approved := consumer(c2, "", cnpgByDefault(t, c3, cnpg))
	op := provisioned(t, approved, Succeeded)
	plan := PlanProvision(ProvisionInput{Environment: "staging", Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: approved, Place: RenderPlace{Cluster: "cid"}})
	op.Status.Plan.Provision, op.Spec.Params.PlanDigest = &plan, ProvisionPlanDigest(plan.Changes)
	drifted := consumer(c2, "", implementingOffering(t, c3, "adapter: "+rdsRepo+"@"+rdsDigest+"\nadapterValues: {region: eu-west-1}\n",
		map[string]validation.OfferingAdapter{rdsRepo + "@" + rdsDigest: bound(t, kitFixture(t, "aws-rds"), rdsRepo, rdsDigest)}))
	if _, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, drifted, ""); err == nil || !strings.Contains(err.Error(), "adapter") {
		t.Fatalf("silent adapter drift: %v", err)
	}
	if _, err := ProvisionIntentOf("cid", ServiceRef{Name: "invoices"}, op, approved, ""); err != nil {
		t.Fatal(err)
	}
}

// interfaceReader serves postgresql with postgresql-shared in staging and
// production, the offering resolving to served; asked records each ref
// Resolve read.
func interfaceReader(served validation.ResolvedConfigRef, asked *[]string) InterfaceReader {
	m := block.PlatformMap{Environments: []block.MapEnvironment{
		{Name: "staging", Interfaces: map[string]string{"postgresql": "postgresql-shared"}},
		{Name: "production", Interfaces: map[string]string{"postgresql": "postgresql-shared"}},
		{Name: "qa"},
	}}
	return InterfaceReader{Map: &m,
		Newest: func(_ context.Context, name string) (string, error) { return "reg.example/" + name + "@" + c3, nil },
		Resolve: func(_ context.Context, ref string) validation.ResolvedConfigRef {
			*asked = append(*asked, ref)
			return served
		}}
}

// ifaceConsumer is invoices referencing the canonical postgresql
// interface, declaring staging, production and qa.
func ifaceConsumer(t *testing.T) Revision {
	r := validation.ResolvedConfigRef{Name: "database", Ref: ifaceAt, Provider: kitFixture(t, "interface").Contract}
	to := consumer(c2, "", r)
	to.Bundle.Contract.Environments = append(to.Bundle.Contract.Environments,
		contract.Environment{Name: "production", File: "staging.yaml"}, contract.Environment{Name: "qa", File: "staging.yaml"})
	return to
}

// TestProvisionResolvesTheInterfaceRef: a configuration that references
// the canonical interface provisions, per environment, through the
// offering the platform map names and the adapter that offering binds
// there (MQ1, block.ResolveInterface).
func TestProvisionResolvesTheInterfaceRef(t *testing.T) {
	var asked []string
	to := ifaceConsumer(t)
	r := interfaceReader(cnpgByDefault(t, c3, cnpgFixture(t)), &asked)
	for env, repo := range map[string]string{"staging": cnpgRepo, "production": rdsRepo} {
		resolved := ResolveInterfaces(context.Background(), to, env, r)
		c := onlyChange(t, PlanProvision(ProvisionInput{Environment: env, Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: resolved}))
		if c.Adapter != repo || c.OfferingDigest != c3 || c.Configuration != "database" {
			t.Fatalf("%s: %+v", env, c)
		}
	}
	if len(asked) != 2 || asked[0] != "reg.example/postgresql-shared@"+c3 || to.ConfigRefs["database"].Offering != nil {
		t.Fatalf("asked %v; the revision changed in place: %+v", asked, to.ConfigRefs["database"])
	}
}

// TestProvisionInterfaceRefRefused: an interface the platform map serves
// with no offering in the environment, or served by an offering of another
// interface, fails the target gate with one code naming the environment
// and the interface; with no platform map read it is unknown.
func TestProvisionInterfaceRefRefused(t *testing.T) {
	var asked []string
	other := cnpgByDefault(t, c3, cnpgFixture(t))
	other.Offering.Service.Implements = &contract.Implements{Ref: "oci://reg.example/interfaces/mysql@" + c1}
	for name, tc := range map[string]struct {
		env  string
		r    InterfaceReader
		want refusal.Code
		in   string
	}{
		"not served":      {"qa", interfaceReader(cnpgByDefault(t, c3, cnpgFixture(t)), &asked), refusal.InterfaceNotServed, "environments.qa.interfaces.postgresql"},
		"other interface": {"staging", interfaceReader(other, &asked), refusal.AdapterInterfaceMismatch, "implements mysql"},
		"no map":          {"staging", InterfaceReader{Why: "this client reads no platform map"}, "", "this client reads no platform map"},
	} {
		to := ResolveInterfaces(context.Background(), ifaceConsumer(t), tc.env, tc.r)
		p := PlanProvision(ProvisionInput{Environment: tc.env, Namespace: "team-billing", Service: ServiceRef{Name: "invoices"}, To: to})
		if len(p.Changes) != 0 || len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], tc.in) {
			t.Fatalf("%s: %+v", name, p)
		}
		in := PlanInput{Spec: OperationSpec{Params: Params{To: to.ContractRef}}, Stage: StageSpec{Environment: tc.env}, Running: to.ContractRef, To: to}
		v, wantResult := provisionTargetGate(in, p), Unknown
		if tc.want != "" {
			wantResult = Fail
		}
		if v.Result != wantResult || !strings.Contains(v.Message, string(tc.want)) {
			t.Fatalf("%s: %+v", name, v)
		}
	}
}

// TestPlannedInterfacesPinTheApprovedOffering: the intent resolves an
// interface reference to the offering digest the approved change renders,
// never the platform map's or the registry's newest.
func TestPlannedInterfacesPinTheApprovedOffering(t *testing.T) {
	var asked []string
	served := cnpgByDefault(t, c3, cnpgFixture(t))
	resolve := func(_ context.Context, ref string) validation.ResolvedConfigRef {
		asked = append(asked, ref)
		return served
	}
	plan := &ProvisionPlan{Environment: "staging", Changes: []ProvisionChange{{Configuration: "database", OfferingRepository: "reg.example/postgresql-shared", OfferingDigest: c1}}}
	to := PlannedInterfaces(context.Background(), ifaceConsumer(t), plan, resolve)
	if len(asked) != 1 || asked[0] != "reg.example/postgresql-shared@"+c1 || to.ConfigRefs["database"].Offering == nil {
		t.Fatalf("asked %v, got %+v", asked, to.ConfigRefs["database"])
	}
	if got := PlannedInterfaces(context.Background(), ifaceConsumer(t), plan, nil); got.ConfigRefs["database"].Offering != nil {
		t.Fatal("no resolver must leave the reference unresolved")
	}
}
