package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"gopkg.in/yaml.v3"
	"oras.land/oras-go/v2"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/digest"
	"github.com/trianalab/pacto/v5/pkg/externalcatalog"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/ocireferrer/capabilities"
	"github.com/trianalab/pacto/v5/pkg/orgindex"
	"github.com/trianalab/pacto/v5/pkg/positioning"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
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
// for the bundles it rewrites.
const signCatalogCLI = "pacto block publish --plan <file> --sign-key <key> (or sign in as a person)"

// catalogPlanner is the catalog start of the offering kind: it copies a
// signed catalog pack's entries into the organization's registry, by digest,
// never over a repository that holds a tag.
type catalogPlanner struct{ s *Service }

// catalogPlanDoc is what a catalog plan declares: the pack, who signed it
// and one row per entry.
type catalogPlanDoc struct {
	Catalog  string `yaml:"catalog"`
	Version  string `yaml:"version"`
	Digest   string `yaml:"digest"`
	SignedBy string `yaml:"signedBy"`
	// Publishers is the blocks.publishers entry an installation adds to
	// accept the copies: the catalog's signer for the interfaces copied
	// byte for byte, and as the attester of the adapters' conformance
	// proofs copied onto them. Pacto writes no installation trust itself.
	Publishers []block.Publisher `yaml:"publishers"`
	Entries    []catalogRow      `yaml:"entries"`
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

// catalogInstallDoc is an install object a person applies: a package's
// Configuration, or the ImageConfig that points the packages' dependencies
// on other packages of the pack at their copies.
type catalogInstallDoc struct {
	APIVersion string            `yaml:"apiVersion"`
	Kind       string            `yaml:"kind"`
	Metadata   map[string]string `yaml:"metadata"`
	Spec       map[string]any    `yaml:"spec"`
}

// catalogDraft is a planned catalog copy: the pack and the target registry
// the rows were decided for.
type catalogDraft struct {
	pack     catalogpack.Pack
	registry string
	signedBy string
	rows     []catalogRow
	// landed is the digest each entry landed at, by path, as the publish
	// writes them: a rewritten entry's differs from the pack's.
	landed map[string]string
}

// Plan reads, verifies and decodes the pack c's catalog start names, and
// decides each entry: kept when its target repository lists its version,
// rewritten when it is a bundle referencing other entries, else
// copied. The declarations are the rows and an install object per package
// copied; the intent digest names them.
func (pl catalogPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, _, err := pl.plan(ctx, c)
	return p, err
}

func (pl catalogPlanner) plan(ctx context.Context, c block.Change) (block.Plan, catalogDraft, error) {
	// A plan writes nothing, so each subject's referrers are listed once: every
	// entry's suite resolves the interfaces and adapters it composes again.
	ctx = withReferrerCache(ctx)
	ref, err := pl.packRef(*c.Start.Catalog)
	if err != nil {
		return block.Plan{}, catalogDraft{}, err
	}
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, BlockCallerOf(ctx).Declare.Registry))
	if registry == "" {
		return block.Plan{}, catalogDraft{}, refusal.New(refusal.NoRegistry, "--registry", "a catalog is copied into your registry: "+refusal.NameRegistry)
	}
	pack, packDigest, signedBy, err := pl.readPack(ctx, ref)
	if err != nil {
		return block.Plan{}, catalogDraft{}, err
	}
	if refused := pl.importEntries(ctx, pack, registry); len(refused) > 0 {
		return block.Plan{Name: pack.Name, Refusals: refused, NeedsPerson: personCodes(refused)}, catalogDraft{}, &refused[0]
	}
	d := catalogDraft{pack: pack, registry: registry, signedBy: signedBy}
	doc := catalogPlanDoc{Catalog: ref.Repo + ":" + ref.Version, Version: pack.Version, Digest: packDigest, SignedBy: signedBy,
		Publishers: catalogPublishers(BlockCallerOf(ctx).RunTrust)}
	var copied []catalogpack.Entry
	for _, e := range pack.Entries {
		row, err := pl.planEntry(ctx, e, registry, pinsCopies(pack, e))
		if err != nil {
			return block.Plan{}, catalogDraft{}, err
		}
		doc.Entries = append(doc.Entries, row)
		if e.Kind == catalogpack.KindPackage && row.Action == catalogCopy {
			copied = append(copied, e)
		}
	}
	refused, notes := pl.legacyInUse(ctx, copied)
	if len(refused) > 0 {
		return block.Plan{Name: pack.Name, Refusals: refused}, catalogDraft{}, &refused[0]
	}
	configs := catalogInstallDocs(pack, registry, copied)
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
	out := block.Plan{Name: pack.Name, Declarations: buf.Bytes(), IntentDigest: digest.Of(buf.Bytes()), Notes: notes}
	for _, w := range pack.Warnings {
		out.Notes = append(out.Notes, block.Note{Path: "start.catalog", Message: "the catalog " + doc.Catalog + " is read as written before the rename: " + w})
	}
	return out, d, nil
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
		if kind, ok := declarationKinds[e.Kind]; ok { // values, no bundle: its signer alone is judged
			if _, _, r := pl.s.importSigner(ctx, ref, kind); r != nil {
				return []refusal.Refusal{*r}
			}
			continue
		}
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
		if _, err := semver.Parse(v, semver.Strict); err != nil {
			return ref, refusal.New(refusal.ArgumentInvalid, "--start", "this build of Pacto ("+cmp.Or(pl.s.Version, "dev")+") has no catalog of its own: name one with --start catalog:<ref>")
		}
		return block.Ref{Repo: defaultCatalogPack, Version: v}, nil
	}
	if ref.Version == "" {
		return ref, refusal.New(refusal.ArgumentInvalid, "--start", "name the catalog by its version tag: catalog:"+ref.Repo+":<version>")
	}
	return ref, nil
}

