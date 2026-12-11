package block

import (
	"context"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// Relation is how Pacto touches an object: it manages it (it wrote it),
// adopted or wrapped it (ownership moved to Pacto), or only observes it.
type Relation string

const (
	RelationManaged  Relation = "managed"
	RelationAdopted  Relation = "adopted"
	RelationWrapped  Relation = "wrapped"
	RelationObserved Relation = "observed"
)

// Relations are the relations in the order surfaces list them.
var Relations = []Relation{RelationManaged, RelationAdopted, RelationWrapped, RelationObserved}

// TouchedObject is one object Pacto touches. Legacy says it still carries
// the old managed-by value (pacto-operator) the operator relabels.
type TouchedObject struct {
	GVK         GVK      `json:"gvk"`
	Namespace   string   `json:"namespace,omitempty"`
	Name        string   `json:"name"`
	Relation    Relation `json:"relation"`
	Block       string   `json:"block,omitempty"`
	Service     string   `json:"service,omitempty"`
	Environment string   `json:"environment,omitempty"`
	// Cluster is the cluster the object lives on, by its id (the
	// kube-system namespace UID), "" when the inventory could not read it.
	Cluster string `json:"cluster,omitempty" doc:"The cluster the object lives on, by its id (the kube-system namespace UID); absent when the inventory could not read it"`
	Legacy  bool   `json:"legacy,omitempty"`
}

// TouchedPage is one page of touched objects, the cursor of the next (""
// at the end) and why the page may miss objects ("" when read whole).
type TouchedPage struct {
	Objects []TouchedObject `json:"objects"`
	Next    string          `json:"next,omitempty"`
	Partial string          `json:"partial,omitempty"`
}

// Inventory lists the objects Pacto touches, one page at a time, filtered
// by ListQuery.Relation. It only reads: nothing it lists is written.
type Inventory interface {
	Touched(ctx context.Context, q ListQuery) (TouchedPage, error)
}

// noInventory is why a kernel with no inventory lists nothing: unknown,
// never an empty complete list.
const noInventory = "no inventory source is configured"

// Touched is one page of the objects Pacto touches, at most MaxListPage,
// narrowed by q's text and environment after the inventory paged it, so a
// narrowed page can hold fewer objects and still name the next.
func (k *Kernel) Touched(ctx context.Context, q ListQuery) (TouchedPage, error) {
	if q.Relation != "" && !slices.Contains(Relations, q.Relation) {
		return TouchedPage{}, refusal.New(refusal.ArgumentInvalid, "relation", "no relation "+string(q.Relation)+": use managed, adopted, wrapped or observed")
	}
	if q.Installation != "" {
		return TouchedPage{Partial: noFederation}, nil
	}
	if k.o.Inventory == nil {
		return TouchedPage{Partial: noInventory}, nil
	}
	if q.Limit <= 0 || q.Limit > MaxListPage {
		q.Limit = MaxListPage
	}
	page, err := k.o.Inventory.Touched(ctx, q)
	page.Objects = slices.DeleteFunc(page.Objects, func(o TouchedObject) bool {
		return !q.named(o.Name) || q.Environment != "" && o.Environment != q.Environment
	})
	return page, err
}

// noFederation is why a listing of another installation's objects lists
// nothing: no federation source reads one, which is unknown, never an
// installation that touches nothing.
// ponytail: this installation's inventory only; a federated read lists a child's objects once its source kind lands (515-S14).
const noFederation = "the objects of another installation are not read: no federation source is configured"
