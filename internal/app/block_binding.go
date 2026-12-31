package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	psemver "github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
)

// implementsPath is the edit path that names the interface an offering
// implements (pacto block plan --implements).
const implementsPath = "implements"

// bindingPlanner plans an offering binding: the edit paths of the offering
// row (block.OfferingEditPaths) set on its producers.yaml, the newest
// published version's or, with implements on an offering not published
// yet, a new implementing offering's whose core is a byte copy of the
// interface's (D13). The kernel then judges the binding as it judges any
// offering it drafts: an adapter per class in every environment, each
// pinned, conformant and proven (D9, D14).
type bindingPlanner struct{ s *Service }

// bindingDraft is a planned binding: the offering's repository, its next
// version, every file of the bundle and the version it edits ("" for new).
type bindingDraft struct {
	repo, version, from string
	files               map[string][]byte
	old                 []byte       // the producers file of from, nil for new
	oldContract         []byte       // the contract file of from, nil for new
	dropped             []block.Note // the values the edit's adapter switch removes
	declares            bool         // a person's declaration: from is the newest accepted version
	base                editBase     // the version from, as editBase read it
	named               []string     // adapters the base carries unvouched, proven by self-attestation alone, the person acknowledges
}

// Plan drafts the binding c's edit sets, with the consumers it reaches.
func (pl bindingPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	d, err := pl.draft(ctx, c, plannedDeclarer(ctx))
	if err != nil {
		return block.Plan{}, err
	}
	if d.unchanged() {
		return block.Plan{}, refusal.New(refusal.NothingToChange, "edit", d.repo+" "+d.from+" already binds what the edit sets: nothing to publish, and the version stays "+d.from)
	}
	p := block.Plan{Name: c.Name, Declarations: d.files[DefaultContractPath], Files: d.files, IntentDigest: filesDigest(d.files)}
	if p.NeedsPerson = pl.person(ctx, c, d); len(p.NeedsPerson) > 0 { // where and why (unified audit U49)
		p.Notes = append(p.Notes, block.Note{Code: refusal.BindingNeedsPerson, Path: producer.OfferingFile,
			Message: bindingPersonWhy(d) + ": " + block.PersonPublishes})
	}
	p.Notes = append(p.Notes, d.dropped...)
	p.Notes = append(p.Notes, baseNotes(d.from, "", d.base.unconfirmed)...)
	if d.declares {
		p.Notes = append(p.Notes, declarationNote(d))
	}
	if len(d.named) > 0 {
		// adapter-waiver-laundered-by-trivial-person-edit: the person vouches
		// for each adapter the base carries unvouched whose proof is its
		// own publisher's attestation alone.
		p.NeedsPerson = append(p.NeedsPerson, refusal.BindingNeedsPerson)
		p.Notes = append(p.Notes, block.Note{Code: refusal.BindingNeedsPerson, Path: producer.OfferingFile,
			Message: d.from + " is not a person's declaration that vouches for " + strings.Join(d.named, ", ") +
				", whose conformance rests on their own publisher's attestation alone: your declaration vouches for each of them, so the provision gate accepts that attestation"})
	}
	pl.impact(ctx, c, d, &p)
	return p, nil
}

// plannedDeclarer is the person whose declaration the binding a caller of
// ctx plans is published as, as plannedSigner names them before any login
// (their issuer, plannedAsker for the subject); nil when the signer
// declareSigner would pick may not declare.
func plannedDeclarer(ctx context.Context) *signerChoice {
	bc := BlockCallerOf(ctx)
	o := bc.Declare.Signing
	if o.Login == nil {
		o.Login = bc.Declare.Login
	}
	c, err := plannedSigner(ctx, o, bc.Declare.Agent)
	if err != nil || !c.MayDeclare {
		return nil
	}
	c.Identity.Subject = plannedAsker
	return &c
}

// plannedAsker stands for the person in a planned declaration until they
// log in: the plan shows it, its intent digest covers it, and the publish
// writes the login's subject in its place once the digest holds.
const plannedAsker = "you, once you log in"

// declarationNote says what the declaration a person's binding version
// writes stands on: the version it edits, the newest the installation
// accepts. Its record, with every range it accepts, is in the plan's files
// and its intent digest.
func declarationNote(d bindingDraft) block.Note {
	msg := "you declare this version as yours, so the installation signer policy accepts it; its record is " + contract.InferredRecordFile + " in this plan"
	if d.from != "" {
		msg += "; it edits " + d.from + ", the newest version the installation accepts"
	}
	return block.Note{Path: contract.InferredRecordFile, Message: msg}
}

// bindingPersonWhy says what of d a person decides: where it binds
// otherwise than the version it edits (block.BindingScopeChanges), or the
// adapter target it adds.
func bindingPersonWhy(d bindingDraft) string {
	was, _ := producer.ParseBinding(d.old)                          //nolint:errcheck // an unread old binding binds nothing
	now, _ := producer.ParseBinding(d.files[producer.OfferingFile]) //nolint:errcheck // person parsed it
	if changed := block.BindingScopeChanges(was, now, nil); d.old != nil && len(changed) > 0 {
		return "the binding changes " + strings.Join(bindingScopeWords(changed, was, now), ", ")
	}
	return "the binding adds an adapter target the offering never wrote"
}

