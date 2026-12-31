package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/diff"
	"github.com/trianalab/pacto/v5/pkg/envoffering"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// ContractEditor edits, in place, the bundle folder dir of a published
// service revision with pacto_edit's arguments set (block.ServiceEditPaths,
// each its typed JSON value), checked as pacto_edit checks an edit, and
// answers the edit's own result: its changes, warnings and impact, read
// from snap when one is set. The command layer sets it (internal/mcp holds
// the engine).
type ContractEditor func(ctx context.Context, dir string, set map[string]any, snap *fleet.FleetSnapshot) (any, error)

// editsRevision says c edits a published service revision: it sets
// fields, accepts nothing and has no start or a revision start that pins
// the one edited.
func editsRevision(c block.Change) bool {
	return c.Edit != nil && len(c.Edit.Set) > 0 && !accepts(c) && (c.Start == nil || c.Start.Revision != nil)
}

// revisionDraft is a planned edit of a published revision: its repository,
// the version it publishes, every file of the edited bundle and the edit's
// own result.
type revisionDraft struct {
	repo, version string
	files         map[string][]byte
	diff          diff.Result
	detail        any
	// from and to are the revision edited and the edited one.
	from, to *contract.Bundle
	// checkout is the folder a checkout edit was planned on, "" for a
	// published revision.
	checkout string
	// unaccepted says why the base is accepted by no rule (editBase).
	unaccepted string
	// unconfirmed says why the base could not be confirmed the newest
	// version accepted (editBase).
	unconfirmed []string
}

// baseNotes are the plan notes of the base an edit starts from, version:
// accepted by no rule (unaccepted, "" for an accepted base), and not
// confirmed the newest version accepted (unconfirmed, none when it is).
func baseNotes(version, unaccepted string, unconfirmed []string) []block.Note {
	var out []block.Note
	if unaccepted != "" {
		out = append(out, block.Note{Code: refusal.OfferingNotAccepted, Path: "name", Message: "starts from " + version + ", which no rule accepts: declares nothing"})
	}
	if len(unconfirmed) > 0 {
		out = append(out, block.Note{Code: refusal.VersionConflict, Path: "version", Message: "starts from " + version +
			", which could not be confirmed the newest version accepted: " + strings.Join(unconfirmed, "; ")})
	}
	return out
}

