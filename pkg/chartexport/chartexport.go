// Package chartexport renders what Pacto installed and governs on a set of
// clusters as one umbrella Helm chart with one subchart per cluster, so the
// installed state is downloadable and reinstallable. It takes objects already
// read (the caller lists them through Pacto's ownership labels) and never
// talks to a cluster. Secret values never reach the chart: each becomes an
// ExternalSecret reading a store path when the cluster holds a secret store
// of Pacto's, else a required value the installer supplies.
package chartexport

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultName is the umbrella chart's name when the caller names none.
const DefaultName = "pacto-installation"

// Cluster is one cluster's objects, as read from its API server.
type Cluster struct {
	// Name is the cluster's display name; it becomes the subchart's name.
	Name    string
	Objects []map[string]any
}

// Missing is a cluster the export could not read, and why.
type Missing struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Chart is a rendered chart: its name, version and files by path from the
// chart root.
type Chart struct {
	Name    string            `json:"name"`
	Version string            `json:"version"`
	Files   map[string][]byte `json:"-"`
	// Clusters are the subcharts, in order.
	Clusters []string `json:"clusters"`
	// Missing are the clusters left out, listed in NOTES.txt.
	Missing []Missing `json:"missing,omitempty"`
	// Objects counts the exported objects, Secrets the Secrets among them.
	Objects int `json:"objects"`
	Secrets int `json:"secrets"`
	// SecretValues are the values the installer supplies, as the helm --set
	// paths <cluster>.secrets.<namespace>/<name>.<key>.
	SecretValues []string `json:"secretValues,omitempty"`
	// StorePaths are the Secrets read from a secret store instead, as the
	// helm --set paths <cluster>.secrets.<namespace>/<name>.path of their
	// store path, which defaults to <namespace>/<name>.
	StorePaths []string `json:"storePaths,omitempty"`
}

// strippedMetadata are the metadata fields the API server assigns: a
// reinstall gets its own.
var strippedMetadata = []string{"uid", "resourceVersion", "managedFields", "generation", "creationTimestamp",
	"generateName", "selfLink", "deletionTimestamp", "deletionGracePeriodSeconds", "ownerReferences", "finalizers"}

// strippedAnnotations are annotations a tool writes about one install. The
// last applied configuration of a Secret holds its values.
var strippedAnnotations = []string{"kubectl.kubernetes.io/last-applied-configuration", "deployment.kubernetes.io/revision",
	"meta.helm.sh/release-name", "meta.helm.sh/release-namespace"}

// Strip is obj without what its cluster assigned: status, server-set
// metadata, the annotations tools write about one install, a Service's
// allocated cluster IPs, a Job's generated selector and labels and the rules
// the aggregation controller fills in an aggregated ClusterRole. obj is changed in place and returned.
func Strip(obj map[string]any) map[string]any {
	delete(obj, "status")
	if obj["kind"] == "ClusterRole" && obj["aggregationRule"] != nil {
		delete(obj, "rules")
	}
	if md, ok := obj["metadata"].(map[string]any); ok {
		for _, f := range strippedMetadata {
			delete(md, f)
		}
		if ann, ok := md["annotations"].(map[string]any); ok {
			for _, a := range strippedAnnotations {
				delete(ann, a)
			}
			if len(ann) == 0 {
				delete(md, "annotations")
			}
		}
	}
	spec, _ := obj["spec"].(map[string]any)
	switch {
	case spec == nil:
	case obj["kind"] == "Service" && spec["clusterIP"] != "None":
		delete(spec, "clusterIP")
		delete(spec, "clusterIPs")
	case obj["kind"] == "Job" && spec["manualSelector"] != true:
		delete(spec, "selector")
		stripJobLabels(obj)
		tmpl, _ := spec["template"].(map[string]any)
		stripJobLabels(tmpl)
	}
	return obj
}

// jobLabels are the labels the API server gives a Job and its pods, naming
// the Job's uid: a reinstall that sends them is refused.
var jobLabels = []string{"controller-uid", "batch.kubernetes.io/controller-uid", "job-name", "batch.kubernetes.io/job-name"}

