package delivery

import (
	"cmp"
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
// keys land in its secrets-store. unread says why Pacto cannot tell them all,
// "" when it read every claim: a revision or an offering that cannot be read
// never reads as one that gives no Secret.
func ConnectionSecrets(svc ServiceRef, rev Revision, env string) (secrets []string, unread string) {
	reqs, unknown := provisionRequests(rev, env)
	for name, r := range reqs {
		if r == nil || !givesKeys(r.binding) {
			continue
		}
		secrets = append(secrets, ResourceName(svc.Domain, svc.Name, name, env))
	}
	slices.Sort(secrets)
	return secrets, strings.Join(unknown, ", ")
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

// podTemplates are the workload kinds whose pod template Pacto reads and
// patches: the API version of each and the path to its pod template.
var podTemplates = map[string]struct {
	apiVersion string
	path       []string
}{
	"Deployment":  {"apps/v1", []string{"spec", "template"}},
	"StatefulSet": {"apps/v1", []string{"spec", "template"}},
	"DaemonSet":   {"apps/v1", []string{"spec", "template"}},
	"Job":         {"batch/v1", []string{"spec", "template"}},
	"CronJob":     {"batch/v1", []string{"spec", "jobTemplate", "spec", "template"}},
}

// ConnectionPatch is the one Flux Kustomization patches entry Pacto writes
// in platform mode on the Kustomization it created for a managed Stage, and
// the only patch mediation accepts there: a strategic-merge patch adding
// envFrom secretRef entries for secrets to one container of workload, at the
// pod template of its kind. Nil when there is no Secret. Each entry is
// optional: the claims provision with the same promote, so the pod may start
// before a Secret lands, and an offering whose Composition composes no Secret
// named like the resource must not keep the workload from starting. The patch is JSON,
// which is YAML, encoded with sorted keys, so the same input always gives
// the same bytes.
//
// containers are the names of the workload's containers as the version
// renders them (WorkloadContainers). The patch names a container the
// workload has, so the merge, keyed on name, never adds one with no image:
// the only container whatever its name, else the one named like the
// service. Several containers and none of that name is
// ConnectionContainerAmbiguous; no container, or a kind whose pod template
// Pacto does not know, is ConnectionContainersUnread: never a patch left out.
//
// ponytail: envFrom has no merge key, so the patch replaces the container's
// own envFrom. Merge it if a workload carries one.
func ConnectionPatch(svc ServiceRef, workload WorkloadRef, containers, secrets []string) (map[string]any, *refusal.Refusal) {
	if len(secrets) == 0 {
		return nil, nil
	}
	pod, known := podTemplates[workload.Kind]
	if !known || len(containers) == 0 {
		why := "Pacto does not know where a " + workload.Kind + " holds its pod template"
		if known {
			why = "it lists no container"
		}
		return nil, containersUnread(workload, why)
	}
	name := svc.Name
	switch {
	case len(containers) == 1:
		name = containers[0]
	case !slices.Contains(containers, name):
		return nil, refusal.New(refusal.ConnectionContainerAmbiguous, strings.Join(pod.path, ".")+".spec.containers", fmt.Sprintf(
			"%s %s has containers %s and none is named %s, so Pacto cannot tell which one takes the connection Secrets %s: "+
				"rename that container to %s", workload.Kind, workload.Name, strings.Join(containers, ", "), svc.Name,
			strings.Join(secrets, ", "), svc.Name)).WithSubject(workload.Kind + " " + workload.Name)
	}
	from := make([]any, len(secrets))
	for i, s := range secrets {
		from[i] = map[string]any{"secretRef": map[string]any{"name": s, "optional": true}}
	}
	var at any = map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"name": name, "envFrom": from}}}}
	for i := len(pod.path) - 1; i >= 0; i-- {
		at = map[string]any{pod.path[i]: at}
	}
	doc := at.(map[string]any)
	doc["apiVersion"], doc["kind"], doc["metadata"] = pod.apiVersion, workload.Kind, map[string]any{"name": workload.Name}
	patch, _ := json.Marshal(doc) // plain maps and strings: Marshal cannot fail
	return map[string]any{"patch": string(patch), "target": map[string]any{"kind": workload.Kind, "name": workload.Name}}, nil
}

// containersUnread is the ConnectionContainersUnread finding on workload,
// why naming what Pacto could not read.
func containersUnread(workload WorkloadRef, why string) *refusal.Refusal {
	return refusal.New(refusal.ConnectionContainersUnread, "spec.workload", "Pacto cannot read the containers of "+workload.Kind+" "+
		workload.Name+", so it cannot tell which one takes the connection Secrets: "+why).WithSubject(workload.Kind + " " + workload.Name)
}

// WorkloadContainers are the names of the containers of workload, in order,
// as the version in inspected renders it into its namespace, read at the pod
// template of its kind. A workload Pacto cannot read them from is
// ConnectionContainersUnread, saying why: the version does not apply it,
// it is templated, transformed by a kustomization or written twice, its
// kind holds no pod template Pacto knows, or a container has no name.
func WorkloadContainers(in ManifestInspection, workload WorkloadRef) ([]string, *refusal.Refusal) {
	o := ManifestObject{Kind: workload.Kind, Namespace: in.Namespace, Name: workload.Name}
	pod, known := podTemplates[workload.Kind]
	doc, read := in.Doc(o)
	switch {
	case !known:
		return nil, containersUnread(workload, "Pacto does not know where a "+workload.Kind+" holds its pod template")
	case read:
	case slices.Contains(in.every, o):
		return nil, containersUnread(workload, "the version templates it, transforms it in a kustomization or writes it twice")
	case len(in.Unread) > 0:
		return nil, containersUnread(workload, "Pacto cannot read all the version applies")
	default:
		return nil, containersUnread(workload, "the version does not apply it in "+in.Namespace)
	}
	list, _ := field(doc, append(slices.Clone(pod.path), "spec", "containers")...).([]any)
	var out []string
	for _, c := range list {
		m, _ := c.(map[string]any)
		name, _ := m["name"].(string)
		if name == "" {
			return nil, containersUnread(workload, "a container has no name")
		}
		out = append(out, name)
	}
	return out, nil
}

// ConnectionPatchOf is the connection patch of rev in env: nil when it
// gives no Secret, else ConnectionPatch on the container its workload has in
// the inspection inspect reads, called only then. A revision whose Secrets
// Pacto cannot tell is ConnectionContainersUnread, so a connection patch is
// never dropped because a read failed.
func ConnectionPatchOf(svc ServiceRef, workload WorkloadRef, rev Revision, env string,
	inspect func() ManifestInspection) (map[string]any, *refusal.Refusal) {
	secrets, unread := ConnectionSecrets(svc, rev, env)
	if unread != "" {
		return nil, refusal.New(refusal.ConnectionContainersUnread, "configurations", "Pacto cannot tell the connection Secrets "+
			short(cmp.Or(rev.Digest, rev.ContractRef))+" gives "+workload.Kind+" "+workload.Name+": "+unread).
			WithSubject(workload.Kind + " " + workload.Name)
	}
	if len(secrets) == 0 {
		return nil, nil
	}
	containers, r := WorkloadContainers(inspect(), workload)
	if r != nil {
		return nil, r
	}
	return ConnectionPatch(svc, workload, containers, secrets)
}
