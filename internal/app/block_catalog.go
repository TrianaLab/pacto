package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"gopkg.in/yaml.v3"
	"oras.land/oras-go/v2"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/externalcatalog"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v4/pkg/orgindex"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

// defaultCatalogPack is the catalog Pacto's release publishes beside each
// version, read at this binary's version when a catalog start names none.
const defaultCatalogPack = "ghcr.io/trianalab/pacto/starter-catalog"

// The actions a catalog plan takes on an entry.
const (
	catalogCopy    = "copy"
	catalogKeep    = "keep"
	catalogRewrite = "rewrite"
	catalogSkip    = "skip"
)

// signCatalogCLI is the next step of a catalog publish that has no signer
// for the golden paths it rewrites.
const signCatalogCLI = "pacto block publish --plan <file> --sign-key <key> (or sign in as a person)"

// catalogPlanner is the catalog start of the offering kind: it copies a
// signed catalog pack's entries into the organization's registry, by digest,
// never over a repository that holds a tag.
type catalogPlanner struct{ s *Service }

// catalogPlanDoc is what a catalog plan declares: the pack, who signed it
// and one row per entry.
type catalogPlanDoc struct {
	Catalog  string       `yaml:"catalog"`
	Version  string       `yaml:"version"`
	Digest   string       `yaml:"digest"`
	SignedBy string       `yaml:"signedBy"`
	Entries  []catalogRow `yaml:"entries"`
}

// catalogRow is one entry of a catalog plan: where it comes from, where it
// lands and what the publish does with it.
type catalogRow struct {
	Name   string       `yaml:"name"`
	Kind   string       `yaml:"kind"`
	Source string       `yaml:"source"`
	Target string       `yaml:"target"`
	Action string       `yaml:"action"`
	Origin block.Origin `yaml:"origin"`
	Reason string       `yaml:"reason"`
}

// configurationDoc is a package's install object a person applies.
type configurationDoc struct {
	APIVersion string            `yaml:"apiVersion"`
	Kind       string            `yaml:"kind"`
	Metadata   map[string]string `yaml:"metadata"`
	Spec       map[string]string `yaml:"spec"`
}

// catalogDraft is a planned catalog copy: the pack and the target registry
// the rows were decided for.
type catalogDraft struct {
	pack     catalogpack.Pack
	registry string
	rows     []catalogRow
}

// Plan reads, verifies and decodes the pack c's catalog start names, and
// decides each entry: kept when its target repository lists any tag,
// rewritten when it is a golden path referencing other entries, else
// copied. The declarations are the rows and an install object per package
// copied; the intent digest names them.
func (pl catalogPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, _, err := pl.plan(ctx, c)
	return p, err
}

func (pl catalogPlanner) plan(ctx context.Context, c block.Change) (block.Plan, catalogDraft, error) {
	ref, err := pl.packRef(*c.Start.Catalog)
	if err != nil {
		return block.Plan{}, catalogDraft{}, err
	}
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, BlockCallerOf(ctx).Declare.Registry))
	if registry == "" {
		return block.Plan{}, catalogDraft{}, refusal.New(refusal.NoRegistry, "--registry", "a catalog is copied into your registry: pass --registry <host/path>")
	}
	pack, digest, signedBy, err := pl.readPack(ctx, ref)
	if err != nil {
		return block.Plan{}, catalogDraft{}, err
	}
	if refused := pl.importEntries(ctx, pack, registry); len(refused) > 0 {
		return block.Plan{Name: pack.Name, Refusals: refused, NeedsPerson: personCodes(refused)}, catalogDraft{}, &refused[0]
	}
	d := catalogDraft{pack: pack, registry: registry}
	doc := catalogPlanDoc{Catalog: ref.Repo + ":" + ref.Version, Version: pack.Version, Digest: digest, SignedBy: signedBy}
	var configs []configurationDoc
	for _, e := range pack.Entries {
		row, err := pl.planEntry(ctx, e, registry)
		if err != nil {
			return block.Plan{}, catalogDraft{}, err
		}
		doc.Entries = append(doc.Entries, row)
		if e.Kind == catalogpack.KindPackage && row.Action == catalogCopy {
			configs = append(configs, configurationDoc{APIVersion: "pkg.crossplane.io/v1", Kind: "Configuration", Metadata: map[string]string{"name": e.Name},
				Spec: map[string]string{"package": targetRepo(registry, e) + "@" + e.Digest()}})
		}
	}
	if err := pl.skipUnpinnable(ctx, pack, doc.Entries); err != nil {
		return block.Plan{}, catalogDraft{}, err
	}
	d.rows = doc.Entries
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(doc) // plain data; encoding cannot fail
	for _, cfg := range configs {
		_ = enc.Encode(cfg)
	}
	sum := sha256.Sum256(buf.Bytes())
	return block.Plan{Name: pack.Name, Declarations: buf.Bytes(), IntentDigest: "sha256:" + hex.EncodeToString(sum[:])}, d, nil
}

