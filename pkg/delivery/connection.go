package delivery

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/anypath"
	"github.com/trianalab/pacto/v5/pkg/producer"
	"github.com/trianalab/pacto/v5/pkg/refusal"
)

// Connection is one connection a claim gives its workload: the Secret its
// offering's outputs declare (producer.Outputs), in the Stage's namespace,
// and each key the workload reads from it as an environment variable.
type Connection struct {
	Secret string          `json:"secret" doc:"The Secret, in the Stage's namespace, the offering's outputs declare"`
	Keys   []ConnectionKey `json:"keys,omitempty" doc:"Each key the workload reads, the Secret key it is read from and the environment variable it lands in, which the configuration's env may rename"`
}

// ConnectionKey is one key the workload reads, named as the offering's
// outputs.keys names it, the key of the Secret it is read from and the
// environment variable it lands in: as the configuration's env names it,
// else EnvName.
type ConnectionKey struct {
	Name string `json:"name" doc:"The key the workload reads, as outputs.keys names it"`
	Key  string `json:"key" doc:"The key of the Secret it is read from"`
	// Env is the environment variable the key lands in: the configuration's
	// env for Name, else EnvName of the configuration and Name. Optional only so an Operation recorded before
	// it was named still validates.
	// +optional
	Env string `json:"env,omitempty" doc:"The environment variable the key lands in: the configuration's env for it, else the configuration name and the key in upper snake case, joined by _"`
}

// envUnsafe is a run of characters an environment variable name in upper
// snake case does not hold.
var envUnsafe = regexp.MustCompile(`[^A-Z0-9]+`)

// EnvName is the environment variable the key of a configuration's
// connection lands in: the configuration name, then the key, each in upper
// snake case (upper case, each run of other characters one _), joined by _.
// database and uri give DATABASE_URI; backups and AWS_ENDPOINT_URL give
// BACKUPS_AWS_ENDPOINT_URL. The prefix is the configuration, not the
// offering: a contract names each configuration once
// (DUPLICATE_CONFIGURATION_NAME), so two configurations of one offering (two
// databases) never land in the same variable, and neither does a key two
// offerings share (password).
//
// ponytail: names are not checked against each other, so configuration a-b
// key c and configuration a key b-c both give A_B_C. Refuse that pair if a
// contract ever holds it.
func EnvName(configuration, key string) string {
	snake := func(s string) string { return strings.Trim(envUnsafe.ReplaceAllString(strings.ToUpper(s), "_"), "_") }
	return snake(configuration) + "_" + snake(key)
}

// connectionOf is the connection a claim of resource for configuration
// gives its workload through the producers file b: nil when its outputs
// declare no Secret for the workload (producer.Binding.WorkloadSecret). Its
// keys are each key of outputs.keys, then each key keyMap renames that they
// leave out, sorted (an adapter's keyMap may rename a key of its interface
// its own outputs.keys leaves out), each read from the Secret key keyMap
// maps it from, itself otherwise, and landing in the variable env (the
// configuration's env) names it, else EnvName.
func connectionOf(b *producer.Binding, resource, configuration string, env map[string]string) *Connection {
	secret, ok := b.WorkloadSecret(resource)
	if !ok {
		return nil
	}
	c := &Connection{Secret: secret}
	for _, k := range b.WorkloadKeys() {
		c.Keys = append(c.Keys, ConnectionKey{Name: k, Key: cmp.Or(b.Outputs.KeyMap[k], k), Env: cmp.Or(env[k], EnvName(configuration, k))})
	}
	return c
}