// bindingScopeWords says each scope BindingScopeChanges names in words:
// the default, an environment by name, or the cloud accounts with their
// before and after (unified audit R7-33: an allowedAccounts change never
// reads as a change of the default).
func bindingScopeWords(changed []string, was, now producer.Binding) []string {
	out := make([]string, len(changed))
	for i, c := range changed {
		switch c {
		case "default":
			out[i] = "what the default binds (every environment that overrides nothing)"
		case "allowedAccounts":
			out[i] = "the cloud accounts its claims may reach (allowedAccounts " + cmp.Or(strings.Join(was.AllowedAccounts, ", "), "any") + " -> " + cmp.Or(strings.Join(now.AllowedAccounts, ", "), "any") + ")"
		default:
			out[i] = "what environment " + c + " binds"
		}
	}
	return out
}

// Publish writes the binding p planned, signed by the caller, when it still
// has p's intent digest; a version the repository already holds is
// VersionConflict.
func (pl bindingPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	// A person's version declares the binding as theirs, so the
	// installation signer policy, not a publisher rule, accepts it. Its
	// base and its record are what the plan showed: the digest covers both.
	var planned *signerChoice
	if !a.Agent {
		planned = plannedDeclarer(ctx)
	}
	d, err := pl.draft(ctx, p.Change, planned)
	if err != nil {
		return block.Ref{}, err
	}
	if filesDigest(d.files) != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "--plan", "the binding plan changed since it was reviewed: plan again")
	}
	caller := BlockCallerOf(ctx)
	sc, err := pl.s.declareSigner(ctx, caller.Declare.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	if sc.Source == signerNone {
		return block.Ref{}, refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published: an offering binding is signed by you, and "+sc.Why).WithCLI(signCatalogCLI)
	}
	// The planned declaration names who logged in, or, for a login the
	// signer policy does not cover, is dropped from the draft it writes
	// (pushVersionOrDraft, ownDeclaration).
	reg := pl.s.store(caller.Declare)
	switch head, err := reg.Head(ctx, d.repo+":"+d.version); {
	case err != nil:
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, d.repo, "reading "+d.repo+":"+d.version+": "+err.Error())
	case head != nil:
		return block.Ref{}, refusal.New(refusal.VersionConflict, "version", d.repo+" already holds version "+d.version+": set the next version")
	}
	return pushVersionOrDraft(ctx, reg, d.repo, d.version, d.files, sc, a)
}

// draft is the offering c names with c's edit applied to its producers
// file and its version raised: c's version, else the next patch. A draft
// a person declares (declarer, as plannedDeclarer names them) starts from
// the newest version the installation accepts and carries the declaration
// it will publish, which names the person once they log in: the record is
// part of what the plan shows and its intent digest covers.
func (pl bindingPlanner) draft(ctx context.Context, c block.Change, declarer *signerChoice) (bindingDraft, error) {
	caller := BlockCallerOf(ctx)
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, caller.Declare.Registry))
	if registry == "" {
		return bindingDraft{}, refusal.New(refusal.NoRegistry, "--registry", "an offering binding is published to your registry: "+refusal.NameRegistry)
	}
	d := bindingDraft{repo: path.Join(registry, c.Name), declares: declarer != nil}
	if err := pl.current(ctx, c, &d); err != nil {
		return d, err
	}
	if ref, ok := c.Edit.Set[implementsPath]; ok {
		if err := pl.implement(ctx, c, &d, fmt.Sprint(ref)); err != nil {
			return d, err
		}
	}
	d.version = cmp.Or(c.Version, nextPatch(d.from), "1.0.0")
	raw, err := producer.SetYAML(d.files[DefaultContractPath], []string{"service", "version"}, d.version)
	if err == nil {
		d.files[DefaultContractPath] = raw
		d.files[producer.OfferingFile], err = producer.EditBinding(d.files[producer.OfferingFile], c.Edit.Set)
	}
	if err == nil {
		pl.dropUndeclared(ctx, &d, c.Edit.Set)
	}
	if err != nil {
		return d, refusal.New(refusal.ContractInvalid, producer.OfferingFile, err.Error())
	}
	if err := validBinding(d.files); err != nil {
		return d, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	if declarer == nil {
		return d, nil
	}
	vouched, named := vouches(d.old, d.files[producer.OfferingFile], d.base, func(ref string) bool { return pl.s.selfAttestedOnly(ctx, ref) })
	d.named = named
	return d, pl.s.declareBinding(d.files, *declarer, vouched)
}

