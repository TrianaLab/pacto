package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// clusterStep is the kind cluster a scenario runs on (lib.sh
// cluster_start_bg, ensure_cluster, keep_or_teardown):
//
//	kindCluster: {name: NAME, start: true}     start creating it in the background
//	kindCluster: {name: NAME}                  wait for it or create it; sets KUBECONFIG
//	kindCluster: {name: NAME, teardown: true}  delete it, unless it is kept
//
// Config is a kind config, applied only when the cluster is created.
// NoReuse marks a cluster a CI group shares as one the reset deletes rather
// than brings back (a platform install, which a reset to fresh cannot undo).
//
// In a CI group that shares one cluster (PACTO_KIND_SHARED, set by
// scripts/ci/kind-scenario.sh) it writes, once per cluster, the record lib.sh
// _shared_record writes, in the same files and format, so lib.sh
// shared_reset resets it after the scenario; and like _shared_drop_unfit it
// deletes a shared cluster this scenario may not reuse.
type clusterStep struct {
	Name      string `yaml:"name"`
	Config    string `yaml:"config,omitempty"`
	Start     bool   `yaml:"start,omitempty"`
	Teardown  bool   `yaml:"teardown,omitempty"`
	NoReuse   bool   `yaml:"noReuse,omitempty"`
	Namespace string `yaml:"namespace,omitempty"` // named by the teardown when it keeps the cluster
}

func init() { register("kindCluster", func() Typed { return &clusterStep{} }) }

func (c *clusterStep) Validate() []error {
	var errs []error
	if c.Name == "" {
		errs = append(errs, errors.New("kindCluster needs a name"))
	}
	if c.Start && c.Teardown {
		errs = append(errs, errors.New("kindCluster either starts or tears down"))
	}
	return errs
}

func (c *clusterStep) Run(ctx context.Context, r *Runner, s *scope, _ Action) error {
	f, err := s.expandAll([]string{c.Name, c.Config, c.Namespace})
	if err != nil {
		return err
	}
	k := &kindCluster{ctx: ctx, r: r, s: s, name: f[0], config: f[1]}
	switch {
	case c.Teardown:
		k.teardown(f[2])
		return nil
	case c.Start:
		k.start()
		return nil
	}
	return k.ensure(c.NoReuse)
}

// kindCluster is one kind cluster as a step sees it.
type kindCluster struct {
	ctx          context.Context
	r            *Runner
	s            *scope
	name, config string
}

func (k *kindCluster) run(stdin string, argv ...string) Result {
	return k.r.runIn(k.ctx, k.s, "", nil, stdin, argv...)
}

func (k *kindCluster) exists() bool {
	for _, l := range lines(k.run("", "kind", "get", "clusters").Stdout) {
		if l == k.name {
			return true
		}
	}
	return false
}

// create creates the cluster; a half-created one is deleted, so the next
// attempt starts clean.
func (k *kindCluster) create() Result {
	argv := []string{"kind", "create", "cluster", "--name", k.name, "--wait", "90s"}
	if k.config != "" {
		argv = append(argv, "--config", k.config)
	}
	// kind create writes its context into $KUBECONFIG and makes it current:
	// pointed at the scenario's kubeconfig, a second cluster (a member)
	// would take over every later kubectl. It writes a file of its own.
	scratch := "KUBECONFIG=" + filepath.Join(k.s.because("${WORK}"), "kind-create-"+k.name)
	res := k.r.runIn(k.ctx, k.s, "", []string{scratch}, "", argv...)
	if !res.ok() {
		k.delete()
	}
	return res
}

func (k *kindCluster) delete() { k.run("", "kind", "delete", "cluster", "--name", k.name) }

// start begins creating the cluster in the background, so the image builds
// that follow overlap it; ensure waits for it.
func (k *kindCluster) start() {
	k.dropUnfit(true)
	if k.exists() {
		return
	}
	done := make(chan Result, 1)
	// The creation reads a copy of the scope: the actions it overlaps save.
	bg, s := *k, *k.s
	s.saved = maps.Clone(k.s.saved)
	bg.s = &s
	go func() { done <- bg.create() }()
	k.r.clusters[k.name] = done
}

func (k *kindCluster) ensure(noReuse bool) error {
	if done, ok := k.r.clusters[k.name]; ok {
		delete(k.r.clusters, k.name)
		if res := <-done; !res.ok() {
			k.r.printf("%s\n  infra: background cluster creation failed; trying again\n", tail(res.combined(), 2000))
		}
	}
	k.dropUnfit(false)
	if !k.exists() {
		if err := k.r.infra(k.ctx, "create kind cluster "+k.name, k.create); err != nil {
			return err
		}
	}
	// Every scenario reads its own kubeconfig copy, never the caller's
	// current context.
	res := k.run("", "kind", "get", "kubeconfig", "--name", k.name)
	if !res.ok() {
		return fail("kind writes the kubeconfig of %s", res.combined(), k.name)
	}
	path := filepath.Join(k.s.because("${WORK}"), "kubeconfig-"+k.name)
	if err := os.WriteFile(path, []byte(res.Stdout), 0o600); err != nil {
		return err
	}
	k.s.saved["KUBECONFIG"] = path
	if err := k.record(); err != nil {
		return err
	}
	if st := k.state(); noReuse && st != "" {
		return os.WriteFile(filepath.Join(st, "audit"), nil, 0o644)
	}
	return nil
}

