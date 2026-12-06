package detection

import (
	"context"
	"maps"
	"slices"

	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/xrdoffering"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
)

// providerConfigs reads the ProviderConfigs the targets of the environment
// offerings in the cluster map to: the XRDs annotated
// envoffering.AnnotationProduces name their kinds through the parameters
// they mark envoffering.KeywordProviderConfig, and each kind whose resource
// is in Readers.ProviderConfigResources is listed for its
// spec.credentials.source only, never a Secret. It returns the rows, at
// most envoffering.MaxProviderConfigs, and the kinds listed in full; a kind
// the operator may not or could not list, or one past the bound, is not
// listed in full, so its targets read unknown. Nothing is read without a
// configured resource.
func (d *Detector) providerConfigs(ctx context.Context) ([]envoffering.ProviderConfigRow, []string) {
	if len(d.Readers.ProviderConfigResources) == 0 {
		return nil, nil
	}
	targets := map[string]envoffering.Target{}
	err := d.listAll(ctx, xrdGVK, func(u *unstructured.Unstructured) {
		if u.GetAnnotations()[envoffering.AnnotationProduces] != envoffering.ProducesCluster {
			return
		}
		doc, err := xrdoffering.SpecSchema(u)
		if err != nil {
			return // serves no referenceable version: no offering, no target
		}
		ts, _ := envoffering.TargetParameters(doc) // an open mark is refused at acceptance
		for _, t := range ts {
			targets[envoffering.KindOf(t.APIVersion, t.Kind)] = t
		}
	})
	if err != nil {
		return nil, nil
	}
	var rows []envoffering.ProviderConfigRow
	var kinds []string
	for _, kind := range slices.Sorted(maps.Keys(targets)) {
		t := targets[kind]
		if d.providerConfigKind(ctx, t, &rows) {
			kinds = append(kinds, kind)
		}
	}
	return rows, kinds
}

// providerConfigKind appends to rows the ProviderConfigs of t's kind and
// reports whether it listed that kind in full. A kind no API serves is
// listed in full with none, when its group is configured.
func (d *Detector) providerConfigKind(ctx context.Context, t envoffering.Target, rows *[]envoffering.ProviderConfigRow) bool {
	gv, err := schema.ParseGroupVersion(t.APIVersion)
	if err != nil {
		return false
	}
	gvk := gv.WithKind(t.Kind)
	mapping, err := d.Writer.RESTMapper().RESTMapping(gvk.GroupKind(), gvk.Version)
	switch {
	case meta.IsNoMatchError(err):
		return slices.ContainsFunc(d.Readers.ProviderConfigResources, func(r schema.GroupResource) bool { return r.Group == gv.Group })
	case err != nil || !slices.Contains(d.Readers.ProviderConfigResources, mapping.Resource.GroupResource()):
		return false
	}
	full := true
	err = d.listAll(ctx, gvk, func(u *unstructured.Unstructured) {
		if len(*rows) == envoffering.MaxProviderConfigs {
			full = false
			return
		}
		source, _, _ := unstructured.NestedString(u.Object, "spec", "credentials", "source")
		*rows = append(*rows, envoffering.ProviderConfigRow{APIVersion: t.APIVersion, Kind: t.Kind, Name: u.GetName(), Source: source,
			Federation: envoffering.FederationOf(source), StaticAllowed: slices.Contains(d.Readers.AllowStaticCredentials, u.GetName())})
	})
	return err == nil && full
}
