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
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v4/pkg/producer"
)

// FieldManager is the field manager of every object the installer writes.
const FieldManager = "pacto-producer-installer"

// AnnotationSource names the declaration an object was applied from.
const AnnotationSource = producer.AnnotationSource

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

// Render is the objects d installs (producer.Manifests).
func Render(d Declaration) ([]*unstructured.Unstructured, error) {
	objs, err := producer.Manifests(d.Doc, d.Files, d.Source())
	if err != nil {
		return nil, err
	}
	out := make([]*unstructured.Unstructured, len(objs))
	for i, o := range objs {
		out[i] = &unstructured.Unstructured{Object: o}
	}
	return out, nil
}

// gvrOf is the resource u is written to, at u's own version.
func gvrOf(u *unstructured.Unstructured) schema.GroupVersionResource {
	gvr := resources[u.GetKind()]
	gvr.Version = u.GroupVersionKind().Version
	return gvr
}
