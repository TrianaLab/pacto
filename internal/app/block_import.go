package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"testing/fstest"
	"time"

	"github.com/sigstore/sigstore-go/pkg/root"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// What an import writes beside the bytes it copies, and the publisher's
// suite verdict it reads for display.
const (
	blockAcceptanceType = "application/vnd.pacto.block-acceptance.v1+json"
	blockOverlayType    = "application/vnd.pacto.block-overlay.v1+json"
	blockTestType       = "application/vnd.pacto.block-test.v1+json"
	// maxImportReferrers caps the referrers one import reads of a kind;
	// maxOverlayBytes an overlay schema, charged before it is decoded.
	maxImportReferrers = 16
	maxOverlayBytes    = 64 << 10
	// The files an import plan declares.
	importAcceptanceFile = "acceptance.yaml"
	importOverlayFile    = "overlay.json"
	// The states of an import acceptance: a person's, or an agent's draft a
	// person accepts by importing again.
	importAccepted = "accepted"
	importDraft    = "draft"
	// importCopied is the record a catalog publish attaches to each bundle
	// it copied or rewrote: where it came from, shown and never an
	// acceptance.
	importCopied = "copied"
	// trustedBySettings and trustedByRun say who trusted the signer.
	trustedBySettings = "blocks.publishers"
	trustedByRun      = "this run"
	// trustedByPerson says a person accepted an unsigned package's digest,
	// signed by nobody.
	trustedByPerson = "a person's acceptance of its digest"
	signedByNobody  = "nobody: unsigned"
)

// RunTrust is whom a person trusts for one CLI run, on an import or a
// catalog start: a keyless Publisher and its Issuer, or Key, a PEM public
// key or trust config file. The MCP tools and the HTTP routes never set it:
// trusting a publisher is a settings change there.
type RunTrust struct{ Publisher, Issuer, Key string }

// empty says the run trusts nobody of its own.
func (t RunTrust) empty() bool { return t == RunTrust{} }

// importAcceptance is what an import declares and the consumer signs: the
// source by digest, the catalog that listed it, where it lands, who signed it and who trusted that
// signer, the publisher's suite verdict beside the local one and the
// overlay's digest. Publish adds the state, the actor and when.
type importAcceptance struct {
	Source           string `json:"source" yaml:"source"`
	Catalog          string `json:"catalog,omitempty" yaml:"catalog,omitempty"`
	Target           string `json:"target" yaml:"target"`
	SignedBy         string `json:"signedBy" yaml:"signedBy"`
	TrustedBy        string `json:"trustedBy" yaml:"trustedBy"`
	PublisherVerdict string `json:"publisherVerdict" yaml:"publisherVerdict"`
	LocalVerdict     string `json:"localVerdict" yaml:"localVerdict"`
	OverlayDigest    string `json:"overlayDigest,omitempty" yaml:"overlayDigest,omitempty"`
	State            string `json:"state,omitempty" yaml:"state,omitempty"`
	Actor            string `json:"actor,omitempty" yaml:"actor,omitempty"`
	OnBehalfOf       string `json:"onBehalfOf,omitempty" yaml:"onBehalfOf,omitempty"`
	AcceptedAt       string `json:"acceptedAt,omitempty" yaml:"acceptedAt,omitempty"`
}

// importJudged is a block an import read, pinned, verified, judged and
// tested: or the refusals that hold it.
type importJudged struct {
	src       block.Ref
	b         block.Block
	signedBy  string
	trustedBy string
	report    block.Report
	verdict   string
}

// importDraftOf is a planned import: what it copies, where, the overlay
// and the acceptance it signs.
type importDraftOf struct {
	src     block.Ref
	target  string
	version string
	overlay []byte
	acc     importAcceptance
}

// importPlanner is the import start of a consumed kind (offering, golden
// path, environment offering, a canonical interface and its adapters): a block of that kind another installation published, copied by
// digest after its signer was judged against the publishers this
// installation trusts for the kind and the suite ran here.
type importPlanner struct {
	s    *Service
	kind block.Kind
}

// Plan plans the import c's start names.
func (pl importPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, _, err := pl.plan(ctx, c)
	return p, err
}

func (pl importPlanner) plan(ctx context.Context, c block.Change) (block.Plan, importDraftOf, error) {
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, BlockCallerOf(ctx).Declare.Registry))
	if registry == "" {
		return block.Plan{}, importDraftOf{}, refusal.New(refusal.NoRegistry, "--registry", "an import is copied into your registry: "+refusal.NameRegistry)
	}
	var overlay []byte
	if c.Edit != nil {
		overlay = c.Edit.Overlay
	}
	ref, catalog, err := pl.s.catalogEntryRef(ctx, *c.Start.Import)
	if err != nil {
		return block.Plan{}, importDraftOf{}, err
	}
	if r := validation.OCIRefRefusal("start.import", "the "+string(pl.kind), ref.String()); catalog == "" && r != nil {
		return block.Plan{}, importDraftOf{}, r
	}
	return pl.s.importEntry(ctx, pl.kind, ref, catalog, registry, c.Name, overlay)
}