// missingPack refuses the catalog at, which could not be read. Pacto's own
// catalog says the release of its version publishes it and how to go on
// without it (cold test r12 B6).
func missingPack(at string, err error) *refusal.Refusal {
	r := refusal.New(refusal.RegistryUnreadable, at, "reading the catalog "+at+": "+err.Error())
	if v, ok := strings.CutPrefix(at, defaultCatalogPack+":"); ok {
		r.WithMessage(refusal.Clause(r.Message) + "; the release of Pacto " + v + " publishes it, and this registry does not hold it yet")
		r.CLI = "name a catalog you hold with --catalog <repository>:<version>; to try Pacto with no installation, start on your laptop: " + positioning.StartPage
	}
	return r
}

// readPack resolves ref, verifies the pack's signature before reading a
// byte of it, then decodes it and refuses a version other than ref's tag.
func (pl catalogPlanner) readPack(ctx context.Context, ref block.Ref) (catalogpack.Pack, string, string, error) {
	reg := pl.s.env().publishRegistry()
	at := ref.String()
	head, err := reg.Head(ctx, at)
	if err != nil || head == nil {
		return catalogpack.Pack{}, "", "", missingPack(at, cmp.Or(err, errors.New("not found")))
	}
	verify, signedBy, err := pl.verifier(ctx)
	if err != nil {
		return catalogpack.Pack{}, "", "", err
	}
	if err := verifyDigest(ctx, reg, verify, ref.Repo, head.Digest); err != nil {
		if r, ok := refusal.As(err); ok {
			return catalogpack.Pack{}, "", "", r
		}
		return catalogpack.Pack{}, "", "", refusal.New(refusal.BlockSignatureUnverified, at, "the catalog "+at+" is not copied: no signature by "+signedBy+" verifies").WithCause(err).
			WithCLI("name who signs the catalog: --trust-key <key or trust config>, or --trust-publisher <identity> --trust-issuer <issuer>")
	}
	pack, err := decodePack(ctx, reg, ref.Repo, head)
	if err == nil && pack.Version != ref.Version {
		err = fmt.Errorf("it is version %s, not %s", pack.Version, ref.Version)
	}
	if err != nil {
		return catalogpack.Pack{}, "", "", refusal.New(refusal.ArgumentInvalid, "--start", "The reference "+at+" is no catalog pack to copy").WithCause(err)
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
		return nil, "", refusal.New(refusal.ArgumentInvalid, "--trust-key", "The flags --trust-key and --trust-publisher or --trust-issuer each name who signs the catalog: pass one of them")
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

// catalogPublishers is the blocks.publishers entry of whoever signs the
// catalog (src, else the Pacto release signer): trusted for interfaces and
// to attest adapters. Its publisher is never the adapters' own: the copies
// of adapters are signed by the organization (MQ6).
func catalogPublishers(src RunTrust) []block.Publisher {
	role := block.Publisher{Kinds: []block.Kind{block.KindInterface}, Attests: []block.Kind{block.KindAdapter}}
	if src.Key == "" {
		role.Identity, role.Issuer = cmp.Or(src.Publisher, externalcatalog.DefaultSigner), cmp.Or(src.Issuer, externalcatalog.DefaultIssuer)
		return []block.Publisher{role}
	}
	t, err := DeliveryTrust(src.Key)
	if err != nil || t == nil {
		return nil // verifier refuses an unreadable trust
	}
	var out []block.Publisher
	for _, k := range t.Keys {
		p := role
		p.Key, p.Identity, p.Issuer = k.PublicKey, k.Identity, k.Issuer
		out = append(out, p)
	}
	return out
}

// planEntry decides one entry: kept when its target repository lists the
// entry's version (an unreadable listing is refused, never read as empty),
// so a newer pack lands its new versions beside the ones you hold, rewritten
// when a bundle (an offering, an adapter or a golden path) references other entries, else copied.
func (pl catalogPlanner) planEntry(ctx context.Context, e catalogpack.Entry, registry string, rewrite bool) (catalogRow, error) {
	if catalogpack.Declaration(e.Kind) {
		return pl.planDeclaration(ctx, e, registry)
	}
	target := targetRepo(registry, e)
	row := catalogRow{Name: e.Name, Kind: e.Kind, Source: e.Ref, Target: target + ":" + e.Version, Action: catalogCopy, Origin: block.OriginCatalog}
	tags, err := pl.s.env().publishRegistry().Tags(ctx, target)
	switch {
	case err != nil:
		return row, refusal.New(refusal.RegistryUnreadable, target, "listing "+target+": "+err.Error())
	case slices.Contains(tags, e.Version), len(tags) > 0 && BlockCallerOf(ctx).StarterImport:
		row.Action, row.Reason = catalogKeep, "exists (yours): never overwritten"
	case rewrite:
		row.Action, row.Reason = catalogRewrite, "references rewritten to "+registry+": signed by you on publish"
	case e.Kind == catalogpack.KindPackage:
		row.Reason = "package, keeps its signatures"
	default:
		row.Reason = "keeps the publisher signature"
	}
	return row, nil
}

// declarationStore is where the gate or ladder entry e is published under
// registry: the gate of its name, or the path to production.
func declarationStore(registry string, e catalogpack.Entry) declStore {
	if e.Kind == catalogpack.KindLadder {
		return ladderStore(registry)
	}
	return gateStore(registry, e.Name)
}

// planDeclaration decides a gate or ladder entry. When registry has a gate
// of its name, or a path to production, it is kept (the platform's own
// wins, as an offering's does), unless it is still the one an earlier
// starter import published from this catalog and the pack's values
// changed: a newer catalog then plans its values as the next version, in
// the pending draft a person publishes. Else the starter import publishes
// it as the installation's own, a ladder only when it names the
// environments of the installation's seed ladder (SeedLadder, the chart's
// delivery.environments.ladder), which the promoter follows until a map is
// published. A person's own copy skips it: a gate and the platform map are
// a person's to publish, in a plan of their own. An unreadable declaration
// is refused, never read as none.
func (pl catalogPlanner) planDeclaration(ctx context.Context, e catalogpack.Entry, registry string) (catalogRow, error) {
	st := declarationStore(registry, e)
	what := map[string]string{catalogpack.KindGate: "gate", catalogpack.KindLadder: "path to production"}[e.Kind]
	row := catalogRow{Name: e.Name, Kind: e.Kind, Source: e.Ref, Target: st.repo, Action: catalogCopy, Origin: block.OriginCatalog,
		Reason: "published as your own " + what + ", signed by the installation"}
	values, at, err := pl.s.readDeclaration(ctx, st, "")
	if err != nil {
		return row, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the "+st.what()+" in "+st.repo+": "+err.Error())
	}
	caller := BlockCallerOf(ctx)
	if len(values) > 0 {
		row.Action, row.Reason = catalogKeep, "exists (yours): never overwritten"
		starters, err := pl.s.starterPublished(ctx, registry, e.Name)
		if err != nil || !slices.Contains(starters, at) {
			return row, err
		}
		next, err := pl.declarationValues(ctx, e)
		if err != nil {
			return row, err
		}
		if !reflect.DeepEqual(values, next) {
			row.Action, row.Reason = catalogCopy, "the "+what+" the starter import published, untouched since: this catalog version publishes its new values as the next version"
		}
		return row, nil
	}
	if !caller.StarterImport {
		row.Action, row.Reason = catalogSkip, "not copied: a person publishes the "+what+" in a plan of its own (pacto block plan "+string(declarationKinds[e.Kind])+"/"+e.Name+")"
		return row, nil
	}
	if e.Kind == catalogpack.KindLadder && len(caller.SeedLadder) > 0 {
		next, err := pl.declarationValues(ctx, e)
		if err != nil {
			return row, err
		}
		if envs := mapEnvironments(next); !slices.Equal(envs, caller.SeedLadder) {
			row.Action, row.Reason = catalogSkip, "not copied: it names the environments "+strings.Join(envs, ", ")+" and the installation's seed ladder (delivery.environments.ladder) names "+
				strings.Join(caller.SeedLadder, ", ")+", which the promoter follows until a person publishes a path to production (pacto block plan ladder/"+e.Name+")"
		}
	}
	return row, nil
}

// mapEnvironments are the environment names of a path to production's
// values, in order; none when they do not parse.
func mapEnvironments(values map[string]any) []string {
	m, err := block.ParsePlatformMap(values)
	if err != nil {
		return nil
	}
	var out []string
	for _, env := range m.Environments {
		out = append(out, env.Name)
	}
	return out
}

// starterPublished are the digests of the declarations the newest starter
// import recorded in registry under the entry name: what the installation
// published from the catalog and nobody changed since, when still current.
func (s *Service) starterPublished(ctx context.Context, registry, name string) ([]string, error) {
	repo := oci.InstallationRepository(registry, oci.StarterRepository)
	reg := s.env().publishRegistry()
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, repo, "listing the starter catalog imports in "+repo+": "+err.Error())
	}
	newest := semver.Newest(tags)
	if newest == "" {
		return nil, nil
	}
	head, err := reg.Head(ctx, repo+":"+newest)
	var raw []byte
	if err == nil && head != nil {
		raw, _, err = reg.Layer(ctx, repo, head.Digest)
	}
	var rec starterRecord
	if err == nil {
		err = json.Unmarshal(raw, &rec)
	}
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, repo, "reading the starter catalog import "+repo+":"+newest+": "+err.Error())
	}
	var out []string
	for _, c := range rec.Entries {
		if _, d, ok := strings.Cut(c.Target, "@"); ok && c.Name == name {
			out = append(out, d)
		}
	}
	return out, nil
}

