package delivery

import (
	"encoding/json"
	"slices"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// ConnectionSecrets are the connection Secrets, sorted, that the claims of
// rev give its workload in env: one per configuration that names an
// offering, in the Stage's namespace and named like the resource
// (ResourceName). An offering whose producers file gives an identity output
// and no keys gives none, and neither does a control-plane offering, whose
// keys land in its secrets-store. A revision that cannot be read gives none.
func ConnectionSecrets(svc ServiceRef, rev Revision, env string) []string {
	reqs, _ := provisionRequests(rev, env)
	var out []string
	for name, r := range reqs {
		if r == nil || !givesKeys(r.binding) {
			continue
		}
		out = append(out, ResourceName(svc.Domain, svc.Name, name, env))
	}
	slices.Sort(out)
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
// the only patch mediation accepts there: a strategic-merge patch adding
// envFrom secretRef entries for secrets to the container named like the
// service in workload. Nil when there is no Secret. The patch is JSON, which
// is YAML, encoded with sorted keys, so the same input always gives the
// same bytes.
//
// ponytail: the container is the one named like the service (a contract
// names no container); envFrom has no merge key, so the patch replaces
// that container's own envFrom. Read the first container's name and merge
// its envFrom if a workload carries one.
func ConnectionPatch(svc ServiceRef, workload WorkloadRef, secrets []string) map[string]any {
	if len(secrets) == 0 {
		return nil
	}
	from := make([]any, len(secrets))
	for i, s := range secrets {
		from[i] = map[string]any{"secretRef": map[string]any{"name": s}}
	}
	patch, _ := json.Marshal(map[string]any{ // plain maps and strings: Marshal cannot fail
		"apiVersion": "apps/v1", "kind": workload.Kind, "metadata": map[string]any{"name": workload.Name},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{
			"containers": []any{map[string]any{"name": svc.Name, "envFrom": from}}}}},
	})
	return map[string]any{"patch": string(patch), "target": map[string]any{"kind": workload.Kind, "name": workload.Name}}
}