// vouches is what a person's declaration of the binding now, edited from
// the binding was of base, vouches for (repository@digest, sorted): each
// adapter now adds or changes, each one a person-declared base vouched
// for, and each other one base carries whose proof rests on its own
// publisher's attestation alone (selfAttested), which named lists for the
// plan to put before the person. An adapter pinned to no digest is
// vouched for by nobody.
func vouches(was, now []byte, base editBase, selfAttested func(ref string) bool) (vouched, named []string) {
	before := adapterSet(was)
	for _, a := range slices.Sorted(maps.Keys(adapterSet(now))) {
		switch {
		case !before[a], base.how == fleet.AcceptanceDeclaration && slices.Contains(base.vouched, a):
			vouched = append(vouched, a)
		case selfAttested(a):
			vouched, named = append(vouched, a), append(named, a)
		}
	}
	return vouched, named
}

// adapterSet is every adapter raw, a producers file, binds, as
// repository@digest; an unreadable file or an unpinned adapter adds none.
func adapterSet(raw []byte) map[string]bool {
	b, _ := producer.ParseBinding(raw) //nolint:errcheck // an unread binding binds nothing
	out := map[string]bool{}
	for _, ref := range b.AdapterRefs() {
		if repo, _, digest := contract.SplitOCIRef(contract.TrimOCIScheme(ref)); digest != "" {
			out[repo+"@"+digest] = true
		}
	}
	return out
}

// selfAttestedOnly reports whether the conformance of the adapter ref
// rests on its own publisher's attestation alone: every proof a trusted
// attester signed is the publisher's. Proofs that do not read count as
// such: fail closed, the person is told.
func (s *Service) selfAttestedOnly(ctx context.Context, ref string) bool {
	p := s.adapterProofs(ctx, ref)
	return p.Err != "" || attestedByPublisherOnly(p)
}

// attestedByPublisherOnly reports whether p, proofs that read, hold at
// least one trusted proof and every one is p's own publisher's.
func attestedByPublisherOnly(p adapterkit.Proofs) bool {
	attested := false
	for _, sp := range p.Proofs {
		if !sp.Attests || sp.Signer == "" {
			continue
		}
		if sp.Signer != p.Publisher || p.Publisher == "" {
			return false
		}
		attested = true
	}
	return attested
}

// dropUndeclared applies block.DropUndeclared to d, each adapter read
// from the registry by digest.
func (pl bindingPlanner) dropUndeclared(ctx context.Context, d *bindingDraft, set map[string]any) {
	store := pl.s.store(BlockCallerOf(ctx).Declare)
	d.files[producer.OfferingFile], d.dropped = block.DropUndeclared(d.files[producer.OfferingFile], set, func(r block.Ref) *contract.Bundle {
		b, _ := store.Pull(ctx, r.Repo+"@"+r.Digest) // an adapter that does not read drops nothing where it is bound
		return b
	})
}