// importEntries judges every entry of pack as an import does: its signer
// against the publishers the installation trusts and the run's own trust
// (the Pacto release signer when the run names none), and, for a bundle,
// the suite run here. A catalog is a list, never an authority: the pack's
// signer vouches for no entry. An unsigned package passes when a person
// accepts its digest in this run or accepted its copy in registry before.
func (pl catalogPlanner) importEntries(ctx context.Context, pack catalogpack.Pack, registry string) []refusal.Refusal {
	caller := BlockCallerOf(ctx)
	if caller.RunTrust.empty() {
		caller.RunTrust = RunTrust{Publisher: externalcatalog.DefaultSigner, Issuer: externalcatalog.DefaultIssuer}
	}
	caller.AcceptUnsigned = slices.Clone(caller.AcceptUnsigned)
	for _, e := range pack.Entries {
		if e.Kind == catalogpack.KindPackage && pl.s.unsignedAccepted(ctx, targetRepo(registry, e), e.Digest()) {
			caller.AcceptUnsigned = append(caller.AcceptUnsigned, e.Digest())
		}
	}
	ctx = WithBlockCaller(ctx, caller)
	for _, e := range pack.Entries {
		ref := block.Ref{Repo: e.Repo(), Version: e.Version, Digest: e.Digest()}
		kind, ok := catalogKinds[e.Kind]
		if !ok { // a package: Decode admits no other kind
			kind = block.KindProducer
		}
		if _, refused := pl.s.judgeImport(ctx, ref, kind); len(refused) > 0 {
			return refused
		}
	}
	return nil
}

// packRef is the pack ref names, Pacto's own catalog at this binary's
// version when it names none. A pack is named by its version tag, which its
// decoded version must equal: one release signer signs every version.
func (pl catalogPlanner) packRef(ref block.Ref) (block.Ref, error) {
	if ref.Repo == "" {
		v := strings.TrimPrefix(pl.s.Version, "v")
		if _, err := semver.StrictNewVersion(v); err != nil {
			return ref, refusal.New(refusal.ArgumentInvalid, "--start", "this build of Pacto ("+cmp.Or(pl.s.Version, "dev")+") has no catalog of its own: name one with --start catalog:<ref>")
		}
		return block.Ref{Repo: defaultCatalogPack, Version: v}, nil
	}
	if ref.Version == "" {
		return ref, refusal.New(refusal.ArgumentInvalid, "--start", "name the catalog by its version tag: catalog:"+ref.Repo+":<version>")
	}
	return ref, nil
}