// importEntry plans importing ref, a block of kind listed by catalog
// (empty for a bare ref), into registry as name (the source's repository
// name when empty), narrowed by overlay: the ref is pinned, its signer
// judged by the publishers trusted for kind, the suite run on it here,
// its kind matched and the overlay checked to only narrow. The
// declarations are the acceptance; the files add the overlay.
func (s *Service) importEntry(ctx context.Context, kind block.Kind, ref block.Ref, catalog, registry, name string, overlay []byte) (block.Plan, importDraftOf, error) {
	j, refused := s.judgeImport(ctx, ref, kind)
	switch {
	case len(refused) > 0 || j.b.Kind == kind:
	case kind == block.KindEnvironmentOffering && j.b.Kind == block.KindOffering:
		// An environment offering is an offering that produces a cluster.
		if !producesCluster(j.b) {
			refused = []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "--start", "The reference "+ref.String()+" is an offering that produces no cluster: import it with pacto block plan offering/<name> --start import:"+ref.String())}
		}
	default:
		refused = []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "--start", "The reference "+ref.String()+" is a "+string(j.b.Kind)+
			" block: import it with pacto block plan "+string(j.b.Kind)+"/<name> --start import:"+ref.String())}
	}
	if len(refused) == 0 {
		var more []refusal.Refusal
		j.b.Overlay, more = overlayDoc(overlay)
		refused = append(more, block.CheckOverlay(j.b)...)
		if j.b.Overlay == nil {
			refused = more
		}
	}
	p := block.Plan{Name: cmp.Or(name, j.b.Name)}
	if len(refused) > 0 {
		p.Refusals, p.NeedsPerson = refused, personCodes(refused)
		return p, importDraftOf{}, &refused[0]
	}
	d := importDraftOf{src: j.src, target: registry + "/" + cmp.Or(name, path.Base(j.src.Repo)), version: cmp.Or(j.src.Version, j.b.Version)}
	if j.b.Overlay != nil {
		d.overlay, _ = json.Marshal(j.b.Overlay) // decoded from JSON, so it marshals
	}
	d.acc = importAcceptance{Source: j.src.Repo + "@" + j.src.Digest, Catalog: catalog, Target: d.target + ":" + d.version + "@" + j.src.Digest,
		SignedBy: j.signedBy, TrustedBy: j.trustedBy, PublisherVerdict: j.verdict, LocalVerdict: j.report.Verdict}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(map[string]importAcceptance{"import": d.acc}) // plain data
	p.Declarations = buf.Bytes()
	p.Files = map[string][]byte{importAcceptanceFile: p.Declarations}
	if d.overlay != nil {
		p.Files[importOverlayFile] = d.overlay
	}
	p.IntentDigest = filesDigest(p.Files)
	p.Diff = s.importDiff(ctx, d.target, j.b)
	return p, d, nil
}

// overlayDoc is raw as an overlay schema, nil when raw is empty; past its
// size bound or no JSON object it is refused before it is read.
func overlayDoc(raw []byte) (schemax.Doc, []refusal.Refusal) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > maxOverlayBytes {
		return nil, []refusal.Refusal{*refusal.New(refusal.SchemaTooLarge, "overlay", fmt.Sprintf("the overlay is %s, more than %d", words.Count(len(raw), "byte", "bytes"), maxOverlayBytes))}
	}
	var doc schemax.Doc
	if err := json.Unmarshal(raw, &doc); err != nil || doc == nil {
		return nil, []refusal.Refusal{*refusal.New(refusal.ArgumentInvalid, "overlay", "the overlay is one JSON Schema object")}
	}
	return doc, nil
}

// importDiff grades the source against the copy target already holds, the
// zero result when it holds none or either cannot be read.
func (s *Service) importDiff(ctx context.Context, target string, b block.Block) diff.Result {
	g := blockRegistry{s}
	head, err := g.Head(ctx, target)
	var cur block.Block
	if err == nil && head != "" && head != b.Ref.Digest {
		cur, err = g.Resolve(ctx, block.Ref{Repo: target, Digest: head})
	}
	if err != nil || cur.Files == nil {
		return diff.Result{}
	}
	// ponytail: both resolved, so both parsed once already.
	oc, _ := contract.Parse(bytes.NewReader(cur.Files[DefaultContractPath]))
	nc, _ := contract.Parse(bytes.NewReader(b.Files[DefaultContractPath]))
	return *diff.Compare(ctx, oc, nc, mapFS(cur.Files), mapFS(b.Files))
}