// teardown deletes the cluster unless it is kept: a run that failed in CI
// (the diagnostics step reads it next), KEEP_E2E_CLUSTER, or a cluster a CI
// group shares (scripts/ci/kind-scenario.sh resets it instead).
func (k *kindCluster) teardown(ns string) {
	rc := k.s.because("${rc:-0}")
	if v, _ := k.s.lookupOK("CI"); v != "" && rc != "0" {
		k.r.printf("== failed in CI — leaving namespace '%s' in kind cluster '%s' for the diagnostics step ==\n", ns, k.name)
		return
	}
	if v, _ := k.s.lookupOK("KEEP_E2E_CLUSTER"); v != "" {
		kc, _ := k.s.lookupOK("KUBECONFIG")
		k.r.printf("== KEEP_E2E_CLUSTER set — leaving namespace '%s' in kind cluster '%s' for inspection (KUBECONFIG=%s) ==\n", ns, k.name, orDefault(kc, "unset"))
		return
	}
	if !k.shared() {
		k.delete()
	}
}

// --- the shared-cluster record (lib.sh _shared_*) ---------------------------

// sharedVolatile are kept out of the record: events come and go, and the
// endpoints controller writes Endpoints for the Services it reads.
var sharedVolatile = map[string]bool{"events": true, "events.events.k8s.io": true, "endpoints": true, "nodes": true,
	"componentstatuses": true, "certificatesigningrequests.certificates.k8s.io": true}

func (k *kindCluster) shared() bool {
	v, _ := k.s.lookupOK("PACTO_KIND_SHARED")
	return v != ""
}

// state is the record's directory for the cluster now named so (the
// control plane's container id tells a recreated cluster from the one
// recorded); empty when it does not run or no group shares it.
func (k *kindCluster) state() string {
	if !k.shared() {
		return ""
	}
	res := k.run("", "docker", "inspect", "-f", "{{.Id}}", k.name+"-control-plane")
	id := strings.TrimSpace(res.Stdout)
	if !res.ok() || len(id) < 12 {
		return ""
	}
	return filepath.Join(k.s.because("${RUNNER_TEMP:-/tmp}"), "kind-shared", k.name+"-"+id[:12])
}

// configSum is what the record keeps of the kind config: none, or its POSIX
// cksum.
func (k *kindCluster) configSum() string {
	if k.config == "" {
		return "none"
	}
	b, _ := os.ReadFile(k.config)
	return strconv.FormatUint(uint64(cksum(b)), 10)
}

// dropUnfit deletes the shared cluster when this scenario may not reuse it.
// A cluster with no record was created by this scenario and is kept.
func (k *kindCluster) dropUnfit(quiet bool) {
	st := k.state()
	if st == "" {
		return
	}
	cfg, err := os.ReadFile(filepath.Join(st, "config"))
	if err != nil {
		return
	}
	why := ""
	if _, err := os.Stat(filepath.Join(st, "audit")); err == nil {
		why = "its control plane writes an audit log"
	} else if strings.TrimRight(string(cfg), "\n") != k.configSum() {
		why = "this scenario asks for another kind config"
	}
	switch {
	case why != "":
		k.r.printf("  shared cluster %s: created again, %s\n", k.name, why)
		k.delete()
	case !quiet:
		k.r.printf("  shared cluster %s: reused\n", k.name)
	}
}

// record writes what the fresh cluster holds, once per cluster: config is
// written last, so the record is whole once it is there.
func (k *kindCluster) record() error {
	st := k.state()
	if st == "" {
		return nil
	}
	if _, err := os.Stat(filepath.Join(st, "config")); err == nil {
		return nil
	}
	err := os.MkdirAll(st, 0o755)
	objects, listed := k.objects()
	write := func(name, body string) {
		err = errors.Join(err, os.WriteFile(filepath.Join(st, name), []byte(body), 0o644))
	}
	write("objects", objects)
	if !listed {
		k.r.printf("  shared cluster %s: could not list its objects; it will not be reused\n", k.name)
		write("audit", "")
	}
	write("kube-system", k.kubeSystem())
	write("certs.d", k.nodeDirs())
	if b, _ := os.ReadFile(k.config); k.config != "" && bytes.Contains(b, []byte("audit-log-path")) {
		write("audit", "")
	}
	write("config", k.configSum()+"\n")
	return err
}

