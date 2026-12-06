package delivery

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v4/pkg/producer"
	"github.com/trianalab/pacto/v4/pkg/refusal"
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
// envFrom secretRef entries for secrets to one container of workload. Nil
// when there is no Secret. The patch is JSON, which is YAML, encoded with
// sorted keys, so the same input always gives the same bytes.
//
// containers are the names of the workload's containers as the version
// renders them (WorkloadContainers). The patch names a container the
// workload has, so the merge, keyed on name, never adds one with no image:
// the only container whatever its name, else the one named like the
// service. Several containers and none of that name is
// ConnectionContainerAmbiguous; containers Pacto could not read give no
// patch.
//
// ponytail: envFrom has no merge key, so the patch replaces the container's
// own envFrom. Merge it if a workload carries one.
func ConnectionPatch(svc ServiceRef, workload WorkloadRef, containers, secrets []string) (map[string]any, *refusal.Refusal) {
	if len(secrets) == 0 || len(containers) == 0 {
		return nil, nil
	}
	name := svc.Name
	switch {
	case len(containers) == 1:
		name = containers[0]
	case !slices.Contains(containers, name):
		return nil, refusal.New(refusal.ConnectionContainerAmbiguous, "spec.template.spec.containers", fmt.Sprintf(
			"%s %s has containers %s and none is named %s, so Pacto cannot tell which one takes the connection Secrets %s: "+
				"rename that container to %s", workload.Kind, workload.Name, strings.Join(containers, ", "), svc.Name,
			strings.Join(secrets, ", "), svc.Name)).WithSubject(workload.Kind + " " + workload.Name)
	}
	from := make([]any, len(secrets))
	for i, s := range secrets {
		from[i] = map[string]any{"secretRef": map[string]any{"name": s}}
	}
	patch, _ := json.Marshal(map[string]any{ // plain maps and strings: Marshal cannot fail
		"apiVersion": "apps/v1", "kind": workload.Kind, "metadata": map[string]any{"name": workload.Name},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{
			"containers": []any{map[string]any{"name": name, "envFrom": from}}}}},
	})
	return map[string]any{"patch": string(patch), "target": map[string]any{"kind": workload.Kind, "name": workload.Name}}, nil
}

// WorkloadContainers are the names of the containers of workload, in order,
// as the version in inspected renders it into its namespace: nil when in
// holds no plain document of it, or one with a container with no name.
//
// ponytail: reads spec.template, as ConnectionPatch writes it; a CronJob
// nests its template deeper and reads none.
func WorkloadContainers(in ManifestInspection, workload WorkloadRef) []string {
	doc, _ := in.Doc(ManifestObject{Kind: workload.Kind, Namespace: in.Namespace, Name: workload.Name})
	list, _ := field(doc, "spec", "template", "spec", "containers").([]any)
	var out []string
	for _, c := range list {
		m, _ := c.(map[string]any)
		name, _ := m["name"].(string)
		if name == "" {
			return nil
		}
		out = append(out, name)
	}
	return out
}