// Connections are the connections, sorted by Secret, that the claims of rev
// give its workload in env: one per configuration whose offering's outputs
// declare keys and the Secret they land in, each key named as the
// configuration's env maps it. An offering that declares none
// (producer.Binding.UndeclaredOutputs, ConnectionOutputsUndeclared) gives
// no connection, and neither does one whose outputs are an identity or a
// secrets-store, nor a part (Parts): its keys reach only its head's
// adapter. unread says why Pacto cannot tell them all, "" when it read
// every claim: a revision or an offering that cannot be read never reads as
// one that gives no connection.
func Connections(svc ServiceRef, rev Revision, env string) (conns []Connection, unread string) {
	reqs, unknown := provisionRequests(rev, env)
	parts := partsOf(reqs)
	for name, r := range reqs {
		if r == nil || isPart(parts, name) {
			continue
		}
		if c := connectionOf(r.binding, ResourceName(svc.Domain, svc.Name, name, env), name, r.env); c != nil {
			conns = append(conns, *c)
		}
	}
	slices.SortFunc(conns, func(a, b Connection) int { return strings.Compare(a.Secret, b.Secret) })
	return conns, strings.Join(unknown, ", ")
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
// the only patch mediation accepts there: a strategic-merge patch giving one
// container of workload, at the pod template of its kind, each connection:
// an env entry per key, named by the key's Env (EnvName) and read with
// valueFrom.secretKeyRef from the Secret's key, and a pod volume named like
// the Secret whose items project each Secret key at the key's own name, for
// a workload that mounts it. Never envFrom: it would give every key of the
// Secret, unprefixed, so two offerings' password would collide, and envFrom
// prefix cannot upper-case a key such as uri. Nil when there is no
// connection. The patch is JSON, which is YAML, encoded with sorted keys,
// so the same input always gives the same bytes.
//
// containers are the names of the workload's containers as the version
// renders them (WorkloadContainers). The patch names a container the
// workload has, so the merge, keyed on name, never adds one with no image:
// the only container whatever its name, else the one named like the
// service. Several containers and none of that name is
// ConnectionContainerAmbiguous; no container, or a kind whose pod template
// Pacto does not know, is ConnectionContainersUnread: never a patch left out.
// env and volumes merge by name, so the workload's own entries stay.
func ConnectionPatch(svc ServiceRef, workload WorkloadRef, containers []string, conns []Connection) (map[string]any, *refusal.Refusal) {
	if len(conns) == 0 {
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
			"The %s %s has containers %s and none is named %s, so Pacto cannot tell which one takes the connection Secrets %s: "+
				"rename that container to %s", workload.Kind, workload.Name, strings.Join(containers, ", "), svc.Name,
			secretNames(conns), svc.Name)).WithSubject(workload.Kind + " " + workload.Name)
	}
	container := map[string]any{"name": name}
	spec := map[string]any{"containers": []any{container}}
	var env, volumes []any
	for _, c := range conns {
		items := make([]any, len(c.Keys))
		for i, k := range c.Keys {
			env = append(env, map[string]any{"name": k.Env, "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": c.Secret, "key": k.Key}}})
			items[i] = map[string]any{"key": k.Key, "path": k.Name}
		}
		volumes = append(volumes, map[string]any{"name": volumeName(c.Secret), "secret": map[string]any{"secretName": c.Secret, "items": items}})
	}
	container["env"], spec["volumes"] = env, volumes
	var at any = map[string]any{"spec": spec}
	for i := len(pod.path) - 1; i >= 0; i-- {
		at = map[string]any{pod.path[i]: at}
	}
	doc := at.(map[string]any)
	doc["apiVersion"], doc["kind"], doc["metadata"] = pod.apiVersion, workload.Kind, map[string]any{"name": workload.Name}
	patch, _ := json.Marshal(doc) // plain maps and strings: Marshal cannot fail
	return map[string]any{"patch": string(patch), "target": map[string]any{"kind": workload.Kind, "name": workload.Name}}, nil
}

// volumeName is the pod volume of the connection Secret secret: its name,
// shortened with a hash past the 63 characters a volume name (a DNS label)
// holds, as ResourceName shortens a resource's.
func volumeName(secret string) string {
	if len(secret) <= 63 {
		return secret
	}
	return strings.TrimRight(secret[:54], "-") + "-" + hex8(secret)
}

// secretNames is the Secrets of conns, joined.
func secretNames(conns []Connection) string {
	names := make([]string, len(conns))
	for i, c := range conns {
		names[i] = c.Secret
	}
	return strings.Join(names, ", ")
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
	list, _ := anypath.Get(doc, append(slices.Clone(pod.path), "spec", "containers")...).([]any)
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
// gives no connection, else ConnectionPatch on the container its workload has in
// the inspection inspect reads, called only then. A revision whose Secrets
// Pacto cannot tell is ConnectionContainersUnread, so a connection patch is
// never dropped because a read failed.
func ConnectionPatchOf(svc ServiceRef, workload WorkloadRef, rev Revision, env string,
	inspect func() ManifestInspection) (map[string]any, *refusal.Refusal) {
	conns, unread := Connections(svc, rev, env)
	if unread != "" {
		return nil, refusal.New(refusal.ConnectionContainersUnread, "configurations", "Pacto cannot tell the connection Secrets "+
			short(cmp.Or(rev.Digest, rev.ContractRef))+" gives "+workload.Kind+" "+workload.Name+": "+unread).
			WithSubject(workload.Kind + " " + workload.Name)
	}
	if len(conns) == 0 {
		return nil, nil
	}
	containers, r := WorkloadContainers(inspect(), workload)
	if r != nil {
		return nil, r
	}
	return ConnectionPatch(svc, workload, containers, conns)
}
