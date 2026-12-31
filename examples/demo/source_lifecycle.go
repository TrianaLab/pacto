package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing/fstest"

	"github.com/Masterminds/semver/v3"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/dashboard"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/schemax"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// demoServicePlanner plans, for the tab's kernel, the next version of a
// service the fleet shows that retires it, sets its lifecycle or drops a
// dependency, drafted from its current revision as the app's planner
// drafts it from the newest published one (block.LifecycleDraft). A
// publish answers what a live host answers: a person publishes it from the
// service's folder.
type demoServicePlanner struct {
	q     func() *fleet.Query
	byRef map[string]*contract.Bundle
	// tab names the versions already on their way (tabPublished.taken); nil names none
	tab *tabPublished
}

func (p demoServicePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start == nil && c.Edit != nil && c.Edit.Vulnerability != nil {
		return p.planException(c)
	}
	if c.Preview != "" {
		return p.planPreview(ctx, c)
	}
	if isRequest(c) {
		return p.planRequest(ctx, c)
	}
	if pl, ok, err := demoNewService(c, p.q(), func(ref string) *contract.Bundle { return p.byRef[ref] }); ok {
		if err != nil || c.Edit == nil || len(c.Edit.Set) == 0 {
			return pl, err
		}
		return p.newWithEdit(pl, c)
	}
	if c.Start == nil && envChange(c) {
		return p.planEnvironments(c)
	}
	if c.Start != nil || !block.LifecycleChange(c) {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "start", "the tab plans the lifecycle of a published service, or a request from Offerings; declare an inferred service from its page")
	}
	return p.planLifecycle(c)
}

// planRequest is the plan of a request from Offerings: the request drafted
// over the published bundle of the service c names, held as a live host holds it.
func (p demoServicePlanner) planRequest(ctx context.Context, c block.Change) (block.Plan, error) {
	b := p.bundle(c)
	if b == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the fleet shows no published revision of "+c.Name+" to request for")
	}
	c, err := p.claimParts(c)
	if err != nil {
		return block.Plan{}, err
	}
	pl, err := requestDraft(adapterkit.FilesOf(b.FS), c, p.q().Attachments(), p.tab.takenBy(c.Name))
	if err == nil {
		err = p.heldHost(ctx, pl)
	}
	return pl, err
}

// planLifecycle is the lifecycle draft of the published service c names, at
// a version no release took (untaken).
func (p demoServicePlanner) planLifecycle(c block.Change) (block.Plan, error) {
	raw := p.current(c)
	if raw == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the fleet shows no published revision of "+c.Name+" to change")
	}
	pl, err := block.LifecycleDraft(raw, c, demoNow())
	if err != nil {
		return pl, err
	}
	return p.untaken(pl, c)
}

// newWithEdit is new service pl with c's edit applied as a request is
// (requestDraft): one change that creates the service with its blocks,
// attachments and golden path, as a live host plans a blank start with an
// edit, at the version the new service starts at.
func (p demoServicePlanner) newWithEdit(pl block.Plan, c block.Change) (block.Plan, error) {
	ct, _, err := contract.ParseDocument(pl.Declarations)
	if err != nil {
		return pl, err
	}
	edit := *c.Edit
	var r *refusal.Refusal
	if edit.Set, r = p.q().GatewayAddresses(c.Name, c.Edit.Set); r != nil { // each block through a gateway answers at the new service's address in each environment
		return pl, r
	}
	c.Edit = &edit
	if c, err = p.claimParts(c); err != nil {
		return pl, err
	}
	d, err := requestDraft(pl.Files, c, p.q().Attachments(), nil)
	if err != nil {
		return d, err
	}
	d.Files[contractFile], _ = producer.SetYAML(d.Files[contractFile], []string{"service", "version"}, ct.Service.Version) // the draft parsed: its service is a mapping
	d.Declarations, d.IntentDigest = d.Files[contractFile], filesDigest(d.Files)
	return d, nil
}

