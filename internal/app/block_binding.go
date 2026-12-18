package app

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/Masterminds/semver/v3"
	v1 "github.com/google/go-containerregistry/pkg/v1"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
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
	old                 []byte   // the producers file of from, nil for new
	dropped             []string // the values the edit's adapter switch removes, by path
}

// Plan drafts the binding c's edit sets, with the consumers it reaches.
func (pl bindingPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	d, err := pl.draft(ctx, c)
	if err != nil {
		return block.Plan{}, err
	}
	p := block.Plan{Name: c.Name, Declarations: d.files[DefaultContractPath], Files: d.files, IntentDigest: filesDigest(d.files)}
	p.NeedsPerson = pl.person(ctx, c, d)
	for _, at := range d.dropped {
		p.Notes = append(p.Notes, block.Note{Code: refusal.ParameterNotDeclared, Path: at,
			Message: at[strings.LastIndex(at, ".")+1:] + " will be removed: no adapter bound there takes it"})
	}
	pl.impact(ctx, c, d, &p)
	return p, nil
}

// Publish writes the binding p planned, signed by the caller, when it still
// has p's intent digest; a version the repository already holds is
// VersionConflict.
func (pl bindingPlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	d, err := pl.draft(ctx, p.Change)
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
	reg := pl.s.store(caller.Declare)
	switch head, err := reg.Head(ctx, d.repo+":"+d.version); {
	case err != nil:
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, d.repo, "reading "+d.repo+":"+d.version+": "+err.Error())
	case head != nil:
		return block.Ref{}, refusal.New(refusal.VersionConflict, "version", d.repo+" already holds version "+d.version+": set the next version")
	}
	digest, err := pushSignedBundle(ctx, reg, d.repo, d.version, d.files, sc.Signer, nil)
	if err != nil {
		return block.Ref{}, err
	}
	return block.Ref{Repo: d.repo, Version: d.version, Digest: digest}, nil
}

// draft is the offering c names with c's edit applied to its producers
// file and its version raised: c's version, else the next patch.
func (pl bindingPlanner) draft(ctx context.Context, c block.Change) (bindingDraft, error) {
	caller := BlockCallerOf(ctx)
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, caller.Declare.Registry))
	if registry == "" {
		return bindingDraft{}, refusal.New(refusal.NoRegistry, "--registry", "an offering binding is published to your registry: pass --registry <host/path>")
	}
	d := bindingDraft{repo: path.Join(registry, c.Name)}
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
		err = pl.dropUndeclared(ctx, &d, c.Edit.Set)
	}
	if err != nil {
		return d, refusal.New(refusal.ContractInvalid, producer.OfferingFile, err.Error())
	}
	if err := validBinding(d.files); err != nil {
		return d, refusal.New(refusal.ContractInvalid, DefaultContractPath, err.Error())
	}
	return d, nil
}

// switchesAdapter reports whether set names an adapter of the binding: the
// default, a class's or an environment's (its ref, a class's or the whole
// override), any path but a value.
func switchesAdapter(set map[string]any) bool {
	for k := range set {
		if k == "adapter" || strings.HasPrefix(k, "adapterByClass.") || strings.HasPrefix(k, "adapters.") && !strings.Contains(k, ".values") {
			return true
		}
	}
	return false
}

// dropUndeclared is the one rule of an adapter switch (builder round 10
// B6): the platform values no adapter now bound where they apply declares
// (validation.UndeclaredBindingValues) are removed from d's producers file
// and listed in d.dropped, so a value only the old adapter took never
// refuses the switch. A value the edit itself sets stays, for the check to
// judge; an adapter that does not read drops nothing where it is bound.
func (pl bindingPlanner) dropUndeclared(ctx context.Context, d *bindingDraft, set map[string]any) error {
	if !switchesAdapter(set) {
		return nil
	}
	b, err := producer.ParseBinding(d.files[producer.OfferingFile])
	if err != nil {
		return nil // the kernel refuses a producers file that does not parse
	}
	a := validation.OfferingAdapters{Binding: b, ByRef: map[string]validation.OfferingAdapter{}}
	store := pl.s.store(BlockCallerOf(ctx).Declare)
	for _, ref := range b.AdapterRefs() {
		r := block.ParseRef(contract.TrimOCIScheme(ref))
		if r.Digest == "" {
			continue
		}
		if ab, err := store.Pull(ctx, r.Repo+"@"+r.Digest); err == nil {
			if ad, _, err := validation.ReadOfferingAdapter(ab.Contract, ab.FS); err == nil {
				a.ByRef[ref] = ad
			}
		}
	}
	for _, at := range validation.UndeclaredBindingValues(a) {
		if _, own := set[at]; own {
			continue
		}
		raw, err := producer.SetYAML(d.files[producer.OfferingFile], strings.Split(at, "."), nil)
		if err != nil {
			return err
		}
		d.files[producer.OfferingFile], d.dropped = raw, append(d.dropped, at)
	}
	return nil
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

// current reads into d the newest published version of the offering:
// none, with implements set, starts a new offering.
func (pl bindingPlanner) current(ctx context.Context, c block.Change, d *bindingDraft) error {
	from, _, b, err := newestPublished(ctx, pl.s.store(BlockCallerOf(ctx).Declare), d.repo, AcceptOptions{})
	var r *refusal.Refusal
	switch {
	case err == nil:
		d.from, d.files = from, adapterkit.FilesOf(b.FS)
		d.old = d.files[producer.OfferingFile]
	case !errors.As(err, &r) || r.Code != refusal.NotPublished:
		return refusal.New(refusal.RegistryUnreadable, d.repo, err.Error())
	case c.Edit.Set[implementsPath] == nil:
		return refusal.New(refusal.ArgumentInvalid, "--implements", d.repo+" holds no offering to bind: name the interface a new one implements with --implements <ref>")
	default:
		d.files = map[string][]byte{}
	}
	return nil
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
// says. An unpinned ref is refused: the copy must name what it copies.
func (pl bindingPlanner) implement(ctx context.Context, c block.Change, d *bindingDraft, ref string) error {
	r := block.ParseRef(ref)
	if r.Digest == "" {
		return refusal.New(refusal.OfferingRefNotPinned, implementsPath, ref+" names no digest: pin the interface the offering implements")
	}
	ib, err := pl.s.store(BlockCallerOf(ctx).Declare).Pull(ctx, r.Repo+"@"+r.Digest)
	if err != nil {
		return refusal.New(refusal.RegistryUnreadable, implementsPath, "reading "+ref+": "+err.Error())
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
		d.files[DefaultContractPath] = fmt.Appendf(nil, "pactoVersion: %q\nservice:\n  name: %s\n  version: 1.0.0\n  owner: {team: %s}\n  offering: %s\n"+
			"configurations:\n  - name: %s\n    schema: %s\n    required: true\n",
			contract.Current(), c.Name, cmp.Or(c.Owner, "platform"), c.Name, contract.CoreConfiguration, core)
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
// the digest.
func pushSignedBundle(ctx context.Context, reg publish.Registry, repo, version string, files map[string][]byte, signer signing.Signer, after func(digest string) error) (string, error) {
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
