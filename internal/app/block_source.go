package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/ociindex"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// sourceType is the artifact type of a published data source instance;
// sourcesRepo the repository under the installation's registry that holds
// every instance, tagged <name>.<n>, so the instances list by one tag read
// on every registry.
const (
	sourceType  = "application/vnd.pacto.source.v1+json"
	sourcesRepo = "pacto-sources"
	// annDeleted marks a deleted instance's last version.
	annDeleted = "io.pacto.source.deleted"
)

// sourcePlanner plans the source kind: one data source instance, its
// document in the change's values, checked by block.CheckSource against
// the installation's settings and its other instances, and published as a
// signed artifact pinned by digest.
type sourcePlanner struct{ s *Service }

// Plan checks the instance c names. A delete plans the instance's removal
// (the kernel refused it already when anything uses it).
func (pl sourcePlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	p, _, err := pl.plan(ctx, c)
	return p, err
}

// sourceDraft is what a planned source publishes.
type sourceDraft struct {
	repo, tag string
	body      []byte
	deleted   bool
}

func (pl sourcePlanner) plan(ctx context.Context, c block.Change) (block.Plan, sourceDraft, error) {
	registry := contract.TrimOCIScheme(cmp.Or(c.Registry, BlockCallerOf(ctx).Declare.Registry))
	if registry == "" {
		return block.Plan{}, sourceDraft{}, refusal.New(refusal.NoRegistry, "--registry", "a source is published to your registry: pass --registry <host/path>")
	}
	if !contract.ValidSlug(c.Name) {
		return block.Plan{}, sourceDraft{}, refusal.New(refusal.NameInvalid, "name", fmt.Sprintf("%q is no source name: name it in lower-case letters, digits and dashes", c.Name))
	}
	repo := path.Join(registry, sourcesRepo)
	all, head, err := pl.s.sourceInstances(ctx, repo)
	if err != nil {
		return block.Plan{}, sourceDraft{}, refusal.New(refusal.RegistryUnreadable, repo, "the data sources could not be read: "+err.Error())
	}
	d := sourceDraft{repo: repo, tag: c.Name + "." + strconv.Itoa(head[c.Name]+1), deleted: c.Action == block.ActionDelete, body: []byte("{}")}
	p := block.Plan{Name: c.Name}
	if i := slices.IndexFunc(all, func(x block.Source) bool { return x.Name == c.Name }); d.deleted && i >= 0 {
		p.NeedsPerson, p.Notes = block.SourcePerson(all[i], all), childReleaseNotes(all[i])
	}
	if !d.deleted {
		var values map[string]any
		if c.Edit != nil {
			values = c.Edit.Values
		}
		src := block.Source{Name: c.Name, Doc: values}
		refused, person := block.CheckSource(src, all, BlockCallerOf(ctx).Facts)
		p.NeedsPerson = person
		if len(refused) > 0 {
			p.Refusals = refused
			return p, d, &refused[0]
		}
		d.body, _ = json.Marshal(values) // plain data
	}
	p.Declarations = d.body
	p.IntentDigest = filesDigest(map[string][]byte{d.tag: d.body, "deleted": []byte(strconv.FormatBool(d.deleted))})
	return p, d, nil
}

// childReleaseNotes is what deleting a child installation's source leaves
// for a person to release in the child (KB-S14-4): the fleet-read token it
// minted for this parent, which reads until it is revoked or expires, and
// the catalogs this installation imported from it. Any other source leaves
// nothing.
func childReleaseNotes(s block.Source) []block.Note {
	if s.Type() != fleet.SourceKindInstallation {
		return nil
	}
	ref, _ := s.Doc["token"].(map[string]any)
	sec, _ := ref["secretKeyRef"].(map[string]any)
	name, _ := sec["name"].(string)
	catalogs := "the catalogs it published (this source names none under catalogs)"
	if names := stringsOf(s.Doc["catalogs"]); len(names) > 0 {
		catalogs = strings.Join(names, ", ")
	}
	return []block.Note{
		{Code: refusal.DestructiveNeedsPerson, Path: "token", Message: "this installation stops reading child " + s.Name +
			", but the fleet-read token in Secret " + name + " reads its fleet until it expires, at most 24 hours after the child last renewed it",
			Next: "in the child, unset dashboard.auth.tokenSignIn.fleetReadSecret so it renews the token no more, then delete Secret " + name},
		{Code: refusal.DestructiveNeedsPerson, Path: "catalogs", Message: "the catalogs this installation imported from child " + s.Name +
			" stay in blocks.catalogs and their blocks stay accepted", Next: "remove " + catalogs + " from blocks.catalogs"},
	}
}

