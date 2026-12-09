// Package infrainventory is the typed "cluster unchanged" inventory the kind
// graders share: the Crossplane kinds served with the categories composite,
// managed and claim (found once; only composite must be non-empty), every
// object of those kinds plus each XR's composed objects, as (apiVersion,
// kind, namespace, name) to generation and spec digest.
package infrainventory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Kubectl runs kubectl with args for the grader and returns its output (JSON
// when args ask for it). Each grader passes its own, so its tests fake it.
type Kubectl func(ctx context.Context, args ...string) ([]byte, error)

// categories are the Crossplane categories the inventory lists.
var categories = []string{"composite", "managed", "claim"}

// discoveryTries and DiscoveryPoll (a test sets it to 0) bound how long Kinds waits for a
// composite kind to be served: about 60 s, the discovery lag of an
// apiserver that has just restarted (run 10's temp-environment read "no
// XRD is served" while the composite kinds were still there).
var (
	discoveryTries = 12
	DiscoveryPoll  = 5 * time.Second
)

// Kinds are the resources (name.group) the cluster serves with an
// inventory category, read from kubectl api-resources -o wide. While no
// composite kind is served it reads again, up to discoveryTries times; a
// cluster that still serves none, or a call that fails, is an error. No
// claim or managed kind is fine (Crossplane v2 XRs with no provider).
func Kinds(ctx context.Context, kubectl Kubectl) ([]string, error) {
	for try := 1; ; try++ {
		kinds, err := kindsOnce(ctx, kubectl)
		if !errors.Is(err, errNoComposite) || try >= discoveryTries {
			return kinds, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(DiscoveryPoll):
		}
	}
}

// errNoComposite is a cluster that serves no composite kind.
var errNoComposite = errors.New("the cluster serves no composite kind: no XRD is served, so no inventory can say the cluster is unchanged")

// kindsOnce is one read of Kinds.
func kindsOnce(ctx context.Context, kubectl Kubectl) ([]string, error) {
	out, err := kubectl(ctx, "api-resources", "-o", "wide")
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	header := lines[0]
	api, namespaced, cat := strings.Index(header, "APIVERSION"), strings.Index(header, "NAMESPACED"), strings.Index(header, "CATEGORIES")
	if api < 0 || namespaced < api || cat < 0 {
		return nil, fmt.Errorf("kubectl api-resources -o wide printed no APIVERSION, NAMESPACED or CATEGORIES column: %q", header)
	}
	var kinds []string
	composite := false
	for _, l := range lines[1:] {
		if len(l) <= cat {
			continue
		}
		cats := strings.Split(strings.TrimSpace(l[cat:]), ",")
		if !slices.ContainsFunc(cats, func(c string) bool { return slices.Contains(categories, c) }) {
			continue
		}
		composite = composite || slices.Contains(cats, "composite")
		resource := strings.Fields(l)[0]
		if group, _, ok := strings.Cut(strings.TrimSpace(l[api:namespaced]), "/"); ok {
			resource += "." + group
		}
		kinds = append(kinds, resource)
	}
	if !composite {
		return nil, errNoComposite
	}
	return kinds, nil
}

// Object is what the inventory reads of an object.
type Object struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name       string `json:"name"`
		Namespace  string `json:"namespace"`
		Generation int64  `json:"generation"`
	} `json:"metadata"`
	Spec any `json:"spec"`
}

// Key is the object's inventory key, apiVersion/kind/namespace/name.
func (o Object) Key() string {
	return strings.Join([]string{o.APIVersion, o.Kind, o.Metadata.Namespace, o.Metadata.Name}, "/")
}

// Value is the object's inventory value, generation:sha256(spec).
func (o Object) Value() string {
	spec, _ := json.Marshal(o.Spec) //nolint:errchkjson // decoded JSON always marshals; map keys come out sorted
	return fmt.Sprintf("%d:%x", o.Metadata.Generation, sha256.Sum256(spec))
}

// Ref is one composed object an XR names.
type Ref struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Namespace  string `json:"namespace"`
}

// RefsOf are the composed objects raw (an XR) names, in its namespace when
// the reference names none.
func RefsOf(raw json.RawMessage, ns string) []Ref {
	var x struct {
		Spec struct {
			Crossplane struct {
				ResourceRefs []Ref `json:"resourceRefs"`
			} `json:"crossplane"`
		} `json:"spec"`
	}
	_ = json.Unmarshal(raw, &x)
	refs := x.Spec.Crossplane.ResourceRefs
	for i := range refs {
		if refs[i].Namespace == "" {
			refs[i].Namespace = ns
		}
	}
	return refs
}

// Composed are the inventory keys of the objects raw (an XR in ns) names.
func Composed(raw json.RawMessage, ns string) []string {
	var keys []string
	for _, r := range RefsOf(raw, ns) {
		keys = append(keys, strings.Join([]string{r.APIVersion, r.Kind, r.Namespace, r.Name}, "/"))
	}
	return keys
}

// List lists every object of kinds across namespaces, plus the objects each
// one names in spec.crossplane.resourceRefs, keyed by
// apiVersion/kind/namespace/name, valued generation:sha256(spec). A list
// error fails it; a composed object that is gone is left out.
func List(ctx context.Context, kubectl Kubectl, kinds []string) (map[string]string, error) {
	out, err := kubectl(ctx, "get", strings.Join(kinds, ","), "-A", "-o", "json")
	if err != nil {
		return nil, err
	}
	var l struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(out, &l); err != nil {
		return nil, fmt.Errorf("listing %s: %w", strings.Join(kinds, ","), err)
	}
	inv := map[string]string{}
	for _, raw := range l.Items {
		var o Object
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		inv[o.Key()] = o.Value()
		for _, r := range RefsOf(raw, o.Metadata.Namespace) {
			if err := addComposed(ctx, kubectl, inv, r); err != nil {
				return nil, err
			}
		}
	}
	return inv, nil
}

// addComposed adds the composed object r to inv, unless it is gone.
func addComposed(ctx context.Context, kubectl Kubectl, inv map[string]string, r Ref) error {
	resource := r.Kind
	if group, version, ok := strings.Cut(r.APIVersion, "/"); ok {
		resource = r.Kind + "." + version + "." + group
	}
	out, err := kubectl(ctx, "get", resource, r.Name, "-n", r.Namespace, "-o", "json")
	switch {
	case err != nil && strings.Contains(err.Error(), "NotFound"):
		return nil
	case err != nil:
		return err
	}
	var o Object
	if err := json.Unmarshal(out, &o); err != nil {
		return err
	}
	inv[o.Key()] = o.Value()
	return nil
}

// Diff are the keys whose value differs between before and after, or that
// only one holds, sorted.
func Diff(before, after map[string]string) []string {
	var keys []string
	for k, v := range before {
		if after[k] != v {
			keys = append(keys, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}