// objects is one line per object the record counts, NAMESPACE|type/name (-
// for a cluster-scoped one), sorted: every cluster-scoped object and every
// namespaced one no other object owns.
func (k *kindCluster) objects() (string, bool) {
	names := map[string]string{} // group|kind -> the name kubectl deletes it by
	var types []string
	for _, l := range strings.Split(k.run("", "kubectl", "api-resources", "--verbs=list,delete", "--no-headers").Stdout, "\n") {
		// NAME [SHORTNAMES] APIVERSION NAMESPACED KIND
		f := strings.Fields(l)
		if len(f) < 4 {
			continue
		}
		n, g := f[0], f[len(f)-3]
		if i := strings.Index(g, "/"); i >= 0 {
			g = g[:i]
			n += "." + g
		} else {
			g = ""
		}
		if !sharedVolatile[n] {
			names[g+"|"+f[len(f)-1]] = n
			types = append(types, n)
		}
	}
	if len(types) == 0 {
		return "", false
	}
	var list struct {
		Items []sharedObject `json:"items"`
	}
	out := k.run("", "kubectl", "get", strings.Join(types, ","), "-A", "-o", "json").Stdout
	if strings.TrimSpace(out) == "" || json.Unmarshal([]byte(out), &list) != nil {
		return "", false
	}
	seen := map[string]bool{}
	for _, it := range list.Items {
		if l := it.line(names); l != "" {
			seen[l] = true
		}
	}
	return sortedLines(sortedKeys(seen)), true
}

// sharedObject is the part of an object the record reads.
type sharedObject struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name            string            `json:"name"`
		Namespace       string            `json:"namespace"`
		OwnerReferences []any             `json:"ownerReferences"`
		Labels          map[string]string `json:"labels"`
	} `json:"metadata"`
}

// line is the object's record line, empty when the record leaves it out.
func (o sharedObject) line(names map[string]string) string {
	m := o.Metadata
	if m.Namespace != "" && len(m.OwnerReferences) > 0 {
		return ""
	}
	if _, auto := m.Labels["kube-aggregator.kubernetes.io/automanaged"]; auto {
		return ""
	}
	g, _, grouped := strings.Cut(o.APIVersion, "/")
	if !grouped {
		g = ""
	}
	n, ok := names[g+"|"+o.Kind]
	if !ok {
		return ""
	}
	return orDefault(m.Namespace, "-") + "|" + n + "/" + m.Name
}

// kubeSystem is the kube-system ConfigMaps' names and data as
// `jq -S '[.items[] | {name: .metadata.name, data}]'` prints them; empty
// when they cannot be read.
func (k *kindCluster) kubeSystem() string {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Data map[string]string `json:"data"`
		} `json:"items"`
	}
	res := k.run("", "kubectl", "-n", "kube-system", "get", "configmap", "-o", "json")
	if !res.ok() || json.Unmarshal([]byte(res.Stdout), &list) != nil {
		return ""
	}
	out := []map[string]any{}
	for _, it := range list.Items {
		var data any
		if it.Data != nil {
			data = it.Data
		}
		out = append(out, map[string]any{"name": it.Metadata.Name, "data": data})
	}
	return jqPretty(out)
}

// jqPretty is v as jq -S prints it: sorted keys, two-space indent, HTML
// characters as they are, U+007F escaped and U+2028/U+2029 not.
// ponytail: a string holding a literal backslash-u2028 would be unescaped
// too; kube-system ConfigMaps hold none (a miss only costs a recreated
// cluster).
func jqPretty(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v) // maps of strings always encode
	return strings.NewReplacer("\x7f", `\u007f`, `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(b.String())
}

// nodeDirs are the containerd registry directories of each node, "node
// dir" a line, sorted.
func (k *kindCluster) nodeDirs() string {
	var out []string
	for _, node := range strings.Fields(k.run("", "kind", "get", "nodes", "--name", k.name).Stdout) {
		// A fresh node has no certs.d: ls fails and prints nothing.
		for _, d := range strings.Fields(k.run("", "docker", "exec", node, "ls", "/etc/containerd/certs.d").Stdout) {
			out = append(out, node+" "+d)
		}
	}
	sort.Strings(out)
	return sortedLines(out)
}

// sortedLines joins lines, each ending in a newline.
func sortedLines(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return strings.Join(list, "\n") + "\n"
}

// cksum is the POSIX cksum CRC of b (the CRC-32 polynomial 0x04C11DB7, most
// significant bit first, over the bytes then their length).
func cksum(b []byte) uint32 {
	var crc uint32
	step := func(c byte) {
		crc ^= uint32(c) << 24
		for i := 0; i < 8; i++ {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	for _, c := range b {
		step(c)
	}
	for n := len(b); n > 0; n >>= 8 {
		step(byte(n))
	}
	return ^crc
}