// planRevisionEdit plans c, an edit of a published service revision, with
// pacto_edit's engine: the edited bundle, graded against the revision it
// edits, at the version the grade needs. Nothing is written.
func planRevisionEdit(ctx context.Context, s *Service, c block.Change) (block.Plan, error) {
	d, err := s.revisionDraft(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	notes := s.destructiveNotes(ctx, d)
	var person []refusal.Code
	if len(notes) > 0 {
		person = []refusal.Code{refusal.DestructiveNeedsPerson}
	}
	notes = append(notes, s.unplacedNotes(ctx, cmp.Or(c.Registry, BlockCallerOf(ctx).Declare.Registry), d)...)
	notes = append(notes, s.unreadListNotes(ctx, d)...)
	notes = append(notes, unattachedNotes(c)...)
	notes = append(notes, baseNotes(d.from.Contract.Service.Version, d.unaccepted, d.unconfirmed)...)
	if d.checkout != "" {
		notes = append(notes, block.Note{Code: refusal.PlannedOnCheckout, Path: "name", Message: "planned on the checkout " + d.checkout +
			" at version " + d.version + ": a person's publish writes the change into the folder (an agent, a key or an ambient token writes a draft outside it); nothing is pushed until pacto publish " + d.checkout, Next: "pacto publish " + d.checkout})
	}
	return block.Plan{Name: path.Base(d.repo), Declarations: d.files[DefaultContractPath], Files: d.files, Diff: d.diff,
		Detail: d.detail, IntentDigest: filesDigest(d.files), NeedsPerson: person, Notes: notes}, nil
}

// unattachedNotes say, of each attachment c makes to the service itself
// (an empty target), that no field of the contract records it, so the
// planned declarations carry no trace of it and nothing serves the
// certificate unless the app does (cold test r18 R18-1). Each names the
// caller's own call attached to a route instead.
func unattachedNotes(c block.Change) []block.Note {
	var notes []block.Note
	for i, raw := range asAnyList(c.Edit.Set[block.AttachPath]) {
		a, _ := raw.(map[string]any)
		attachable, _ := a["attachable"].(string)
		if target, _ := a["target"].(string); target != "" || attachable == "" {
			continue
		}
		e, _ := refusal.Lookup(refusal.CertificateUnattached)
		call := block.CallOf(c, map[string]any{fmt.Sprintf("%s[%d].target", block.AttachPath, i): "<route>"})
		notes = append(notes, block.Note{Code: e.Code, Path: fmt.Sprintf("edit.%s[%d].target", block.AttachPath, i),
			Message: attachable + " is attached to the service itself, which no field of the contract records, so the planned declarations do not show it: " +
				"nothing serves it unless the app mounts its Secret and serves TLS",
			Next: e.Next, Command: call.CLI})
	}
	return notes
}

// asAnyList is v as a list, nil when it is none.
func asAnyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// unreadListNotes say, when the caller read no installation lists, that
// each value the edit adds or changes and a list closes (a host, an
// issuer, a storage location) was not checked against one: it is judged
// when the change is planned against its environment (cold test r13 M16).
func (s *Service) unreadListNotes(ctx context.Context, d revisionDraft) []block.Note {
	if BlockCallerOf(ctx).Facts.Allowed != nil {
		return nil
	}
	was := map[string]map[string]any{}
	for _, cfg := range d.from.Contract.Configurations {
		was[cfg.Name] = cfg.Values
	}
	changed := map[string]bool{}
	for _, cfg := range d.to.Contract.Configurations {
		changed[cfg.Name] = !reflect.DeepEqual(was[cfg.Name], cfg.Values)
	}
	refs, _ := validation.ResolveConfigRefs(ctx, d.to.Contract, d.to.FS, validation.ConfigRefOptions{Resolver: s.PolicyResolver(contract.OCIScheme + d.repo)})
	var notes []block.Note
	for _, f := range validation.AllowedUnread(d.to.Contract, refs, changed) {
		at := strings.Join(f.Path, ".")
		notes = append(notes, block.Note{Code: f.Code, Path: at, Message: "no installation list was read here, so this value is " + f.Message, Next: f.Next})
	}
	return notes
}

// destructiveNotes are the provision changes d asks for in each environment
// of either revision that delete, replace or shrink a stateful offering, by
// the provision gate's own rule (delivery.PlanProvision): each needs a
// person, as its provision will (DestructiveNeedsPerson).
// ponytail: a configuration whose offering does not resolve plans nothing
// here; the provision gate holds it as unknown when it runs.
func (s *Service) destructiveNotes(ctx context.Context, d revisionDraft) []block.Note {
	from, to := s.provisionRevision(ctx, d.repo, d.from), s.provisionRevision(ctx, d.repo, d.to)
	envs := map[string]bool{}
	for _, c := range []*contract.Contract{d.from.Contract, d.to.Contract} {
		for _, e := range c.Environments {
			envs[e.Name] = true
		}
	}
	e, _ := refusal.Lookup(refusal.DestructiveNeedsPerson)
	var notes []block.Note
	for _, env := range slices.Sorted(maps.Keys(envs)) {
		plan := delivery.PlanProvision(delivery.ProvisionInput{Environment: env, From: from, To: to})
		for _, c := range plan.Changes {
			if c.Destructive {
				notes = append(notes, block.Note{Code: e.Code, Path: "environments." + env + "." + c.Configuration,
					Message: c.Action + " of the stateful offering " + c.Offering + " that configuration " +
						c.Configuration + " asks for in " + env + " (" + strings.Join(c.Fields, ", ") + "): " + e.Meaning,
					Next: "a person decides: the provision of this revision waits for one"})
			}
		}
	}
	return notes
}

// unplacedNotes say of each temporary environment d adds with no offering
// and no rung of the platform map under registry (the caller's, else the
// one published there) that nothing will run it yet, so deploying it is
// refused NoStage. A note, never a refusal: a later placement may place it.
// Each names the environment offerings in the caller's view of the fleet.
func (s *Service) unplacedNotes(ctx context.Context, registry string, d revisionDraft) []block.Note {
	declared := map[string]bool{}
	for _, e := range d.from.Contract.Environments {
		declared[e.Name] = true
	}
	var added []string
	for _, e := range d.to.Contract.Environments {
		if e.Lifetime == contract.EnvironmentTemporary && e.Offering == nil && !declared[e.Name] {
			added = append(added, e.Name)
		}
	}
	if len(added) == 0 {
		return nil
	}
	bc := BlockCallerOf(ctx)
	m, why := bc.Map, "no rung of the platform map places it"
	if m == nil {
		var err error
		if m, _, err = s.InstalledMap(ctx, registry); err != nil {
			why = "whether a rung of the platform map places it is unknown (" + err.Error() + ")"
		}
	}
	var notes []block.Note
	for _, name := range added {
		if m != nil && slices.ContainsFunc(m.Environments, func(e block.MapEnvironment) bool { return e.Name == name }) {
			continue
		}
		notes = append(notes, block.Note{Code: refusal.NoStage, Path: "environments." + name + ".offering",
			Message: "environment " + name + " is temporary and names no offering, and " + why + ", so nothing will run it yet: " +
				"deploying it is refused NoStage. Environment offerings " + envOfferingsOf(bc.Declare.Fleet) +
				"; a block list of kind environment-offering lists them with their refs",
			Next: "name one in add_environments[].offering, or have a person add " + name + " to the platform map, then plan again"})
	}
	return notes
}

// envOfferingsOf names the offerings of snap whose revisions produce a
// cluster (envoffering.Produces).
func envOfferingsOf(snap *fleet.FleetSnapshot) string {
	names := map[string]bool{}
	if snap != nil {
		for _, r := range snap.Revisions {
			if envoffering.Produces(r.Contract) {
				names[r.Service] = true
			}
		}
	}
	return "in your view of the fleet: " + cmp.Or(strings.Join(slices.Sorted(maps.Keys(names)), ", "), "none")
}

// provisionRevision is b, a revision of repo, as a provision plan reads it:
// with its configuration refs resolved.
func (s *Service) provisionRevision(ctx context.Context, repo string, b *contract.Bundle) delivery.Revision {
	opts := validation.ConfigRefOptions{Resolver: s.PolicyResolver(contract.OCIScheme + repo)}
	refs, _ := validation.ResolveConfigRefs(ctx, b.Contract, b.FS, opts)
	return delivery.Revision{ContractRef: repo, Bundle: b, ConfigRefs: refs}
}

// publishRevisionEdit publishes the edited revision p planned, signed by
// the caller, while its files still have p's intent digest; a version the
// repository already holds is VersionConflict.
func publishRevisionEdit(ctx context.Context, s *Service, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := s.revisionDraft(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if d.checkout != "" {
		return writeCheckout(ctx, d, p, a)
	}
	return publishDraft(ctx, s, p, a, d.repo, d.version, d.files, "an edited revision")
}

// writeCheckout writes into its folder every file of d, a checkout edit p
// planned, that the edit changed, while the files still have p's intent
// digest. The checkout stays the source: pacto publish pushes it, so the
// ref answered names the folder and the version it now holds. Only a
// person writes the checkout, by the rule every publish decides a person
// by (plannedSigner): an agent, a key or an ambient token writes the edited
// bundle and its plan as a draft outside the checkout instead, which a
// person reviews and publishes (cold test r13 B2). A preview never writes
// a checkout (block.Previewable refuses one).
// ponytail: an edit only adds and changes files; one that removes a file would leave it in the folder.
func writeCheckout(ctx context.Context, d revisionDraft, p block.Plan, a block.Approval) (block.Ref, error) {
	if filesDigest(d.files) != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "plan", "the checkout "+d.checkout+" changed since the plan was reviewed: plan again")
	}
	bc := BlockCallerOf(ctx)
	o := bc.Declare.Signing
	o.Login, o.Draft = bc.Declare.Login, bc.Declare.Draft || a.Agent
	if c, err := plannedSigner(ctx, o, a.Agent); err != nil || a.Agent || c.Class != delivery.ClassHuman {
		return writeCheckoutDraft(d, p)
	}
	was := adapterkit.FilesOf(d.from.FS)
	for rel, data := range d.files {
		if bytes.Equal(was[rel], data) {
			continue
		}
		if err := writeFileIn(d.checkout, rel, data); err != nil {
			return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "name", "writing the checkout "+d.checkout).WithCause(err)
		}
	}
	return block.Ref{Repo: d.checkout, Version: d.version}, nil
}

