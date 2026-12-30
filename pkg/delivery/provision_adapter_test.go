package delivery

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
		if st := reqs["database"].status; st["secretName"] != "secretName" || len(st) != 2 {
			t.Fatalf("%s: the adapter reports the interface's status paths: %v", env, st)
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
	const target = "catalog.pacto.trianalab.io/PostgreSQL" // the cnpg fixture's target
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
		{"self-attested, a person declared the binding", &AdapterProofs{Ref: ref, Publisher: attester.Identity, Proofs: []SignedProof{signed(good, attester)}}, true, Pass},
		{"brownfield drift", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Cluster: &edited}, false, Fail},
		{"brownfield cluster not read", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}}, false, Unknown},
		{"brownfield unchanged", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Cluster: &same}, false, Pass},
		{"brownfield drift the detection read", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Targets: map[string]adapterkit.Brownfield{target: edited}}, false, Fail},
		{"brownfield unchanged the detection read", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Targets: map[string]adapterkit.Brownfield{target: same}}, false, Pass},
		{"brownfield detection read another target", &AdapterProofs{Ref: ref, Proofs: []SignedProof{signed(bf, attester)}, Targets: map[string]adapterkit.Brownfield{"platform.acme.io/XPostgres": same}}, false, Unknown},
		{"current and trusted", &AdapterProofs{Ref: ref, Proofs: []SignedProof{{Proof: good, Signer: "mallory@evil"}, signed(good, attester)}}, false, Pass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
			if tc.proofs != nil {
				in.Adapters = []AdapterProofs{*tc.proofs}
			}
			if tc.byPerson {
				personDeclares(in, cnpgRepo+"@"+cnpgDigest)
			}
			v := verdictOf(t, planOf(in), GateOffering)
			if v.Result != tc.want || tc.want == Fail && v.Citation["code"] != string(refusal.AdapterNotConformant) {
				t.Fatalf("%+v", v)
			}
		})
	}
}

// personDeclares makes in's offering one carol declared and signed as
// herself, vouching for the adapters vouched (repository@digest), under a
// signer policy covering its repository.
func personDeclares(in PlanInput, vouched ...string) {
	r := in.To.ConfigRefs["database"]
	fsys := fstest.MapFS{}
	for k, v := range r.OfferingFS.(fstest.MapFS) {
		fsys[k] = v
	}
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: carol, Adapters: vouched}}
	fsys[contract.InferredRecordFile] = &fstest.MapFile{Data: rec.Marshal()}
	r.OfferingFS = fsys
	in.To.ConfigRefs["database"] = r
	in.Offerings[0].Signature = personSigned(carolSubject, contract.SignerClassHuman)
	in.Offerings[0].Declarers = &fleet.DeclarationSignerPolicy{Signers: []fleet.PersonSigner{{Issuer: dexIssuer, Subjects: `[^@]+@example\.com`,
		Repositories: []string{contract.OCIRepository(r.OfferingRef)}}}, InteractiveIssuers: []string{dexIssuer}}
}

// TestAdapterSelfAttestationNeedsTheDeclarer: a self-attested proof holds
// only when the acceptance rule accepted the binding as a person's
// declaration; a co-signer classed human (any email certificate the root
// accepts, covered by no signer policy) never lifts the refusal, nor does a
// declaring person the policy does not cover.
func TestAdapterSelfAttestationNeedsTheDeclarer(t *testing.T) {
	cnpg := cnpgFixture(t)
	attester := block.Publisher{Identity: "release@acme", Issuer: "https://token.actions.githubusercontent.com", Kinds: []block.Kind{block.KindAdapter}, Attests: []block.Kind{block.KindAdapter}}
	self := AdapterProofs{Ref: cnpgRepo + "@" + cnpgDigest, Publisher: attester.Identity,
		Proofs: []SignedProof{{Proof: proofOf(t, cnpg), Signer: attester.Identity, Attests: attester.AttestsFor(block.KindAdapter)}}}
	in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Adapters = []AdapterProofs{self}
	in.Offerings[0].Signature.Signers = []fleet.VerifiedSigner{{Subject: "mallory@gmail.com", Issuer: "https://accounts.google.com", Class: string(ClassHuman)}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.AdapterNotConformant) {
		t.Fatalf("a human-classed co-signer lifted the self-attestation refusal: %+v", v)
	}
	in = adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Adapters = []AdapterProofs{self}
	personDeclares(in, cnpgRepo+"@"+cnpgDigest)
	in.Offerings[0].Declarers.Signers[0].Repositories = []string{"reg.example/elsewhere/*"}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail {
		t.Fatalf("a declarer outside the policy lifted the refusal: %+v", v)
	}
	// adapter-waiver-laundered-by-trivial-person-edit: a declared version
	// that does not vouch for the adapter (it inherited it unnamed from a
	// base CI published, the person's edit changed a default) never lifts
	// its publisher's self-attestation.
	in = adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Adapters = []AdapterProofs{self}
	personDeclares(in, "reg.example/adapters/other@sha256:"+strings.Repeat("e", 64))
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.AdapterNotConformant) {
		t.Fatalf("an inherited, unvouched adapter lifted the refusal: %+v", v)
	}
	in = adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Adapters = []AdapterProofs{self}
	personDeclares(in, cnpgRepo+"@"+cnpgDigest)
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("a vouched adapter: %+v", v)
	}
}