// mapFS is a block's files as a file system.
func mapFS(files map[string][]byte) fstest.MapFS {
	out := fstest.MapFS{}
	for name, data := range files {
		out[name] = &fstest.MapFile{Data: data}
	}
	return out
}

// personCodes are the codes of refused a person decides, once each.
func personCodes(refused []refusal.Refusal) []refusal.Code {
	var out []refusal.Code
	for _, r := range refused {
		if e, ok := refusal.Lookup(r.Code); ok && e.Person && !slices.Contains(out, r.Code) {
			out = append(out, r.Code)
		}
	}
	return out
}

// judgeImport pins ref, judges its signer by the publishers trusted for
// kind and, for a bundle (every kind but a producer package), runs the
// suite on it: every failed check refuses with its own code. The
// publisher's verdict is read for display only.
func (s *Service) judgeImport(ctx context.Context, ref block.Ref, kind block.Kind) (importJudged, []refusal.Refusal) {
	src, r := s.pinImport(ctx, ref)
	if r != nil {
		return importJudged{src: ref}, []refusal.Refusal{*r}
	}
	j := importJudged{src: src}
	if j.signedBy, j.trustedBy, r = s.importSigner(ctx, src, kind); r != nil {
		return j, []refusal.Refusal{*r}
	}
	if kind == block.KindProducer {
		return j, nil
	}
	k := s.BlockKernel()
	b, _, err := k.Get(ctx, src)
	if err != nil {
		re, _ := refusal.As(err) // Get answers refusals alone
		return j, []refusal.Refusal{*re}
	}
	j.b = b
	j.report = k.Test(block.WithSecretApprover(ctx, s.secretApprover(ctx, src)), src, block.TestOptions{})
	j.verdict = b.Provenance.Verdict
	var out []refusal.Refusal
	for _, c := range j.report.Checks {
		if c.Verdict == block.VerdictFailed {
			out = append(out, c.Refusals...)
		}
	}
	return j, out
}

// secretApprover is who may grant the secret exceptions src carries: a
// person the installation signer policy lets approve, whose keyless
// signature on src verifies (publish.SecretApprover). The policy is the one
// the caller's signing read, else the one the cluster serves; with none read
// nobody grants an exception, whatever signed src. Suite check 15 asks it
// only when an exception names a finding.
func (s *Service) secretApprover(ctx context.Context, src block.Ref) block.SecretApprover {
	return func() string {
		caller := BlockCallerOf(ctx)
		policy := caller.Declare.Signing.Policy
		if policy == nil && caller.Declare.Dynamic != nil {
			policy, _, _ = readSignerPolicy(ctx, caller.Declare.Dynamic)
		}
		if policy == nil {
			return ""
		}
		return publish.SecretApprover(ctx, s.store(caller.Declare), src.Repo, src.Digest, *policy)
	}
}

// pinImport is ref pinned to the digest its tag names now; a ref with
// neither is refused.
func (s *Service) pinImport(ctx context.Context, ref block.Ref) (block.Ref, *refusal.Refusal) {
	if ref.Digest != "" {
		return ref, nil
	}
	if ref.Version == "" {
		return ref, refusal.New(refusal.ArgumentInvalid, "--start", "name the block you import by its version or digest: import:"+ref.Repo+":<version>")
	}
	h, err := s.store(BlockCallerOf(ctx).Declare).Head(ctx, ref.String())
	switch {
	case err != nil:
		return ref, refusal.New(refusal.RegistryUnreadable, ref.String(), "reading "+ref.String()+": "+err.Error())
	case h == nil:
		return ref, refusal.New(refusal.NotFound, ref.String(), "the registry holds no "+ref.String())
	}
	ref.Digest = h.Digest
	return ref, nil
}