// untaken is the lifecycle draft pl of the service c names as the tab
// publishes it: every file of its current bundle with the drafted contract,
// at a version no release took. A version already on its way (payments-
// service 2.2.0 waits at prod and was never published) gives way to the next
// minor after the newest taken one, the bump LifecycleDraft takes over its
// base: a patch would let a POTENTIAL_BREAKING change (a widened range)
// through the version rule the promoter's impact gate holds it to.
func (p demoServicePlanner) untaken(pl block.Plan, c block.Change) (block.Plan, error) {
	ct, _, err := contract.ParseDocument(pl.Declarations)
	if err != nil {
		return pl, err
	}
	next, err := semver.NewVersion(ct.Service.Version)
	if err != nil {
		return pl, err
	}
	var top *semver.Version
	for _, s := range p.tab.takenBy(c.Name) {
		if v, err := semver.NewVersion(s); err == nil && (top == nil || v.GreaterThan(top)) {
			top = v
		}
	}
	files := map[string][]byte{}
	if b := p.bundle(c); b != nil && b.FS != nil {
		files = adapterkit.FilesOf(b.FS)
	}
	files[contractFile] = pl.Declarations
	if top != nil && !next.GreaterThan(top) {
		if files[contractFile], err = producer.SetYAML(pl.Declarations, []string{"service", "version"}, top.IncMinor().String()); err != nil {
			return pl, err
		}
	}
	pl.Declarations, pl.Files, pl.IntentDigest = files[contractFile], files, filesDigest(files)
	return pl, nil
}

// current is the contract text of the current revision of the service c
// names, nil when the tab holds none.
func (p demoServicePlanner) current(c block.Change) []byte {
	if b := p.bundle(c); b != nil {
		return b.RawYAML
	}
	return nil
}

// bundle is the bundle of the newest published release of the service c
// names, nil when the tab holds none. A plan starts from the newest
// published revision, as the app's planner does, never from the one a
// Stage runs: two publishes in a row then take two versions (B3).
func (p demoServicePlanner) bundle(c block.Change) *contract.Bundle {
	if p.q == nil {
		return nil
	}
	key, ok := demoBlockKey(p.q(), c.Kind, c.Name)
	rev := p.q().ProviderCurrentRevision(key)
	if !ok || rev == nil {
		return nil
	}
	return cmp.Or(p.newestRelease(rev.Service), p.byRef[rev.ResolvedRef])
}

// newestRelease is the bundle of service's newest revision that no preview
// published: a preview's prerelease runs in its temporary environment, yet a
// plan starts from the release, as the app's planner reads tags without
// previews (block.WithoutPreviews). Nil when the tab holds none.
func (p demoServicePlanner) newestRelease(service string) *contract.Bundle {
	var best *contract.Bundle
	var top *semver.Version
	for _, b := range p.byRef {
		if b == nil || b.Contract == nil || b.Contract.Service.Name != service {
			continue
		}
		if fleet.TriedVersion(b.Contract.Service.Version) {
			continue
		}
		if v, err := semver.NewVersion(b.Contract.Service.Version); err == nil && (top == nil || v.GreaterThan(top)) {
			best, top = b, v
		}
	}
	return best
}