// declarationValues are the values of the gate or ladder entry e, read
// from the pack at its digest: an artifact that is no declaration, or
// values that are no YAML object, are refused.
func (pl catalogPlanner) declarationValues(ctx context.Context, e catalogpack.Entry) (map[string]any, error) {
	reg := pl.s.env().publishRegistry()
	head, err := reg.Head(ctx, e.Ref)
	var raw []byte
	if err == nil && head == nil {
		err = errors.New("not found")
	}
	if err == nil && head.ArtifactType != catalogpack.DeclarationType {
		err = errors.New("its artifact type is " + cmp.Or(head.ArtifactType, "none") + ", not " + catalogpack.DeclarationType)
	}
	if err == nil {
		raw, _, err = reg.Layer(ctx, e.Repo(), e.Digest())
	}
	var values map[string]any
	if err == nil {
		err = yaml.Unmarshal(raw, &values)
	}
	if err != nil {
		return nil, refusal.New(refusal.RegistryUnreadable, e.Ref, "reading the "+e.Kind+" "+e.Ref+": "+err.Error())
	}
	return values, nil
}

// publishDeclaration publishes the values of the gate or ladder entry e,
// read from the pack at its digest, as the next declaration of its store
// under d's registry: the first on a starter import, signed with the
// installation key, or the next of the one an earlier import published.
func (pl catalogPlanner) publishDeclaration(ctx context.Context, d catalogDraft, e catalogpack.Entry, a block.Approval) (CatalogPublished, error) {
	st := declarationStore(d.registry, e)
	done := CatalogPublished{Name: e.Name, Action: catalogCopy, Target: st.repo}
	values, err := pl.declarationValues(ctx, e)
	if err != nil {
		return done, err
	}
	plan := DocumentPlan{}
	if _, plan.Base, err = pl.s.readDeclaration(ctx, st, ""); err != nil {
		return done, refusal.New(refusal.RegistryUnreadable, st.repo, "reading the "+st.what()+" in "+st.repo+": "+err.Error())
	}
	ref, err := pl.s.publishDeclaration(ctx, st, values, plan, a)
	if err == nil {
		done.Target = ref.Repo + ":" + ref.Version + "@" + ref.Digest
	}
	return done, err
}