// readPack resolves ref, verifies the pack's signature before reading a
// byte of it, then decodes it and refuses a version other than ref's tag.
func (pl catalogPlanner) readPack(ctx context.Context, ref block.Ref) (catalogpack.Pack, string, string, error) {
	reg := pl.s.env().publishRegistry()
	at := ref.String()
	head, err := reg.Head(ctx, at)
	if err != nil || head == nil {
		return catalogpack.Pack{}, "", "", refusal.New(refusal.RegistryUnreadable, at, fmt.Sprintf("reading the catalog %s: %v", at, cmp.Or[any](err, "not found")))
	}
	verify, signedBy, err := pl.verifier(ctx)
	if err != nil {
		return catalogpack.Pack{}, "", "", err
	}
	if err := verifyDigest(ctx, reg, verify, ref.Repo, head.Digest); err != nil {
		if r, ok := refusal.As(err); ok {
			return catalogpack.Pack{}, "", "", r
		}
		return catalogpack.Pack{}, "", "", refusal.New(refusal.BlockSignatureUnverified, at, "the catalog "+at+" is not copied: no signature by "+signedBy+" verifies: "+err.Error()).
			WithCLI("name who signs the catalog: --trust-key <key or trust config>, or --trust-publisher <identity> --trust-issuer <issuer>")
	}
	pack, err := decodePack(ctx, reg, ref.Repo, head)
	if err == nil && pack.Version != ref.Version {
		err = fmt.Errorf("it is version %s, not %s", pack.Version, ref.Version)
	}
	if err != nil {
		return catalogpack.Pack{}, "", "", refusal.New(refusal.ArgumentInvalid, "--start", at+" is no catalog pack to copy: "+err.Error())
	}
	return pack, head.Digest, signedBy, nil
}

// decodePack is the catalog pack head names in repo, read after its
// signature verified: refused when it is no catalog pack.
func decodePack(ctx context.Context, reg publish.Registry, repo string, head *publish.Remote) (catalogpack.Pack, error) {
	raw, _, err := reg.Layer(ctx, repo, head.Digest)
	if err == nil && head.ArtifactType != catalogpack.ArtifactType {
		err = errors.New("its artifact type is " + cmp.Or(head.ArtifactType, "none") + ", not " + catalogpack.ArtifactType)
	}
	if err != nil {
		return catalogpack.Pack{}, err
	}
	return catalogpack.Decode(raw)
}

// verifier is how the pack's signature is checked, and who must have signed
// it: the keys of the caller's trust config, else the keyless identity
// (default the Pacto release signer) under the caller's trusted root.
func (pl catalogPlanner) verifier(ctx context.Context) (publish.BundleVerifier, string, error) {
	caller := BlockCallerOf(ctx)
	src := caller.RunTrust
	if src.Key != "" && (src.Publisher != "" || src.Issuer != "") {
		return nil, "", refusal.New(refusal.ArgumentInvalid, "--trust-key", "--trust-key and --trust-publisher or --trust-issuer each name who signs the catalog: pass one of them")
	}
	if src.Key != "" {
		t, err := DeliveryTrust(src.Key)
		if err != nil {
			return nil, "", refusal.New(refusal.ArgumentInvalid, "--trust-key", err.Error())
		}
		var names []string
		for _, k := range t.Keys {
			names = append(names, keyName(k))
		}
		return keysVerifier(publisherRule(caller, t), delivery.KindPublisher, t.Keys, new(string)), strings.Join(names, " or "), nil
	}
	root := caller.Declare.Signing.TrustedRoot
	tm, err := declareRoot(root)
	if err != nil {
		return nil, "", refusal.New(refusal.ArgumentInvalid, "--trusted-root", err.Error())
	}
	id, iss := cmp.Or(src.Publisher, externalcatalog.DefaultSigner), cmp.Or(src.Issuer, externalcatalog.DefaultIssuer)
	return pqVerifier(publisherRule(caller, nil), delivery.KindPublisher, delivery.TrustedKey{Identity: id, Issuer: iss},
		publish.PolicyVerifier(signing.Policy{Identity: id, Issuer: iss, Root: tm, Tlog: root == ""})), id + " from " + iss, nil
}

