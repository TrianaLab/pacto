package app

import (
	"cmp"
	"context"
	"encoding/json"
	"reflect"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// The files of an offering that hosts its producer: the definition of the
// composite and the Composition that composes objects from it.
const (
	xrdFile         = "xrd.yaml"
	compositionFile = "composition.yaml"
)

// blockRenderer renders an offering whose bundle hosts its producer: the
// composite the Crossplane adapter writes (the kind xrd.yaml defines, the
// block's labels, its deletion policy and the class's Composition) and the
// objects composition.yaml composes from it, each owned by the composite.
// Any other block it renders nothing for here (block.ErrNotRendered): a
// producer named by ref or observed is rendered where it is installed.
type blockRenderer struct{}

// Render renders b at values.
func (blockRenderer) Render(_ context.Context, b block.Block, values map[string]any) ([]block.Object, error) {
	xrd, comp := firstDoc(b.Files[xrdFile]), firstDoc(b.Files[compositionFile])
	if b.Kind != block.KindOffering || xrd == nil || comp == nil {
		return nil, block.ErrNotRendered
	}
	group, _ := dig(xrd, "spec", "group").(string)
	kind, _ := dig(xrd, "spec", "names", "kind").(string)
	compositionRef := []string{"spec", "crossplane", "compositionRef", "name"}
	if claim, _ := dig(xrd, "spec", "claimNames", "kind").(string); claim != "" {
		kind, compositionRef = claim, []string{"spec", "compositionRef", "name"}
	}
	spec := jsonCopy(values)
	class, _ := spec[schemax.ClassProperty].(string)
	delete(spec, schemax.ClassProperty)
	annotations := map[string]any{block.AnnotationDeletionPolicy: delivery.DeletionOrphan}
	if b.Ref.Digest != "" {
		annotations[block.AnnotationSource] = block.Annotations(b)[block.AnnotationSource]
	}
	composite := block.Object{"apiVersion": group + "/" + xrdVersion(xrd), "kind": kind, "spec": spec,
		"metadata": map[string]any{"name": b.Name, "annotations": annotations,
			"labels": map[string]any{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: b.Name, block.LabelBlockVersion: b.Version}}}
	name, _ := dig(comp, "metadata", "name").(string)
	setAt(composite, compositionRef, cmp.Or(class, name))
	out := []block.Object{composite}
	owner := []any{map[string]any{"apiVersion": composite["apiVersion"], "kind": kind, "name": b.Name, "controller": true}}
	for i, r := range composedResources(comp) {
		obj := jsonCopy(r["base"])
		for _, p := range asList(r["patches"]) {
			pm, _ := p.(map[string]any)
			from, _ := pm["fromFieldPath"].(string)
			to, _ := pm["toFieldPath"].(string)
			if t, _ := pm["type"].(string); from == "" || t != "" && t != "FromCompositeFieldPath" {
				continue
			}
			// ponytail: transforms are not applied, so a mapped value shows raw; apply them when a check reads one.
			if v, ok := valueAt(composite, block.Segments(from)); ok {
				setAt(obj, block.Segments(cmp.Or(to, from)), jsonCopyAny(v))
			}
		}
		rname, _ := r["name"].(string)
		meta, _ := obj["metadata"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
			obj["metadata"] = meta
		}
		meta["name"] = cmp.Or(meta["name"], any(b.Name+"-"+cmp.Or(rname, strconv.Itoa(i))))
		meta["ownerReferences"] = owner
		out = append(out, obj)
	}
	return out, nil
}

// blockApplier dry-runs a render locally: applying next over current
// changes something when an object differs.
// ponytail: a structural compare; a server-side dry run when a cluster client is wired to the kernel.
type blockApplier struct{}

// DryRun says whether applying next over current changes an object.
func (blockApplier) DryRun(_ context.Context, current, next []block.Object) (bool, error) {
	return !reflect.DeepEqual(current, next), nil
}

// firstDoc is the first YAML document of data as a map, nil when it holds
// none.
func firstDoc(data []byte) map[string]any {
	var doc map[string]any
	_ = yaml.Unmarshal(data, &doc) // a file that is no YAML map hosts nothing
	return doc
}

// xrdVersion is the version of xrd a composite is written at: the first
// referenceable one, else the first.
func xrdVersion(xrd map[string]any) string {
	versions := asList(dig(xrd, "spec", "versions"))
	pick := ""
	for _, v := range versions {
		vm, _ := v.(map[string]any)
		name, _ := vm["name"].(string)
		if vm["referenceable"] == true {
			return name
		}
		pick = cmp.Or(pick, name)
	}
	return pick
}

// composedResources are the resources a Composition composes: in its
// pipeline's inputs, or in spec.resources of the legacy form.
func composedResources(comp map[string]any) []map[string]any {
	lists := [][]any{asList(dig(comp, "spec", "resources"))}
	for _, step := range asList(dig(comp, "spec", "pipeline")) {
		lists = append(lists, asList(dig(step, "input", "resources")))
	}
	var out []map[string]any
	for _, l := range lists {
		for _, r := range l {
			if rm, ok := r.(map[string]any); ok && rm["base"] != nil {
				out = append(out, rm)
			}
		}
	}
	return out
}

// dig is the value at keys under v, nil when a key is absent.
func dig(v any, keys ...string) any {
	for _, k := range keys {
		m, _ := v.(map[string]any)
		v = m[k]
	}
	return v
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// jsonCopy is a deep copy of v as a JSON object, empty when v is none.
func jsonCopy(v any) map[string]any {
	out, _ := jsonCopyAny(v).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// jsonCopyAny is a deep copy of v in JSON's types.
func jsonCopyAny(v any) any {
	var out any
	data, _ := json.Marshal(v) // YAML and JSON values always marshal
	_ = json.Unmarshal(data, &out)
	return out
}

// valueAt is the value at segs under node, false when there is none.
func valueAt(node any, segs []string) (any, bool) {
	for _, seg := range segs {
		switch n := node.(type) {
		case map[string]any:
			v, ok := n[seg]
			if !ok {
				return nil, false
			}
			node = v
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(n) {
				return nil, false
			}
			node = n[i]
		default:
			return nil, false
		}
	}
	return node, true
}

// setAt sets v at segs under obj, making the maps and lists on the way: a
// numeric segment indexes a list.
func setAt(obj map[string]any, segs []string, v any) {
	var set func(node any, segs []string) any
	set = func(node any, segs []string) any {
		if len(segs) == 0 {
			return v
		}
		if i, err := strconv.Atoi(segs[0]); err == nil && i >= 0 {
			l, _ := node.([]any)
			for len(l) <= i {
				l = append(l, nil)
			}
			l[i] = set(l[i], segs[1:])
			return l
		}
		m, _ := node.(map[string]any)
		if m == nil {
			m = map[string]any{}
		}
		m[segs[0]] = set(m[segs[0]], segs[1:])
		return m
	}
	set(obj, segs)
}
