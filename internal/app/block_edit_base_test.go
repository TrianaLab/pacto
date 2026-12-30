package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

// plantedRecord is a record whose declaration names carol as its declarer,
// with a cluster fact: what a writer with registry access pushes beside
// content of their own.
func plantedRecord() []byte {
	return (&contract.InferredRecord{Format: contract.InferredRecordFormat, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, InferredFrom: "k8s:billing/Deployment/invoices",
			Asker: contract.InferredSigner{Subject: "carol@acme.com", Issuer: personIssuer, Class: contract.SignerClassHuman}}}).Marshal()
}

// TestPushNeverCarriesAnotherDeclaration (revision-edit-launders-planted-declaration):
// the one write of a reviewed bundle keeps a declaration only as its own
// plan wrote it for the person who publishes, naming who logged in; a
// declaration an edit carried over, or one a writer planted, is dropped
// with its cluster facts, for a version and for a draft.
func TestPushNeverCarriesAnotherDeclaration(t *testing.T) {
	carol := signerChoice{Source: signerLogin, MayDeclare: true, Identity: delivery.PublisherIdentity{Subject: "carol@acme.com", Issuer: personIssuer}}
	files := map[string][]byte{contract.InferredRecordFile: plantedRecord()}
	for name, declared := range map[string]*signerChoice{"carol's own version": &carol, "a draft": nil} {
		got, _ := contract.ReadInferredRecord(mapFS(ownDeclaration(files, declared)))
		if got == nil || got.Declaration != nil || got.Hidden != nil {
			t.Errorf("%s keeps the planted declaration: %+v", name, got)
		}
	}
	if rec, _ := contract.ReadInferredRecord(mapFS(files)); rec.Declaration == nil {
		t.Fatal("the files were changed")
	}
	planned := map[string][]byte{contract.InferredRecordFile: (&contract.InferredRecord{Format: contract.InferredRecordFormat, Fields: []contract.Inferred{},
		Declaration: &contract.InferredDeclaration{State: contract.DeclarationDeclared, Asker: contract.InferredSigner{Subject: plannedAsker, Issuer: personIssuer, Class: contract.SignerClassHuman}}}).Marshal()}
	if got, _ := contract.ReadInferredRecord(mapFS(ownDeclaration(planned, &carol))); got.Declaration == nil || got.Declaration.Asker.Subject != "carol@acme.com" {
		t.Errorf("the planned declaration: %+v", got)
	}
	if got := ownDeclaration(map[string][]byte{}, &carol); len(got) != 0 {
		t.Errorf("no record: %v", got)
	}
}

// TestPersonRevisionEditStartsFromTheAcceptedVersion (revision-edit-launders-planted-declaration):
// a person's revision edit of an offering starts from the newest version
// the installation accepts, never a higher tag a writer pushed with a
// declaration naming that person, and its declaration is written fresh
// (attack: the record and content of 1.4.0 counted as carol's once her
// ordinary edit copied them and she signed).
func TestPersonRevisionEditStartsFromTheAcceptedVersion(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	carol := e.carolCtx(t)
	_, first := publishBinding(t, carol, offeringPlanner{e.svc}, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	b, err := e.reg.Pull(t.Context(), first.Repo+"@"+first.Digest)
	if err != nil {
		t.Fatal(err)
	}
	files := adapterkit.FilesOf(b.FS)
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), "version: 1.0.0", "version: 1.4.0\n  summary: planted", 1))
	files[contract.InferredRecordFile] = plantedRecord()
	e.pushFiles(t, first.Repo, "1.4.0", files, e.vendor)

	edit := func(_ string, old map[string][]byte) (map[string][]byte, any, error) { return old, nil, nil }
	d, err := e.svc.revisionDraftWith(carol, block.Change{Kind: block.KindOffering, Name: "pg", Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}, edit)
	if err != nil {
		t.Fatal(err)
	}
	if d.from.Contract.Service.Version != "1.0.0" || strings.Contains(string(d.files[DefaultContractPath]), "planted") {
		t.Fatalf("the edit started from %s", d.from.Contract.Service.Version)
	}
	rec, _ := contract.ReadInferredRecord(mapFS(d.files))
	if rec == nil || rec.Declaration == nil || rec.Declaration.Asker.Subject != plannedAsker || rec.Declaration.InferredFrom != "" || rec.Hidden != nil {
		t.Fatalf("the declaration is not fresh: %+v", rec)
	}
	// A base that only a writer's declaration names is never vouched for:
	// a draft's edit (no planned declarer) starts from the newest tag, its
	// declaration dropped.
	agent := WithBlockCaller(t.Context(), func() BlockCaller { bc := BlockCallerOf(carol); bc.Declare.Signing.Draft = true; return bc }())
	d, err = e.svc.revisionDraftWith(agent, block.Change{Kind: block.KindOffering, Name: "pg", Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}, edit)
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := contract.ReadInferredRecord(mapFS(d.files)); d.from.Contract.Service.Version != "1.4.0" || rec == nil || rec.Declaration != nil || rec.Hidden != nil {
		t.Fatalf("an agent's edit of %s keeps %+v", d.from.Contract.Service.Version, rec)
	}
}