// importSigner judges who signed src against the publishers the
// installation trusts and the run's own trust: the signer and who trusted
// it, or the refusal that holds the import (with the signer it names when
// a keyless signature names someone else). An unread trust list with no
// run trust holds it; so does an attached signature none of them verifies:
// BlockPublisherNotTrusted when a keyless signature names someone else,
// BlockSignatureUnverified when nothing is signed or no signature verifies
// at all.
// ponytail: a signature by a public key nobody listed cannot be verified
// without that key, so it reads as unverified, never as untrusted.
func (s *Service) importSigner(ctx context.Context, src block.Ref, kind block.Kind) (string, string, *refusal.Refusal) {
	caller := BlockCallerOf(ctx)
	at := src.String()
	if !caller.Facts.Read && caller.RunTrust.empty() {
		return "", "", importNotTrusted(at, "The block "+at+" is not imported: "+block.TrustUnread+", so whether its publisher is trusted is unknown").WithCLI(block.TrustUnreadNext + ", or import once with --trust-key <key>")
	}
	reg := s.store(caller.Declare)
	verifiers, err := s.trustedVerifiers(caller, kind)
	if err != nil {
		return "", "", err
	}
	var pq *refusal.Refusal
	for _, v := range verifiers {
		verr := verifyDigest(ctx, reg, v.verify, src.Repo, src.Digest)
		if verr == nil {
			return v.name, v.by, nil
		}
		if r, ok := refusal.As(verr); ok && pq == nil {
			pq = r
		}
	}
	if pq != nil {
		return "", "", pq
	}
	verr := publish.VerifyDigest(ctx, reg, func([]byte, []byte) (string, error) { return "", errors.New("unread") }, src.Repo, src.Digest)
	if errors.Is(verr, publish.ErrNoSignature) {
		if kind == block.KindProducer && slices.Contains(caller.AcceptUnsigned, src.Digest) {
			return signedByNobody, trustedByPerson, nil
		}
		return "", "", importUnverified(at, "The block "+at+" is not imported: no signature is attached to it")
	}
	if tm, rerr := declareRoot(caller.Declare.Signing.TrustedRoot); rerr == nil {
		signers, _ := publish.SignersOf(ctx, reg, tm, caller.Declare.Signing.TrustedRoot == "", src.Repo, src.Digest)
		if len(signers) > 0 {
			return signers[0].Subject + " from " + signers[0].Issuer, "", importNotTrusted(at, "The block "+at+" is not imported: it is signed by "+signers[0].Subject+" from "+signers[0].Issuer+", a publisher this installation does not trust")
		}
	}
	return "", "", importUnverified(at, "The block "+at+" is not imported: no signature attached to it verifies under a publisher this installation trusts")
}

// adapterProofs is the kernel's AdapterProofs: the conformance proofs
// attached to the adapter ref names, read under the attesters the caller's
// trust lists (publish.AdapterProofs), and the adapter's own publisher: the
// attester that signed it, else the signer an import names. A trust list
// not read, or proofs not read whole, leave the adapter's conformance
// unknown.
func (s *Service) adapterProofs(ctx context.Context, ref string) adapterkit.Proofs {
	caller := BlockCallerOf(ctx)
	if !caller.Facts.Read || caller.Facts.Trust == nil {
		return adapterkit.Proofs{Ref: ref, Err: block.TrustUnread + ", so who may attest adapters is unknown: " + block.TrustUnreadNext}
	}
	rootFile := caller.Declare.Signing.TrustedRoot
	attesters, err := publish.Attesters(caller.Facts.Trust.Publishers, func() (root.TrustedMaterial, bool, error) {
		tm, err := declareRoot(rootFile)
		return tm, rootFile == "", err
	})
	if err != nil {
		return adapterkit.Proofs{Ref: ref, Err: refusal.Cause(ctx, err)}
	}
	out := publish.AdapterProofs(ctx, s.store(caller.Declare), ref, attesters)
	if out.Err == "" && out.Publisher == "" {
		out.Publisher, _, _ = s.importSigner(ctx, block.ParseRef(contract.TrimOCIScheme(ref)), block.KindAdapter)
	}
	return out
}

// DetectedAdapterProofs is Delivery.AdapterProofs for the installation the
// operator's detection at ref advertises: each adapter's conformance proofs
// read as the offering plan reads them (adapterProofs), under the trust that
// installation advertises, with the brownfield targets it detected now (a
// brownfield proof is judged against them); nil without ref, so the plan
// asks a person.
func (s *Service) DetectedAdapterProofs(ref string) func(ctx context.Context, refs []string) []delivery.AdapterProofs {
	src := s.detectionReader(ref)
	if src == nil {
		return nil
	}
	return func(ctx context.Context, refs []string) []delivery.AdapterProofs {
		res, st := src.Read(ctx)
		ctx = WithBlockCaller(ctx, BlockCaller{Facts: InstallationFacts(res.Declared(ref), st)})
		var targets map[string]adapterkit.Brownfield
		if st.Status == fleet.SourceAvailable {
			targets = fleet.BrownfieldTargets(res.Brownfield)
		}
		out := make([]delivery.AdapterProofs, len(refs))
		for i, r := range refs {
			out[i] = s.adapterProofs(ctx, r)
			out[i].Targets = targets
		}
		return out
	}
}

