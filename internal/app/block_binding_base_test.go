package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// carolCtx is a caller of e's registry who logs in as carol, judged under
// an installation whose signer policy covers every acme.com person for the
// offerings in e's registry, under the Sigstore root it carries.
func (e *canonEnv) carolCtx(t *testing.T) context.Context {
	t.Helper()
	o := sigstoreRoot(t)
	root, err := os.ReadFile(o.TrustedRoot)
	if err != nil {
		t.Fatal(err)
	}
	tok := personToken("carol@acme.com")
	o.Login = func(context.Context) (string, error) { return tok, nil }
	return e.bindingCtx(t, func(bc *BlockCaller) {
		bc.Declare.Signing = o
		bc.Accept.Trust = func(context.Context) (Installation, error) {
			return Installation{Signers: []delivery.PersonSigner{{Issuer: personIssuer, Subjects: `[^@]+@acme\.com`,
				Repositories: []string{e.registry + "/*"}, TrustedRoot: string(root)}}, InteractiveIssuers: []string{personIssuer}}, nil
		}
	})
}

// publishBinding plans c as ctx's caller and publishes the plan.
func publishBinding(t *testing.T, ctx context.Context, pl offeringPlanner, c block.Change) (block.Plan, block.Ref) {
	t.Helper()
	p, err := pl.Plan(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	p.Change = c
	ref, err := pl.Publish(ctx, p, block.Approval{})
	if err != nil {
		t.Fatal(err)
	}
	return p, ref
}

// TestPersonBindingStartsFromTheNewestAcceptedVersion: a person's binding
// version starts from the newest version the installation accepts, never
// the newest tag (attack: whoever can push writes a higher unaccepted
// version with its own contract and record, and the next person's binding
// edit would copy it and sign it as theirs, declared). The declared record is in the plan's
// files and intent digest.
func TestPersonBindingStartsFromTheNewestAcceptedVersion(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	carol := e.carolCtx(t)
	_, first := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	b, err := e.reg.Pull(t.Context(), first.Repo+"@"+first.Digest)
	if err != nil {
		t.Fatal(err)
	}
	files := adapterkit.FilesOf(b.FS)
	files[DefaultContractPath] = []byte(strings.Replace(string(files[DefaultContractPath]), "version: 1.0.0", "version: 9.9.9\n  summary: pushed by whoever can write the repository", 1))
	rec, _ := contract.ReadInferredRecord(b.FS)
	rec.Declaration.State, rec.Declaration.Asker = contract.DeclarationDraft, contract.InferredSigner{Issuer: signerKey, Class: contract.SignerClassAgent}
	files[contract.InferredRecordFile] = rec.Marshal()
	e.pushFiles(t, first.Repo, "9.9.9", files, e.vendor)

	p, ref := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if ref.Version != "1.0.1" {
		t.Fatalf("carol's edit started from %s, not 1.0.0, the newest accepted version", ref.Version)
	}
	got, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if got.Contract.Service.Summary != "" {
		t.Errorf("the unaccepted version's contract was copied: %q", got.Contract.Service.Summary)
	}
	out, _ := contract.ReadInferredRecord(got.FS)
	if out == nil || out.Declaration == nil || len(out.Declaration.Accepted) > 0 || out.Declaration.Asker.Subject != "carol@acme.com" {
		t.Errorf("the published declaration: %+v", out)
	}
	if planned, _ := contract.ReadInferredRecord(mapFS(p.Files)); planned == nil || planned.Declaration == nil || planned.Declaration.State != contract.DeclarationDeclared {
		t.Errorf("the plan does not show the declaration it publishes: %+v", planned)
	}
	if !strings.Contains(planNotes(p), "1.0.0, the newest version the installation accepts") {
		t.Errorf("the plan does not name the version it edits: %s", planNotes(p))
	}
}

// TestPersonBindingRefusedWithNoAcceptedVersion: an offering none of whose
// versions the installation accepts (here, signed only by a key) has no
// version a person's declaration may start from, so the plan is refused
// before anything is signed; so is one read with no installation trust.
func TestPersonBindingRefusedWithNoAcceptedVersion(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	if _, err := pl.Plan(e.bindingCtx(t, nil), bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)})); err != nil {
		t.Fatal(err)
	}
	publishBinding(t, e.bindingCtx(t, nil), pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	c := bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)})
	if _, err := pl.Plan(e.carolCtx(t), c); !isRefusal(err, refusal.OfferingNotAccepted) || !strings.Contains(err.Error(), "1.0.0 is not accepted") {
		t.Fatalf("a key-signed base: %v", err)
	}
	untrusted := WithBlockCaller(e.carolCtx(t), func() BlockCaller { bc := BlockCallerOf(e.carolCtx(t)); bc.Accept.Trust = nil; return bc }())
	if _, err := pl.Plan(untrusted, c); !isRefusal(err, refusal.OfferingNotAccepted) {
		t.Fatalf("no installation trust: %v", err)
	}
}

// planNotes is every note message of p.
func planNotes(p block.Plan) string {
	var out []string
	for _, n := range p.Notes {
		out = append(out, n.Message)
	}
	return strings.Join(out, "\n")
}

// plainStore is a registry that lists no referrers, so no signature of it
// can be checked.
type plainStore struct{ publish.Registry }