// planEntry decides one entry: kept when its target repository lists a
// tag (an unreadable listing is refused, never read as empty), rewritten
// when a golden path references other entries, else copied.
func (pl catalogPlanner) planEntry(ctx context.Context, e catalogpack.Entry, registry string) (catalogRow, error) {
	target := targetRepo(registry, e)
	row := catalogRow{Name: e.Name, Kind: e.Kind, Source: e.Ref, Target: target + ":" + e.Version, Action: catalogCopy, Origin: block.OriginCatalog}
	tags, err := pl.s.env().publishRegistry().Tags(ctx, target)
	switch {
	case err != nil:
		return row, refusal.New(refusal.RegistryUnreadable, target, "listing "+target+": "+err.Error())
	case len(tags) > 0:
		row.Action, row.Reason = catalogKeep, "exists (yours): never overwritten"
	case len(e.References) > 0:
		row.Action, row.Reason = catalogRewrite, "references rewritten to "+registry+": signed by you on publish"
	case e.Kind == catalogpack.KindPackage:
		row.Reason = "package, keeps its signatures"
	default:
		row.Reason = "keeps the publisher signature"
	}
	return row, nil
}

// skipUnpinnable turns into skip every golden path that would be rewritten
// to reference an entry you keep whose repository does not hold the pack's
// revision of it: pinned there, its reference would name a manifest the
// publish never writes.
func (pl catalogPlanner) skipUnpinnable(ctx context.Context, pack catalogpack.Pack, rows []catalogRow) error {
	byName := map[string]int{}
	for i, e := range pack.Entries {
		byName[e.Name] = i
	}
	for i, e := range pack.Entries {
		if rows[i].Action != catalogRewrite {
			continue
		}
		for _, name := range e.References {
			j := byName[name]
			if rows[j].Action != catalogKeep {
				continue
			}
			repo, _, _ := contract.SplitOCIRef(rows[j].Target)
			at := repo + "@" + pack.Entries[j].Digest()
			h, err := pl.s.env().publishRegistry().Head(ctx, at)
			if err != nil {
				return refusal.New(refusal.RegistryUnreadable, repo, "reading "+at+": "+err.Error())
			}
			if h == nil {
				rows[i].Action, rows[i].Reason = catalogSkip, "not copied: it references "+name+", which you keep, and "+repo+" does not hold the catalog's revision "+
					pack.Entries[j].Digest()+"; copy it by hand, pinned to your own "+name
				break
			}
		}
	}
	return nil
}

// targetRepo is where e lands: <registry>/<name>, a package under
// <registry>/crossplane/<name>.
func targetRepo(registry string, e catalogpack.Entry) string {
	return registry + "/" + e.Path()
}

// CatalogPublished is what a catalog publish did with one entry: its
// action, where it landed (target:version@digest; the rewritten golden
// path's new digest) and, for a bundle it wrote, its index note.
type CatalogPublished struct {
	Name   string `json:"name"`
	Action string `json:"action"`
	Target string `json:"target"`
	Index  string `json:"index,omitempty"`
}

// Publish plans p's change again and, when it still has p's intent digest,
// copies every entry it neither keeps nor skips, rewrites and signs the
// golden paths that reference other entries, and indexes every bundle it
// wrote. Without a signer for those golden paths it refuses before anything
// is copied. A catalog lands in many repositories, so it returns no ref:
// the caller's BlockSeen.Catalog has what happened to each entry, also the
// entries written before a failure.
func (pl catalogPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	now, d, err := pl.plan(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if now.IntentDigest != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "--plan", "the catalog plan changed since it was reviewed (now "+now.IntentDigest+"): plan again")
	}
	var signer *signing.Signer
	for _, r := range d.rows {
		if r.Action == catalogRewrite && signer == nil {
			if signer, err = pl.signer(ctx, a); err != nil {
				return block.Ref{}, err
			}
		}
	}
	got := seen(ctx)
	for i, e := range d.pack.Entries {
		done, err := pl.publishEntry(ctx, d, e, d.rows[i].Action, signer)
		if err == nil && d.rows[i].Action == catalogCopy {
			err = pl.recordUnsigned(ctx, d, e, a)
		}
		if err != nil {
			return block.Ref{}, err
		}
		got.Catalog = append(got.Catalog, done)
	}
	return block.Ref{}, nil
}

