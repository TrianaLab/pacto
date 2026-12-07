package app

import (
	"context"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/oci"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
			r, ok := refusal.As(err)
			if !ok {
				r = refusal.New(refusal.RegistryUnreadable, "ref", err.Error())
			}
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