// bindingDraft is the next patch of the offering c names with the binding
// paths c sets (block.OfferingEditPaths) written on its producers.yaml,
// drafted from the fleet's current revision as the app's binding planner
// drafts it from the newest published one.
func (p demoServicePlanner) bindingDraft(c block.Change) (block.Plan, error) {
	b := p.bundle(c)
	var files map[string][]byte
	var err error
	switch ref, implements := c.Edit.Set["implements"].(string); {
	case c.Edit.Set[block.PartsPath] != nil:
		return p.composed(c, b)
	case b == nil && implements:
		files, err = p.implementing(c, ref)
		if err != nil {
			return block.Plan{}, err
		}
	case b == nil:
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the fleet shows no published revision of "+c.Name+" to bind")
	default:
		files = adapterkit.FilesOf(b.FS)
		var v *semver.Version
		if v, err = semver.NewVersion(b.Contract.Service.Version); err == nil {
			files[contractFile], err = producer.SetYAML(b.RawYAML, []string{"service", "version"}, v.IncPatch().String())
		}
	}
	if err == nil {
		files[producer.OfferingFile], err = producer.EditBinding(files[producer.OfferingFile], c.Edit.Set)
	}
	var dropped []block.Note
	if err == nil {
		files[producer.OfferingFile], dropped = block.DropUndeclared(files[producer.OfferingFile], c.Edit.Set, func(r block.Ref) *contract.Bundle {
			return p.byRef[contract.OCIScheme+r.String()]
		})
	}
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ContractInvalid, producer.OfferingFile, err.Error())
	}
	// D2: the offering's overlays, by the one check every binding planner runs, before the rest of the binding
	if refused := block.DraftOverlayRefusals(files, contractFile); len(refused) > 0 {
		return block.Plan{Name: c.Name, Refusals: refused}, &refused[0]
	}
	// ponytail: only the pin of each adapter is judged; the app also judges coverage and conformance, add both if the demo binds more
	b2, err := producer.ParseBinding(files[producer.OfferingFile])
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ContractInvalid, producer.OfferingFile, err.Error())
	}
	refs := b2.AdapterRefs()
	if _, ok := refs["adapter"]; !ok {
		refs["adapter"] = ""
	}
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		if !strings.Contains(refs[at], "@sha256:") {
			return block.Plan{}, refusal.New(refusal.BlockRefNotPinned, "edit."+at, "the adapter at "+at+" names no digest: bind an adapter reference pinned to its digest")
		}
	}
	return block.Plan{Name: c.Name, Declarations: files[contractFile], Files: files, IntentDigest: filesDigest(files), Notes: dropped}, nil
}

// implementing is a new offering c names that implements the interface ref
// pins, as the app's binding planner drafts it (internal/app,
// bindingPlanner.implement): its own contract, named, versioned and owned
// as c says, and a byte copy of the interface's core. An empty or unpinned
// ref, one the tab holds no interface at, or no owner (the offering's first
// version names its owner) is refused, as the app refuses each.
func (p demoServicePlanner) implementing(c block.Change, ref string) (map[string][]byte, error) {
	switch {
	case strings.TrimSpace(ref) == "":
		return nil, refusal.New(refusal.ParameterRequired, "implements", "The offering implements no interface: import the interface from a reference, or pick another interface.")
	case c.Owner == "":
		return nil, block.OwnerRequiredFirst(c.Name, "offered")
	}
	if !strings.Contains(ref, "@sha256:") {
		return nil, refusal.New(refusal.OfferingRefNotPinned, "implements", "The interface reference "+ref+" names no digest: pin the interface the offering implements")
	}
	ib := p.byRef[contract.OCIScheme+contract.TrimOCIScheme(ref)]
	if ib == nil || ib.Contract.Interface == nil || ib.Contract.SchemaOf(contract.CoreConfiguration) == "" {
		return nil, refusal.New(refusal.AdapterInterfaceMismatch, "implements", "The tab holds no interface "+ref)
	}
	core := ib.Contract.SchemaOf(contract.CoreConfiguration)
	data, err := fs.ReadFile(ib.FS, core)
	if err != nil {
		return nil, refusal.New(refusal.InterfaceInvalid, "implements", "Pacto could not read the core "+core+" of "+ref)
	}
	text := fmt.Sprintf("pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  owner: {team: %s}\n  offering: %s\n  implements:\n    ref: %s\nconfigurations:\n  - name: %s\n    schema: %s\n    required: true\n",
		contract.Current(), c.Name, cmp.Or(c.Version, "1.0.0"), c.Owner, c.Name, ref, contract.CoreConfiguration, core)
	return map[string][]byte{contractFile: []byte(text), core: data}, nil
}