func importNotTrusted(at, msg string) *refusal.Refusal {
	return refusal.New(refusal.BlockPublisherNotTrusted, at, msg).
		WithCLI("add the publisher to blocks.publishers, or import once with --trust-publisher <identity> --trust-issuer <issuer>, or --trust-key <key>")
}

func importUnverified(at, msg string) *refusal.Refusal {
	return refusal.New(refusal.BlockSignatureUnverified, at, msg).
		WithCLI("add the publisher's key or identity to blocks.publishers, or import once with --trust-key <key>, or --trust-publisher <identity> --trust-issuer <issuer>; " +
			"an unsigned producer package a person accepts once with --accept-unsigned <digest>")
}

// unsignedAccepted says a person of this installation accepted the
// unsigned package repo@digest before: an accepted acceptance attached to
// it, of at most maxImportReferrers read, whose signature verifies keyless
// as a person the installation signer policy allows. Anything unread is
// not accepted.
func (s *Service) unsignedAccepted(ctx context.Context, repo, digest string) bool {
	reg := s.store(BlockCallerOf(ctx).Declare)
	refs, err := reg.Referrers(ctx, repo, digest, blockAcceptanceType)
	if err != nil {
		return false
	}
	var tm root.TrustedMaterial // read once an acceptance needs its signature judged: most packages have none
	for _, d := range refs[:min(len(refs), maxImportReferrers)] {
		if _, ok, err := s.personAccepted(ctx, reg, repo, d, &tm); ok || err != nil {
			return ok
		}
	}
	return false
}

// personAccepted is the acceptance referrer d of repo, and whether it is
// accepted and signed by a person (personSigned).
func (s *Service) personAccepted(ctx context.Context, reg publish.Registry, repo, d string, tm *root.TrustedMaterial) (importAcceptance, bool, error) {
	acc, err := newestAcceptance(ctx, reg, repo, []string{d}, importAccepted)
	if err != nil || acc.State != importAccepted {
		return acc, false, err
	}
	ok, err := s.personSigned(ctx, reg, repo, d, tm)
	return acc, ok, err
}

// personSigned says the referrer d of repo is signed keyless by a person
// the installation signer policy allows. tm is the caller's trusted root,
// read on first need; an error is a root that does not read or signatures
// that could not be listed (none attached, or none verifying, is false).
func (s *Service) personSigned(ctx context.Context, reg publish.Registry, repo, d string, tm *root.TrustedMaterial) (bool, error) {
	o := BlockCallerOf(ctx).Declare.Signing
	if *tm == nil {
		var err error
		if *tm, err = declareRoot(o.TrustedRoot); err != nil {
			return false, err
		}
	}
	signers, err := publish.SignersOf(ctx, reg, *tm, o.TrustedRoot == "", repo, d)
	for _, id := range signers {
		if delivery.Classified(id, o.Rules).Class == delivery.ClassHuman && checkInstallationSigner(id, o.Policy) == nil {
			return true, nil
		}
	}
	if errors.Is(err, publish.ErrNoSignature) || errors.Is(err, publish.ErrSignatureInvalid) {
		err = nil
	}
	return false, err
}

// namedVerifier is one publisher a block may be signed by, and who trusts it.
type namedVerifier struct {
	name, by string
	verify   publish.BundleVerifier
}

// trustedVerifiers are the publishers caller trusts for kind: its run's
// own trust, then the entries of the installation's list that judge kind. A keyless publisher is judged under the
// caller's trusted root (public-good Sigstore's by default), read only
// when one is listed.
func (s *Service) trustedVerifiers(caller BlockCaller, kind block.Kind) ([]namedVerifier, *refusal.Refusal) {
	var out []namedVerifier
	run := caller.RunTrust
	if run.Key != "" {
		t, err := DeliveryTrust(run.Key)
		if err != nil || t == nil {
			return nil, refusal.New(refusal.ArgumentInvalid, "--trust-key", "Pacto cannot read the run's trust key: "+fmt.Sprint(cmp.Or[any](err, "no key")))
		}
		name := new(string)
		out = append(out, namedVerifier{name: "the key " + run.Key, by: trustedByRun, verify: keysVerifier(publisherRule(caller, t), delivery.KindPublisher, t.Keys, name)})
	}
	var pubs []block.Publisher
	if run.Publisher != "" || run.Issuer != "" {
		pubs = append(pubs, block.Publisher{Identity: run.Publisher, Issuer: run.Issuer})
	}
	if caller.Facts.Trust != nil {
		for _, p := range caller.Facts.Trust.Publishers {
			if p.Judges(kind) {
				pubs = append(pubs, p)
			}
		}
	}
	for i, p := range pubs {
		by := trustedBySettings
		if i == 0 && (run.Publisher != "" || run.Issuer != "") {
			by = trustedByRun
		}
		name, v, err := publisherVerifier(caller, p)
		if err != nil {
			return nil, err
		}
		out = append(out, namedVerifier{name: name, by: by, verify: v})
	}
	return out, nil
}