// validBinding refuses a drafted offering whose contract does not
// validate: published, it would read invalid and drop out of every
// offering list.
func validBinding(files map[string][]byte) error {
	raw := files[DefaultContractPath]
	c, err := contract.Parse(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	return validDeclaration(&contract.Bundle{Contract: c, RawYAML: raw, FS: mapFS(files)})
}

// current reads into d the version of the offering the edit starts from
// (editBase): the newest the installation accepts, refused for a person's
// declaration when none is and else the newest published; none, with
// implements set, starts a new offering.
func (pl bindingPlanner) current(ctx context.Context, c block.Change, d *bindingDraft) error {
	reg := pl.s.store(BlockCallerOf(ctx).Declare)
	base, err := pl.s.editBase(ctx, reg, d.repo, d.declares)
	var r *refusal.Refusal
	switch {
	case err == nil:
		d.from, d.files, d.base = base.tag, base.files, base
		d.old, d.oldContract = d.files[producer.OfferingFile], d.files[DefaultContractPath]
	case !errors.As(err, &r) || r.Code != refusal.NotPublished:
		return err // none accepted, or the registry unread (editBase's refusal)
	case c.Edit.Set[implementsPath] == nil:
		return refusal.New(refusal.ArgumentInvalid, "--implements", d.repo+" holds no offering to bind: name the interface a new one implements with --implements <ref>")
	default:
		d.files = map[string][]byte{}
	}
	return nil
}

// editBase is the version an edit starts from, as editBase reads it: its
// tag, digest and bundle, every file of the bundle with the record's
// declaration and cluster facts dropped (contract.InferredRecord.WithoutDeclaration),
// and how the installation accepts it and, accepted as a person's
// declaration, the adapters it vouched for.
type editBase struct {
	tag     string
	digest  string
	bundle  *contract.Bundle
	files   map[string][]byte
	how     string
	vouched []string
	// unaccepted says why none of the repository's versions is accepted,
	// when the base is the newest published instead: a plan names it.
	unaccepted string
	// unconfirmed says why the base could not be confirmed the newest
	// version accepted (notRolledBack): a plan names it (baseNotes).
	unconfirmed []string
}

// notRolledBack refuses base when it is older than a version of repo known
// accepted: the newest the installation's signed target snapshots carry
// (snapshotMark), the newest an earlier edit's base on this machine read
// accepted (versionMarks), or one the caller's fleet view knows accepted
// (newerAccepted). The registry's tags are anyone's with push or tag
// delete, so a base below any of them would roll back what that version
// changed; the snapshot's mark, signed by the operator, holds on a fresh
// machine too. A snapshot the installation expects that cannot be read,
// or a fleet view that cannot be read, is a refusal: whether a newer
// version was accepted is unknown (R7-2). With no snapshot configured
// (offline or solo use) the local mark is the floor, and a view read in
// part (a registry with no organization index) counts what it read but
// never proves no newer version exists: both say so in the base's
// unconfirmed, which the plan names.
func (s *Service) notRolledBack(ctx context.Context, repo string, base *editBase) error {
	restore := func(newest, from string) error {
		return refusal.New(refusal.VersionConflict, "version", from+" version "+newest+" of "+repo+" accepted, newer than "+base.tag+
			", the newest version the registry lists as accepted: a newer tag was deleted, overwritten or hidden, so an edit from "+base.tag+
			" would roll back what it changed. Restore the tag of "+newest+" and plan again")
	}
	mark, configured, why := s.snapshotMark(ctx, repo)
	switch {
	case why != "":
		return refusal.New(refusal.RegistryUnreadable, repo, "the target snapshot that keeps the newest version of "+repo+" the installation accepted could not be read ("+
			why+"), so whether a version newer than "+base.tag+" was accepted is unknown. Plan again once it reads")
	case mark != "" && psemver.Compare(base.tag, mark) < 0:
		return restore(mark, "the installation's signed target snapshot holds")
	case !configured:
		base.unconfirmed = append(base.unconfirmed, "no target snapshot is configured, so only this machine's mark keeps it from rolling back")
	}
	if mark != "" {
		s.acceptedMarks.raise(s.acceptedMarksFile(), repo, mark) // a snapshot's mark survives offline use
	}
	if base.how != "" {
		if local := s.acceptedMarks.raise(s.acceptedMarksFile(), repo, base.tag); local != "" {
			return restore(local, "an earlier edit read")
		}
	}
	snap, err := s.useView(ctx, repo)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, repo, "the fleet view that keeps the versions of "+repo+" known accepted could not be read ("+
			refusal.Cause(ctx, err)+"), so whether a version newer than "+base.tag+" was accepted is unknown. Plan again once it reads")
	}
	if newer := newerAccepted(snap, repo, base.tag); len(newer) > 0 {
		return restore(strings.Join(newer, ", "), "the fleet knows")
	}
	if gap := fleet.ReadGap(snap); gap != "" {
		base.unconfirmed = append(base.unconfirmed, "the fleet was read in part ("+gap+")")
	}
	return nil
}

// editBase is the one base of every edit of a published version, of any
// kind and by anyone (an offering's binding, a revision, a lifecycle or a
// canonical edit): the newest version of repo the installation accepts
// for its kind (newestAccepted), never a newer tag nobody accepted, which a
// registry writer may have pushed. A base's declaration and the cluster
// facts only a declaration vouches for never reach a new version: its own
// declaration is written fresh at plan time, inside the intent digest, and
// only over an accepted base (how set). When none of repo's versions is
// accepted, a binding, whose version always declares (strict), is refused;
// any other edit starts from the newest published and declares nothing, so
// it is accepted no more than its base. A base older than a version the
// caller's fleet view knows accepted is refused (newerAccepted).
func (s *Service) editBase(ctx context.Context, reg publish.Registry, repo string, strict bool) (editBase, error) {
	var out editBase
	var err error
	out.tag, out.digest, out.bundle, out.how, err = s.newestAccepted(ctx, reg, repo)
	if r, ok := refusal.As(err); ok && r.Code == refusal.OfferingNotAccepted && !strict {
		// None of repo's versions is accepted under any kind's rule: the
		// edit starts from the newest published, declares nothing, and the
		// plan says its base is accepted by no rule (Unaccepted).
		out.unaccepted = r.Message
		out.tag, out.digest, out.bundle, err = newestPublished(ctx, reg, repo, AcceptOptions{})
	}
	if _, ok := refusal.As(err); err != nil && !ok {
		err = refusal.New(refusal.RegistryUnreadable, repo, err.Error())
	}
	if err != nil {
		return out, err
	}
	if strict && out.bundle.Contract.Service.Offering == "" {
		// The kind is the accepted versions': a binding binds an offering.
		return out, refusal.New(refusal.OfferingNotAccepted, "name", "a binding starts from the newest accepted version of "+repo+", and "+out.tag+
			", the newest accepted, is no offering: none of its accepted versions is one")
	}
	if err := s.notRolledBack(ctx, repo, &out); err != nil {
		return out, err
	}
	out.files = baseFiles(out.bundle)
	if rec, _ := contract.ReadInferredRecord(out.bundle.FS); out.how == fleet.AcceptanceDeclaration && rec != nil {
		out.vouched = rec.Declaration.Adapters // accepted as a declaration: it carries one
	}
	return out, nil
}

