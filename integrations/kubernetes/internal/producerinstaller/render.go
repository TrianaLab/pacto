/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package producerinstaller is the producer installer: on its cluster it
// applies exactly the verified producer declarations that name the
// cluster's installation identity, with dependency resolution off, and it
// never touches a package it did not install. It runs as its own
// Deployment under the ServiceAccount pacto-producer-installer, whose
// ClusterRole the chart fixes to the six package and composition
// resources, and imports only Pacto's public packages.
package producerinstaller

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/producer"
)

// FieldManager is the field manager of every object the installer writes.
const FieldManager = "pacto-producer-installer"

// AnnotationSource names the declaration (repository@digest) an object was
// applied from; an object that already carries it is up to date.
const AnnotationSource = "pacto.trianalab.io/source"

// RuntimeConfigPrefix prefixes the DeploymentRuntimeConfig and the
// ServiceAccount of each provider the installer installs, so the
// composed-object admission policy can name the guarded provider
// identities.
const RuntimeConfigPrefix = "pacto-"

const (
	pkgGroup = "pkg.crossplane.io"
	extGroup = "apiextensions.crossplane.io"
)

// The resources the installer writes, by kind: exactly the six the chart's
// ClusterRole grants.
var resources = map[string]schema.GroupVersionResource{
	"Provider":                    {Group: pkgGroup, Version: "v1", Resource: "providers"},
	"Function":                    {Group: pkgGroup, Version: "v1", Resource: "functions"},
	"Configuration":               {Group: pkgGroup, Version: "v1", Resource: "configurations"},
	"DeploymentRuntimeConfig":     {Group: pkgGroup, Version: "v1beta1", Resource: "deploymentruntimeconfigs"},
	"CompositeResourceDefinition": {Group: extGroup, Version: "v1", Resource: "compositeresourcedefinitions"},
	"Composition":                 {Group: extGroup, Version: "v1", Resource: "compositions"},
}

// Resources is the six resources the installer writes, sorted by name.
func Resources() []schema.GroupVersionResource {
	out := slices.Collect(maps.Values(resources))
	slices.SortFunc(out, func(a, b schema.GroupVersionResource) int { return strings.Compare(a.Resource, b.Resource) })
	return out
}

// packageKinds is the object kind of each package type.
var packageKinds = map[string]string{
	producer.TypeProvider:      "Provider",
	producer.TypeFunction:      "Function",
	producer.TypeConfiguration: "Configuration",
}

// Declaration is one verified producer declaration: where it was read,
// its document, its files and whether it publishes a removal.
type Declaration struct {
	Repo, Digest string
	Doc          producer.Doc
	Files        map[string][]byte
	Removal      string
}

// Source is the AnnotationSource value of d.
func (d Declaration) Source() string { return d.Repo + "@" + d.Digest }

// Render is the objects d installs: its package and each dependency as a
// pinned package object with dependency resolution off, a provider's
// DeploymentRuntimeConfig pinning its ServiceAccount name, and a hosted
// producer's CompositeResourceDefinition and Composition from its files.
// A chart, or a hosted producer whose base is a chart, installs nothing
// here: its chart renders per claim. A hosted file of any other kind is
// why it installs nothing at all.
func Render(d Declaration) ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	if kind, ok := packageKinds[d.Doc.Spec.Type]; ok {
		out = append(out, pkgObjects(kind, d.Doc.Name, d.Doc.Spec.Package)...)
	}
	for _, dep := range d.Doc.Spec.Dependencies {
		out = append(out, pkgObjects(packageKinds[dep.Type], depName(dep.Package), dep.Package)...)
	}
	if h := d.Doc.Spec.Hosted; h != nil && h.Base == "composition" {
		hosted, err := hostedObjects(d.Files, h.Files)
		if err != nil {
			return nil, err
		}
		out = append(out, hosted...)
	}
	for _, u := range out {
		u.SetLabels(map[string]string{block.LabelManagedBy: block.ManagedBy, block.LabelBlock: d.Doc.Name, block.LabelBlockVersion: d.Doc.Version})
		u.SetAnnotations(map[string]string{AnnotationSource: d.Source()})
	}
	return out, nil
}

// pkgObjects is the package object kind name for pkg, with a provider's
// DeploymentRuntimeConfig first.
func pkgObjects(kind, name, pkg string) []*unstructured.Unstructured {
	spec := map[string]any{"package": pkg, "skipDependencyResolution": true}
	var out []*unstructured.Unstructured
	if kind == "Provider" {
		rc := RuntimeConfigPrefix + name
		out = append(out, object("DeploymentRuntimeConfig", rc, map[string]any{
			"serviceAccountTemplate": map[string]any{"metadata": map[string]any{"name": rc}}}))
		spec["runtimeConfigRef"] = map[string]any{"name": rc}
	}
	return append(out, object(kind, name, spec))
}

// object is a cluster-scoped object of kind named name with spec.
func object(kind, name string, spec map[string]any) *unstructured.Unstructured {
	gvr := resources[kind]
	return &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": gvr.GroupVersion().String(), "kind": kind,
		"metadata": map[string]any{"name": name}, "spec": spec}}
}

// depName is the object name of a dependency: its repository's last path
// segment, with no tag or digest.
func depName(pkg string) string {
	repo, _, _ := strings.Cut(pkg, "@")
	repo = repo[strings.LastIndex(repo, "/")+1:]
	name, _, _ := strings.Cut(repo, ":")
	return name
}

// hostedObjects reads the hosted files paths of files: each one object, a
// CompositeResourceDefinition or a Composition of apiextensions.crossplane.io.
func hostedObjects(files map[string][]byte, paths []string) ([]*unstructured.Unstructured, error) {
	var out []*unstructured.Unstructured
	for _, p := range paths {
		u := &unstructured.Unstructured{}
		if err := yaml.Unmarshal(files[p], &u.Object); err != nil || u.Object == nil {
			return nil, fmt.Errorf("hosted file %s holds no object", p)
		}
		gv, _ := schema.ParseGroupVersion(u.GetAPIVersion())
		if _, ok := resources[u.GetKind()]; !ok || gv.Group != extGroup || u.GetName() == "" || u.GetNamespace() != "" {
			return nil, fmt.Errorf("hosted file %s is a %s %s: the installer applies only a named CompositeResourceDefinition or Composition of %s", p, u.GetAPIVersion(), u.GetKind(), extGroup)
		}
		out = append(out, u)
	}
	return out, nil
}

// gvrOf is the resource u is written to, at u's own version.
func gvrOf(u *unstructured.Unstructured) schema.GroupVersionResource {
	gvr := resources[u.GetKind()]
	gvr.Version = u.GroupVersionKind().Version
	return gvr
}