// writeFileIn writes data at rel, a slash path, under dir.
func writeFileIn(dir, rel string, data []byte) error {
	at := filepath.Join(dir, filepath.FromSlash(rel))
	err := os.MkdirAll(filepath.Dir(at), 0o755)
	if err == nil {
		err = os.WriteFile(at, data, 0o644)
	}
	return err
}

// checkoutDraftVersion is the version of the ref a checkout draft answers:
// it names no version of the service, and every surface reads it as a
// draft (CheckoutDraftOf).
const checkoutDraftVersion = "checkout-draft"

// CheckoutDraftsDir is where checkout drafts are written, outside every
// checkout: pacto/checkout-drafts under the user's cache directory.
func CheckoutDraftsDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "pacto", "checkout-drafts")
}

// writeCheckoutDraft writes every file of d, the checkout edit p planned,
// and p as plan.json into a folder of its own under CheckoutDraftsDir: the
// checkout is left as it was until a person publishes the plan.
func writeCheckoutDraft(d revisionDraft, p block.Plan) (block.Ref, error) {
	dir := filepath.Join(CheckoutDraftsDir(), cmp.Or(d.to.Contract.Service.Name, "service")+"-"+strings.TrimPrefix(block.ReviewedIntent(p), "sha256:")[:12])
	plan, _ := json.MarshalIndent(BlockPlanDoc{Kind: p.Kind, Name: p.Name, Change: p.Change, IntentDigest: block.ReviewedIntent(p)}, "", "  ") // plain data
	files := maps.Clone(d.files)
	err := os.RemoveAll(dir)
	for rel, data := range files {
		err = errors.Join(err, writeFileIn(filepath.Join(dir, "bundle"), rel, data))
	}
	if err = errors.Join(err, writeFileIn(dir, "plan.json", plan)); err != nil {
		return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "name", "writing the draft of the checkout "+d.checkout+" under "+dir).WithCause(err)
	}
	return block.Ref{Repo: dir, Version: checkoutDraftVersion}, nil
}

// CheckoutDraftOf is the draft folder r names when a publish wrote a
// checkout draft (writeCheckoutDraft), else false.
func CheckoutDraftOf(r block.Ref) (string, bool) {
	return r.Repo, r.Version == checkoutDraftVersion && r.Repo != ""
}