// implementsInterface says c plans an offering that implements an
// interface (Build > Offer something > + New offering, From an interface)
// or a composed offering of offerings (Combine, D3), which the tab lists
// in Offerings once a person publishes it.
func implementsInterface(c block.Change) bool {
	return editsBinding(c) && (c.Edit.Set["implements"] != nil || c.Edit.Set[block.PartsPath] != nil)
}

// composed is the composed offering c names (D3), drafted as the app's
// binding planner drafts it: the parts pinned, judged by the one rule
// (block.ComposeRefusal) over the tab's bundles, written as service.parts
// on the next patch of b, or a new contract owned as c says; it binds no
// adapter.
func (p demoServicePlanner) composed(c block.Change, b *contract.Bundle) (block.Plan, error) {
	parts, err := block.DecodeParts(c.Edit.Set[block.PartsPath])
	if err != nil {
		return block.Plan{}, err
	}
	for i, pt := range parts {
		if !strings.Contains(pt.Ref, "@sha256:") {
			return block.Plan{}, refusal.New(refusal.OfferingRefNotPinned, fmt.Sprintf("parts[%d].ref", i), "The part reference "+pt.Ref+" names no digest: pin the offering")
		}
		parts[i].Ref = contract.OCIScheme + contract.TrimOCIScheme(pt.Ref)
	}
	repo := "" // a new offering: nothing published can hold it yet
	for ref, x := range p.byRef {
		if x.Contract != nil && x.Contract.Service.Name == c.Name && x.Contract.Service.Offering != "" {
			repo = block.ParseRef(contract.TrimOCIScheme(ref)).Repo
		}
	}
	if err := block.ComposeRefusal(repo, parts, p.partReader()); err != nil {
		return block.Plan{}, err
	}
	var raw []byte
	switch {
	case b != nil:
		v, verr := semver.NewVersion(b.Contract.Service.Version)
		if verr != nil {
			return block.Plan{}, refusal.New(refusal.ContractInvalid, contractFile, verr.Error())
		}
		raw, err = producer.SetYAML(b.RawYAML, []string{"service", "version"}, v.IncPatch().String())
	case c.Owner == "":
		return block.Plan{}, block.OwnerRequiredFirst(c.Name, "offered")
	default:
		raw = fmt.Appendf(nil, "pactoVersion: %q\nservice:\n  name: %s\n  version: %s\n  owner: {team: %s}\n  offering: %s\n", contract.Current(), c.Name, cmp.Or(c.Version, "1.0.0"), c.Owner, c.Name)
	}
	if err == nil {
		raw, err = producer.SetYAML(raw, []string{"service", "parts"}, parts)
	}
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ContractInvalid, contractFile, err.Error())
	}
	files := map[string][]byte{contractFile: raw}
	return block.Plan{Name: c.Name, Declarations: raw, Files: files, IntentDigest: filesDigest(files), Parts: block.PartNames(c.Name, raw)}, nil
}

// claimParts is c with each composed offering its add_configuration_refs
// adds claimed part by part, by the one expansion (block.ClaimRefs, D3).
func (p demoServicePlanner) claimParts(c block.Change) (block.Change, error) {
	refs, _ := c.Edit.Set["add_configuration_refs"].([]any)
	out, expanded, err := block.ClaimRefs(refs, p.partReader())
	if err != nil || !expanded {
		return c, err
	}
	edit := *c.Edit
	edit.Set = maps.Clone(edit.Set)
	edit.Set["add_configuration_refs"] = out
	c.Edit = &edit
	return c, nil
}