// recordUnsigned attaches a person's acceptance to the copy of e when e is
// an unsigned package whose digest this run accepts, so later runs read it
// in place of --accept-unsigned. An agent, or a signer that names no
// person, writes a draft, which no later run reads as accepted.
// ponytail: only a copied package is recorded; a kept one needs the flag on every run.
func (pl catalogPlanner) recordUnsigned(ctx context.Context, d catalogDraft, e catalogpack.Entry, a block.Approval) error {
	caller := BlockCallerOf(ctx)
	if e.Kind != catalogpack.KindPackage || !slices.Contains(caller.AcceptUnsigned, e.Digest()) {
		return nil
	}
	c, err := pl.s.declareSigner(ctx, caller.Declare.Signing, a.Agent)
	if err != nil {
		return err
	}
	target := targetRepo(d.registry, e)
	acc := importAcceptance{Source: e.Ref, Catalog: d.pack.Name, Target: target + ":" + e.Version + "@" + e.Digest(), SignedBy: signedByNobody, TrustedBy: trustedByPerson}
	return pl.s.attachAcceptance(ctx, pl.s.env().publishRegistry(), c, a, acc, target, e.Digest())
}

// signer is who signs the rewritten golden paths: the publish's signer,
// refused (BlockSignatureUnverified) when there is none.
func (pl catalogPlanner) signer(ctx context.Context, a block.Approval) (*signing.Signer, error) {
	c, err := pl.s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, a.Agent)
	if err != nil {
		return nil, err
	}
	if c.Source == signerNone {
		return nil, refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was copied: the golden paths this catalog rewrites are signed by you on publish, and "+c.Why).
			WithCLI(signCatalogCLI)
	}
	return &c.Signer, nil
}

// publishEntry carries out one row's action and indexes the bundle it
// wrote; a failed index write never fails it and is said in its note.
func (pl catalogPlanner) publishEntry(ctx context.Context, d catalogDraft, e catalogpack.Entry, action string, signer *signing.Signer) (CatalogPublished, error) {
	target := targetRepo(d.registry, e)
	done := CatalogPublished{Name: e.Name, Action: action, Target: target + ":" + e.Version}
	digest := e.Digest()
	var err error
	switch action {
	case catalogKeep, catalogSkip:
		return done, nil
	case catalogRewrite:
		digest, err = pl.rewriteRefs(ctx, d, e, target, *signer)
	default:
		err = pl.copyEntry(ctx, e, target)
	}
	done.Target += "@" + digest
	if err != nil || e.Kind == catalogpack.KindPackage {
		return done, err
	}
	b, err := pl.s.env().publishRegistry().Pull(ctx, target+"@"+digest)
	if err != nil {
		return done, refusal.New(refusal.RegistryUnreadable, target, "reading "+target+"@"+digest+" back: "+err.Error())
	}
	done.Index = pl.s.keepIndexEntry(ctx, b, target+":"+e.Version, digest, orgindex.Publisher{}, "")
	return done, nil
}

// copyEntry copies e's manifest and blobs by digest to target, copies every
// referrer, naming each with its write-once tag where target's registry
// serves no Referrers API, and only then tags its version: a copy that
// fails half way leaves no tag, so the next plan copies it again rather
// than keeping it as yours.
func (pl catalogPlanner) copyEntry(ctx context.Context, e catalogpack.Entry, target string) error {
	env := pl.s.env()
	reg, ok := env.publishRegistry().(provenanceRegistry)
	if !ok {
		return refusal.New(refusal.RegistryUnreadable, e.Repo(), "this registry client cannot list what is attached to "+e.Ref)
	}
	src, err := env.refusalRepo(e.Repo())
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, e.Repo(), err.Error())
	}
	dst, err := env.refusalRepo(target)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, target, err.Error())
	}
	refs, err := reg.ReferrerDescriptors(ctx, e.Repo(), e.Digest())
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, e.Ref, "listing what is attached to "+e.Ref+": "+err.Error())
	}
	desc, err := src.Resolve(ctx, e.Digest())
	if err == nil {
		err = oras.CopyGraph(ctx, src, dst, desc, oras.DefaultCopyGraphOptions)
	}
	var mode capabilities.ReferrersMode
	if err == nil {
		mode, err = reg.Mode(ctx, target, e.Digest())
	}
	for i := 0; err == nil && i < len(refs); i++ {
		if !isImportType(refs[i].ArtifactType) { // a consumer's import records stay with it
			err = copyReferrer(ctx, src, dst, mode, e.Digest(), refs[i])
		}
	}
	if err == nil {
		err = dst.Tag(ctx, desc, e.Version)
	}
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, target, "copying "+e.Ref+" to "+target+": "+err.Error())
	}
	return nil
}

