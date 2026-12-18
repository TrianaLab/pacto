package discover

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
)

// Helm is read statically: Chart.yaml, Chart.lock and the values files, as
// data. No template is rendered and no dependency is downloaded; a vendored
// charts/*.tgz is never opened.

// maxChartDepth is how deep under the folder a chart is read.
const maxChartDepth = 2

// valuesRE names a chart's values files: values.yaml, and values-<env>.yaml
// or values.<env>.yaml with the environment in group 1.
var valuesRE = regexp.MustCompile(`^values(?:[-.]([^.]+))?\.ya?ml$`)

// keepChartFile keeps the root of the parsed file p, named name, when the
// Helm reader reads it. A values file with no document (empty, comments
// alone, or one that does not parse) is kept as an empty mapping: its name
// still names its environment.
func (r *reader) keepChartFile(p, name string, docs []*yaml.Node) {
	values := valuesRE.MatchString(name)
	switch {
	case name != "Chart.yaml" && name != "Chart.lock" && !values:
	case len(docs) > 0 && len(docs[0].Content) > 0:
		r.chartFiles[p] = docs[0].Content[0]
	case values:
		r.chartFiles[p] = &yaml.Node{Kind: yaml.MappingNode}
	}
}

// charts reads every chart at most maxChartDepth folders deep: the
// dependencies Chart.lock pins and what its values files say. A subchart
// unpacked under another chart's charts/ folder is that chart's dependency,
// never the service, so it is not read.
func (r *reader) charts() {
	for _, p := range slices.Sorted(maps.Keys(r.chartFiles)) {
		dir := path.Dir(p)
		if path.Base(p) != "Chart.yaml" || (dir != "." && strings.Count(dir, "/") >= maxChartDepth) || r.subchart(dir) {
			continue
		}
		r.chartDependencies(dir)
		r.chartValues(dir)
		r.chartTemplates(dir)
	}
}

// subchart reports whether the chart in dir sits in the charts/ folder of
// another chart.
func (r *reader) subchart(dir string) bool {
	parent := path.Dir(dir)
	_, ok := r.chartFiles[path.Join(path.Dir(parent), "Chart.yaml")]
	return path.Base(parent) == "charts" && ok
}

// chartDependencies is each dependency of the chart in dir that Chart.lock
// pins, under the lock's digest; any other is a finding.
func (r *reader) chartDependencies(dir string) {
	chartYAML := path.Join(dir, "Chart.yaml")
	lock := r.chartFiles[path.Join(dir, "Chart.lock")]
	digest := scalar(contract.MapValue(lock, "digest"))
	locked := map[string]*yaml.Node{}
	for _, d := range items(contract.MapValue(lock, "dependencies")) {
		locked[scalar(contract.MapValue(d, "name"))] = d
	}
	for _, d := range items(contract.MapValue(r.chartFiles[chartYAML], "dependencies")) {
		name := scalar(contract.MapValue(d, "name"))
		l := locked[name]
		if l == nil || digest == "" {
			r.find(CodeChartDependencyUnlocked, fmt.Sprintf("%s:%d", chartYAML, d.Line), unlockedDependencyMessage(name))
			continue
		}
		r.chartDeps = append(r.chartDeps, contract.InferredChartDependency{Chart: dir, Name: name, Version: scalar(contract.MapValue(l, "version")),
			Repository: cleanURL(scalar(contract.MapValue(l, "repository"))), Digest: digest})
	}
}

// chartValues reads the values files of the chart in dir: values.yaml for
// the image, ports and environment keys, and each values-<env>.yaml for its
// environment keys alone, outranked by values.yaml, and as the file of its
// environment. Each is read at the root and under every dependency's key.
func (r *reader) chartValues(dir string) {
	for _, p := range slices.Sorted(maps.Keys(r.chartFiles)) {
		m := valuesRE.FindStringSubmatch(path.Base(p))
		if m == nil || path.Dir(p) != dir {
			continue
		}
		values, rank := r.chartFiles[p], rankChart
		components := r.componentValues(dir, values)
		if m[1] == "" {
			images := 0
			for _, v := range components {
				if r.valuesImage(p, v) {
					images++
				}
				r.valuesPorts(p, v)
			}
			if images > 1 {
				r.find(CodeAmbiguous, p, componentsMessage(images))
			}
		} else {
			rank++
			r.environment(p, p, m[1], p, rankEnvValues, contract.ConfidencePossible)
		}
		for _, v := range components {
			r.valuesEnv(p, rank, v)
		}
		stringLeaves(values, "", func(n *yaml.Node, key string) { r.value("helmValues", p, n.Line, key, n.Value) })
	}
}