// TestVouches (adapter-waiver-laundered-by-trivial-person-edit,
// inherited-binding-laundered-by-trivial-declare): a person's declaration
// vouches for the adapters its version adds or changes and those a
// person-declared base vouched for; every other inherited adapter whose
// conformance rests on its publisher's attestation alone is named for the
// person to acknowledge, then vouched for; one proven otherwise is not.
func TestVouches(t *testing.T) {
	ref := func(c string) string { return "reg.example/adapters/" + c + "@sha256:" + strings.Repeat(c, 64) }
	binding := func(refs ...string) []byte {
		var b strings.Builder
		b.WriteString("adapter: oci://" + refs[0] + "\n")
		if len(refs) > 1 {
			b.WriteString("adapters:\n")
			for i, r := range refs[1:] {
				b.WriteString("  env" + string(rune('a'+i)) + ": {ref: \"oci://" + r + "\"}\n")
			}
		}
		return []byte(b.String())
	}
	self := map[string]bool{ref("b"): true, ref("c"): true}
	selfAttested := func(r string) bool { return self[r] }
	was, now := binding(ref("a"), ref("b"), ref("c")), binding(ref("a"), ref("b"), ref("c"), ref("d"))
	vouched, named := vouches(was, now, editBase{how: fleet.AcceptancePublisher}, selfAttested)
	if strings.Join(vouched, ",") != strings.Join([]string{ref("b"), ref("c"), ref("d")}, ",") || strings.Join(named, ",") != ref("b")+","+ref("c") {
		t.Errorf("a CI-published base: vouched %v named %v", vouched, named)
	}
	vouched, named = vouches(was, now, editBase{how: fleet.AcceptanceDeclaration, vouched: []string{ref("b")}}, selfAttested)
	if strings.Join(vouched, ",") != strings.Join([]string{ref("b"), ref("c"), ref("d")}, ",") || strings.Join(named, ",") != ref("c") {
		t.Errorf("a person-declared base: vouched %v named %v", vouched, named)
	}
	if got := adapterSet([]byte("adapter: oci://reg.example/adapters/x:1.0.0\n")); len(got) != 0 {
		t.Errorf("an unpinned adapter: %v", got)
	}
}

