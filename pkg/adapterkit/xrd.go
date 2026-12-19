package adapterkit

import (
	"bytes"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// AnnotationImplements, on a platform's XRD, names the canonical interface
// (its slug) the XRD implements: a brownfield adapter may target it.
const AnnotationImplements = "pacto.trianalab.io/implements"

// LabelNamespace, on the cluster-scoped composite of a Cluster XRD, names
// the namespace of the service the composite serves: the Pacto Crossplane
// adapter writes it, and the Composition reads it for the namespace the
// composite acts on (the one a backup schedule includes), since the
// composite itself sits in none.
const LabelNamespace = "pacto.trianalab.io/namespace"

// XRD is the part of a CompositeResourceDefinition the kit reads.
type XRD struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
	Spec struct {
		Group string `yaml:"group"`
		Scope string `yaml:"scope"`
		Names struct {
			Kind string `yaml:"kind"`
		} `yaml:"names"`
		ClaimNames struct {
			Kind string `yaml:"kind"`
		} `yaml:"claimNames"`
		ConnectionSecretKeys []string `yaml:"connectionSecretKeys"`
		Versions             []struct {
			Name          string `yaml:"name"`
			Served        bool   `yaml:"served"`
			Referenceable bool   `yaml:"referenceable"`
			Schema        struct {
				OpenAPIV3Schema map[string]any `yaml:"openAPIV3Schema"`
			} `yaml:"schema"`
		} `yaml:"versions"`
	} `yaml:"spec"`
}

// ReadXRD reads one XRD document.
func ReadXRD(data []byte) (XRD, error) {
	var x XRD
	err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&x)
	return x, err
}

// Schema is the openAPIV3Schema of the version x serves named version.
func (x XRD) Schema(version string) (map[string]any, bool) {
	for _, v := range x.Spec.Versions {
		if v.Name == version {
			return v.Schema.OpenAPIV3Schema, true
		}
	}
	return nil, false
}

// Defines reports whether x defines the composite kind, or the claim
// kind, of apiVersion (group/version) and kind, at a version it serves.
func (x XRD) Defines(apiVersion, kind string) bool {
	group, version, _ := strings.Cut(apiVersion, "/")
	_, served := x.Schema(version)
	return x.Spec.Group == group && kind != "" && (x.Spec.Names.Kind == kind || x.Spec.ClaimNames.Kind == kind) && served
}

// Version is the version of x's kinds a target names: the referenceable
// one, else the first served, "" when none is.
func (x XRD) Version() string {
	served := ""
	for _, v := range x.Spec.Versions {
		if v.Referenceable {
			return v.Name
		}
		if v.Served && served == "" {
			served = v.Name
		}
	}
	return served
}

// composition is the part of a Composition the kit reads.
type composition struct {
	Kind     string `yaml:"kind"`
	Metadata struct {
		Name string `yaml:"name"`
	} `yaml:"metadata"`
	Spec struct {
		CompositeTypeRef struct {
			APIVersion string `yaml:"apiVersion"`
			Kind       string `yaml:"kind"`
		} `yaml:"compositeTypeRef"`
	} `yaml:"spec"`
}

// crossplaneObjects are the XRDs and the Compositions, by name, of the
// YAML files of a bundle under crossplane/. A document that does not read
// is skipped: it is none of either.
func crossplaneObjects(files map[string][]byte) (xrds []XRD, comps map[string]composition) {
	comps = map[string]composition{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if !strings.HasPrefix(p, "crossplane/") || !strings.HasSuffix(p, ".yaml") && !strings.HasSuffix(p, ".yml") {
			continue
		}
		dec := yaml.NewDecoder(bytes.NewReader(files[p]))
		for {
			var node yaml.Node
			if dec.Decode(&node) != nil {
				break // the end, or an unreadable rest that holds nothing the kit reads
			}
			var head struct {
				Kind string `yaml:"kind"`
			}
			_ = node.Decode(&head)
			switch head.Kind {
			case "CompositeResourceDefinition":
				var x XRD
				if node.Decode(&x) == nil {
					xrds = append(xrds, x)
				}
			case "Composition":
				var c composition
				if node.Decode(&c) == nil && c.Metadata.Name != "" {
					comps[c.Metadata.Name] = c
				}
			}
		}
	}
	return xrds, comps
}

// node is the schema node at path under root, following properties; nil
// when a segment is not declared. preserved reports whether a node on the
// way (the last included) keeps unknown fields.
func node(root map[string]any, path []string) (n map[string]any, preserved bool) {
	n = root
	for _, seg := range path {
		if n["x-kubernetes-preserve-unknown-fields"] == true {
			preserved = true
		}
		props, _ := n["properties"].(map[string]any)
		next, ok := props[seg].(map[string]any)
		if !ok {
			return nil, preserved
		}
		n = next
	}
	return n, preserved || n["x-kubernetes-preserve-unknown-fields"] == true
}