// baseFiles is every file of b, the version an edit starts from, its
// record without a declaration or the cluster facts only a declaration
// vouches for: an unreadable record is kept for the edit's own checks to
// refuse.
func baseFiles(b *contract.Bundle) map[string][]byte {
	files := adapterkit.FilesOf(b.FS)
	if rec, err := contract.ReadInferredRecord(b.FS); err == nil && rec != nil && rec.Declaration != nil {
		files[contract.InferredRecordFile] = rec.WithoutDeclaration().Marshal()
	}
	return files
}

// newestAccepted is the newest final version of repo the installation
// accepts for its kind (acceptedAt), with its digest, its bundle and how it
// is accepted. A version that is not accepted, or whose acceptance is
// unknown, is passed over: an edit never launders a version nobody
// accepted. So is a tag whose bundle is another version (an alias a writer
// moved): the base is what its tag says, so each digest is a candidate
// under one tag at most. Every final version is paged through, so
// unaccepted tags pushed above the newest accepted one never hide it. The
// kind is the repository's, never the candidate's: a repository any of
// whose versions is an offering takes only an offering as the base, so a
// version that drops service.offering (accepted on its signer alone) never
// stands in for the accepted offering below it. None accepted is
// OfferingNotAccepted, saying why the newest is not.
func (s *Service) newestAccepted(ctx context.Context, reg publish.Registry, repo string) (string, string, *contract.Bundle, string, error) {
	accepted := s.acceptedAt(ctx, reg, repo)
	hows := map[string]string{}
	offerings := false
	keep := func(tag, digest string, b *contract.Bundle) string {
		switch {
		case b.Contract.Service.Version != tag:
			return "holds version " + b.Contract.Service.Version + ", not the " + tag + " its tag says"
		case offerings && b.Contract.Service.Offering == "":
			return "is no offering, and " + repo + " holds offerings: a version that drops service.offering is never an offering's base"
		}
		how, why := accepted(digest, b)
		hows[tag] = how
		return why
	}
	tag, digest, b, passed, err := newestFinal(ctx, reg, repo, AcceptOptions{}, keep)
	if err == nil && tag != "" && b.Contract.Service.Offering == "" {
		// ponytail: pulls every final version of a repository whose base is
		// no offering; a kind index (the manifest's io.pacto.kind) would
		// read heads alone.
		// The kind is decided by accepted versions alone: an offering tag
		// nobody accepted, which a registry writer may push, never flips a
		// service's repository to an offering's (R7-editbase-kind-flip-to-planted).
		anyOffering := func(_, digest string, o *contract.Bundle) string {
			if o.Contract.Service.Offering == "" {
				return "is no offering"
			}
			_, why := accepted(digest, o)
			return why
		}
		var t string
		if t, _, _, _, err = newestFinal(ctx, reg, repo, AcceptOptions{}, anyOffering); err == nil && t != "" {
			offerings = true
			tag, digest, b, passed, err = newestFinal(ctx, reg, repo, AcceptOptions{}, keep)
		}
	}
	switch {
	case err != nil:
		return "", "", nil, "", err
	case tag == "":
		return "", "", nil, "", refusal.New(refusal.OfferingNotAccepted, "name", "an edit starts from the newest version of "+repo+
			" the installation accepts, and none of its versions is: "+passed)
	}
	return tag, digest, b, hows[tag], nil
}

// acceptedAt judges a bundle of repo by digest as the installation accepts
// its kind, on its signature checked under the installation's trust
// (BlockCaller.Accept.Trust): an offering by fleet.OfferingAcceptance, the
// one rule the provision gate and the consumable list judge with, on that
// signature and its own record, for repo and its owner team; any other
// bundle (a service, an adapter, an interface, a golden path) when a
// publisher source the installation trusts verified its signer. How it is
// accepted, else why it is not.
func (s *Service) acceptedAt(ctx context.Context, reg publish.Registry, repo string) func(digest string, b *contract.Bundle) (how, why string) {
	bc := BlockCallerOf(ctx)
	prov := acceptProvenanceOver(reg, bc.Accept.Trust)
	if prov == nil {
		return func(string, *contract.Bundle) (string, string) {
			return "", "cannot be checked: the registry lists no signatures"
		}
	}
	// The trust is the installation's alone: a root the caller passes
	// (--trusted-root) never judges whether someone else's version is
	// accepted.
	prov.TrustedRootJSON = installationRoot(ctx, bc.Accept.Trust)
	prov.withOwnerPolicy(s.fleetOwnerPolicy(""))
	return func(digest string, b *contract.Bundle) (string, string) {
		bp := prov.Check(ctx, "oci", contract.OCIScheme+repo+"@"+digest, b.Contract)
		if b.Contract.Service.Offering == "" {
			return scopedPublisher(bp, prov.DeclarationSigners(ctx, repo), repo)
		}
		rec, _ := contract.ReadInferredRecord(b.FS) // an unreadable record declares nothing a person accepted
		how, _, _, why, _ := fleet.OfferingAcceptance(bp, rec, prov.DeclarationSigners(ctx, repo),
			fleet.DeclarationScope{Repository: contract.OCIRepository(repo), Service: b.Contract.Service.Name})
		if how != "" {
			return how, ""
		}
		return "", "is not accepted: " + why
	}
}