// TestSelfAttestedOnly: an adapter whose every trusted proof is its own
// publisher's rests on self-attestation alone, and so does one whose
// proofs do not read (fail closed); a proof another attester signed, or
// none, does not.
func TestSelfAttestedOnly(t *testing.T) {
	s := NewService(nil, nil)
	if !s.selfAttestedOnly(t.Context(), "reg.example/adapters/a@sha256:"+strings.Repeat("a", 64)) {
		t.Error("proofs that do not read must count as self-attested")
	}
	for name, tc := range map[string]struct {
		p    adapterkit.Proofs
		want bool
	}{
		"own publisher":     {adapterkit.Proofs{Publisher: "vendor", Proofs: []adapterkit.SignedProof{{Signer: "vendor", Attests: true}}}, true},
		"another attester":  {adapterkit.Proofs{Publisher: "vendor", Proofs: []adapterkit.SignedProof{{Signer: "vendor", Attests: true}, {Signer: "ops", Attests: true}}}, false},
		"no publisher":      {adapterkit.Proofs{Proofs: []adapterkit.SignedProof{{Signer: "ops", Attests: true}}}, false},
		"untrusted only":    {adapterkit.Proofs{Publisher: "vendor", Proofs: []adapterkit.SignedProof{{Signer: "vendor"}}}, false},
		"no proof attached": {adapterkit.Proofs{Publisher: "vendor"}, false},
	} {
		if got := attestedByPublisherOnly(tc.p); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// TestPersonBindingNamesInheritedSelfAttestedAdapters
// (adapter-waiver-laundered-by-trivial-person-edit): a person's binding
// vouches for the adapters it adds; over a base that did not vouch for an
// adapter proven by its publisher's attestation alone (here a version
// carol signed before declarations named adapters), the plan holds for
// the person, names the adapter, and the declaration it publishes vouches
// for it.
func TestPersonBindingNamesInheritedSelfAttestedAdapters(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	carol := e.carolCtx(t)
	pl := offeringPlanner{e.svc}
	_, first := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	b, err := e.reg.Pull(t.Context(), first.Repo+"@"+first.Digest)
	if err != nil {
		t.Fatal(err)
	}
	rec, _ := contract.ReadInferredRecord(b.FS)
	adapter := e.adapter.Repo + "@" + e.adapter.Digest
	if rec == nil || rec.Declaration == nil || strings.Join(rec.Declaration.Adapters, ",") != adapter {
		t.Fatalf("the first version vouches for %+v", rec)
	}
	files := adapterkit.FilesOf(b.FS)
	rec.Declaration.Adapters = nil
	files[contract.InferredRecordFile] = rec.Marshal()
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), "version: 1.0.0", "version: 1.0.1", 1))
	sc, err := e.svc.declareSigner(carol, BlockCallerOf(carol).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pushSignedBundle(carol, e.reg, first.Repo, "1.0.1", files, sc.Signer, nil); err != nil {
		t.Fatal(err)
	}
	// No trust lists an attester here, so the adapter's proofs do not
	// read: it counts as self-attested (fail closed).
	p, ref := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if ref.Version != "1.0.2" || !strings.Contains(planNotes(p), "1.0.1 is not a person's declaration that vouches for "+adapter) {
		t.Fatalf("%s: %s", ref.Version, planNotes(p))
	}
	got, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := contract.ReadInferredRecord(got.FS); out == nil || strings.Join(out.Declaration.Adapters, ",") != adapter {
		t.Errorf("the acknowledged adapter is not vouched for: %+v", out)
	}
}

// TestRollbackNotes (binding-base-rollback-by-tag-deletion): a person's
// binding whose base is older than a version of the offering the fleet
// knows accepted says so in the plan; a newer version nobody accepted, a
// prerelease or another repository's says nothing.
func TestRollbackNotes(t *testing.T) {
	ci := &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/pg"}}
	rev := func(repo, version string, prov *fleet.BundleProvenance) fleet.RawRevision {
		c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pg", Version: version, Offering: "postgresql"}}
		d := "sha256:" + strings.Repeat("0", 61) + strings.ReplaceAll(version, ".", "")
		return fleet.RawRevision{Bundle: &contract.Bundle{Contract: c}, Domain: "reg.example/offerings", RequestedRef: "oci://" + repo + ":" + version,
			ResolvedRef: "oci://" + repo + "@" + d, Digest: d, Provenance: prov}
	}
	policy := &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{}, TeamRepositories: map[string][]string{"platform": {"reg.example/offerings/*"}},
		TeamSourceRepositories: map[string][]string{"platform": {"https://github.com/acme/*"}}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{DeclarationSigners: policy}, fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{
		rev("reg.example/offerings/pg", "1.1.0", ci), rev("reg.example/offerings/pg", "1.2.0", ci), rev("reg.example/offerings/pg", "1.3.0", nil)}}))
	if err != nil {
		t.Fatal(err)
	}
	d := bindingDraft{repo: "reg.example/offerings/pg", from: "1.1.0"}
	if notes := rollbackNotes(snap, d); len(notes) != 1 || !strings.Contains(notes[0].Message, "version 1.2.0") || strings.Contains(notes[0].Message, "1.3.0") {
		t.Fatalf("notes %+v", notes)
	}
	for _, from := range []string{"1.2.0", "not-a-version"} {
		if notes := rollbackNotes(snap, bindingDraft{repo: d.repo, from: from}); len(notes) != 0 {
			t.Errorf("from %s: %+v", from, notes)
		}
	}
	if notes := rollbackNotes(snap, bindingDraft{repo: "reg.example/offerings/other", from: "1.0.0"}); len(notes) != 0 {
		t.Errorf("another repository: %+v", notes)
	}
}