// stringsOf is the strings of a decoded JSON array; anything else is none.
func stringsOf(v any) []string {
	var out []string
	items, _ := v.([]any)
	for _, i := range items {
		if s, ok := i.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// Publish writes the planned instance as its next version, signed, and
// answers it pinned by digest. An unsigned source is never written.
func (pl sourcePlanner) Publish(ctx context.Context, p block.Plan, a block.Approval) (block.Ref, error) {
	now, d, err := pl.plan(ctx, p.Change)
	if err != nil {
		return block.Ref{}, err
	}
	if now.IntentDigest != p.IntentDigest {
		return block.Ref{}, refusal.New(refusal.PlanStale, "--plan", "the sources changed since the plan was reviewed (now "+now.IntentDigest+"): plan again")
	}
	c, err := pl.s.declareSigner(ctx, BlockCallerOf(ctx).Declare.Signing, a.Agent)
	if err != nil {
		return block.Ref{}, err
	}
	if c.Source == signerNone {
		return block.Ref{}, refusal.New(refusal.SignerUnverified, "--sign-key", "a source is published signed: log in or pass --sign-key")
	}
	ann := map[string]string{ociindex.AnnAction: "source", ociindex.AnnActor: c.Identity.Subject, ociindex.AnnObject: p.Change.Name}
	if a.OnBehalfOf != "" {
		ann["io.pacto.onBehalfOf"] = a.OnBehalfOf
	}
	if d.deleted {
		ann[annDeleted] = "true"
	}
	reg := pl.s.env().publishRegistry()
	digest, err := reg.Write(ctx, d.repo, publish.Blob(sourceType, d.body, ann))
	if err == nil {
		err = publish.SignDigest(ctx, reg, c.Signer, d.repo, digest)
	}
	if err == nil {
		err = reg.Tag(ctx, d.repo, digest, d.tag)
	}
	if err != nil {
		return block.Ref{}, refusal.New(refusal.RegistryUnreadable, d.repo, "writing source "+d.tag+": "+err.Error())
	}
	return block.Ref{Repo: d.repo, Version: d.tag, Digest: digest}, nil
}

// sourceInstances are the instances repo holds, each at its newest version
// (a deleted one left out), and the newest version number per name. A
// repository past block.MaxSources names is read in part: an error, never
// a shorter list.
func (s *Service) sourceInstances(ctx context.Context, repo string) ([]block.Source, map[string]int, error) {
	reg := s.store(BlockCallerOf(ctx).Declare)
	tags, err := reg.Tags(ctx, repo)
	if err != nil {
		return nil, nil, err
	}
	head := map[string]int{}
	for _, t := range tags {
		name, n, ok := strings.Cut(t, ".")
		if v, err := strconv.Atoi(n); ok && err == nil && v > head[name] {
			head[name] = v
		}
	}
	if len(head) > block.MaxSources {
		return nil, nil, fmt.Errorf("%d sources, more than the %d one check reads", len(head), block.MaxSources)
	}
	out := []block.Source{}
	for name, n := range head {
		src, err := s.readSource(ctx, reg, repo, name+"."+strconv.Itoa(n))
		if err != nil {
			return nil, nil, err
		}
		if src != nil {
			out = append(out, *src)
		}
	}
	slices.SortFunc(out, func(a, b block.Source) int { return strings.Compare(a.Name, b.Name) })
	return out, head, nil
}

// readSource reads the instance tag names; nil when it is deleted.
func (s *Service) readSource(ctx context.Context, reg publish.Registry, repo, tag string) (*block.Source, error) {
	h, err := reg.Head(ctx, repo+":"+tag)
	if err != nil || h == nil {
		return nil, fmt.Errorf("reading %s:%s: %v", repo, tag, err)
	}
	raw, ann, err := reg.Layer(ctx, repo, h.Digest)
	if err != nil {
		return nil, err
	}
	if ann[annDeleted] == "true" {
		return nil, nil
	}
	name, _, _ := strings.Cut(tag, ".")
	src := &block.Source{Name: name, Digest: h.Digest}
	if err := json.Unmarshal(raw, &src.Doc); err != nil {
		return nil, fmt.Errorf("%s:%s is no source document: %w", repo, tag, err)
	}
	return src, nil
}

// sourceUses is who uses the source r names: the facts the installation's
// registry and instances give. ponytail: the Stages' trusted CI identities,
// the gates' sources and the delivery clusters are not read yet, so a CI,
// Grafana, cost or applier source reads as in use for all anyone knows;
// read them from the delivery Stages when a delete of those must pass.
func (s *Service) sourceUses(ctx context.Context, r block.Ref) ([]block.Use, error) {
	registry := path.Dir(r.Repo)
	if registry == "." {
		registry = contract.TrimOCIScheme(BlockCallerOf(ctx).Declare.Registry)
	}
	repo := path.Join(registry, sourcesRepo)
	all, _, err := s.sourceInstances(ctx, repo)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(x block.Source) bool { return x.Name == path.Base(r.Repo) })
	if i < 0 {
		return nil, fmt.Errorf("%s holds no source %s", repo, path.Base(r.Repo))
	}
	return block.SourceUses(all[i], block.SourceUseFacts{Registry: registry, Sources: all})
}

// listSources is one page of the data source instances <registry>/pacto-sources
// holds, by name from the cursor (a position), each at its newest version
// with its document as source.json: instances, never one row per type.
func (s *Service) listSources(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	registry := contract.TrimOCIScheme(cmp.Or(q.Registry, BlockCallerOf(ctx).Declare.Registry))
	if registry == "" {
		return block.ListPage{}, refusal.New(refusal.NoRegistry, "--registry", "the data sources are read from your registry: pass --registry <host/path>")
	}
	repo := path.Join(registry, sourcesRepo)
	all, head, err := s.sourceInstances(ctx, repo)
	if err != nil {
		return block.ListPage{Partial: "the data sources could not be read: " + err.Error()}, nil
	}
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(all) {
		return block.ListPage{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("cursor %q is no position in these %d sources: pass the next a page answered", q.Cursor, len(all)))
	}
	end := min(start+q.Limit, len(all))
	page := block.ListPage{AsOf: s.env().now().UTC().Format(time.RFC3339)}
	if end < len(all) {
		page.Next = strconv.Itoa(end)
	}
	for _, src := range all[start:end] {
		doc, _ := json.Marshal(src.Doc) // plain data
		page.Blocks = append(page.Blocks, block.Block{Kind: block.KindSource, Name: src.Name,
			Ref:   block.Ref{Repo: src.Name, Version: src.Name + "." + strconv.Itoa(head[src.Name]), Digest: src.Digest},
			Files: map[string][]byte{"source.json": doc}})
	}
	return page, nil
}
