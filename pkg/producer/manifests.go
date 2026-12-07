package producer

import (
	"bytes"
	"fmt"
	"maps"
	"strings"

	"gopkg.in/yaml.v3"
)

// RuntimeConfigPrefix prefixes the DeploymentRuntimeConfig and the
// ServiceAccount of each provider Pacto installs, so the composed-object
// admission policy can name the guarded provider identities.
const RuntimeConfigPrefix = "pacto-"

// AnnotationSource names the declaration (repository@digest) an installed
// object was applied from; an object that already carries it is up to date.
const AnnotationSource = "pacto.trianalab.io/source"

// The labelling contract every installed object carries (pkg/block's
// LabelManagedBy, LabelBlock and LabelBlockVersion, which import this
// package).
const (
	labelManagedBy    = "app.kubernetes.io/managed-by"
	labelBlock        = "pacto.trianalab.io/block"
	labelBlockVersion = "pacto.trianalab.io/block-version"
)

const (
	pkgAPI = "pkg.crossplane.io/v1"
	extAPI = "apiextensions.crossplane.io"
)

// packageKinds is the object kind of each package type.
var packageKinds = map[string]string{TypeProvider: "Provider", TypeFunction: "Function", TypeConfiguration: "Configuration"}

// HostedKinds are the kinds a hosted producer's files may hold.
var HostedKinds = []string{"CompositeResourceDefinition", "Composition"}

// Manifests is the objects installing d takes, each labelled for d and
// annotated with source (repository@digest): each dependency, then its
// package, as a pinned package object with dependency resolution off, a
// provider's DeploymentRuntimeConfig pinning its ServiceAccount name, and a
// hosted producer's CompositeResourceDefinition and Composition read from
// files, whether its base is composition or own. A chart, or a hosted producer whose base is a chart, installs
// nothing: its chart renders per claim. A hosted file of any other kind is
// why nothing installs.
func Manifests(d Doc, files map[string][]byte, source string) ([]map[string]any, error) {
	var out []map[string]any
	// Dependency resolution is off, so each dependency (an adapter's
	// interface package, its providers and functions) is written before
	// the package that needs it.
	for _, dep := range d.Spec.Dependencies {
		out = append(out, pkgObjects(packageKinds[dep.Type], depName(dep.Package), dep.Package)...)
	}
	if kind, ok := packageKinds[d.Spec.Type]; ok {
		out = append(out, pkgObjects(kind, d.Name, d.Spec.Package)...)
	}
	if h := d.Spec.Hosted; h != nil && h.Base != BaseChart { // composition or own: XRDs and Compositions from files
		hosted, err := hostedObjects(files, h.Files)
		if err != nil {
			return nil, err
		}
		out = append(out, hosted...)
	}
	for _, o := range out {
		meta := o["metadata"].(map[string]any)
		// A hosted file's own labels and annotations stay: a Composition's
		// labels are what a compositionSelector matches, and an XRD's
		// pacto.trianalab.io/offering names the offering it backs. Pacto's
		// own keys are set over them.
		meta["labels"] = overlay(meta["labels"], map[string]any{labelManagedBy: "pacto", labelBlock: d.Name, labelBlockVersion: d.Version})
		meta["annotations"] = overlay(meta["annotations"], map[string]any{AnnotationSource: source})
	}
	return out, nil
}

// overlay is the map base holds (none when it is no map) with set's keys
// over it.
func overlay(base any, set map[string]any) map[string]any {
	out := map[string]any{}
	if m, ok := base.(map[string]any); ok {
		maps.Copy(out, m)
	}
	maps.Copy(out, set)
	return out
}

// ManifestsYAML is Manifests as one YAML stream.
func ManifestsYAML(objs []map[string]any) string {
	var b strings.Builder
	for i, o := range objs {
		if i > 0 {
			b.WriteString("---\n")
		}
		y, _ := yaml.Marshal(o) // maps of strings, bools and maps always marshal
		b.Write(y)
	}
	return b.String()
}

// pkgObjects is the package object kind name for pkg, a provider's
// DeploymentRuntimeConfig first.
func pkgObjects(kind, name, pkg string) []map[string]any {
	spec := map[string]any{"package": pkg, "skipDependencyResolution": true}
	var out []map[string]any
	if kind == "Provider" {
		rc := RuntimeConfigPrefix + name
		out = append(out, manifest("pkg.crossplane.io/v1beta1", "DeploymentRuntimeConfig", rc, map[string]any{
			"serviceAccountTemplate": map[string]any{"metadata": map[string]any{"name": rc}}}))
		spec["runtimeConfigRef"] = map[string]any{"name": rc}
	}
	return append(out, manifest(pkgAPI, kind, name, spec))
}

func manifest(apiVersion, kind, name string, spec map[string]any) map[string]any {
	return map[string]any{"apiVersion": apiVersion, "kind": kind, "metadata": map[string]any{"name": name}, "spec": spec}
}

// depName is the object name of a dependency: its repository's last path
// segment, with no tag or digest.
func depName(pkg string) string {
	repo, _, _ := strings.Cut(pkg, "@")
	repo = repo[strings.LastIndex(repo, "/")+1:]
	name, _, _ := strings.Cut(repo, ":")
	return name
}

// hostedObjects reads the hosted files paths of files: each one named,
// cluster-scoped CompositeResourceDefinition or Composition of
// apiextensions.crossplane.io.
func hostedObjects(files map[string][]byte, paths []string) ([]map[string]any, error) {
	var out []map[string]any
	for _, p := range paths {
		var o map[string]any
		if err := yaml.NewDecoder(bytes.NewReader(files[p])).Decode(&o); err != nil || o == nil {
			return nil, fmt.Errorf("hosted file %s holds no object", p)
		}
		api, _ := o["apiVersion"].(string)
		kind, _ := o["kind"].(string)
		meta, _ := o["metadata"].(map[string]any)
		name, _ := meta["name"].(string)
		_, namespaced := meta["namespace"]
		if !strings.HasPrefix(api, extAPI+"/") || (kind != HostedKinds[0] && kind != HostedKinds[1]) || name == "" || namespaced {
			return nil, fmt.Errorf("hosted file %s is a %s %s: Pacto installs only a named CompositeResourceDefinition or Composition of %s", p, api, kind, extAPI)
		}
		out = append(out, o)
	}
	return out, nil
}