// componentValues are the values the chart in dir sets for each component:
// the root, then the key of each dependency of its Chart.yaml (its alias,
// else its name), the usual wrapper chart.
func (r *reader) componentValues(dir string, values *yaml.Node) []*yaml.Node {
	out := []*yaml.Node{values}
	for _, d := range items(contract.MapValue(r.chartFiles[path.Join(dir, "Chart.yaml")], "dependencies")) {
		key := cmp.Or(scalar(contract.MapValue(d, "alias")), scalar(contract.MapValue(d, "name")))
		if v := contract.MapValue(values, key); key != "" && v != nil && v.Kind == yaml.MappingNode {
			out = append(out, v)
		}
	}
	return out
}

// valuesImage is the image the values file p sets: image as a string, or
// image.repository with image.tag. It reports whether there is one.
func (r *reader) valuesImage(p string, values *yaml.Node) bool {
	img := contract.MapValue(values, "image")
	at := img
	value := scalar(img)
	if repo := scalar(contract.MapValue(img, "repository")); repo != "" {
		at, value = contract.MapValue(img, "repository"), repo
		if tag := scalar(contract.MapValue(img, "tag")); tag != "" {
			value += ":" + tag
		}
	}
	if value != "" {
		r.addAt(p, at.Line, rankChart, "image", value, "")
	}
	return value != ""
}

// valuesPorts are the container ports the values file p sets as numbers:
// service.port, service.targetPort, containerPort and ports[].containerPort.
func (r *reader) valuesPorts(p string, values *yaml.Node) {
	svc := contract.MapValue(values, "service")
	for _, n := range []*yaml.Node{contract.MapValue(svc, "port"), contract.MapValue(svc, "targetPort"), contract.MapValue(values, "containerPort")} {
		r.port(p, rankChart, n, "")
	}
	for _, it := range items(contract.MapValue(values, "ports")) {
		r.port(p, rankChart, contract.MapValue(it, "containerPort"), scalar(contract.MapValue(it, "protocol")))
	}
}

// port is the port n in the file p sets over proto (tcp when empty), when n
// is a number; a named port is not read.
func (r *reader) port(p string, rank int, n *yaml.Node, proto string) {
	if n != nil && n.Tag == "!!int" {
		r.portAt(p, n.Line, rank, n.Value, proto)
	}
}

// portAt is the port num, set at line of the file p over proto (tcp when
// empty), when num is one.
func (r *reader) portAt(p string, line, rank int, num, proto string) {
	if proto != "" {
		proto = "/" + proto
	}
	if port, proto, ok := exposedPort(num + proto); ok {
		r.addAt(p, line, rank, fmt.Sprintf("ports[%d]", port), fmt.Sprintf("%d/%s", port, proto), "")
	}
}

// valuesEnv are the environment keys env and extraEnv set in the values file
// p, as map keys or list names. A value is never read.
func (r *reader) valuesEnv(p string, rank int, values *yaml.Node) {
	for _, key := range []string{"env", "extraEnv"} {
		n := contract.MapValue(values, key)
		var names []*yaml.Node
		if n != nil && n.Kind == yaml.MappingNode {
			for i := 0; i < len(n.Content); i += 2 {
				names = append(names, n.Content[i])
			}
		}
		for _, it := range items(n) {
			names = append(names, contract.MapValue(it, "name"))
		}
		for _, name := range names {
			if k := scalar(name); k != "" {
				r.addKey(p, name.Line, rank, k)
			}
		}
	}
}

// addKey adds the configuration key k, set at line of the file p: its type,
// never its value.
func (r *reader) addKey(p string, line, rank int, k string) {
	value, declare := configField(EnvVar{File: p, Name: k})
	r.addAt(p, line, rank, "configuration."+k, value, declare)
}

func (r *reader) addAt(p string, line, rank int, field, value, declare string) {
	r.add(entry{Inferred: contract.Inferred{Field: field, Value: value, Source: fmt.Sprintf("%s:%d", p, line), Confidence: contract.ConfidenceLikely, Declare: declare}, rank: rank, file: p})
}

// scalar is n's text when n is a scalar, else "".
func scalar(n *yaml.Node) string {
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

// items are the entries of the sequence n, none when n is not one.
func items(n *yaml.Node) []*yaml.Node {
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	return n.Content
}