// scopedPublisher is how a bundle of repo that is no offering is accepted
// as an edit's base, on its signature check bp, else why it is not: a
// publisher rule, policy or release signer verified it (a Stage's pin
// covers the services it delivers, never the base a person's edit signs
// over), and when the owner policy gives repo to a team, its CI
// certificate is that team's (policy.CIPublishes): an unscoped CI
// signature never stands in for the team's own.
func scopedPublisher(bp *fleet.BundleProvenance, policy *fleet.DeclarationSignerPolicy, repo string) (string, string) {
	switch {
	case bp == nil || bp.Signature.Status != fleet.SignatureVerified:
		return "", "is not accepted: no publisher rule, policy or release signer the installation trusts verified its signer"
	case bp.Signature.Source == delivery.PublisherSourcePin:
		return "", "is not accepted: only a Stage's pin covers its signer, and a pin never accepts the base a person's edit signs over"
	}
	if policy.Owner(repo) != "" {
		if why, _ := policy.CIPublishes(bp.Signature, repo); why != "" {
			return "", "is not accepted: " + why
		}
	}
	return fleet.AcceptancePublisher, ""
}

// installationRoot is the Sigstore trusted root the installation signer
// policy's first signer entry carries, read from cluster-held trust; ""
// (public-good Sigstore) when none carries one or the trust cannot be read.
// ponytail: one root per check; a publisher under another private root
// reads unaccepted (refused, never accepted) until the checker takes a root
// per signer.
func installationRoot(ctx context.Context, trust func(context.Context) (Installation, error)) string {
	if trust == nil {
		return ""
	}
	in, err := trust(ctx)
	if err != nil {
		return ""
	}
	for _, sg := range in.Signers {
		if sg.TrustedRoot != "" {
			return sg.TrustedRoot
		}
	}
	return ""
}

// unchanged says the draft edits a published offering and sets nothing it
// does not already hold: its producers file and its contract, version
// aside, are the published version's (cold test 16 C17). A no-op is
// never a new version.
func (d bindingDraft) unchanged() bool {
	if d.old == nil || !sameYAML(d.files[producer.OfferingFile], d.old) {
		return false
	}
	at, err := producer.SetYAML(d.files[DefaultContractPath], []string{"service", "version"}, d.from)
	return err == nil && sameYAML(at, d.oldContract)
}