// CheckoutDraftNext is what follows the checkout draft in dir: a person
// reviews it and publishes its plan, which writes the checkout it names.
func CheckoutDraftNext(dir string) string {
	from := "the folder the plan was made in"
	if wd, err := os.Getwd(); err == nil {
		from = wd
	}
	return "a person reviews " + filepath.Join(dir, "bundle") + ", then, from " + from + ", runs pacto block publish --plan " + filepath.Join(dir, "plan.json") +
		" with no --sign-key and no --draft, which writes the change into the checkout"
}

// CheckoutDir is the folder name names when it is a checkout path (".",
// "./dir", "../dir" or an absolute path), as service/<path> names one.
func CheckoutDir(name string) (string, bool) {
	if block.NamesCheckout(name) {
		return name, true
	}
	return "", false
}

// checkoutDraft is revisionDraftWith on the checkout dir (cold test r12
// B7): the edit is planned on the folder's files, graded against them and
// versioned over the newer of the folder's version and the newest one the
// service published. A remote caller reads no folder of the server's.
func (s *Service) checkoutDraft(ctx context.Context, c block.Change, dir string, edit fileEditor) (revisionDraft, error) {
	d := revisionDraft{checkout: dir}
	if refusal.IsRemote(ctx) {
		return d, refusal.New(refusal.ExecuteNeedsStdio, "name", dir+" is a checkout, a folder on your machine, which this server does not read: "+
			"plan it with the CLI or pacto mcp --transport stdio where the folder is, or name the published service").WithCLI("pacto block plan service/" + dir)
	}
	b, err := readLocalBundle(dir)
	if err != nil {
		return d, refusal.New(refusal.ArgumentInvalid, "name", dir+" is no service checkout: name the folder pacto init wrote, or the published service as service/<name>").WithCause(err)
	}
	b.Complete(dirBase(dir))
	caller := BlockCallerOf(ctx)
	d.repo = subjectRepo(block.Change{Name: b.Contract.Service.Name, Registry: c.Registry}, caller.Declare.Registry)
	// A folder that names no version yet publishes its first one.
	newest := cmp.Or(b.Contract.Service.Version, "0.0.0")
	if d.repo != "" {
		if v, _, _, err := newestPublished(ctx, s.store(caller.Declare), d.repo, AcceptOptions{}); err == nil && semver.Compare(v, newest) > 0 {
			newest = v
		}
	}
	if d.files, d.detail, err = edit(b.Contract.Service.Name, adapterkit.FilesOf(b.FS)); err != nil {
		return d, err
	}
	nc, err := s.allowedValues(ctx, d.repo, d.files)
	if err != nil {
		return d, err
	}
	d.diff = *diff.Compare(ctx, b.Contract, nc, b.FS, mapFS(d.files))
	d.from, d.to = b, &contract.Bundle{Contract: nc, FS: mapFS(d.files)}
	return d, d.raise(newest, c.Edit.Set["version"])
}

// publishNew publishes d, the draft of a new block p planned again, to
// <registry>/<its name> at the version its contract pins.
func publishNew(ctx context.Context, s *Service, p block.Plan, d block.Plan, a block.Approval, what string) (block.Ref, error) {
	c := p.Change
	c.Name = d.Name
	repo := subjectRepo(c, BlockCallerOf(ctx).Declare.Registry)
	if repo == "" {
		return block.Ref{}, refusal.New(refusal.NoRegistry, "--registry", what+" is published to your registry: "+refusal.NameRegistry)
	}
	nc, err := contract.Parse(bytes.NewReader(d.Files[DefaultContractPath]))
	if err != nil {
		return block.Ref{}, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	return publishDraft(ctx, s, p, a, repo, nc.Service.Version, d.Files, what)
}

// publishDraft publishes files, the draft p planned and a person reviewed,
// to repo at version, signed by the caller, while they still have p's
// intent digest; a version the repository already holds is
// VersionConflict. what names the draft in a refusal.
func publishDraft(ctx context.Context, s *Service, p block.Plan, a block.Approval, repo, version string, files map[string][]byte, what string) (block.Ref, error) {
	if filesDigest(files) != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "plan", what+" changed since it was reviewed: plan again")
	}
	caller := BlockCallerOf(ctx)
	sc, err := s.declareSigner(ctx, caller.Declare.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	if sc.Source == signerNone {
		return block.Ref{}, refusal.New(refusal.BlockSignatureUnverified, "--sign-key", "nothing was published: "+what+" is signed by you, and "+sc.Why).
			WithCLI(signCatalogCLI)
	}
	reg := s.store(caller.Declare)
	switch head, err := reg.Head(ctx, repo+":"+version); {
	case err != nil:
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+":"+version+": "+err.Error())
	case head != nil:
		return block.Ref{}, refusal.New(refusal.VersionConflict, "edit.version", repo+" already holds version "+version+": set the next version")
	}
	return s.pushVersionOrDraft(ctx, reg, repo, version, files, sc, a)
}