// publisherVerifier names p and verifies a signature by it: its key, or
// its keyless identity and issuer under the caller's trusted root.
// Under the run's or the installation's requirePostQuantum rule
// (publisherRule) only an ML-DSA key verifies.
func publisherVerifier(caller BlockCaller, p block.Publisher) (string, publish.BundleVerifier, *refusal.Refusal) {
	rule, k := publisherRule(caller, nil), delivery.TrustedKey{PublicKey: p.Key, Identity: p.Identity, Issuer: p.Issuer}
	if p.Key != "" {
		pol, err := signing.PolicyOf(delivery.TrustedKey{PublicKey: p.Key})
		if err != nil {
			return "", nil, refusal.New(refusal.ArgumentInvalid, "blocks.publishers", err.Error())
		}
		return "the key " + signing.Hint(pol.Key), pqVerifier(rule, delivery.KindPublisher, k, publish.PolicyVerifier(pol)), nil
	}
	if p.Identity == "" || p.Issuer == "" {
		return "", nil, refusal.New(refusal.ArgumentInvalid, "--trust-publisher", "The flags --trust-publisher and --trust-issuer name one keyless publisher together: pass both")
	}
	root := caller.Declare.Signing.TrustedRoot
	tm, err := declareRoot(root)
	if err != nil {
		return "", nil, refusal.New(refusal.ArgumentInvalid, "--trusted-root", err.Error())
	}
	return p.Identity + " from " + p.Issuer, pqVerifier(rule, delivery.KindPublisher, k, publish.PolicyVerifier(signing.Policy{Identity: p.Identity, Issuer: p.Issuer, Root: tm, Tlog: root == ""})), nil
}

// publisherRule is the requirePostQuantum rule a publisher, catalog or
// producer signature is read under (delivery.KindPublisher): on when the
// run asks for it (--require-post-quantum), the installation's
// blocks.requirePostQuantum is set or t, a --trust-key or contribution
// trust config (nil for none), lists publisher.
func publisherRule(caller BlockCaller, t *delivery.TrustConfig) delivery.TrustConfig {
	if caller.Declare.RequirePostQuantum || caller.Facts.Trust != nil && caller.Facts.Trust.RequirePostQuantum ||
		t != nil && slices.Contains(t.RequirePostQuantum, delivery.KindPublisher) {
		return delivery.TrustConfig{RequirePostQuantum: []string{delivery.KindPublisher}}
	}
	return delivery.TrustConfig{}
}

// publisherVerdict is the newest verdict a signer the caller trusts
// attached to src (blockVerdicts): shown beside the local verdict, never
// used for it.
func (s *Service) publisherVerdict(ctx context.Context, src block.Ref, kind block.Kind) string {
	return newestVerdict(s.blockVerdicts(ctx, src, kind))
}

// Publish copies the planned import by digest with its signature
// referrers, attaches the overlay and, last, the acceptance naming its
// digest: a person's login signs both. An agent, or a signer that names no
// person (a key), writes the acceptance as a draft, on behalf of whom the
// approval names, which a person accepts by importing again.
func (pl importPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	now, d, err := pl.plan(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if now.IntentDigest != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "--plan", "the import plan changed since it was reviewed (now "+now.IntentDigest+"): plan again")
	}
	s := pl.s
	c, err := s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	reg := s.env().publishRegistry()
	digest := d.src.Digest
	if h, herr := reg.Head(ctx, d.target+"@"+digest); herr != nil || h == nil {
		e := catalogpack.Entry{Name: path.Base(d.target), Ref: d.src.Repo + "@" + digest, Version: d.version}
		if err := (catalogPlanner{s}).copyEntry(ctx, e, d.target); err != nil {
			return block.Ref{}, err
		}
	}
	var signer *signing.Signer
	if c.Source != signerNone {
		signer = &c.Signer
	}
	acc := d.acc
	if d.overlay != nil {
		if acc.OverlayDigest, err = attachSigned(ctx, reg, signer, blockOverlayType, d.overlay, d.target, digest); err != nil {
			return block.Ref{}, err
		}
	}
	if err := s.attachAcceptance(ctx, reg, c, a, acc, d.target, digest); err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: d.target, Version: d.version, Digest: digest}, nil
}