// partReader reads a pinned part reference from the tab's bundles: its
// contract and its provisioning schema, nil when the tab holds none.
func (p demoServicePlanner) partReader() block.PartReader {
	return func(ref string) (*contract.Contract, schemax.Doc) {
		b := p.byRef[contract.OCIScheme+contract.TrimOCIScheme(ref)]
		if r := block.ParseRef(contract.TrimOCIScheme(ref)); b == nil && r.Digest != "" {
			// the tab keys a bundle with or without its tag: the repository and digest name it either way
			for k, x := range p.byRef {
				if kr := block.ParseRef(contract.TrimOCIScheme(k)); kr.Repo == r.Repo && kr.Digest == r.Digest {
					b = x
					break
				}
			}
		}
		if b == nil {
			return nil, nil
		}
		var doc schemax.Doc
		if s := b.Contract.SchemaOf(contract.CoreConfiguration); s != "" {
			if data, err := fs.ReadFile(b.FS, s); err == nil {
				doc, _ = schemax.Parse(data, s)
			}
		}
		return b.Contract, doc
	}
}

// editsBinding says c sets a path of an offering's binding rather than
// its contract (a summary, an owner or a dropped dependency).
func editsBinding(c block.Change) bool {
	if c.Kind != block.KindOffering || !editsContract(c) {
		return false
	}
	for k := range c.Edit.Set {
		if !slices.Contains(block.ContractEditPaths, k) && !strings.HasPrefix(k, "dependencies.") {
			return true
		}
	}
	return false
}

// filesDigest names a plan by every file it writes, in path order.
func filesDigest(files map[string][]byte) string {
	var all strings.Builder
	for _, k := range slices.Sorted(maps.Keys(files)) {
		all.WriteString(k + "\n" + string(files[k]) + "\n")
	}
	return digestOf(all.String())
}

func (demoServicePlanner) Publish(ctx context.Context, p block.Plan, _ block.Approval) (block.Ref, error) {
	if e := p.Change.Edit; p.Change.Start == nil && e != nil && e.Vulnerability != nil {
		return publishException(ctx, p)
	}
	return block.Ref{}, refusal.New(refusal.ArgumentInvalid, "action", block.LifecycleFromFolder)
}

// demoUses is the tab's in-use reader: who uses a block in the fleet the
// tab shows, as the app reads it from its own (fleet.BlockUses).
func demoUses(q func() *fleet.Query) func(context.Context, block.Kind, block.Ref) ([]block.Use, error) {
	if q == nil {
		return nil
	}
	return func(_ context.Context, kind block.Kind, r block.Ref) ([]block.Use, error) {
		if key, ok := demoServiceKey(q(), path.Base(r.Repo)); ok && kind == block.KindService {
			domain, name := fleet.ParseServiceKey(key)
			r.Repo = path.Join(domain, name)
		}
		uses, err := fleet.BlockUses(q().SnapshotForSerialization(), kind, r)
		if kind == block.KindService && errors.Is(err, fleet.ErrReadInPart) {
			// the tab's fleet is read in part by design (its story shows a mirror's partial answer), yet it holds every
			// service there is: the consumers it shows are all of them, so VersionInUse names one that exists and a
			// service nobody uses retires cleanly
			err = nil
		}
		return uses, err
	}
}

// demoServiceKey is the key of the contracted service the fleet q names
// name, the first by key when two domains share it: the tab's services sit
// in the default domain and one story domain, never under the registry a
// change names. A catalog interface or adapter is no service: postgresql
// names the offering, never the interface it implements.
func demoServiceKey(q *fleet.Query, name string) (fleet.ServiceKey, bool) {
	return demoBlockKey(q, block.KindService, name)
}