// pushVersionOrDraft is the one write of a reviewed bundle: an agent's
// approval (MCP, --draft) writes repo's next draft-<n> tag, never version;
// a person's writes version. Every planner that pushes a bundle at a
// version writes through it, so no agent publish pushes a semver tag
// (unified audit R9-14), and neither does a login that names no person
// (R12-13; a key or no signer already reached here as an agent, through
// block.Decide).
//
// A declaration reaches the push only as its own plan wrote it for the
// person who publishes: ownDeclaration names that person, and drops every
// other declaration, an inherited or a planted one (revision-edit-launders-planted-declaration).
//
// The version published is judged by the one acceptance (acceptedAt), as
// every judgement of a version is, so an accepted publish raises this
// machine's mark: the floor of the next edit here.
func (s *Service) pushVersionOrDraft(ctx context.Context, reg publish.Registry, repo, version string, files map[string][]byte, sc signerChoice, a block.Approval) (block.Ref, error) {
	if a.Agent || sc.Source == signerLogin && !sc.MayDeclare {
		return pushDraftBundle(ctx, reg, repo, files, sc.Signer)
	}
	var declared *signerChoice
	if sc.Source == signerLogin {
		declared = &sc
	}
	digest, err := pushSignedBundle(ctx, reg, repo, version, files, sc.Signer, declared, nil)
	if err != nil {
		return block.Ref{}, err
	}
	if b, err := reg.Pull(ctx, repo+"@"+digest); err == nil {
		s.acceptedAt(ctx, reg, repo)(digest, b)
	}
	return block.Ref{Repo: repo, Version: version, Digest: digest}, nil
}

// pushDraftBundle writes files, an agent's draft or one --draft asks for,
// as repo's next draft-<n> tag, never its version (cold test r14): a
// version tag would stand for a release no person published, and the
// person's own publish of the same version would then be refused. A number another run took meanwhile is
// retried once at the next one.
func pushDraftBundle(ctx context.Context, reg publish.Registry, repo string, files map[string][]byte, signer signing.Signer) (block.Ref, error) {
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, repo, "listing the drafts of "+repo+": "+err.Error())
	}
	n := publish.NextDraft(tags, publish.DraftPrefix)
	for try := n; try <= n+1; try++ {
		tag := publish.DraftPrefix + strconv.Itoa(try)
		if head, err := reg.Head(ctx, repo+":"+tag); err != nil || head != nil {
			continue
		}
		digest, err := pushSignedBundle(ctx, reg, repo, tag, files, signer, nil, nil)
		return block.Ref{Repo: repo, Version: tag, Digest: digest}, err
	}
	return block.Ref{}, refusal.New(refusal.VersionConflict, repo, "two draft tags were taken while this run wrote one: publish again")
}

// revisionDraft reads the revision c edits (the one its revision start
// pins, else the newest published version), edits it with the caller's
// contract editor in a folder of its own and raises its version to what
// the grade needs over the newest published version, or checks the version
// the edit sets.
func (s *Service) revisionDraft(ctx context.Context, c block.Change) (revisionDraft, error) {
	caller := BlockCallerOf(ctx)
	if caller.EditContract == nil {
		return revisionDraft{}, refusal.New(refusal.ArgumentInvalid, "edit", "this surface edits no published revision: edit the service's folder with pacto_edit")
	}
	return s.revisionDraftWith(ctx, c, func(name string, old map[string][]byte) (map[string][]byte, any, error) {
		named, err := s.offeringNames(ctx, contract.TrimOCIScheme(cmp.Or(c.Registry, caller.Declare.Registry)), c.Edit.Set)
		if err != nil {
			return nil, nil, err
		}
		files, set, err := s.attachInto(ctx, subjectRepo(c, caller.Declare.Registry), old, named)
		if err != nil {
			return nil, nil, err
		}
		return editInFolder(ctx, caller, name, files, set)
	})
}

// offeringNames is set with every offering reference it adds (a
// configuration's ref, an environment's offering.ref) that names an
// offering by its bare name (no scheme and no path) pinned to the newest
// version registry publishes under that name (cold test r12 C25, unified
// audit R5-35: an environment's bare offering name was refused
// ExecuteNeedsStdio), and every registry reference with no scheme, as
// pacto_block_list answers it, given oci:// (r11 C25): a bare name is never
// read as a folder. A name registry does not publish, or no registry, is
// refused with the listing that names the offerings.
func (s *Service) offeringNames(ctx context.Context, registry string, set map[string]any) (map[string]any, error) {
	for _, list := range []struct{ key, inner string }{{"add_configuration_refs", ""}, {"add_environments", "offering"}} {
		refs, _ := set[list.key].([]any)
		var out []any
		for i, raw := range refs {
			m, _ := raw.(map[string]any)
			holder := m
			at := fmt.Sprintf("edit.%s[%d].ref", list.key, i)
			if list.inner != "" {
				holder, _ = m[list.inner].(map[string]any)
				at = fmt.Sprintf("edit.%s[%d].%s.ref", list.key, i, list.inner)
			}
			ref, _ := holder["ref"].(string)
			pinned, err := s.offeringRef(ctx, registry, at, ref)
			if err != nil {
				return nil, err
			}
			if pinned == ref {
				continue
			}
			if out == nil {
				out = slices.Clone(refs)
			}
			h := maps.Clone(holder)
			h["ref"] = pinned
			if list.inner == "" {
				out[i] = h
			} else {
				e := maps.Clone(m)
				e[list.inner] = h
				out[i] = e
			}
		}
		if out != nil {
			set = maps.Clone(set)
			set[list.key] = out
		}
	}
	return set, nil
}