// copyReferrer copies the referrer r of subject from src to dst, named by
// its write-once tag where dst serves no Referrers API.
func copyReferrer(ctx context.Context, src, dst oras.Target, mode capabilities.ReferrersMode, subject string, r v1.Descriptor) error {
	desc, err := src.Resolve(ctx, r.Digest.String())
	if err == nil {
		err = oras.CopyGraph(ctx, src, dst, desc, oras.DefaultCopyGraphOptions)
	}
	if err == nil && mode == capabilities.ReferrersWriteOnceTags {
		err = dst.Tag(ctx, desc, publish.SigTag(subject, r.Digest.String()))
	}
	return err
}

// rewriteRefs re-packs the golden path e with every reference to another
// entry of the pack pinned to that entry's copy, <registry>/<name>:<version>
// @<digest> (the byte copy keeps the digest the signed pack names), pushes
// it to target by digest, signs it with signer and only then tags its
// version. It returns the new digest.
func (pl catalogPlanner) rewriteRefs(ctx context.Context, d catalogDraft, e catalogpack.Entry, target string, signer signing.Signer) (string, error) {
	reg := pl.s.env().publishRegistry()
	b, err := reg.Pull(ctx, e.Ref)
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, e.Ref, "reading the golden path "+e.Ref+": "+err.Error())
	}
	raw, _ := fs.ReadFile(b.FS, DefaultContractPath) // a pulled bundle holds pacto.yaml
	// The longest reference first: a shorter one it starts with (the same
	// ref without its digest) is never swapped inside it.
	olds := bundleRefs(b.Contract)
	slices.SortStableFunc(olds, func(a, b string) int { return len(b) - len(a) })
	for _, old := range olds {
		if to := packTarget(d, old); to != "" {
			raw = bytes.ReplaceAll(raw, []byte(old), []byte(to))
		}
	}
	// A pulled bundle is in memory, so walking it cannot fail; the swapped
	// references change no field the image's kind is read from.
	files, _ := copyFSWithReplace(b.FS, DefaultContractPath, raw)
	nb := &contract.Bundle{Contract: b.Contract, RawYAML: raw, FS: files}
	digest, err := oci.BundleDigest(nb)
	if err == nil {
		img, _ := oci.BundleImage(nb) // packed once already for its digest
		h, _ := v1.NewHash(digest)
		_, err = reg.Write(ctx, target, pinnedImage{img, h})
	}
	if err == nil {
		err = publish.SignDigest(ctx, reg, signer, target, digest)
	}
	if err == nil {
		err = reg.Tag(ctx, target, digest, e.Version)
	}
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, target, "publishing the rewritten golden path "+target+": "+err.Error())
	}
	return digest, nil
}

// bundleRefs are the OCI references c names: its configuration and policy
// refs and its dependencies'.
func bundleRefs(c *contract.Contract) []string {
	var out []string
	for _, r := range c.ReferenceRefs() {
		out = append(out, r.Ref)
	}
	for _, dep := range c.Dependencies {
		if dep.Ref != "" {
			out = append(out, dep.Ref)
		}
	}
	return out
}

// packTarget is the copy of the pack entry ref names, "" when ref names a
// repository no entry of the pack comes from.
func packTarget(d catalogDraft, ref string) string {
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range d.pack.Entries {
		if e.Repo() == repo {
			return contract.OCIScheme + targetRepo(d.registry, e) + ":" + e.Version + "@" + e.Digest()
		}
	}
	return ""
}

// pinnedImage is a bundle image with the digest computed when it was
// packed: its layer is a stream, so it knows its own digest only once read.
type pinnedImage struct {
	v1.Image
	digest v1.Hash
}

func (p pinnedImage) Digest() (v1.Hash, error) { return p.digest, nil }