// attachAcceptance attaches acc to repo@digest, last, signed by c when it
// signs at all: accepted when c is a person's login and no agent asked,
// else a draft on behalf of whom a names, which a person accepts by
// importing again.
func (s *Service) attachAcceptance(ctx context.Context, reg publish.Registry, c signerChoice, a block.Approval, acc importAcceptance, repo, digest string) error {
	var signer *signing.Signer
	if c.Source != signerNone {
		signer = &c.Signer
	}
	acc.State, acc.Actor, acc.OnBehalfOf = importDraft, c.Identity.Subject, a.OnBehalfOf
	if !a.Agent && c.MayDeclare {
		acc.State = importAccepted
	}
	acc.AcceptedAt = s.env().now().UTC().Format("2006-01-02T15:04:05.000000000Z")
	body, _ := json.Marshal(acc) // plain data
	_, err := attachSigned(ctx, reg, signer, blockAcceptanceType, body, repo, digest)
	return err
}

// attachSigned attaches body to repo@digest as artifactType and, with a
// signer, signs the referrer: its digest is returned.
func attachSigned(ctx context.Context, reg publish.Registry, signer *signing.Signer, artifactType string, body []byte, repo, digest string) (string, error) {
	d, err := publish.Attach(ctx, reg, artifactType, body, repo, digest)
	if err == nil && signer != nil {
		err = publish.SignDigest(ctx, reg, *signer, repo, d)
	}
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, repo, "attaching "+artifactType+" to "+repo+"@"+digest+": "+err.Error())
	}
	return d, nil
}

// errOverlayMissing is an import this installation cannot read as
// accepted: its overlay is not there, or its acceptance is not.
var errOverlayMissing = errors.New("the overlay its acceptance names, or the acceptance its overlay needs, is missing")

// importOverlay is the overlay the newest accepted import of r names, nil
// when r holds no accepted import or one without an overlay. Only records a
// person signed count: an acceptance or overlay signed keyless by a person
// the installation signer policy allows (personSigned, as for an unsigned
// package), so a planted or unsigned acceptance is no acceptance and an
// agent's draft narrows nothing until a person accepts it. An overlay a
// person signed with no acceptance a person signed (the acceptance deleted),
// more records than are read, or an acceptance whose overlay is missing is
// errOverlayMissing: the import is then not accepted, never used without its
// overlay (sec-c p12 F18).
// ponytail: a registry writer who deletes both the acceptance and the
// overlay leaves a block that reads as published here, not imported; its
// publisher's signature still has to pass the provenance gate.
func (s *Service) importOverlay(ctx context.Context, r block.Ref) (schemax.Doc, error) {
	reg := s.store(BlockCallerOf(ctx).Declare)
	refs, err := reg.Referrers(ctx, r.Repo, r.Digest, blockAcceptanceType)
	if err != nil {
		return nil, err
	}
	overlays, err := reg.Referrers(ctx, r.Repo, r.Digest, blockOverlayType)
	switch {
	case err != nil:
		return nil, err
	case len(refs) > maxImportReferrers || len(overlays) > maxImportReferrers:
		return nil, fmt.Errorf("%w: it carries more than %d import records, more than Pacto reads", errOverlayMissing, maxImportReferrers)
	}
	var tm root.TrustedMaterial
	best, err := s.newestPersonAccepted(ctx, reg, r.Repo, refs, &tm)
	if err != nil {
		return nil, err
	}
	if best.State == "" {
		for _, d := range overlays {
			if ok, err := s.personSigned(ctx, reg, r.Repo, d, &tm); ok || err != nil {
				return nil, cmp.Or(err, fmt.Errorf("%w: a person signed its overlay %s and no acceptance", errOverlayMissing, d))
			}
		}
		return nil, nil
	}
	if best.OverlayDigest == "" {
		return nil, nil
	}
	raw, _, err := reg.Layer(ctx, r.Repo, best.OverlayDigest)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errOverlayMissing, err)
	}
	doc, refused := overlayDoc(raw)
	if refused != nil {
		return nil, fmt.Errorf("%w: %s", errOverlayMissing, refused[0].Message)
	}
	return doc, nil
}

// newestPersonAccepted is the newest of the acceptance referrers digests of
// repo that a person accepted (personAccepted), the zero acceptance when
// none is.
func (s *Service) newestPersonAccepted(ctx context.Context, reg publish.Registry, repo string, digests []string, tm *root.TrustedMaterial) (importAcceptance, error) {
	var best importAcceptance
	for _, d := range digests {
		acc, ok, err := s.personAccepted(ctx, reg, repo, d, tm)
		if err != nil {
			return importAcceptance{}, err
		}
		if ok && acc.AcceptedAt > best.AcceptedAt {
			best = acc
		}
	}
	return best, nil
}