// TestPersonBindingBaseUnreadable: a person's binding over a registry
// whose versions cannot be listed is RegistryUnreadable, and over one that
// lists no signatures no version reads accepted, so it is refused.
func TestPersonBindingBaseUnreadable(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	publishBinding(t, e.carolCtx(t), pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	c := bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)})
	for store, want := range map[publish.Registry]refusal.Code{failingTags{e.reg}: refusal.RegistryUnreadable, plainStore{e.reg}: refusal.OfferingNotAccepted} {
		ctx := WithBlockCaller(t.Context(), func() BlockCaller { bc := BlockCallerOf(e.carolCtx(t)); bc.Declare.Store = store; return bc }())
		if _, err := pl.Plan(ctx, c); !isRefusal(err, want) {
			t.Errorf("%T: %v, want %s", store, err, want)
		}
	}
}

// TestBindingLoginThatMayNotDeclareWritesADraft: a plan made before the
// login declares; a login the installation's signer rules class as no
// person declares nothing, so its version is a draft with no declaration.
func TestBindingLoginThatMayNotDeclareWritesADraft(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	ctx := WithBlockCaller(t.Context(), func() BlockCaller {
		bc := BlockCallerOf(e.carolCtx(t))
		bc.Declare.Signing.Rules = []delivery.SignerClassRule{{Name: "bots", Issuer: personIssuer, Subject: `^carol@acme\.com$`, Class: delivery.ClassAgent}}
		return bc
	}())
	_, ref := publishBinding(t, ctx, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	b, err := e.reg.Pull(t.Context(), ref.Repo+"@"+ref.Digest)
	if err != nil {
		t.Fatal(err)
	}
	if rec, _ := contract.ReadInferredRecord(b.FS); !strings.HasPrefix(ref.Version, "draft-") || rec != nil && rec.Declaration != nil {
		t.Fatalf("%s carries %+v", ref.Version, rec)
	}
}

// TestPersonBindingBaseIsWhatItsTagSays: a tag whose bundle is another
// version (an alias a writer moved above the newest accepted version, to
// roll the edit back) or another service (an accepted bundle copied in from
// elsewhere) is never the base, however accepted its content is.
func TestPersonBindingBaseIsWhatItsTagSays(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	carol := e.carolCtx(t)
	_, first := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	_, second := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)}))
	if err := e.reg.Tag(t.Context(), first.Repo, first.Digest, "9.0.0"); err != nil {
		t.Fatal(err)
	}
	e.pushFiles(t, first.Repo, "9.1.0", map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice:\n  name: mysql\n  version: 9.1.0\n  owner: {team: platform}\n")}, e.vendor)
	_, ref := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{"adapters.prod.ref": ociPinned(e.adapter)}))
	if ref.Version != "1.0.2" {
		t.Fatalf("carol's edit started from %s, not %s, the newest accepted version its tag names", ref.Version, second.Version)
	}
}

// TestPersonBindingPagesPastUnacceptedVersions: unaccepted versions pushed
// above the newest accepted one, however many, never hide it.
func TestPersonBindingPagesPastUnacceptedVersions(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	carol := e.carolCtx(t)
	_, first := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	for i := range 20 {
		v := fmt.Sprintf("2.%d.0", i)
		e.pushFiles(t, first.Repo, v, map[string][]byte{DefaultContractPath: []byte("pactoVersion: \"2.6\"\nservice:\n  name: pg\n  version: " + v + "\n  owner: {team: platform}\n")}, e.vendor)
	}
	if _, ref := publishBinding(t, carol, pl, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)})); ref.Version != "1.0.1" {
		t.Fatalf("carol's edit started from %s", ref.Version)
	}
}

// TestPersonBindingBaseJudgedUnderTheInstallationRoot: whether a base is
// accepted is judged under the trust the installation holds, never a root
// the caller passes (attack: a forged version under an attacker's root,
// accepted because the person's client verifies with that root).
func TestPersonBindingBaseJudgedUnderTheInstallationRoot(t *testing.T) {
	noAmbient(t)
	e := newCanonEnv(t)
	pl := offeringPlanner{e.svc}
	carol := e.carolCtx(t)
	publishBinding(t, carol, pl, bindingChange("pg", map[string]any{implementsPath: ociPinned(e.iface), "adapter": ociPinned(e.adapter)}))
	ctx := WithBlockCaller(t.Context(), func() BlockCaller {
		bc := BlockCallerOf(carol)
		trust := bc.Accept.Trust
		bc.Accept.Trust = func(ctx context.Context) (Installation, error) {
			in, err := trust(ctx)
			in.Signers[0].TrustedRoot = "" // the installation trusts public-good Sigstore; the caller still passes the test root
			return in, err
		}
		return bc
	}())
	if _, err := pl.Plan(ctx, bindingChange("pg", map[string]any{"adapters.staging.ref": ociPinned(e.adapter)})); !isRefusal(err, refusal.OfferingNotAccepted) {
		t.Fatalf("a base accepted under the caller's root: %v", err)
	}
}

// TestInstallationRootUnread: with no installation trust, or one that
// cannot be read, no root is taken from it (public-good Sigstore, under
// which a private signer reads unaccepted, never accepted).
func TestInstallationRootUnread(t *testing.T) {
	if installationRoot(t.Context(), nil) != "" {
		t.Error("no trust reader")
	}
	failing := func(context.Context) (Installation, error) {
		return Installation{Signers: []delivery.PersonSigner{{TrustedRoot: "{}"}}}, errors.New("forbidden")
	}
	if installationRoot(t.Context(), failing) != "" {
		t.Error("an unread trust")
	}
}
