package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// touchedResources are the resources the touched inventory reads: the
// objects the promoter writes.
var touchedResources = []schema.GroupVersionResource{gvrOCIRepository, gvrKustomization, gvrHelmRelease}

// touchedSelectors find an object Pacto wrote: the labelling contract's
// managed-by (the legacy value too) or the promoter's own label.
var touchedSelectors = []string{
	block.LabelManagedBy + " in (" + strings.Join(append([]string{block.ManagedBy}, block.LegacyManagedBy...), ",") + ")",
	delivery.ManagedLabel + "=pacto",
}

// Why a touched page is partial however the cluster answers.
const (
	// ponytail: an offering's composite kind comes from its producer; list composites once a producer names its kind (515-S5b).
	compositesUnlisted = "the composites of offerings are not listed: their kind comes from each offering's producer"
	observedUnlisted   = "observed objects are read by the fleet, which keeps no list of objects"
)

// blockInventory lists the objects Pacto wrote, read with the caller's own
// Kubernetes credentials: the API server's RBAC is the restricted view, so
// a resource the caller cannot list makes the page partial and lists none
// of it.
type blockInventory struct{ s *Service }

// Touched is one page of the objects Pacto wrote, filtered by q.Relation,
// sorted by kind, namespace and name.
func (inv blockInventory) Touched(ctx context.Context, q block.ListQuery) (block.TouchedPage, error) {
	if q.Relation == block.RelationObserved {
		return block.TouchedPage{Partial: observedUnlisted}, nil
	}
	dyn, err := inv.s.env().newDynamic()
	if err != nil {
		return block.TouchedPage{Partial: "no cluster was read: " + refusal.Cause(ctx, err)}, nil
	}
	var objs []block.TouchedObject
	gaps := []string{compositesUnlisted}
	// every object read here lives on the cluster this Pacto reads, named by its id so a surface counts it on that
	// cluster's node; an id that cannot be read leaves the objects unnamed, never placed on another cluster
	uid := ""
	if ns, err := dyn.Resource(gvrNamespaces).Get(ctx, "kube-system", metav1.GetOptions{}); err == nil {
		uid = string(ns.GetUID())
	}
	seen := map[string]bool{}
	for _, gvr := range touchedResources {
		for _, sel := range touchedSelectors {
			list, err := dyn.Resource(gvr).List(ctx, metav1.ListOptions{LabelSelector: sel})
			switch {
			case deliveryOff(err):
				continue // the resource is not installed, so Pacto wrote none
			case apierrors.IsForbidden(err):
				gaps = append(gaps, "you cannot list "+gvr.Resource)
				continue
			case err != nil:
				gaps = append(gaps, "listing "+gvr.Resource+": "+refusal.Cause(ctx, err))
				continue
			}
			for _, o := range list.Items {
				key := gvr.Resource + "/" + o.GetNamespace() + "/" + o.GetName()
				t := touchedOf(o.GetAPIVersion(), o.GetKind(), o.GetNamespace(), o.GetName(), o.GetLabels(), o.GetAnnotations())
				if seen[key] || q.Relation != "" && t.Relation != q.Relation {
					continue
				}
				seen[key] = true
				t.Cluster = uid
				objs = append(objs, t)
			}
		}
	}
	slices.SortFunc(objs, func(a, b block.TouchedObject) int {
		return cmp.Or(strings.Compare(a.GVK.Kind, b.GVK.Kind), strings.Compare(a.Namespace, b.Namespace), strings.Compare(a.Name, b.Name))
	})
	return touchedPage(objs, q, strings.Join(slices.Compact(gaps), "; "))
}

// touchedPage is the page of objs q's cursor and limit name.
func touchedPage(objs []block.TouchedObject, q block.ListQuery, partial string) (block.TouchedPage, error) {
	start, err := strconv.Atoi(cmp.Or(q.Cursor, "0"))
	if err != nil || start < 0 || start > len(objs) {
		return block.TouchedPage{}, refusal.New(refusal.ArgumentInvalid, "cursor",
			fmt.Sprintf("The argument cursor %q is no position in this list of %s: pass the next a page answered", q.Cursor, words.Count(len(objs), "object", "objects")))
	}
	page := block.TouchedPage{Objects: objs[start:], Partial: partial}
	if len(page.Objects) > q.Limit {
		page.Objects, page.Next = page.Objects[:q.Limit], strconv.Itoa(start+q.Limit)
	}
	return page, nil
}

// touchedOf is the touched object an object Pacto wrote reads as: adopted
// or wrapped when its relation annotation says so, wrapped when it carries
// a wrap phase, else managed; legacy while it still carries the old
// managed-by value.
func touchedOf(apiVersion, kind, ns, name string, labels, annotations map[string]string) block.TouchedObject {
	gv, _ := schema.ParseGroupVersion(apiVersion)
	t := block.TouchedObject{GVK: block.GVK{Group: gv.Group, Version: gv.Version, Kind: kind}, Namespace: ns, Name: name,
		Relation: block.RelationManaged, Block: labels[block.LabelBlock], Service: labels[block.LabelService],
		Environment: labels[block.LabelEnvironment], Legacy: slices.Contains(block.LegacyManagedBy, labels[block.LabelManagedBy])}
	if r := block.Relation(annotations[block.AnnotationRelation]); r == block.RelationAdopted || r == block.RelationWrapped {
		t.Relation = r
	} else if _, wrapped := annotations[block.AnnotationWrapPhase]; wrapped {
		t.Relation = block.RelationWrapped
	}
	return t
}