// offeringRef is ref, an offering reference an edit adds at the input path
// at, as offeringNames pins it.
func (s *Service) offeringRef(ctx context.Context, registry, at, ref string) (string, error) {
	switch {
	case ref == "" || strings.Contains(ref, "://") || strings.HasPrefix(ref, ".") || strings.HasPrefix(ref, "/"):
		return ref, nil // an oci:// reference, or a folder, which localRef judges
	case strings.Contains(ref, "/"):
		// a reference as pacto_block_list answers it, with no scheme (cold test r11 C25)
		return contract.OCIScheme + ref, nil
	}
	d := ""
	if registry != "" {
		d, _ = blockRegistry{s}.Head(ctx, registry+"/"+ref)
	}
	if d == "" {
		return "", refusal.New(refusal.ArgumentInvalid, at, ref+" is no offering "+cmp.Or(registry, "this request names a registry for")+
			" publishes: name an offering pacto_block_list {kind: offering} lists, by name or by its oci:// reference").
			WithCLI("pacto block list --registry " + cmp.Or(registry, refusal.RegistryPlaceholder) + " --kind offering").
			WithMCP(`pacto_block_list {"kind":"offering","registry":"` + cmp.Or(registry, refusal.RegistryPlaceholder) + `"}`)
	}
	return contract.OCIScheme + registry + "/" + ref + "@" + d, nil
}

// fileEditor edits old, every file of the revision of the block name, and
// answers the edited files and the edit's own result.
type fileEditor func(name string, old map[string][]byte) (map[string][]byte, any, error)

// revisionDraftWith is revisionDraft with edit in place of the caller's
// contract editor.
func (s *Service) revisionDraftWith(ctx context.Context, c block.Change, edit fileEditor) (revisionDraft, error) {
	if dir, ok := CheckoutDir(c.Name); ok {
		return s.checkoutDraft(ctx, c, dir, edit)
	}
	caller := BlockCallerOf(ctx)
	d := revisionDraft{repo: s.blockRepo(ctx, c, caller.Declare.Registry)}
	if d.repo == "" {
		return d, refusal.New(refusal.NoRegistry, "--registry", "an edited revision is published to your registry: "+refusal.NameRegistry)
	}
	reg := s.store(caller.Declare)
	newest, _, b, err := newestPublished(ctx, reg, d.repo, AcceptOptions{})
	pinned := c.Start != nil && c.Start.Revision != nil
	if r, ok := refusal.As(err); err != nil && (!ok || r.Code != refusal.NotPublished || !pinned || c.Preview == "") {
		// A new service's preview revision edits (its discard) with no
		// published version beside it; any other edit needs one.
		return d, revisionUnread(d.repo, err)
	}
	// Every edit starts from the newest version the installation accepts
	// for its kind (editBase), and a person's edit of an accepted offering
	// declares the new one as theirs. A pinned start declares only when it
	// is that version: the plan's diff is against it, so a person never
	// declares a regression of what a newer accepted version changed while
	// the plan shows only their own edit.
	var base editBase
	if b != nil {
		if base, err = s.editBase(ctx, reg, d.repo, false); err != nil {
			return d, err
		}
		b, d.unaccepted, d.unconfirmed = base.bundle, base.unaccepted, base.unconfirmed
	}
	person := plannedDeclarer(ctx)
	if pinned {
		pin, err := reg.Pull(ctx, d.repo+"@"+c.Start.Revision.Digest)
		if err != nil {
			return d, refusal.New(refusal.NotFound, "start.revision", "reading "+d.repo+"@"+c.Start.Revision.Digest+": "+err.Error())
		}
		if c.Start.Revision.Digest != base.digest {
			if person != nil && pin.Contract.Service.Offering != "" && base.how != "" {
				return d, refusal.New(refusal.ArgumentInvalid, "start.revision", "your edit of "+d.repo+" declares the new version as yours, so it starts from "+
					base.tag+", the newest version the installation accepts, and "+c.Start.Revision.Digest+" is not it: drop start.revision")
			}
			// A pinned start is judged by its kind's rule, as the base is: a
			// bundle nobody accepted (any tag, any claimed version) never
			// becomes what a plan's diff is shown against while a version is
			// accepted (R8-pinned-start-launders-unaccepted-service-bundle);
			// with none accepted the plan already says no rule accepts it.
			if base.how != "" {
				if how, why := s.acceptedAt(ctx, reg, d.repo)(c.Start.Revision.Digest, pin); how == "" {
					return d, refusal.New(refusal.OfferingNotAccepted, "start.revision", "an edit of "+d.repo+" starts from a version the installation accepts, and "+
						c.Start.Revision.Digest+" "+why+": drop start.revision to start from "+base.tag)
				}
			}
			base = editBase{} // a pinned version that is not the base declares nothing
		}
		b = pin
	}
	var declarer *signerChoice
	if b != nil && b.Contract.Service.Offering != "" && base.how != "" {
		declarer = person
	}
	if d.files, d.detail, err = edit(path.Base(d.repo), baseFiles(b)); err == nil {
		err = s.declareEdit(d.files, declarer, base, adapterkit.FilesOf(b.FS)[producer.OfferingFile])
	}
	if err != nil {
		return d, err
	}
	d.detail = atRegistry(d.detail, path.Dir(d.repo)) // an unknown impact names the step that answers it
	nc, err := s.allowedValues(ctx, d.repo, d.files)
	if err != nil {
		return d, err
	}
	d.diff = *diff.Compare(ctx, b.Contract, nc, b.FS, mapFS(d.files))
	d.from, d.to = b, &contract.Bundle{Contract: nc, FS: mapFS(d.files)}
	if err := d.raise(newest, c.Edit.Set["version"]); err != nil || c.Preview == "" {
		return d, err
	}
	// A preview's revision is a prerelease of the version the edit
	// publishes, which never becomes the head the reviewed plan publishes over.
	d.version = block.PreviewVersion(d.version, b.Contract.Service.Version, c.Preview, block.PreviewExtends(c))
	d.files[DefaultContractPath], _ = producer.SetYAML(d.files[DefaultContractPath], []string{"service", "version"}, d.version)
	return d, nil
}

