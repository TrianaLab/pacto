package app

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// catalogStore holds the imported catalog name: <name>-<n> of
// <registry>/pacto-catalogs, so one tag list names every catalog.
func catalogStore(registry, name string) declStore {
	return declStore{repo: installationRepo(registry, oci.CatalogsRepository), prefix: name + "-", kind: string(block.KindCatalog)}
}

// catalogDocPlanner plans a catalog the installation imports: the document
// plan, named as the change names it, and the catalog read as the listing
// reads it, so a reference the registry does not hold (NotFound), cannot
// read (RegistryUnreadable), whose signature does not carry the identity
// (BlockSignatureUnverified) or that is no catalog pack is refused before
// anything publishes. A delete, which the kernel lets through only while
// nothing imported from the catalog is in use (CatalogInUse), plans the
// empty declaration that removes it.
type catalogDocPlanner struct {
	documentPlanner
	s *Service
}

// Plan is the document plan of c, with the catalog it names read.
func (p catalogDocPlanner) Plan(ctx context.Context, c block.Change) (block.Plan, error) {
	if c.Action == block.ActionDelete || c.Action == block.ActionRetire {
		return removalPlan(c), nil
	}
	out, err := p.documentPlanner.Plan(ctx, c)
	if err != nil || len(out.Refusals) > 0 {
		return out, err
	}
	cat, err := block.ParseCatalog(c.Edit.Values)
	switch {
	case err != nil:
		out.Refusals = append(out.Refusals, *refusal.New(refusal.ArgumentInvalid, "values", "the catalog cannot be judged by: "+err.Error()))
	case cat.Name != c.Name:
		out.Refusals = append(out.Refusals, *refusal.New(refusal.ArgumentInvalid, "name", "the catalog is named "+cat.Name+" in its document and "+c.Name+" in the change: name it once"))
	default:
		if _, err := (blockCatalogs{p.s}).Entries(ctx, cat); err != nil {
			r, _ := refusal.As(err) // Entries refuses every failure it returns
			out.Refusals = append(out.Refusals, *r)
		}
	}
	return out, nil
}

// Publish signs the catalog as the caller and pushes it as the next
// <name>-<n> of <registry>/pacto-catalogs; a delete pushes the empty
// declaration that removes it.
func (p catalogDocPlanner) Publish(ctx context.Context, pl block.Plan, a block.Approval) (block.Ref, error) {
	fresh, err := republish(ctx, p.Plan, pl)
	if err != nil {
		return block.Ref{}, err
	}
	var values map[string]any // a removal publishes the empty declaration
	if pl.Change.Edit != nil {
		values = pl.Change.Edit.Values
	}
	return p.s.publishDeclaration(ctx, catalogStore(pl.Change.Registry, pl.Change.Name), values, fresh.Detail.(DocumentPlan), a)
}

// importedCatalogs lists the newest declaration of every catalog imported
// under q's registry, one block per name, its values as catalog.yaml; a
// removed catalog (the empty declaration) is listed with no values and is
// read as none. With no registry named it is NoRegistry: only the trust
// list's catalogs are read.
func (s *Service) importedCatalogs(ctx context.Context, q block.ListQuery) (block.ListPage, error) {
	repo := installationRepo(q.Registry, oci.CatalogsRepository)
	if repo == "" {
		return block.ListPage{}, refusal.New(refusal.NoRegistry, "registry", "imported catalogs are read from <registry>/pacto-catalogs: "+refusal.NameRegistry)
	}
	r, err := s.writeRepo(nil, repo)
	var tags []string
	if err == nil {
		tags, err = declarationTags(ctx, r, "")
	}
	if err != nil {
		return block.ListPage{}, refusal.New(refusal.RegistryUnreadable, repo, "reading "+repo+": "+err.Error())
	}
	var page block.ListPage
	for _, name := range catalogNames(tags) {
		if q.Limit > 0 && len(page.Blocks) == q.Limit {
			page.Partial = "more catalogs are imported than one page reads"
			break
		}
		values, dgst, err := s.readDeclaration(ctx, catalogStore(q.Registry, name), "")
		if err != nil {
			page.Partial = "reading the catalog " + name + " in " + repo + ": " + refusal.Cause(ctx, err)
			continue
		}
		doc, _ := yaml.Marshal(values) // decoded values always marshal
		page.Blocks = append(page.Blocks, block.Block{Ref: block.Ref{Repo: repo, Digest: dgst}, Kind: block.KindCatalog, Name: name,
			Files: map[string][]byte{"catalog.yaml": doc}})
	}
	return page, nil
}

// catalogNames are the catalog names the <name>-<n> tags carry, sorted.
func catalogNames(tags []string) []string {
	var out []string
	for _, t := range tags {
		i := strings.LastIndex(t, "-")
		if i <= 0 {
			continue
		}
		if _, err := strconv.Atoi(t[i+1:]); err == nil && !slices.Contains(out, t[:i]) {
			out = append(out, t[:i])
		}
	}
	slices.Sort(out)
	return out
}