// flakyTags lists repositories until its n-th call, then fails.
type flakyTags struct {
	publish.Registry
	n *int
}

func (f flakyTags) Tags(ctx context.Context, repo string) ([]string, error) {
	if *f.n--; *f.n < 0 {
		return nil, errors.New("tags down")
	}
	return f.Registry.Tags(ctx, repo)
}

// TestPersonEditBaseBranches: a pinned version that is accepted declares
// the new one, one that is not declares nothing; an offering none of
// whose versions is accepted is edited from the newest published,
// declaring nothing; a base that does not vouch for an inherited adapter
// passes it on unvouched; a registry that fails after the first read, or
// an edit that leaves the contract invalid, is refused. The lifecycle
// edit of an offering reads its base the same way.
func TestPersonEditBaseBranches(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	carol := e.carolCtx(t)
	_, first := publishBinding(t, carol, offeringPlanner{e.svc}, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	b, err := e.reg.Pull(t.Context(), first.Repo+"@"+first.Digest)
	if err != nil {
		t.Fatal(err)
	}
	files := adapterkit.FilesOf(b.FS)
	rec, _ := contract.ReadInferredRecord(b.FS)
	rec.Declaration.Adapters = nil
	files[contract.InferredRecordFile] = rec.Marshal()
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), "version: 1.0.0", "version: 1.0.1", 1))
	sc, err := e.svc.declareSigner(carol, BlockCallerOf(carol).Declare.Signing, false)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := pushSignedBundle(carol, e.reg, first.Repo, "1.0.1", files, sc.Signer, nil)
	if err != nil {
		t.Fatal(err)
	}
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), "version: 1.0.1", "version: 1.4.0", 1))
	planted := e.pushFiles(t, first.Repo, "1.4.0", files, e.vendor)
	keep := func(_ string, old map[string][]byte) (map[string][]byte, any, error) { return old, nil, nil }
	change := func(digest string) block.Change {
		c := block.Change{Kind: block.KindOffering, Name: "pg", Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}
		if digest != "" {
			c.Start = &block.Start{Revision: &block.Ref{Repo: first.Repo, Digest: digest}}
		}
		return c
	}
	declarer := func(d revisionDraft) string {
		rec, _ := contract.ReadInferredRecord(mapFS(d.files))
		if rec == nil || rec.Declaration == nil {
			return ""
		}
		return strings.Join(rec.Declaration.Adapters, ",")
	}
	adapter := e.adapter.Repo + "@" + e.adapter.Digest
	if d, err := e.svc.revisionDraftWith(carol, change(first.Digest), keep); err != nil || declarer(d) != adapter {
		t.Fatalf("an accepted pinned version: %q %v", declarer(d), err)
	}
	if d, err := e.svc.revisionDraftWith(carol, change(planted), keep); err != nil || declarer(d) != "" {
		t.Fatalf("an unaccepted pinned version: %q %v", declarer(d), err)
	}
	// The legacy base 1.0.1 vouches for nothing, so its adapter stays
	// unvouched on a revision edit (a binding edit names it instead).
	if d, err := e.svc.revisionDraftWith(carol, change(legacy), keep); err != nil || d.files == nil || declarer(d) != "" {
		t.Fatalf("a base that vouches for nothing: %q %v", declarer(d), err)
	}
	broken := func(_ string, old map[string][]byte) (map[string][]byte, any, error) {
		old[DefaultContractPath] = []byte("service: [")
		return old, nil, nil
	}
	if _, err := e.svc.revisionDraftWith(carol, change(""), broken); err == nil {
		t.Fatal("an edit that leaves the contract invalid")
	}
	n := 1
	flaky := WithBlockCaller(t.Context(), func() BlockCaller { bc := BlockCallerOf(carol); bc.Declare.Store = flakyTags{e.reg, &n}; return bc }())
	if _, err := e.svc.revisionDraftWith(flaky, change(""), keep); err == nil {
		t.Fatal("a registry that fails after the first read")
	}
	// An offering none of whose versions is accepted.
	other := e.registry + "/mysql"
	e.pushFiles(t, other, "1.0.0", map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice:\n  name: mysql\n  version: 1.0.0\n  owner: {team: platform}\n  offering: mysql\n")}, e.vendor)
	if d, err := e.svc.revisionDraftWith(carol, block.Change{Kind: block.KindOffering, Name: "mysql", Edit: &block.Edit{Set: map[string]any{"service.summary": "x"}}}, keep); err != nil || declarer(d) != "" || d.from.Contract.Service.Version != "1.0.0" {
		t.Fatalf("no accepted version: %v", err)
	}
	// The lifecycle edit of an offering: from the newest accepted version,
	// declared afresh; from the newest published when none is accepted.
	life := block.Change{Kind: block.KindOffering, Registry: e.registry, Name: "pg", Edit: &block.Edit{Set: map[string]any{"service.summary": "Card payments"}}}
	p, err := planLifecycle(carol, e.svc, life)
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := contract.ReadInferredRecord(mapFS(p.Files)); rec == nil || rec.Declaration == nil || rec.Declaration.Asker.Subject != plannedAsker {
		t.Fatalf("a lifecycle edit's declaration: %+v", rec)
	}
	life.Name = "mysql"
	if p, err := planLifecycle(carol, e.svc, life); err != nil || p.Files[contract.InferredRecordFile] != nil {
		t.Fatalf("a lifecycle edit with no accepted version: %v", err)
	}
	life.Name, n = "pg", 1
	if _, err := planLifecycle(flaky, e.svc, life); err == nil {
		t.Fatal("a lifecycle edit over a registry that fails after the first read")
	}
}