// stripJobLabels drops jobLabels from obj's metadata.labels.
func stripJobLabels(obj map[string]any) {
	md, _ := obj["metadata"].(map[string]any)
	labels, _ := md["labels"].(map[string]any)
	for _, l := range jobLabels {
		delete(labels, l)
	}
}

// Render builds the umbrella chart name (DefaultName when empty) from
// clusters, listing missing in NOTES.txt. version "" is the installation
// revision: 1.0.0-r<12 hex> of the rendered content, so the same installed
// state always exports under the same version.
func Render(name, version string, clusters []Cluster, missing []Missing) Chart {
	c := Chart{Name: name, Files: map[string][]byte{}, Missing: missing}
	if c.Name == "" {
		c.Name = DefaultName
	}
	umbrella := map[string]any{}
	taken := map[string]bool{}
	for _, cl := range clusters {
		sub := subchartName(cl.Name, taken)
		c.Clusters = append(c.Clusters, sub)
		umbrella[sub] = c.renderCluster(sub, cl.Objects)
	}
	c.Files["values.yaml"] = append([]byte(valuesHeader), marshal(umbrella)...)
	c.Files["templates/NOTES.txt"] = []byte(escape(c.notes()))
	c.Version = version
	if c.Version == "" {
		c.Version = "1.0.0-r" + c.revision()
	}
	var deps []any
	for _, sub := range c.Clusters {
		c.Files["charts/"+sub+"/Chart.yaml"] = chartYAML(sub, c.Version, "What Pacto installed and governs on cluster "+sub, nil)
		deps = append(deps, map[string]any{"name": sub, "version": c.Version})
	}
	c.Files["Chart.yaml"] = chartYAML(c.Name, c.Version, "Everything Pacto installed and governs, one subchart per cluster", deps)
	return c
}

const valuesHeader = "# Every value here is a reference: Secret values are never exported.\n" +
	"# Supply each one at install time, for example with --set-file or a values file kept in your secret store.\n"

// renderCluster writes the subchart sub of objs and returns its values.
func (c *Chart) renderCluster(sub string, objs []map[string]any) map[string]any {
	secrets := map[string]any{}
	names := map[string]bool{}
	stores := secretStores(objs)
	for _, o := range objs {
		Strip(o)
		file, body := c.renderObject(sub, o, secrets, stores)
		for base, n := file, 2; names[file]; n++ {
			file = strings.TrimSuffix(base, ".yaml") + "-" + strconv.Itoa(n) + ".yaml"
		}
		names[file] = true
		c.Files["charts/"+sub+"/"+file] = body
		c.Objects++
	}
	values := map[string]any{"secrets": secrets}
	c.Files["charts/"+sub+"/values.yaml"] = append([]byte(valuesHeader), marshal(values)...)
	return values
}

// renderObject is the file o is written to and its body. A CRD goes to
// crds/, which Helm installs first and never templates; every other object
// is a template with its braces escaped, and a Secret becomes an
// ExternalSecret of a store in stores or required values, recorded in secrets.
func (c *Chart) renderObject(sub string, o map[string]any, secrets map[string]any, stores map[string]secretStore) (string, []byte) {
	kind, _ := o["kind"].(string)
	av, _ := o["apiVersion"].(string)
	group, _, grouped := strings.Cut(av, "/")
	if !grouped {
		group = ""
	}
	md, _ := o["metadata"].(map[string]any)
	ns, _ := md["namespace"].(string)
	name, _ := md["name"].(string)
	file := fileName(kind, group, ns, name)
	if kind == "CustomResourceDefinition" {
		return "crds/" + file, marshal(o)
	}
	var data []string
	if kind == "Secret" && group == "" {
		if st := cmp.Or(stores[ns], stores[""]); st.name != "" {
			c.Secrets++
			return "templates/" + fileName("ExternalSecret", "external-secrets.io", ns, name), c.externalSecret(sub, o, st, secrets)
		}
	}
	if labels := helmInstalled(md["labels"]); labels != nil {
		md["labels"] = labels
	} else {
		delete(md, "labels")
	}
	if kind == "Secret" && group == "" {
		data = dataKeyNames(o)
		delete(o, "data")
		delete(o, "stringData")
		c.Secrets++
	}
	body := escape(string(marshal(o)))
	if data != nil {
		ref := ns + "/" + name
		keys := map[string]any{}
		if len(data) == 0 {
			body += "data: {}\n"
		} else {
			body += "data:\n"
		}
		for _, k := range data {
			path := sub + ".secrets." + setPath(ref) + "." + setPath(k)
			keys[k] = ""
			c.SecretValues = append(c.SecretValues, path)
			body += fmt.Sprintf("  %s: {{ required %s (index .Values \"secrets\" %s %s) | b64enc | quote }}\n",
				strconv.Quote(k), strconv.Quote("set "+path+": the value of key "+k+" of Secret "+ref), strconv.Quote(ref), strconv.Quote(k))
		}
		secrets[ref] = keys
	}
	return "templates/" + file, []byte(body)
}