// sameYAML says a and b hold the same document, however each is written.
func sameYAML(a, b []byte) bool {
	var x, y any
	return yaml.Unmarshal(a, &x) == nil && yaml.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// nextPatch is the patch after version, "" for none.
func nextPatch(version string) string {
	v, err := semver.NewVersion(version)
	if err != nil {
		return ""
	}
	return v.IncPatch().String()
}

// implement points d at the interface ref names: its contract implements
// it, and its core is a byte copy of the interface's at that digest
// (D13). A new offering gets a contract of its own, named and owned as c
// says: its first version names its owner (block.OwnerRequiredFirst). An empty
// or unpinned ref is refused: the copy must name what it copies.
func (pl bindingPlanner) implement(ctx context.Context, c block.Change, d *bindingDraft, ref string) error {
	if strings.TrimSpace(ref) == "" {
		// what the dashboard sends when it read no published version of the interface
		return refusal.New(refusal.ParameterRequired, implementsPath, "The offering implements no interface: import the interface from a reference, or pick another interface.")
	}
	if strings.ContainsAny(ref, ", ") {
		// an offering of several interfaces is composition, which is not in
		// this release: the services compose them instead, never a pinning
		// error (unified audit R12-34)
		return refusal.New(refusal.ArgumentInvalid, implementsPath, ref+" names several interfaces: an offering of offerings is not in this release; an offering implements one interface, and a service composes several offerings, "+block.ComposeCaveat).
			WithCLI(block.ComposeCLI).WithMCP(block.ComposeMCP)
	}
	r := block.ParseRef(ref)
	if r.Digest == "" {
		return refusal.New(refusal.OfferingRefNotPinned, implementsPath, ref+" names no digest: pin the interface the offering implements")
	}
	ib, err := pl.s.store(BlockCallerOf(ctx).Declare).Pull(ctx, r.Repo+"@"+r.Digest)
	if err != nil {
		return readFailed(ctx, implementsPath, ref, err)
	}
	core := ib.Contract.SchemaOf(contract.CoreConfiguration)
	if ib.Contract.Interface == nil || core == "" {
		return refusal.New(refusal.AdapterInterfaceMismatch, implementsPath, ref+" is no interface: it declares no interface block and core")
	}
	data, err := fs.ReadFile(ib.FS, core)
	if err != nil {
		return refusal.New(refusal.InterfaceInvalid, implementsPath, ref+": reading its core "+core).WithCause(err)
	}
	if d.files[DefaultContractPath] == nil {
		if c.Owner == "" {
			return block.OwnerRequiredFirst(c.Name, "offered") // current found no published version: this is the offering's first
		}
		d.files[DefaultContractPath] = fmt.Appendf(nil, "pactoVersion: %q\nservice:\n  name: %s\n  version: 1.0.0\n  owner: {team: %s}\n  offering: %s\n"+
			"configurations:\n  - name: %s\n    schema: %s\n    required: true\n",
			contract.Current(), c.Name, c.Owner, c.Name, contract.CoreConfiguration, core)
	}
	pinned := contract.OCIScheme + r.String() // repo[:version]@digest
	raw, err := producer.SetYAML(d.files[DefaultContractPath], []string{"service", "implements"}, map[string]string{"ref": pinned})
	if err != nil {
		return refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	d.files[DefaultContractPath] = raw
	if oc, perr := contract.Parse(bytes.NewReader(raw)); perr == nil && oc.SchemaOf(contract.CoreConfiguration) != "" {
		core = oc.SchemaOf(contract.CoreConfiguration) // an offering keeps its own path for the copy
	}
	d.files[core] = data
	return nil
}

// impact adds to p who the binding reaches: each consumer of the offering
// in an environment the binding changes (every environment when the
// default adapter or a class's default changes; a use or a report that
// names no environment counts), named with the live composites its
// providers report for it there. A live composite keeps the adapter it was
// provisioned with until its next provision Operation moves it (D18), so
// rebinding over the composites of a stateful offering is breaking (D12): a
// person decides, and the plan names them. Consumers not read are a gate
// verdict, never "none"; consumers the caller cannot see are counted.
func (pl bindingPlanner) impact(ctx context.Context, c block.Change, d bindingDraft, p *block.Plan) {
	if d.from == "" {
		return // a new offering: nothing consumes it yet
	}
	envs, all := map[string]bool{"": true}, false
	for key := range c.Edit.Set {
		env, ok := strings.CutPrefix(key, "adapters.")
		env, _, _ = strings.Cut(env, ".")
		envs[env], all = true, all || !ok
	}
	uses, live, partial, err := pl.reach(ctx, d, func(env string) bool { return all || envs[env] })
	if err != nil {
		p.Gates = append(p.Gates, block.GateResult{Gate: "impact", Verdict: "consumers unread: " + refusal.Cause(ctx, err)})
		return
	}
	if partial != "" {
		p.Gates = append(p.Gates, block.GateResult{Gate: "impact", Verdict: "consumers read in part (completeness partial: " + partial + "): the consumers listed are those read"})
	}
	hidden := 0
	var named, moved []string
	for _, u := range uses {
		switch {
		case u.Hidden:
			hidden++
			continue
		case !all && !envs[u.Environment], slices.Contains(named, u.Service):
			continue
		}
		named = append(named, u.Service)
		moved = append(moved, live[u.Service]...)
		why := "consumes " + c.Name + ": no provider reports a live composite of it where the binding changes; its next provision uses this binding"
		if xrs := live[u.Service]; len(xrs) > 0 {
			why = "consumes " + c.Name + " through the live composites " + strings.Join(xrs, ", ") +
				": each keeps the adapter it was provisioned with until its next provision Operation moves it to this binding"
		}
		p.Impact = append(p.Impact, block.Affected{Service: u.Service, Why: why})
	}
	if hidden > 0 {
		p.Impact = append(p.Impact, block.Affected{Service: fmt.Sprintf("%d you cannot see", hidden), Why: "consume " + c.Name + "; their composites are not shown"})
	}
	pl.holdMoves(ctx, d, p, moved, partial)
}

// holdMoves holds p for a person when the binding moves the live
// composites moved of a stateful offering, or when they were read in part
// (partial): it may move some.
func (pl bindingPlanner) holdMoves(ctx context.Context, d bindingDraft, p *block.Plan, moved []string, partial string) {
	if len(moved) == 0 && partial == "" || !pl.stateful(ctx, d) {
		return
	}
	msg := "the binding moves the live composites " + strings.Join(moved, ", ") + " of a stateful offering on their next provision: a person decides"
	if len(moved) == 0 {
		msg = "the live composites of a stateful offering were read in part (" + partial + "), so the binding may move some on their next provision: a person decides"
	}
	p.NeedsPerson = append(p.NeedsPerson, refusal.BindingNeedsPerson)
	p.Notes = append(p.Notes, block.Note{Code: refusal.BindingNeedsPerson, Path: producer.OfferingFile, Message: msg})
}

// reach is who uses the offering d drafts in the caller's fleet view, by
// consumer the live composites its providers report in an environment in
// accepts, and why the uses were read in part ("" when whole); a view read
// in part is an error.
func (pl bindingPlanner) reach(ctx context.Context, d bindingDraft, in func(env string) bool) ([]block.Use, map[string][]string, string, error) {
	snap, err := pl.s.useSnapshot(ctx, d.repo)
	if err != nil {
		return nil, nil, "", err
	}
	// An offering's uses fail only as read in part (block.PartialUses),
	// which still answers the uses read: liveComposites names why.
	uses, _ := fleet.BlockUses(snap, block.KindOffering, block.Ref{Repo: d.repo, Version: d.from}) //nolint:errcheck // see above
	live, partial := liveComposites(snap, path.Base(d.repo), in)
	return uses, live, partial, nil
}

// newerAccepted is each final version of repo the fleet snap knows
// accepted that is newer than from, sorted (binding-base-rollback-by-tag-deletion):
// the fleet's index and targets keep the high-water mark of what was
// accepted, which deleting or hiding a tag never lowers.
func newerAccepted(snap *fleet.FleetSnapshot, repo, from string) []string {
	f, err := semver.NewVersion(from)
	if err != nil || snap == nil {
		return nil
	}
	var newer []string
	for _, rev := range snap.Revisions {
		v, err := semver.NewVersion(rev.Version)
		if err != nil || contract.CanonicalRepositoryOf(rev.ResolvedRef) != contract.CanonicalOCIRepository(repo) || v.Prerelease() != "" || !v.GreaterThan(f) || slices.Contains(newer, rev.Version) {
			continue
		}
		if how, _, _, _, _ := snap.RevisionAcceptance(rev); how != "" {
			newer = append(newer, rev.Version)
		}
	}
	slices.Sort(newer)
	return newer
}

// stateful says the offering d drafts keeps state: its own state, else
// the state of the interface it implements. An interface not read keeps
// state: fail closed.
func (pl bindingPlanner) stateful(ctx context.Context, d bindingDraft) bool {
	c, err := contract.Parse(bytes.NewReader(d.files[DefaultContractPath]))
	switch {
	case err != nil:
		return true
	case c.State != nil:
		return c.State.Type != contract.StateStateless
	case c.Service.Implements == nil:
		return false
	}
	ib, err := pl.s.store(BlockCallerOf(ctx).Declare).Pull(ctx, contract.TrimOCIScheme(c.Service.Implements.Ref))
	return err != nil || ib.Contract.State == nil || ib.Contract.State.Type != contract.StateStateless
}

// liveComposites is, by consumer, every composite the providers of the
// offering report for its uses in an environment in accepts, as
// "<composite> in <environment>", in the order the uses report them, and
// why the uses were read in part ("" when whole, usesOf), never a
// composite dropped.
func liveComposites(snap *fleet.FleetSnapshot, offering string, in func(env string) bool) (map[string][]string, string) {
	uses, partial := fleet.OfferingUsesOf(fleet.NewQuery(snap), fleet.OfferingProviders(snap, offering))
	out := map[string][]string{}
	for _, u := range uses {
		for _, st := range u.Provisioning {
			xr := st.ExternalRef + " in " + cmp.Or(st.Environment, "the default environment")
			if st.ExternalRef != "" && in(st.Environment) && !slices.Contains(out[u.Consumer.Label], xr) {
				out[u.Consumer.Label] = append(out[u.Consumer.Label], xr)
			}
		}
	}
	return out, partial
}

// pushSignedBundle packs files as a bundle, pushes it to repo by digest,
// signs it with signer, runs after (nil for none) on the digest and only
// then tags version: a push that fails half way leaves no tag. It returns
// the digest. It is the one write of a bundle a caller signs over another
// version's files (an edit, a binding, a draft, a catalog's rewritten
// entry, so a starter import's too), and it pushes them as ownDeclaration
// leaves them: only a declaration this publish's plan wrote for the person
// declared logged in as is kept, and every other one (a base's, a
// vendor's, a planted one) is dropped with the cluster facts only a
// declaration vouches for. nil declared keeps none. Every other write of a
// bundle in this package is listed in TestEveryBundlePushGoesThroughTheOneBase.
func pushSignedBundle(ctx context.Context, reg publish.Registry, repo, version string, files map[string][]byte, signer signing.Signer, declared *signerChoice, after func(digest string) error) (string, error) {
	files = ownDeclaration(files, declared)
	c, err := contract.Parse(bytes.NewReader(files[DefaultContractPath]))
	if err != nil {
		return "", refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	nb := &contract.Bundle{Contract: c, RawYAML: files[DefaultContractPath], FS: mapFS(files)}
	digest, err := oci.BundleDigest(nb)
	if err == nil {
		img, _ := oci.BundleImage(nb) // packed once already for its digest
		h, _ := v1.NewHash(digest)
		_, err = reg.Write(ctx, repo, pinnedImage{img, h})
	}
	if err == nil {
		err = publish.SignDigest(ctx, reg, signer, repo, digest)
	}
	if err == nil && after != nil {
		err = after(digest)
	}
	if err == nil {
		err = reg.Tag(ctx, repo, digest, version)
	}
	if err != nil {
		return "", refusal.New(refusal.RegistryUnreadable, repo, "publishing "+repo+":"+version+": "+err.Error())
	}
	return digest, nil
}
