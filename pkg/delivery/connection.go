package delivery

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// Connection is one connection Secret a claim gives its workload, in the
// Stage's namespace and named like the resource (ResourceName): the XR's
// own Secret, which its Composition writes. Keys is set when the adapter the
// claim renders through renames the platform's keys (outputs.keyMap): each
// key the workload reads, under its canonical name, from the platform's
// key. Nil Keys reads every key under its own name.
type Connection struct {
	Secret string
	Keys   []ConnectionKey
}

// ConnectionKey is one connection key the workload reads: its canonical
// name and the platform Secret key it is read from.
type ConnectionKey struct {
	Canonical, Platform string
}

// ConnectionSecrets are the connections, sorted by Secret, that the claims
// of rev give its workload in env: one per configuration that names an
// offering. An offering whose producers file gives an identity output and
// no keys gives none, and neither does a control-plane offering, whose keys
// land in its secrets-store. A revision that cannot be read gives none.
func ConnectionSecrets(svc ServiceRef, rev Revision, env string) []Connection {
	reqs, _ := provisionRequests(rev, env)
	var out []Connection
	for name, r := range reqs {
		if r == nil || !givesKeys(r.binding) {
			continue
		}
		out = append(out, Connection{Secret: ResourceName(svc.Domain, svc.Name, name, env), Keys: connectionKeys(r.binding)})
	}
	slices.SortFunc(out, func(a, b Connection) int { return strings.Compare(a.Secret, b.Secret) })
	return out
}

// connectionKeys is the one mapping of an adapter's outputs.keyMap: each
// connection key b's outputs name, sorted, read from the platform key
// keyMap renames it from (itself otherwise); nil when keyMap renames none,
// so the workload reads the Secret whole.
func connectionKeys(b *producer.Binding) []ConnectionKey {
	if b == nil || len(b.Outputs.KeyMap) == 0 {
		return nil
	}
	names := slices.Concat(b.Outputs.Keys, slices.Collect(maps.Keys(b.Outputs.KeyMap)))
	slices.Sort(names)
	out := make([]ConnectionKey, 0, len(names))
	for _, k := range slices.Compact(names) {
		out = append(out, ConnectionKey{Canonical: k, Platform: cmp.Or(b.Outputs.KeyMap[k], k)})
	}
	return out
}

// givesKeys reports whether an offering with the producers file b (nil for
// none) writes its connection keys to a Secret in the service's namespace.
func givesKeys(b *producer.Binding) bool {
	if b == nil {
		return true
	}
	if b.RendersOn == producer.RendersOnControlPlane {
		return false
	}
	return len(b.Outputs.Keys) > 0 || b.Outputs.Identity == nil
}

// ConnectionPatch is the one Flux Kustomization patches entry Pacto writes
// in platform mode on the Kustomization it created for a managed Stage, and
// the only patch mediation accepts there: a strategic-merge patch giving
// the container named like the service in workload each connection. A
// connection read whole is an envFrom secretRef entry. One whose adapter
// renames keys is read key by key from the XR's own Secret, natively: an
// env var per canonical key (valueFrom.secretKeyRef of the platform key)
// and a pod volume named like the Secret whose items project each platform
// key at its canonical path, for a workload that mounts it. Nil when there
// is no connection. The patch is JSON, which is YAML, encoded with sorted
// keys, so the same input always gives the same bytes.
//
// ponytail: the container is the one named like the service (a contract
// names no container); envFrom has no merge key, so the patch replaces
// that container's own envFrom. Read the first container's name and merge
// its envFrom if a workload carries one.
func ConnectionPatch(svc ServiceRef, workload WorkloadRef, conns []Connection) map[string]any {
	if len(conns) == 0 {
		return nil
	}
	container := map[string]any{"name": svc.Name}
	pod := map[string]any{"containers": []any{container}}
	var from, env, volumes []any
	for _, c := range conns {
		if c.Keys == nil {
			from = append(from, map[string]any{"secretRef": map[string]any{"name": c.Secret}})
			continue
		}
		items := make([]any, len(c.Keys))
		for i, k := range c.Keys {
			env = append(env, map[string]any{"name": k.Canonical, "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": c.Secret, "key": k.Platform}}})
			items[i] = map[string]any{"key": k.Platform, "path": k.Canonical}
		}
		volumes = append(volumes, map[string]any{"name": c.Secret, "secret": map[string]any{"secretName": c.Secret, "items": items}})
	}
	if from != nil {
		container["envFrom"] = from
	}
	if env != nil {
		container["env"], pod["volumes"] = env, volumes
	}
	patch, _ := json.Marshal(map[string]any{ // plain maps and strings: Marshal cannot fail
		"apiVersion": "apps/v1", "kind": workload.Kind, "metadata": map[string]any{"name": workload.Name},
		"spec": map[string]any{"template": map[string]any{"spec": pod}},
	})
	return map[string]any{"patch": string(patch), "target": map[string]any{"kind": workload.Kind, "name": workload.Name}}
}