// managedBy is the label Helm sets to Helm on every template it installs or
// upgrades, whatever the chart wrote.
const managedBy = "app.kubernetes.io/managed-by"

// helmInstalled are labels as a template Helm installs carries them: without
// managedBy, which Helm overwrites, so an exported chart reads the same
// whichever tool last labelled what it was exported from. nil when none is
// left. A CRD (crds/, which Helm never labels) and the Secret an
// ExternalSecret writes (External Secrets, not Helm, labels it) keep theirs.
func helmInstalled(labels any) map[string]any {
	l, _ := labels.(map[string]any)
	out := map[string]any{}
	for k, v := range l {
		if k != managedBy {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// secretStore is an External Secrets store: its kind, name and apiVersion.
type secretStore struct{ apiVersion, kind, name string }

// secretStores are the External Secrets stores among objs: each
// SecretStore under its namespace, the first ClusterSecretStore under "".
func secretStores(objs []map[string]any) map[string]secretStore {
	out := map[string]secretStore{}
	for _, o := range objs {
		av, _ := o["apiVersion"].(string)
		kind, _ := o["kind"].(string)
		md, _ := o["metadata"].(map[string]any)
		ns, _ := md["namespace"].(string)
		name, _ := md["name"].(string)
		if !strings.HasPrefix(av, "external-secrets.io/") || (kind != "SecretStore" && kind != "ClusterSecretStore") {
			continue
		}
		if kind == "ClusterSecretStore" {
			ns = ""
		}
		if _, ok := out[ns]; !ok {
			out[ns] = secretStore{apiVersion: av, kind: kind, name: name}
		}
	}
	return out
}

// storePath stands in the ExternalSecret for its store path template.
const storePath = "PACTO_STORE_PATH"

// externalSecret is Secret o as an ExternalSecret reading every key from
// store st at the path values name, with o's labels on both objects so a
// Pacto that comes up against them adopts them.
func (c *Chart) externalSecret(sub string, o map[string]any, st secretStore, secrets map[string]any) []byte {
	md, _ := o["metadata"].(map[string]any)
	ns, _ := md["namespace"].(string)
	name, _ := md["name"].(string)
	ref := ns + "/" + name
	tmpl := map[string]any{}
	if labels, ok := md["labels"].(map[string]any); ok {
		tmpl["metadata"] = map[string]any{"labels": labels}
	}
	if t, _ := o["type"].(string); t != "" && t != "Opaque" {
		tmpl["type"] = t
	}
	target := map[string]any{"name": name, "creationPolicy": "Owner"}
	if len(tmpl) > 0 {
		target["template"] = tmpl
	}
	data := []any{}
	for _, k := range dataKeyNames(o) {
		data = append(data, map[string]any{"secretKey": k, "remoteRef": map[string]any{"key": storePath, "property": k}})
	}
	es := map[string]any{"apiVersion": st.apiVersion, "kind": "ExternalSecret",
		"metadata": map[string]any{"name": name, "namespace": ns},
		"spec":     map[string]any{"secretStoreRef": map[string]any{"kind": st.kind, "name": st.name}, "target": target, "data": data}}
	if labels := helmInstalled(md["labels"]); labels != nil {
		es["metadata"].(map[string]any)["labels"] = labels
	}
	secrets[ref] = map[string]any{"path": ref}
	c.StorePaths = append(c.StorePaths, sub+".secrets."+setPath(ref)+".path")
	return []byte(strings.ReplaceAll(escape(string(marshal(es))), storePath,
		fmt.Sprintf("{{ index .Values \"secrets\" %s \"path\" | quote }}", strconv.Quote(ref))))
}

// marshal is v as YAML. ponytail: what JSON decoded (maps, slices, strings,
// numbers, booleans) always marshals.
func marshal(v any) []byte {
	b, _ := yaml.Marshal(v)
	return b
}

// dataKeyNames are the key names (never the values) of a Secret's data and stringData, sorted. A
// Secret with no key still gets an empty data map.
func dataKeyNames(o map[string]any) []string {
	keys := []string{}
	for _, f := range []string{"data", "stringData"} {
		if m, ok := o[f].(map[string]any); ok {
			keys = append(keys, slices.Collect(maps.Keys(m))...)
		}
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// setPath is s as one key of a helm --set path: its dots escaped.
func setPath(s string) string { return strings.ReplaceAll(s, ".", `\.`) }

// escape makes s literal text of a Helm template: every {{ prints itself.
func escape(s string) string { return strings.ReplaceAll(s, "{{", `{{ "{{" }}`) }

var nonName = regexp.MustCompile(`[^a-z0-9]+`)

// dnsName is s lower-cased with every run of other characters one dash.
func dnsName(s string) string {
	return strings.Trim(nonName.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// fileName is the file of one object: kind, group, namespace and name.
func fileName(parts ...string) string {
	var out []string
	for _, p := range parts {
		if n := dnsName(p); n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, "-") + ".yaml"
}

// subchartName is the subchart of cluster name: a DNS label, "cluster" when
// nothing is left, made unique among taken.
func subchartName(name string, taken map[string]bool) string {
	base := dnsName(name)
	if base == "" {
		base = "cluster"
	}
	sub := base
	for n := 2; taken[sub]; n++ {
		sub = base + "-" + strconv.Itoa(n)
	}
	taken[sub] = true
	return sub
}

// notes is NOTES.txt: what the chart holds, the values to supply and the
// clusters left out.
func (c *Chart) notes() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s holds what Pacto installed and governs on %d cluster(s): %s.\n", c.Name, len(c.Clusters), strings.Join(c.Clusters, ", "))
	fmt.Fprintf(&b, "Objects: %d, of which %d Secret(s): %d read from a secret store, the others' values you supply.\n", c.Objects, c.Secrets, len(c.StorePaths))
	if len(c.Missing) > 0 {
		b.WriteString("\nThis export is partial. Clusters left out:\n")
		for _, m := range c.Missing {
			fmt.Fprintf(&b, "  - %s: %s\n", m.Name, m.Reason)
		}
	}
	b.WriteString("\nThe objects keep Pacto's ownership labels, so a Pacto that comes up against them adopts them.\n")
	return b.String()
}

// revision is 12 hex of the sha256 of every file rendered so far, by path.
func (c *Chart) revision() string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(c.Files)) {
		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", p, len(c.Files[p]))
		h.Write(c.Files[p])
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// chartYAML is a Chart.yaml of an application chart with its subcharts deps.
func chartYAML(name, version, description string, deps []any) []byte {
	m := map[string]any{"apiVersion": "v2", "name": name, "version": version, "type": "application", "description": description}
	if deps != nil {
		m["dependencies"] = deps
	}
	return marshal(m)
}

// Package is c as the .tgz Helm reads: every file under <name>/, in path
// order with zero times, so the same chart always packs to the same bytes.
func Package(c Chart) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, p := range slices.Sorted(maps.Keys(c.Files)) {
		b := c.Files[p]
		// ponytail: writes into a bytes.Buffer never fail
		_ = tw.WriteHeader(&tar.Header{Name: c.Name + "/" + p, Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg, Format: tar.FormatPAX})
		_, _ = tw.Write(b)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}