// newestAcceptance is the newest import record in one of states among the
// acceptance referrers digests of repo, at most maxImportReferrers of them
// read; the zero acceptance when none is. An agent's draft never is.
func newestAcceptance(ctx context.Context, reg publish.Registry, repo string, digests []string, states ...string) (importAcceptance, error) {
	var best importAcceptance
	for _, d := range digests[:min(len(digests), maxImportReferrers)] {
		raw, _, err := reg.Layer(ctx, repo, d)
		if err != nil {
			return importAcceptance{}, err
		}
		var a importAcceptance
		if json.Unmarshal(raw, &a) == nil && slices.Contains(states, a.State) && a.AcceptedAt > best.AcceptedAt {
			best = a
		}
	}
	return best, nil
}

// The verdicts an import record may name: the local suite's, and the
// publisher's, which may have none. Any other reads unknown.
var (
	localImportVerdicts     = []string{block.VerdictPassed, block.VerdictFailed, block.VerdictIncomplete}
	publisherImportVerdicts = append(slices.Clone(localImportVerdicts), "none")
)

// fleetImport is a as the fleet shows it: its strings bounded, a verdict
// no suite reaches unknown.
// ponytail: the record's signature is not judged, like importOverlay's; it
// is shown, never used, and a planted record clears nothing.
func (a importAcceptance) fleetImport() *fleet.BlockImport {
	at, _ := time.Parse(time.RFC3339Nano, a.AcceptedAt)
	return &fleet.BlockImport{Catalog: capReason(a.Catalog), Source: capReason(a.Source), AsOf: at,
		PublisherVerdict: verdictIn(a.PublisherVerdict, publisherImportVerdicts), LocalVerdict: verdictIn(a.LocalVerdict, localImportVerdicts)}
}

// verdictIn is v when known lists it, else unknown.
func verdictIn(v string, known []string) string {
	if slices.Contains(known, v) {
		return v
	}
	return "unknown"
}

// isImportType says a referrer of artifactType is a consumer's own
// import record, which a copy never carries to another registry.
func isImportType(artifactType string) bool {
	return artifactType == blockAcceptanceType || artifactType == blockOverlayType
}

// canonicalPlanner plans the interface and adapter kinds: a brand-new one
// (start scratch, planCanonicalScratch), a block another
// installation published, imported by digest (start import), or a signed
// catalog copied into the registry with every interface, adapter and
// offering it lists (start catalog), and an adapter drafted from an
// inferred offering (start inferred, adapterPlanner), and an edit of a
// published revision (edit paths, with no start or a revision start). Its
// next version's summary or owner edit, or a retire, is a lifecycle change
// of its contract, as an offering's, published from its folder.
type canonicalPlanner struct{ importPlanner }

// lifecycle says c is the next version of a published interface or
// adapter: an edit of its contract's summary or owner, or a retire.
func (canonicalPlanner) lifecycle(c block.Change) bool {
	return editsOnlyContractFields(c) || c.Start == nil && c.Action == block.ActionRetire
}

// Plan plans c through the engine its start names.
func (pl canonicalPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if pl.lifecycle(c) {
		return planLifecycle(ctx, pl.s, c)
	}
	if editsCanonical(c) {
		return planCanonicalEdit(ctx, pl.s, c)
	}
	switch c.Start.Name() {
	case "scratch":
		return planCanonicalScratch(c)
	case "import":
		return pl.importPlanner.Plan(ctx, c)
	case "catalog":
		return catalogPlanner{pl.s}.Plan(ctx, c)
	case "inferred":
		if c.Kind == block.KindAdapter {
			return adapterPlanner{pl.s}.Plan(ctx, c)
		}
	}
	return block.Plan{}, block.NoStart(c)
}

// Publish copies the imported block or the catalog p planned, or publishes
// the edited revision.
func (pl canonicalPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	if pl.lifecycle(p.Change) && editsOnlyContractFields(p.Change) {
		return publishContractEdit(ctx, pl.s, p, a)
	}
	if pl.lifecycle(p.Change) {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "action", block.LifecycleFromFolder)
	}
	if editsCanonical(p.Change) {
		return publishCanonicalEdit(ctx, pl.s, p, a)
	}
	switch p.Change.Start.Name() {
	case "scratch":
		d, err := planCanonicalScratch(p.Change)
		if err != nil {
			return block.Ref{}, err
		}
		return publishNew(ctx, pl.s, p, d, a, "the new "+string(p.Change.Kind))
	case "import":
		return pl.importPlanner.Publish(ctx, p, a)
	case "catalog":
		return catalogPlanner{pl.s}.Publish(ctx, p, a)
	case "inferred":
		if p.Change.Kind == block.KindAdapter {
			return adapterPlanner{pl.s}.Publish(ctx, p, a)
		}
	}
	return block.Ref{}, block.NoStart(p.Change)
}