// declareEdit writes into files, a person's edit of an offering over
// base, whose producers file was was, the declaration declarer publishes
// (declareBinding): it vouches for the adapters the edit adds or changes
// and those a person-declared base vouched for. A revision or lifecycle
// edit names no inherited adapter for acknowledgement: one the base does
// not vouch for stays unvouched, and a binding edit vouches for it. A nil
// declarer declares nothing.
func (s *Service) declareEdit(files map[string][]byte, declarer *signerChoice, base editBase, was []byte) error {
	if declarer == nil {
		return nil
	}
	vouched, _ := vouches(was, files[producer.OfferingFile], base, func(string) bool { return false })
	return s.declareBinding(files, *declarer, vouched)
}

// atRegistry is detail at registry when it names a step for it, else
// detail.
func atRegistry(detail any, registry string) any {
	if r, ok := detail.(interface{ AtRegistry(string) any }); ok {
		return r.AtRegistry(registry)
	}
	return detail
}

// raise sets d's version: the one the edit sets, checked against the bump
// d's grade needs over newest, else the smallest version the suggested bump
// allows (a minor when the edit adds something).
func (d *revisionDraft) raise(newest string, set any) error {
	v, err := EditVersion(&d.diff, newest, set)
	if err != nil {
		return err
	}
	d.version = v
	if _, ok := set.(string); !ok {
		// The edited contract parsed, so its service is a mapping producer.SetYAML sets.
		d.files[DefaultContractPath], _ = producer.SetYAML(d.files[DefaultContractPath], []string{"service", "version"}, d.version)
	}
	return nil
}

// EditVersion is the version an edit of a published revision publishes at,
// the one rule the plan's declarations and its impact both read (unified
// audit V21): set, the version the edit sets, checked against the bump the
// change d needs over newest, else the smallest version the suggested bump
// allows (a minor when the edit adds something).
func EditVersion(d *diff.Result, newest string, set any) (string, error) {
	if v, ok := set.(string); ok {
		if err := diff.CheckBump(newest, v, diff.RequiredBump(d.Classification, newest)); err != nil {
			return "", refusal.New(refusal.VersionBumpRequired, "edit.version", err.Error())
		}
		return v, nil
	}
	v, err := diff.Floor(newest, diff.SuggestedBump(d, newest))
	if err != nil {
		return newest, nil //nolint:nilerr // an unparseable published version keeps its own
	}
	return v, nil
}

// revisionUnread is why the newest published revision of repo was not
// read: none published, or the registry unread. An edit names a service the
// person believes exists, so its next step, in the message, the CLI and the
// MCP call alike, is to check the registry and the name with the person:
// never to start a new service of that name (cold test 8 B2).
func revisionUnread(repo string, err error) error {
	if r, ok := refusal.As(err); ok && r.Code == refusal.NotPublished {
		reg, name := path.Dir(repo), path.Base(repo)
		return refusal.New(refusal.NotPublished, "name", repo+" holds no published version to edit: check the registry and the name with the person, "+
			"then list what "+reg+" holds").
			WithCLI("pacto block list --registry " + reg + " --q " + name).
			WithMCP(`pacto_block_list {"registry":"` + reg + `","q":"` + name + `"}`)
	}
	return refusal.New(refusal.RegistryUnreadable, repo, err.Error())
}

// blockRepo is the repository of the published block c changes: its
// subjectRepo, except that an interface or adapter named bare is the one the
// organization index lists by that name under <registry>/interfaces/ or
// <registry>/adapters/, where a catalog import puts it, so an interface
// never resolves to the offering of the same name at <registry>/<name>
// (unified audit U22). One the index does not list there keeps
// <registry>/<name>, where a scratch interface is published.
func (s *Service) blockRepo(ctx context.Context, c block.Change, registry string) string {
	return cmp.Or(s.indexedRepo(ctx, c, registry), subjectRepo(c, registry))
}