// skipUnpinnable turns into skip every bundle that would be rewritten
// to reference an entry you keep whose repository does not hold the pack's
// revision of it: pinned there, its reference would name a manifest the
// publish never writes.
func (pl catalogPlanner) skipUnpinnable(ctx context.Context, pack catalogpack.Pack, rows []catalogRow) error {
	byPath := map[string]int{}
	for i, e := range pack.Entries {
		byPath[e.Path()] = i
	}
	for i, e := range pack.Entries {
		if rows[i].Action != catalogRewrite {
			continue
		}
		for _, name := range e.References {
			j := byPath[name]
			if rows[j].Action != catalogKeep || !pinsCopy(e, pack.Entries[j]) {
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

// catalogInstallDocs are the install objects of the packages copied: first an
// ImageConfig per repository prefix the pack's packages come from, which
// rewrites a dependency on a package of the pack (an adapter package on
// its interface package) to its copy under registry, so Crossplane
// resolves it to the Configuration installed here and never installs a
// second one owning the same XRD; then a Configuration per package, every
// interface's package before the adapters' packages that depend on it.
func catalogInstallDocs(pack catalogpack.Pack, registry string, copied []catalogpack.Entry) []catalogInstallDoc {
	if len(copied) == 0 {
		return nil
	}
	var prefixes []string
	interfaces := map[string]bool{}
	for _, e := range pack.Entries {
		interfaces[e.Name] = interfaces[e.Name] || e.Kind == catalogpack.KindInterface
		// ponytail: a pack whose packages do not end in their path gets no rewrite; Crossplane then resolves their dependencies where the pack names them.
		if prefix, ok := strings.CutSuffix(e.Repo(), e.Path()); ok && e.Kind == catalogpack.KindPackage && !slices.Contains(prefixes, prefix) {
			prefixes = append(prefixes, prefix)
		}
	}
	var out []catalogInstallDoc
	for i, prefix := range prefixes {
		name := "pacto-catalog-" + pack.Name
		if i > 0 {
			name += fmt.Sprintf("-%d", i+1)
		}
		out = append(out, catalogInstallDoc{APIVersion: "pkg.crossplane.io/v1beta1", Kind: "ImageConfig", Metadata: map[string]string{"name": name},
			Spec: map[string]any{"matchImages": []map[string]string{{"type": "Prefix", "prefix": prefix}}, "rewriteImage": map[string]string{"prefix": registry + "/"}}})
	}
	slices.SortStableFunc(copied, func(a, b catalogpack.Entry) int {
		return cmp.Compare(rank(!interfaces[a.Name]), rank(!interfaces[b.Name]))
	})
	// An interface's package is installed before the adapters that depend on
	// it, and Crossplane resolves its dependencies (the functions it pins).
	// An adapter's package resolves none: Crossplane would install the
	// interface package it names at the pack's path beside your copy, and
	// the two would contend for the interface's XRD; its functions are the
	// interface package's.
	for _, e := range copied {
		spec := map[string]any{"package": targetRepo(registry, e) + "@" + e.Digest()}
		if !interfaces[e.Name] {
			spec["skipDependencyResolution"] = true
		}
		out = append(out, catalogInstallDoc{APIVersion: "pkg.crossplane.io/v1", Kind: "Configuration", Metadata: map[string]string{"name": e.Name}, Spec: spec})
	}
	return out
}

// legacyInUse is BlockInUse for every package copied whose Configuration,
// applied over the one the caller's cluster runs under the same name,
// drops a Composition a composite resource there still names (D21): an
// interface package keeps its frozen legacy Compositions until each XR
// moved on its next provision Operation. A cluster read that fails leaves
// the use unknown, so it refuses as ClusterUnreachable; with no cluster nothing is read and
// each copied package is a CompositesUnchecked note: its use is unknown,
// never a pass.
func (pl catalogPlanner) legacyInUse(ctx context.Context, copied []catalogpack.Entry) ([]refusal.Refusal, []block.Note) {
	dyn := BlockCallerOf(ctx).Declare.Dynamic
	if dyn == nil {
		var notes []block.Note
		for _, e := range copied {
			notes = append(notes, block.Note{Code: refusal.CompositesUnchecked, Path: e.Path(), Message: "Configuration " + e.Name +
				": whether it drops a Composition still in use is unknown: no cluster to check composites in use", Next: "plan the catalog again from a context that reaches the cluster"})
		}
		return nil, notes
	}
	var out []refusal.Refusal
	for _, e := range copied {
		xrs, err := pl.s.droppedInUse(ctx, dyn, e.Name, e.Ref)
		switch {
		case err != nil:
			// An unread cluster is no use found (cold test r11 M13): say it was not reached and how to plan without it.
			out = append(out, *refusal.New(refusal.ClusterUnreachable, e.Path(), "Configuration "+e.Name+" is not replaced: the cluster of the current kubeconfig context was not read, "+
				"so whether its composite resources still name the Compositions is unknown").WithCause(err).
				WithCLI("fix the kubeconfig context, or pass --no-cluster for a registry no cluster uses yet").WithMCP("pacto_block_plan"))
		case len(xrs) > 0:
			out = append(out, *refusal.New(refusal.BlockInUse, e.Path(), "Configuration "+e.Name+" at "+e.Version+" drops Compositions still in use: "+strings.Join(xrs, "; ")+
				"; move each with its next provision Operation, then plan the catalog again"))
		}
	}
	return out, nil
}

// rank orders false before true.
func rank(b bool) int {
	if b {
		return 1
	}
	return 0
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
// bundles that reference other entries, and indexes every bundle it
// wrote. Without a signer for those bundles it refuses before anything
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
		if (r.Action == catalogRewrite || BlockCallerOf(ctx).StarterImport) && signer == nil {
			if signer, err = pl.signer(ctx, a); err != nil {
				return block.Ref{}, err
			}
		}
	}
	got := seen(ctx)
	d.landed = map[string]string{}
	for _, i := range referencedFirst(d.pack) {
		e := d.pack.Entries[i]
		if catalogpack.Declaration(e.Kind) {
			done := CatalogPublished{Name: e.Name, Action: d.rows[i].Action, Target: d.rows[i].Target}
			if d.rows[i].Action == catalogCopy {
				if done, err = pl.publishDeclaration(ctx, d, e, a); err != nil {
					return block.Ref{}, err
				}
			}
			got.Catalog = append(got.Catalog, done)
			continue
		}
		done, err := pl.publishEntry(ctx, d, e, d.rows[i].Action, signer)
		if err == nil && d.rows[i].Action == catalogCopy {
			err = pl.recordUnsigned(ctx, d, e, a)
		}
		if err != nil {
			return block.Ref{}, err
		}
		_, d.landed[e.Path()], _ = strings.Cut(done.Target, "@")
		if err := pl.recordCopy(ctx, d, e, done, signer); err != nil {
			return block.Ref{}, err
		}
		got.Catalog = append(got.Catalog, done)
	}
	return block.Ref{}, nil
}

// recordCopy attaches, on the installation's starter import, to the bundle
// the publish wrote for e (copied or rewritten, never a package) an import
// record naming the catalog it came from, so the fleet lists the Pacto
// starter catalog as its publisher. Signed by the installation key; shown,
// never used. A person's catalog copy records none: its offerings read as
// whoever signed them.
func (pl catalogPlanner) recordCopy(ctx context.Context, d catalogDraft, e catalogpack.Entry, done CatalogPublished, signer *signing.Signer) error {
	if !BlockCallerOf(ctx).StarterImport || e.Kind == catalogpack.KindPackage || (done.Action != catalogCopy && done.Action != catalogRewrite) {
		return nil
	}
	target, digest, _ := strings.Cut(done.Target, "@")
	repo, _, _ := contract.SplitOCIRef(target)
	acc := importAcceptance{Source: e.Ref, Catalog: d.pack.Name, Target: done.Target, SignedBy: d.signedBy, TrustedBy: trustedByRun,
		State: importCopied, AcceptedAt: pl.s.env().now().UTC().Format("2006-01-02T15:04:05.000000000Z")}
	body, _ := json.Marshal(acc) // plain data
	_, err := attachSigned(ctx, pl.s.env().publishRegistry(), signer, blockAcceptanceType, body, repo, digest)
	return err
}

// referencedFirst is the indexes of pack's entries in pack order, but each
// entry after every entry it references: a rewritten entry lands at a new
// digest, which what references it pins.
func referencedFirst(pack catalogpack.Pack) []int {
	byPath, done := map[string]int{}, map[string]bool{}
	for i, e := range pack.Entries {
		byPath[e.Path()] = i
	}
	var out []int
	var visit func(i int)
	visit = func(i int) {
		e := pack.Entries[i]
		if done[e.Path()] {
			return
		}
		done[e.Path()] = true // Validate refuses no cycle; marking first ends one
		for _, r := range e.References {
			visit(byPath[r])
		}
		out = append(out, i)
	}
	for i := range pack.Entries {
		visit(i)
	}
	return out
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

// signer is who signs the rewritten bundles: the publish's signer,
// refused (BlockSignatureUnverified) when there is none.
func (pl catalogPlanner) signer(ctx context.Context, a block.Approval) (*signing.Signer, error) {
	c, err := pl.s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, a.Agent)
	if err != nil {
		return nil, err
	}
	if c.Source == signerNone {
		return nil, refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was copied: the bundles this catalog rewrites (offerings, adapters and golden paths) are signed by you on publish, and "+c.Why).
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
		return done, readFailed(ctx, target, target+"@"+digest+" (read back)", err)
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

// rewriteRefs re-packs the bundle e (an offering, an adapter or a golden
// path) with every reference to another entry of the pack, in its
// pacto.yaml and its producers file, pinned to that entry's copy,
// <registry>/<name>:<version>@<digest> (the byte copy keeps the digest the
// signed pack names), pushes it to target by digest, signs it with signer,
// attaches to it the conformance proofs of e (an adapter's: they name its
// canonical digest, which the rewrite keeps) and only then tags its
// version. It returns the new digest.
func (pl catalogPlanner) rewriteRefs(ctx context.Context, d catalogDraft, e catalogpack.Entry, target string, signer signing.Signer) (string, error) {
	reg := pl.s.env().publishRegistry()
	b, err := reg.Pull(ctx, e.Ref)
	if err != nil {
		return "", readFailed(ctx, e.Ref, e.Ref, err)
	}
	producers, _ := fs.ReadFile(b.FS, producer.OfferingFile)
	to := map[string]string{}
	for _, old := range catalogpack.BundleRefs(b.Contract, producers) {
		if t := packTarget(d, e, old); t != "" {
			to[old] = t
		}
	}
	nb, err := oci.RewriteBundleRefs(b, to)
	if err != nil {
		return "", refusal.New(refusal.ArgumentInvalid, e.Ref, "rewriting the references of "+e.Ref).WithCause(err)
	}
	files := adapterkit.FilesOf(nb.FS) // pacto.yaml and producers.yaml as rewritten
	var after func(string) error
	if e.Kind == catalogpack.KindAdapter {
		after = func(digest string) error {
			return publish.CopyConformance(ctx, reg, e.Repo(), e.Digest(), target, digest)
		}
	}
	return pushSignedBundle(ctx, reg, target, e.Version, files, signer, after)
}

// packTarget is the copy of the pack entry ref names, at the digest it
// landed at (the pack's until it lands), "" when ref names a repository no
// entry of the pack comes from, or an interface a golden path from
// references (pinsCopy).
func packTarget(d catalogDraft, from catalogpack.Entry, ref string) string {
	repo, _, _ := contract.SplitOCIRef(contract.TrimOCIScheme(ref))
	for _, e := range d.pack.Entries {
		if e.Repo() == repo && pinsCopy(from, e) {
			return contract.OCIScheme + targetRepo(d.registry, e) + ":" + e.Version + "@" + cmp.Or(d.landed[e.Path()], e.Digest())
		}
	}
	return ""
}

// pinsCopy says from's reference to the entry to is rewritten to to's
// copy: always, but a golden path's reference to an interface, which
// stays the canonical interface a consumer references (MQ1) and the
// platform map resolves to the offering of each environment.
func pinsCopy(from, to catalogpack.Entry) bool {
	return from.Kind != catalogpack.KindGoldenPath || to.Kind != catalogpack.KindInterface
}

// pinsCopies says e references an entry of pack it pins to its copy.
func pinsCopies(pack catalogpack.Pack, e catalogpack.Entry) bool {
	for _, to := range pack.Entries {
		if slices.Contains(e.References, to.Path()) && pinsCopy(e, to) {
			return true
		}
	}
	return false
}

// pinnedImage is a bundle image with the digest computed when it was
// packed: its layer is a stream, so it knows its own digest only once read.
type pinnedImage struct {
	v1.Image
	digest v1.Hash
}

func (p pinnedImage) Digest() (v1.Hash, error) { return p.digest, nil }