// demoRepository is the tab's organization index (block.Options.Repository): the repository a contract block the
// change names lives at, its newest release's, read off the declared block the fleet shows under the name
// (demoBlockKey); "" for a block the fleet holds none of, which the dashboard's registry takes. A plan reads its head
// there and the tab publishes its revision there (requestRevision), so an edit, a request or a preview of a story
// service never lands beside it as a second service of the same name.
func demoRepository(q func() *fleet.Query) func(context.Context, block.Change) string {
	return func(_ context.Context, c block.Change) string {
		if q == nil || !slices.Contains([]block.Kind{block.KindService, block.KindOffering, block.KindGoldenPath, block.KindInterface, block.KindAdapter}, c.Kind) {
			return ""
		}
		key, ok := demoBlockKey(q(), c.Kind, c.Name)
		if !ok {
			return ""
		}
		if rev := q().ProviderCurrentRevision(key); rev != nil {
			repo, _, _ := strings.Cut(strings.TrimPrefix(rev.ResolvedRef, contract.OCIScheme), "@")
			return repo
		}
		return ""
	}
}

// demoBlockKey is the key of the declared block of kind the fleet shows
// under name: an interface or adapter is the service Build classified as
// that kind, any other kind a service it did not, never one only a preview
// tried (fleet ServiceRecord.Tried).
func demoBlockKey(q *fleet.Query, kind block.Kind, name string) (fleet.ServiceKey, bool) {
	canonical := fleet.EntityKind("")
	if kind == block.KindInterface || kind == block.KindAdapter {
		canonical = fleet.EntityKind(kind)
	}
	var keys []fleet.ServiceKey
	for k, s := range q.SnapshotForSerialization().Services {
		if s.Name == name && !s.Inferred() && !s.Tried() && s.Canonical == canonical {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if len(keys) == 0 {
		return "", false
	}
	return keys[0], true
}

// demoContractEdits routes the next version of a published offering or
// golden path that sets its summary or owner, or drops a dependency a golden
// path bundles (edit paths, no start), to the
// tab's lifecycle planner, as the app's planners do (editsContract), and
// every other change of the kind to its own planner. Like the app it keeps
// every other file the block holds in the tab's registry (an offering's
// producers): only its contract changes.
type demoContractEdits struct {
	block.Planner
	edits demoServicePlanner
	held  producerBlocks
}

func editsContract(c block.Change) bool {
	return c.Start == nil && c.Action == "" && c.Edit != nil && len(c.Edit.Set) > 0
}

func (p demoContractEdits) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	switch {
	case editsBinding(c):
		return p.edits.bindingDraft(c)
	case !editsContract(c):
		return p.Planner.Plan(ctx, c)
	}
	pl, err := p.edits.Plan(ctx, c)
	if i := slices.IndexFunc(p.held, func(b block.Block) bool { return b.Kind == c.Kind && b.Name == c.Name }); err == nil && i >= 0 {
		files := maps.Clone(p.held[i].Files)
		maps.Copy(files, pl.Files)
		pl.Files, pl.IntentDigest = files, filesDigest(files)
	}
	return pl, err
}

// demoCanonicalPlanner is the tab's planner of an interface or adapter
// change that sets no edit path: a retire is its next version, as the
// app's canonical planner drafts it; the tab imports nothing and copies no
// catalog, so any other change names the start a live host plans it from.
type demoCanonicalPlanner struct{ life demoServicePlanner }

func (p demoCanonicalPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Start == nil && c.Action == block.ActionRetire {
		return p.life.Plan(ctx, c)
	}
	return block.Plan{}, block.NoStart(c)
}

func (p demoCanonicalPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	if pl.Change.Start == nil && pl.Change.Action == block.ActionRetire {
		return p.life.Publish(ctx, pl, a)
	}
	return block.Ref{}, block.NoStart(pl.Change)
}

// demoBindingNoPublish is why the tab publishes no binding it planned.
const demoBindingNoPublish = "the demo publishes an offering binding only with a person's signature, and nobody signs in the demo"

func (p demoContractEdits) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	if editsBinding(pl.Change) {
		return block.Ref{}, refusal.New(refusal.PersonSigningUnavailable, dashboard.RequestPath, demoBindingNoPublish)
	}
	if editsContract(pl.Change) {
		return p.edits.Publish(ctx, pl, a)
	}
	return p.Planner.Publish(ctx, pl, a)
}

