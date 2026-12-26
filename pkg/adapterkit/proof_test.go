package adapterkit

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestProofJudge: a proof holds only when an attester signed it, its
// publisher did not attest it alone (unless a person signs the binding),
// it names this adapter, interface and core, its legs passed and, for a
// brownfield adapter, the cluster's target has not drifted.
func TestProofJudge(t *testing.T) {
	rep := Report{Interface: Identity{Slug: "postgresql", Major: 1, Signer: "pacto release"}, Core: "sha256:c", Adapter: "sha256:a"}
	proof := Proof{Interface: rep.Interface, Core: rep.Core, Adapter: rep.Adapter}
	bf := BrownfieldOf("uid", map[string]any{"spec": map[string]any{}}, nil)
	signed := func(p Proof) SignedProof { return SignedProof{Proof: p, Signer: "attester", Attests: true} }
	edit := func(f func(*Proof)) Proof { p := proof; f(&p); return p }
	for name, c := range map[string]struct {
		proofs           Proofs
		byPerson         bool
		held             bool
		unknown, refused string
	}{
		"held":            {proofs: Proofs{Proofs: []SignedProof{signed(proof)}}, held: true},
		"unread":          {proofs: Proofs{Err: "down"}, unknown: "down"},
		"none":            {proofs: Proofs{}, refused: "no proof is attached"},
		"no signer":       {proofs: Proofs{Proofs: []SignedProof{{Proof: proof}}}, refused: "signed by no identity"},
		"not an attester": {proofs: Proofs{Proofs: []SignedProof{{Proof: proof, Signer: "x"}}}, refused: "x is not trusted"},
		"self-attested": {proofs: Proofs{Publisher: "attester", Proofs: []SignedProof{signed(proof)}},
			refused: "no person signed the offering's binding (a person publishes the offering with their own login"},
		"self, a person":  {proofs: Proofs{Publisher: "attester", Proofs: []SignedProof{signed(proof)}}, byPerson: true, held: true},
		"other adapter":   {proofs: Proofs{Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Adapter = "sha256:b" }))}}, refused: "it proves the adapter sha256:b"},
		"other interface": {proofs: Proofs{Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Interface.Signer = "mallory" }))}}, refused: "another interface"},
		"other core":      {proofs: Proofs{Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Core = "sha256:d" }))}}, refused: "the interface's core is now"},
		"failed leg":      {proofs: Proofs{Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Live = ResultFailed }))}}, refused: "failed"},
		"brownfield unread": {proofs: Proofs{Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Brownfield = &bf }))}},
			unknown: "was not read for"},
		"brownfield moved": {proofs: Proofs{Cluster: &Brownfield{XRD: "sha256:z", Cluster: "other"}, Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Brownfield = &bf }))}},
			refused: "proven on cluster uid, not other; the target XRD changed"},
		"brownfield same": {proofs: Proofs{Cluster: &bf, Proofs: []SignedProof{signed(edit(func(p *Proof) { p.Brownfield = &bf }))}}, held: true},
	} {
		held, unknown, refused := c.proofs.Judge(rep, c.byPerson)
		if held != c.held || !strings.Contains(unknown, c.unknown) || !strings.Contains(refused, c.refused) || (c.unknown == "") != (unknown == "") || (c.refused == "") != (refused == "") {
			t.Errorf("%s: held %v, unknown %q, refused %q", name, held, unknown, refused)
		}
	}
	if (Proof{}).Drift(bf) != "" {
		t.Error("a proof with no brownfield target drifts")
	}
}

// TestFilesOf: every regular file of a bundle by slash path; none for no
// bundle.
func TestFilesOf(t *testing.T) {
	got := FilesOf(fstest.MapFS{"pacto.yaml": {Data: []byte("a")}, "crossplane/xrd.yaml": {Data: []byte("b")}})
	if len(got) != 2 || string(got["crossplane/xrd.yaml"]) != "b" || len(FilesOf(nil)) != 0 {
		t.Errorf("files = %v", got)
	}
}

// TestStaticReadsWhatItHas: an interface whose XRD does not read leaves an
// adapter that targets it unmatched, and a bundle with no contract has no
// core digest.
func TestStaticReadsWhatItHas(t *testing.T) {
	iface := load(t, "interface")
	iface.Files["crossplane/xrd.yaml"] = []byte("{not yaml")
	if got := Static(iface, load(t, "aws-rds")); !strings.Contains(strings.Join(func() []string {
		var out []string
		for _, c := range codes(got) {
			out = append(out, string(c))
		}
		return out
	}(), " "), "AdapterInterfaceMismatch") {
		t.Errorf("refusals = %+v", got.Refusals)
	}
	aws := load(t, "aws-rds")
	aws.Files[AdapterFile] = []byte("classes: {small: x}\n")
	if got := Static(load(t, "interface"), aws); len(got.Refusals) != 1 || !strings.Contains(got.Refusals[0].Message, "names no target composite kind") {
		t.Errorf("an adapter with no target = %+v", got.Refusals)
	}
	if CoreDigest(Bundle{}) != "" {
		t.Error("no contract has a core digest")
	}
}

// TestProofOf: the proof carries the static report and each leg's result;
// a guarantee reads verified only when a passed live leg verified it by its
// head name, the others keep the static leg's status, and the report is left
// as it was.
func TestProofOf(t *testing.T) {
	rep := proofReport()
	p := ProofOf(rep, &RenderReport{Result: ResultPassed, Seed: 7, Platform: "r"}, &LiveReport{Result: ResultPassed, Platform: "l", Verified: []string{"restore"}})
	if p.Guarantees[0].Status != GuaranteeVerified || p.Guarantees[1].Status != GuaranteeAttested || rep.Guarantees[0].Status != GuaranteeAttested {
		t.Fatalf("%+v (report %+v)", p.Guarantees, rep.Guarantees)
	}
	if p.Render != ResultPassed || p.Live != ResultPassed || p.Seed != 7 || p.Platform != "l" || p.Kit != KitVersion || p.Adapter != "sha256:a" {
		t.Fatalf("%+v", p)
	}
}

// proofReport is a static report attesting two guarantees.
func proofReport() Report {
	return Report{Adapter: "sha256:a", Core: "sha256:c", Guarantees: []Guarantee{{Name: "restore.pitr", Status: GuaranteeAttested}, {Name: "readiness", Status: GuaranteeAttested}}}
}

// TestProofOfFailedOrStatic: a failed live leg verifies none and a static
// proof keeps the static leg's status.
func TestProofOfFailedOrStatic(t *testing.T) {
	rep := proofReport()
	f := ProofOf(rep, nil, &LiveReport{Result: ResultFailed, Verified: []string{"restore"}})
	if f.Guarantees[0].Status != GuaranteeAttested || f.Live != ResultFailed || f.Render != "" || f.Stale(rep) == "" {
		t.Fatalf("failed live: %+v", f)
	}
	if s := ProofOf(rep, nil, nil); s.Live != "" || s.Guarantees[0].Status != GuaranteeAttested {
		t.Fatalf("static only: %+v", s)
	}
}