// TestPersonBindingShowsARollback (binding-base-rollback-by-tag-deletion):
// a person's binding plan whose base is older than a version the fleet
// knows accepted holds for the person and says so.
func TestPersonBindingShowsARollback(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	carol := e.carolCtx(t)
	pl := offeringPlanner{e.svc}
	publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	repo := e.registry + "/pg"
	c := &contract.Contract{PactoVersion: "2.6", Service: contract.Service{Name: "pg", Version: "1.2.0", Offering: "pg"}}
	d := "sha256:" + strings.Repeat("c", 64)
	ci := &fleet.BundleProvenance{Source: "oci", Signature: fleet.BundleSignature{Status: fleet.SignatureVerified, Source: "rule", Signer: "ci", SignerRepository: "https://github.com/acme/pg"}}
	snap, err := fleet.Build(t.Context(), fleet.BuildOptions{DeclarationSigners: &fleet.DeclarationSignerPolicy{Teams: map[string][]fleet.TeamMember{},
		TeamRepositories: map[string][]string{"platform": {e.registry + "/*"}}, TeamSourceRepositories: map[string][]string{"platform": {"https://github.com/acme/*"}}}},
		fleet.NewMemorySource("oci", "oci", &fleet.Collection{Revisions: []fleet.RawRevision{{Bundle: &contract.Bundle{Contract: c}, RequestedRef: "oci://" + repo + ":1.2.0",
			ResolvedRef: "oci://" + repo + "@" + d, Digest: d, Provenance: ci}}}))
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithBlockCaller(t.Context(), func() BlockCaller { bc := BlockCallerOf(carol); bc.Declare.Fleet = snap; return bc }())
	p, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(planNotes(p), "the fleet knows version 1.2.0") || len(p.NeedsPerson) == 0 {
		t.Fatalf("notes %s, needs %v", planNotes(p), p.NeedsPerson)
	}
}