// indexedRepo is the repository the organization index lists the
// interface or adapter c names under (interfaces/ or adapters/), "" for
// any other kind, an oci:// name or one the index does not list: the
// kernel's Repository port, so plan and test read one repository (unified
// audit RC95).
func (s *Service) indexedRepo(ctx context.Context, c block.Change, registry string) string {
	repo := subjectRepo(c, registry)
	under := map[block.Kind]string{block.KindInterface: "/interfaces/", block.KindAdapter: "/adapters/"}[c.Kind]
	if repo == "" || under == "" || strings.HasPrefix(c.Name, contract.OCIScheme) {
		return ""
	}
	prefix := path.Dir(repo) + under
	rd := s.IndexEntries(ctx, indexCandidates("", path.Dir(repo)+"/_"))
	for _, e := range rd.entries {
		if r, _, _ := strings.Cut(e.Bundle, "@"); e.Name == c.Name && strings.HasPrefix(r, prefix) {
			return r
		}
	}
	return ""
}

// subjectRepo is the repository of the service c names: an oci://
// reference's own, else the name under c's registry (or registry); "" with
// neither.
func subjectRepo(c block.Change, registry string) string {
	if name, ok := strings.CutPrefix(c.Name, contract.OCIScheme); ok {
		return block.ParseRef(name).Repo
	}
	registry = contract.TrimOCIScheme(cmp.Or(c.Registry, registry))
	if registry == "" || c.Name == "" {
		return ""
	}
	return path.Join(registry, c.Name)
}

// editInFolder writes files into a folder of their own named name, edits
// them there with the caller's contract editor and reads every file back.
// The folder is removed after.
func editInFolder(ctx context.Context, caller BlockCaller, name string, files map[string][]byte, set map[string]any) (map[string][]byte, any, error) {
	root, err := os.MkdirTemp("", "pacto-revision-*")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(root) //nolint:errcheck // best-effort cleanup of a temporary directory
	dir := filepath.Join(root, name)
	for rel, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(p), 0o755); err == nil {
			err = os.WriteFile(p, data, 0o600)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	detail, err := caller.EditContract(ctx, dir, set, caller.Declare.Fleet)
	if err != nil {
		r, ok := refusal.As(err)
		if !ok {
			r = refusal.New(refusal.ContractInvalid, "edit", err.Error())
		}
		if r.Code == refusal.ContractInvalid {
			// The edit is planned again, never checked in a folder this flow has none of (cold test r11 C28).
			r = r.WithCLI(editAgainCLI).WithMCP(editAgainMCP)
		}
		return nil, nil, r
	}
	return adapterkit.FilesOf(os.DirFS(dir)), detail, nil
}

// editAgainCLI and editAgainMCP are the next step of an edit whose
// edited contract fails validation: the same plan with the value fixed,
// after reading the offering's parameters.
const (
	editAgainCLI = "pacto block get <offering ref> --detail input_schema lists each field's type and range; plan the edit again with the value fixed"
	editAgainMCP = `pacto_block_get {"ref":"<offering ref>","detail":"input_schema"}, then pacto_block_plan with the same edit and the value fixed`
)

// allowedValues is the edited contract in files, refused when one of its
// configurations sets a value the installation's allowed lists, as the
// caller read them, leave out: a host outside the allowed domains is
// HostNotAllowed at the value, its message naming what the list allows
// (cold test r2 C4). With no lists read it refuses nothing: the provision
// gate judges the value against its own installation. A host another
// service, or the service in another environment, holds on the cluster of
// an environment the contract declares, or that two of its environments on
// one cluster both ask for, is HostHeld, judged by the
// provision gate's own rule (delivery.ContractHostRefusal) over the fleet
// the caller reads (R15-hosts).
func (s *Service) allowedValues(ctx context.Context, repo string, files map[string][]byte) (*contract.Contract, error) {
	nc, err := contract.Parse(bytes.NewReader(files[DefaultContractPath]))
	if err != nil {
		return nil, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	bc := BlockCallerOf(ctx)
	lists, snap := bc.Facts.Allowed, bc.Declare.Fleet
	claim := delivery.HostClaim{Service: nc.Service.Name, Domain: contract.OCIDomain(contract.OCIScheme + repo), Viewer: true, Snapshot: snap}
	// a host is judged against what others hold, and against the contract's
	// own other environments (R16-08): with neither, nothing to resolve
	held := snap != nil && (len(claim.EnvironmentsOf(nc)) > 1 || slices.ContainsFunc(snap.Provisioning, func(r fleet.ProvisioningRecord) bool { return r.Kind == "configuration" }))
	if lists == nil && !held {
		return nc, nil // nothing to judge the values against: resolve no offering
	}
	refs, _ := validation.ResolveConfigRefs(ctx, nc, mapFS(files), validation.ConfigRefOptions{Resolver: s.PolicyResolver(contract.OCIScheme + repo)})
	if lists != nil {
		if rs := validation.AllowedRefusals(nc, refs, lists); len(rs) > 0 {
			return nil, &rs[0]
		}
	}
	if r := delivery.ContractHostRefusal(claim, nc, mapFS(files), refs); r != nil {
		return nil, r
	}
	return nc, nil
}