// envChange reports whether c only adds environments or moves a temporary
// one's expiry: what New environment (temporary) and its Change plan
// (audit r2 V05, RC47: every form sends an intent the planner accepts).
func envChange(c block.Change) bool {
	if c.Edit == nil || len(c.Edit.Set) == 0 {
		return false
	}
	for k := range c.Edit.Set {
		if k != "add_environments" && k != "set_environment_expires" {
			return false
		}
	}
	return true
}

// planEnvironments plans environment change c on the service's newest
// published revision: the entries add_environments names appended, or the
// expiry set_environment_expires names moved, at the next patch and at
// pactoVersion 2.6 or newer (an environment with no values file).
func (p demoServicePlanner) planEnvironments(c block.Change) (block.Plan, error) {
	raw := p.current(c)
	if raw == nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "the fleet shows no published revision of "+c.Name+" to change")
	}
	var doc struct {
		PactoVersion string `yaml:"pactoVersion"`
		Service      struct {
			Version string `yaml:"version"`
		} `yaml:"service"`
		Environments []any `yaml:"environments"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return block.Plan{}, err
	}
	envs := doc.Environments
	for _, a := range asList(c.Edit.Set["add_environments"]) {
		m, _ := a.(map[string]any)
		name, _ := m["name"].(string)
		if slices.ContainsFunc(envs, func(e any) bool { x, _ := e.(map[string]any); return x["name"] == name }) {
			return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "add_environments", fmt.Sprintf("environment %q is already declared", name))
		}
		entry := maps.Clone(m)
		delete(entry, "noFile")
		envs = append(envs, entry)
	}
	for _, x := range asList(c.Edit.Set["set_environment_expires"]) {
		m, _ := x.(map[string]any)
		for _, e := range envs {
			if em, _ := e.(map[string]any); em["name"] == m["name"] {
				em["expires"] = m["expires"]
			}
		}
	}
	v, err := semver.NewVersion(doc.Service.Version)
	if err != nil {
		return block.Plan{}, refusal.New(refusal.ArgumentInvalid, "name", "The version "+doc.Service.Version+" is no version Pacto can raise")
	}
	raw, _ = producer.SetYAML(raw, []string{"environments"}, envs)
	raw, _ = producer.SetYAML(raw, []string{"service", "version"}, v.IncPatch().String())
	if contract.Older(doc.PactoVersion, "2.6") {
		raw, _ = producer.SetYAML(raw, []string{"pactoVersion"}, "2.6")
	}
	return p.untaken(block.Plan{Name: c.Name, Declarations: raw}, c)
}

// asList is v as a list, nil when it is none.
func asList(v any) []any { l, _ := v.([]any); return l }

// heldHost judges the drafted contract of pl with the provision gate's host
// rule (delivery.ContractHostRefusal) over the tab's fleet, as the
// installation's plan does (R15-hosts): a host another service, or the
// service in another environment, holds on the same cluster refuses it,
// naming the holder, since the tab's reader sees the whole fleet.
func (p demoServicePlanner) heldHost(ctx context.Context, pl block.Plan) error {
	ct, err := contract.Parse(bytes.NewReader(pl.Files[contractFile]))
	if err != nil {
		return nil // requestDraft encodes the contract it decoded
	}
	fsys := fstest.MapFS{}
	for name, data := range pl.Files {
		fsys[name] = &fstest.MapFile{Data: data}
	}
	refs, _ := validation.ResolveConfigRefs(ctx, ct, fsys, validation.ConfigRefOptions{Resolver: refResolver{byRef: p.byRef}})
	claim := delivery.HostClaim{Service: ct.Service.Name, Domain: contract.OCIDomain(demoRegistry), Viewer: true, Snapshot: p.q().SnapshotForSerialization()}
	if r := delivery.ContractHostRefusal(claim, ct, fsys, refs); r != nil {
		return r
	}
	return nil
}