// TestUnreadProofsProposeWhenThePromoterReadsThem: proofs a client did
// not read stay Unknown, never Pass, and when the promoter reads them once
// the operation is proposed the next step says to propose; a reader the
// promoter does not follow keeps the CLI check as its next step.
func TestUnreadProofsProposeWhenThePromoterReadsThem(t *testing.T) {
	cnpg := cnpgFixture(t)
	ref := cnpgRepo + "@" + cnpgDigest
	for name, tc := range map[string]struct {
		proofs    []AdapterProofs
		onPropose bool
		want      string
	}{
		"not read, promoter reads":    {nil, true, ProposeNext},
		"read failed, promoter reads": {[]AdapterProofs{{Ref: ref, Err: "this client reads no conformance proofs"}}, true, ProposeNext},
		"read failed, no promoter":    {[]AdapterProofs{{Ref: ref, Err: "registry down"}}, false, "pacto block test adapter/"},
	} {
		t.Run(name, func(t *testing.T) {
			in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
			in.Adapters = tc.proofs
			in.Place.ReadOnPropose = tc.onPropose
			if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.HasPrefix(v.Citation["next"], tc.want) {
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

// TestProvisionAdapterNotBoundOrNotRead: a class the offering binds no
// adapter for in the environment, an adapter whose bundle was not read and
// an interface reference no platform map resolved each leave the
// configuration unknown, saying why, and plan no change.
func TestProvisionAdapterNotBoundOrNotRead(t *testing.T) {
	byClass := implementingOffering(t, c3, "adapterByClass: {large: "+rdsRepo+"@"+rdsDigest+"}\n",
		map[string]validation.OfferingAdapter{rdsRepo + "@" + rdsDigest: bound(t, kitFixture(t, "aws-rds"), rdsRepo, rdsDigest)})
	unread := implementingOffering(t, c3, "adapter: "+cnpgRepo+"@"+cnpgDigest+"\n", map[string]validation.OfferingAdapter{})
	for name, tc := range map[string]struct {
		to   Revision
		want string
	}{
		"no adapter for the class": {consumer(c2, "", byClass), "binds no adapter for class small in staging"},
		"adapter not read":         {consumer(c2, "", unread), "the adapter " + cnpgRepo + "@" + cnpgDigest + " offering postgresql binds in staging could not be read"},
		"interface not resolved":   {ifaceConsumer(t), "resolves through the platform map, which this plan did not read"},
	} {
		p := planProvision(Revision{}, tc.to, nil)
		if len(p.Changes) != 0 || len(p.Unknown) != 1 || !strings.Contains(p.Unknown[0], tc.want) {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

// TestProvisionPlatformValuesWithoutConsumerValues: a consumer that sets no
// value still renders the platform values the binding sets for its
// adapter, under that adapter's key.
func TestProvisionPlatformValuesWithoutConsumerValues(t *testing.T) {
	to := consumer(c2, "", cnpgByDefault(t, c3, cnpgFixture(t)))
	to.Bundle.Contract.Configurations[0].Values = nil
	reqs, _ := provisionRequests(to, "staging")
	ext, _ := reqs["database"].values["extensions"].(map[string]any)
	if mine, _ := ext["cloudnativepg"].(map[string]any); len(ext) != 1 || mine["region"] != "eu-west-1" {
		t.Fatalf("values %v", reqs["database"].values)
	}
}

// TestAdapterGateInterfaceNotRead: with the interface the offering
// implements unread, the kit cannot run, so the offering gate is unknown,
// never a pass.
func TestAdapterGateInterfaceNotRead(t *testing.T) {
	r := cnpgByDefault(t, c3, cnpgFixture(t))
	r.Interface = nil
	v := verdictOf(t, planOf(adapterIn(t, r, "")), GateOffering)
	if v.Result != Unknown || !strings.Contains(v.Message, "the interface its offering implements could not be read") {
		t.Fatalf("%+v", v)
	}
}

// TestAdapterProofsUnreadByTheReader: a reader that reads no conformance
// proofs leaves every adapter's conformance unknown with its reason, so a
// person decides.
func TestAdapterProofsUnreadByTheReader(t *testing.T) {
	in := adapterIn(t, cnpgByDefault(t, c3, cnpgFixture(t)), "")
	in.Adapters = UnreadProofs(adapterRefs(in.To), "this client reads no conformance proofs")
	if len(in.Adapters) != 2 {
		t.Fatalf("%+v", in.Adapters)
	}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Unknown || !strings.Contains(v.Message, "this client reads no conformance proofs") {
		t.Fatalf("%+v", v)
	}
}

// TestSelfAttestedNeedsTheBindingsSignature: a self-attested proof passes
// only when a person's signature on the binding was verified; an offering
// whose signature was not read, or that was not read at all, fails.
func TestSelfAttestedNeedsTheBindingsSignature(t *testing.T) {
	cnpg := cnpgFixture(t)
	self := AdapterProofs{Ref: cnpgRepo + "@" + cnpgDigest, Publisher: "release@acme",
		Proofs: []SignedProof{{Proof: proofOf(t, cnpg), Signer: "release@acme", Attests: true}}}
	for name, drop := range map[string]func(*PlanInput){
		"signature not read": func(in *PlanInput) { in.Offerings[0].Signature = nil },
		"offering not read":  func(in *PlanInput) { in.Offerings = nil },
	} {
		in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
		in.Adapters = []AdapterProofs{self}
		drop(&in)
		if v := verdictOf(t, planOf(in), GateOffering); v.Result != Fail || v.Citation["code"] != string(refusal.AdapterNotConformant) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestBrownfieldAdapterNeedsNoProducer: an adapter that names no package
// renders through the platform's own Compositions, so the offering gate
// asks no producer of the cluster.
func TestBrownfieldAdapterNeedsNoProducer(t *testing.T) {
	files := maps.Clone(cnpgFixture(t).Files)
	_, rest, _ := strings.Cut(string(files["producers.yaml"]), "\n")
	files["producers.yaml"] = []byte(rest)
	cnpg := bundleOf(t, files)
	in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Place.Producers = nil // the cluster's packages were not read
	in.Adapters = []AdapterProofs{{Ref: cnpgRepo + "@" + cnpgDigest, Proofs: []SignedProof{{Proof: proofOf(t, cnpg), Signer: "release@acme", Attests: true}}}}
	if v := verdictOf(t, planOf(in), GateOffering); v.Result != Pass {
		t.Fatalf("%+v", v)
	}
}

// TestAdapterProducerNotInstalledFails: an adapter's producer is the
// Crossplane package itself, so a cluster whose inventory was read and lists
// neither its source nor its digest does not hold it. The plan refuses it
// ProducerNotInstalled and never reads the package as a producer artifact,
// which a Crossplane package is not.
func TestAdapterProducerNotInstalledFails(t *testing.T) {
	cnpg := cnpgFixture(t)
	in := adapterIn(t, cnpgByDefault(t, c3, cnpg), "")
	in.Place.Producers["c1"] = []block.InstalledProducer{{Name: "provider-other", Digest: c1}}
	in.Place.Package = func(ref string) (string, error) {
		t.Fatalf("read the package %s as a producer artifact", ref)
		return "", nil
	}
	in.Adapters = []AdapterProofs{{Ref: cnpgRepo + "@" + cnpgDigest, Proofs: []SignedProof{{Proof: proofOf(t, cnpg), Signer: "release@acme", Attests: true}}}}
	v := verdictOf(t, planOf(in), GateOffering)
	if v.Result != Fail || v.Citation["code"] != string(refusal.ProducerNotInstalled) {
		t.Fatalf("got %+v", v)
	}
}

// TestOpenConformance: a conformance proof opens only when its statement
// is a conformance statement and its signature verifies; a field a newer
// kit adds is ignored; a statement with no sha256 subject never opens.
func TestOpenConformance(t *testing.T) {
	want := adapterkit.Proof{Interface: adapterkit.Identity{Slug: "postgresql", Major: 1}, Core: "sha256:c", Adapter: "sha256:a", Kit: "v1", Serves: []string{"small"}}
	payload, _ := json.Marshal(map[string]any{"_type": StatementType, "subject": []Subject{{Name: cnpgRepo, Digest: map[string]string{"sha256": strings.Repeat("ab", 32)}}},
		"predicateType": adapterkit.PredicateConformance, "predicate": want})
	b, err := plainSigner{}.Sign(t.Context(), PayloadType, []byte(strings.Replace(string(payload), `"kit":"v1"`, `"kit":"v1","newerField":true`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	var subject []byte
	got, err := OpenConformance(b, func(_, sum []byte) error { subject = sum; return nil })
	if hex.EncodeToString(subject) != strings.Repeat("ab", 32) {
		t.Errorf("verified over %x, want the digest the statement names", subject)
	}
	if err != nil || got.Adapter != want.Adapter || got.Interface != want.Interface || !slices.Equal(got.Serves, want.Serves) {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := OpenConformance(b, func(_, _ []byte) error { return errors.New("untrusted") }); err == nil || !strings.HasPrefix(err.Error(), "signature: ") {
		t.Fatalf("an unverified proof opened: %v", err)
	}
	other, _, _ := SignRefusal(t.Context(), plainSigner{}, NewRefusalStatement("sha256:ab", PublishRefusal{}))
	if _, err := OpenConformance(other, func(_, _ []byte) error { return nil }); err == nil {
		t.Fatal("a refusal opened as a conformance proof")
	}
	bare, _ := json.Marshal(map[string]any{"_type": StatementType, "predicateType": adapterkit.PredicateConformance, "predicate": want})
	unnamed, err := plainSigner{}.Sign(t.Context(), PayloadType, bare)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := OpenConformance(unnamed, func(_, _ []byte) error { return nil }); err == nil || err.Error() != "the statement names no sha256 subject" {
		t.Fatalf("a statement with no subject opened: %v", err)
	}
}
