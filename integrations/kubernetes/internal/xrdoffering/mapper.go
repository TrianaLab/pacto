/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package xrdoffering maps one Crossplane CompositeResourceDefinition (XRD)
// and the Compositions that select it to the files of an inferred offering:
// a contribution bundle whose pacto.yaml declares service.offering, a closed
// provisioning configuration schema that keeps the XRD's bounds and enums and
// names the Compositions as the class enum, and the record citing the source
// files it was read from. It is pure: unstructured objects in, files out.
package xrdoffering

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/trianalab/pacto/v4/pkg/adapterkit"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/envoffering"
	"github.com/trianalab/pacto/v4/pkg/schemax"
)

// The bundle files an inferred offering holds, part of the public format.
const (
	SchemaFile  = "configuration/provisioning.schema.json"
	ObjectFile  = "source/object.yaml"
	ClassesFile = "source/classes.yaml"
)

// Discovery is the mapper version a record names.
const Discovery = "xrdoffering/1"

// CodeNoClass is the record finding of an XRD no Composition selects: the
// offering has no class to provision with.
const CodeNoClass = "NO_CLASS"

// SlugAnnotation names the offering an XRD backs when no Kubernetes kind can
// spell it (http-route, oidc-auth). Its value is the slug when it is a DNS
// label; otherwise the kind rule applies and the record carries
// CodeSlugAnnotationInvalid.
const SlugAnnotation = "pacto.trianalab.io/offering"

// CodeSlugAnnotationInvalid is the record finding of an XRD whose
// SlugAnnotation is no DNS label: the slug falls back to its kind.
const CodeSlugAnnotationInvalid = "SLUG_ANNOTATION_INVALID"

// pactoFileName is the contract file of every bundle.
const pactoFileName = "pacto.yaml"

// maxSummary bounds service.summary (the schema's maxLength).
const maxSummary = 200

// Offering is one XRD mapped: its slug (service.name and service.offering),
// its generation and its bundle files at version Version(Generation, 0).
type Offering struct {
	Slug       string
	Generation int64
	Files      map[string][]byte
	summary    string
	// cluster: the XRD is annotated envoffering.AnnotationProduces, so the
	// record infers envoffering.InferredField (a contribution declares no
	// capabilities; acceptance declares it) and the bundle holds the
	// interface files.
	cluster bool
	// candidates are the interfaces the XRD may implement, best first.
	candidates []string
}

// Version is the version an inferred offering carries: the generation and a
// count of content changes within it, as numeric prerelease identifiers so
// semver orders them (build metadata would not be ordered, and an OCI tag
// holds no '+').
func Version(generation, k int64) string {
	return "0.0.0-inferred." + strconv.FormatInt(generation, 10) + "." + strconv.FormatInt(k, 10)
}

// Map maps xrd and the compositions that select it, recording pacto as the
// Pacto that mapped it and the interfaces among xrds it may implement
// (Candidates). An XRD whose slug is no DNS label or that serves no
// referenceable version is an error: it is skipped and counted.
func Map(xrd *unstructured.Unstructured, xrds, compositions []unstructured.Unstructured, pacto string) (Offering, error) {
	slug := Slug(xrd)
	if !contract.ValidServiceName(slug) {
		return Offering{}, fmt.Errorf("XRD %s: slug %q is no DNS label", xrd.GetName(), slug)
	}
	root, err := pickVersion(xrd)
	if err != nil {
		return Offering{}, fmt.Errorf("XRD %s: %w", xrd.GetName(), err)
	}
	spec, _ := root["properties"].(map[string]any)
	params := mapSchema(spec["spec"])
	// spec.restore is written by the provider adapter when a governed
	// restore operation runs, and spec.extensions holds what each adapter
	// of a canonical interface reads under its own key, validated by Pacto
	// against that adapter: neither is a parameter.
	if props, ok := params["properties"].(map[string]any); ok {
		delete(props, adapterRestoreKey)
		delete(props, schemax.ExtensionsProperty)
	}
	cls := classes(xrd, compositions)
	if len(cls) > 0 {
		names := make([]any, len(cls))
		for i, c := range cls {
			names[i] = c.Name
		}
		props, _ := params["properties"].(map[string]any)
		if props == nil {
			props = map[string]any{}
			params["properties"] = props
		}
		// ponytail: an XRD that declares its own class field has it replaced;
		// the class is how a Composition is selected.
		props["class"] = map[string]any{"type": "string", "enum": names, schemax.TierKeyword: schemax.TierContract}
		req, _ := params["required"].([]any)
		if !slices.Contains(req, any("class")) {
			params["required"] = append(req, "class")
		}
	}
	o := Offering{Slug: slug, Generation: xrd.GetGeneration(), summary: summaryOf(xrd, root),
		cluster:    xrd.GetAnnotations()[envoffering.AnnotationProduces] == envoffering.ProducesCluster,
		candidates: Candidates(xrd, xrds)}
	o.Files = bundleFiles(o, xrd, params, cls, pacto)
	if o.cluster {
		clusterFiles(o.Files, xrd, root)
	}
	return o, nil
}

// SpecSchema is the closed copy of the spec schema of xrd's served and
// referenceable version, as Map writes it before the class field: what
// envoffering.TargetParameters reads the target list from.
func SpecSchema(xrd *unstructured.Unstructured) (map[string]any, error) {
	root, err := pickVersion(xrd)
	if err != nil {
		return nil, err
	}
	spec, _ := root["properties"].(map[string]any)
	return mapSchema(spec["spec"]), nil
}

// At is o with its pacto.yaml at version.
func (o Offering) At(version string) Offering {
	files := maps.Clone(o.Files) // Map always sets Files
	files[pactoFileName] = pactoYAML(o, version)
	o.Files = files
	return o
}

// Slug is the offering slug of an XRD: its SlugAnnotation when that is a DNS
// label, else the lowercased claim kind when the XRD names one, else its
// kind, so the slug stays the same whichever API version lists the XRD.
func Slug(xrd *unstructured.Unstructured) string {
	if a := xrd.GetAnnotations()[SlugAnnotation]; contract.ValidServiceName(a) {
		return a
	}
	kind, _, _ := unstructured.NestedString(xrd.Object, "spec", "claimNames", "kind")
	if kind == "" {
		kind, _, _ = unstructured.NestedString(xrd.Object, "spec", "names", "kind")
	}
	return strings.ToLower(kind)
}

// pickVersion is the openAPIV3Schema of the XRD version that is served and
// referenceable.
func pickVersion(xrd *unstructured.Unstructured) (map[string]any, error) {
	versions, _, _ := unstructured.NestedSlice(xrd.Object, "spec", "versions")
	for _, v := range versions {
		m, _ := v.(map[string]any)
		served, _, _ := unstructured.NestedBool(m, "served")
		ref, _, _ := unstructured.NestedBool(m, "referenceable")
		if served && ref {
			s, _, _ := unstructured.NestedMap(m, "schema", "openAPIV3Schema")
			return s, nil
		}
	}
	return nil, errors.New("no version is both served and referenceable")
}

// adapterRestoreKey is the spec field the provider adapter renders a
// restore onto (crossplaneadapter's restoreKey).
const adapterRestoreKey = "restore"

// mapSchema is a closed copy of the XRD's spec schema: every x-kubernetes-*
// keyword is dropped (provider hints stay out of the contract), a set list
// becomes uniqueItems, but x-kubernetes-preserve-unknown-fields, which schemax.Close reads: a node
// that preserves unknown fields keeps its type (object when it has none)
// and is closed like every object, so it takes no value Pacto cannot name;
// one Close cannot close keeps the keyword and acceptance names it open.
// Every property is written schemax.TierContract. An immutable field (self == oldSelf) is contract, and
// so is every other one (#452 D2): tunable is a person's choice in the
// declared offering, never the mapper's.
func mapSchema(spec any) map[string]any {
	params, _ := runtime.DeepCopyJSONValue(spec).(map[string]any)
	if params == nil {
		params = map[string]any{"type": "object"}
	}
	schemax.Walk(params, func(m map[string]any) {
		props, _ := m["properties"].(map[string]any)
		for _, p := range props {
			if p, ok := p.(map[string]any); ok {
				p[schemax.TierKeyword] = schemax.TierContract
			}
		}
		// A set list is the structural schema's spelling of unique items,
		// which Kubernetes refuses as uniqueItems.
		if m["x-kubernetes-list-type"] == "set" {
			m["uniqueItems"] = true
		}
		for k := range m {
			if strings.HasPrefix(k, "x-kubernetes-") && k != "x-kubernetes-preserve-unknown-fields" {
				delete(m, k)
			}
		}
	})
	schemax.Close(params)
	return params
}

// class is one Composition that selects the XRD.
type class struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Name       string `yaml:"name"`
}

// classes are the Compositions whose compositeTypeRef names the XRD's group
// and kind, at any version, sorted by name.
func classes(xrd *unstructured.Unstructured, compositions []unstructured.Unstructured) []class {
	group, _, _ := unstructured.NestedString(xrd.Object, "spec", "group")
	kind, _, _ := unstructured.NestedString(xrd.Object, "spec", "names", "kind")
	out := []class{}
	for _, c := range compositions {
		apiVersion, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "apiVersion")
		refKind, _, _ := unstructured.NestedString(c.Object, "spec", "compositeTypeRef", "kind")
		gv, err := schema.ParseGroupVersion(apiVersion)
		if err == nil && gv.Group == group && refKind == kind {
			out = append(out, class{APIVersion: c.GetAPIVersion(), Kind: c.GetKind(), Name: c.GetName()})
		}
	}
	slices.SortFunc(out, func(a, b class) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// summaryOf is the first line of the version schema's description, made one
// printable line of at most maxSummary characters, else a fixed line naming
// the XRD.
func summaryOf(xrd *unstructured.Unstructured, root map[string]any) string {
	d, _ := root["description"].(string)
	line, _, _ := strings.Cut(strings.TrimSpace(d), "\n")
	line = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, line))
	if line == "" {
		line = "Inferred from XRD " + xrd.GetName()
	}
	if r := []rune(line); len(r) > maxSummary {
		line = string(r[:maxSummary])
	}
	return line
}

// pactoFile is pacto.yaml, in its key order.
type pactoFile struct {
	PactoVersion   string            `yaml:"pactoVersion"`
	Service        pactoService      `yaml:"service"`
	Configurations []pactoConfigFile `yaml:"configurations"`
}

type pactoService struct {
	Name     string `yaml:"name"`
	Version  string `yaml:"version"`
	Offering string `yaml:"offering"`
	Summary  string `yaml:"summary"`
}

type pactoConfigFile struct {
	Name     string `yaml:"name"`
	Schema   string `yaml:"schema"`
	Required bool   `yaml:"required"`
}

// pactoYAML is o's pacto.yaml at version.
func pactoYAML(o Offering, version string) []byte {
	b, _ := yaml.Marshal(pactoFile{PactoVersion: "2.5", // a struct of strings always marshals
		Service:        pactoService{Name: o.Slug, Version: version, Offering: o.Slug, Summary: o.summary},
		Configurations: []pactoConfigFile{{Name: "provisioning", Schema: SchemaFile, Required: true}}})
	return b
}

// bundleFiles are the bundle files of o: pacto.yaml at generation and k 0,
// the schema, the source object and classes and the record citing them. Map
// keys marshal sorted, so the same input yields the same bytes.
func bundleFiles(o Offering, xrd *unstructured.Unstructured, params map[string]any, cls []class, pacto string) map[string][]byte {
	// Unstructured content is JSON values, which always marshal.
	schemaJSON, _ := json.MarshalIndent(params, "", "  ")
	spec, _, _ := unstructured.NestedMap(xrd.Object, "spec")
	meta := map[string]any{"name": xrd.GetName(), "generation": xrd.GetGeneration()}
	annotation, annotated := xrd.GetAnnotations()[SlugAnnotation]
	annotations := map[string]any{}
	if annotated {
		annotations[SlugAnnotation] = annotation
	}
	if impl, ok := xrd.GetAnnotations()[adapterkit.AnnotationImplements]; ok {
		annotations[adapterkit.AnnotationImplements] = impl
	}
	if o.cluster {
		annotations[envoffering.AnnotationProduces] = envoffering.ProducesCluster
		if keys, ok := xrd.GetAnnotations()[envoffering.AnnotationConnectionKeys]; ok {
			annotations[envoffering.AnnotationConnectionKeys] = keys
		}
	}
	if len(annotations) > 0 {
		meta["annotations"] = annotations
	}
	object, _ := yaml.Marshal(map[string]any{"apiVersion": xrd.GetAPIVersion(), "kind": xrd.GetKind(), "metadata": meta, "spec": spec})
	classesYAML, _ := yaml.Marshal(map[string]any{"compositions": cls})
	rec := &contract.InferredRecord{Format: contract.InferredRecordFormat,
		Inputs: contract.InferredInputs{Pacto: pacto, Discovery: Discovery, Sources: []contract.InferredSourceFile{
			{Path: ClassesFile, Digest: digest(classesYAML)}, {Path: ObjectFile, Digest: digest(object)}}},
		Fields: []contract.Inferred{
			{Field: "service.offering", Value: o.Slug, Source: ObjectFile, Confidence: contract.ConfidenceLikely},
			{Field: "configurations[provisioning]", Value: SchemaFile, Source: ObjectFile, Confidence: contract.ConfidenceLikely},
		}}
	if o.cluster {
		rec.Fields = append(rec.Fields, contract.Inferred{Field: envoffering.InferredField, Value: envoffering.ProducesCluster,
			Source: ObjectFile, Confidence: contract.ConfidenceLikely})
	}
	if len(o.candidates) > 0 {
		confidence := contract.ConfidencePossible
		if xrd.GetAnnotations()[adapterkit.AnnotationImplements] == o.candidates[0] {
			confidence = contract.ConfidenceLikely
		}
		rec.Fields = append(rec.Fields, contract.Inferred{Field: contract.InferredImplementsField, Value: strings.Join(o.candidates, ", "),
			Source: ObjectFile, Confidence: confidence})
	}
	if len(cls) == 0 {
		rec.Findings = []contract.InferredFinding{{Code: CodeNoClass, Source: ClassesFile, Message: "no Composition selects this XRD"}}
	} else {
		names := make([]string, len(cls))
		for i, c := range cls {
			names[i] = c.Name
		}
		rec.Fields = append(rec.Fields, contract.Inferred{Field: "configurations[provisioning].class", Value: strings.Join(names, ", "),
			Source: ClassesFile, Confidence: contract.ConfidenceLikely})
	}
	if annotated && annotation != o.Slug {
		rec.Findings = append(rec.Findings, contract.InferredFinding{Code: CodeSlugAnnotationInvalid, Source: ObjectFile,
			Message: SlugAnnotation + " is no DNS label; the slug is the kind"})
	}
	files := map[string][]byte{SchemaFile: append(schemaJSON, '\n'), ObjectFile: object, ClassesFile: classesYAML,
		contract.InferredRecordFile: rec.Marshal()}
	return Offering{Slug: o.Slug, summary: o.summary, Files: files}.At(Version(o.Generation, 0)).Files
}

// clusterFiles adds to files, for an XRD that produces a cluster, the
// schema of the status its picked version root declares and its
// connection secret keys (spec.connectionSecretKeys, else
// envoffering.AnnotationConnectionKeys): what acceptance checks against
// envoffering.InterfaceV1.
func clusterFiles(files map[string][]byte, xrd *unstructured.Unstructured, root map[string]any) {
	status, _, _ := unstructured.NestedMap(root, "properties", "status")
	if status == nil {
		status = map[string]any{}
	}
	// A v2 XRD may not list spec.connectionSecretKeys (its Composition
	// composes the Secret), so it names them in an annotation.
	keys, _, _ := unstructured.NestedStringSlice(xrd.Object, "spec", "connectionSecretKeys")
	if ann := xrd.GetAnnotations()[envoffering.AnnotationConnectionKeys]; keys == nil && ann != "" {
		for k := range strings.SplitSeq(ann, ",") {
			keys = append(keys, strings.TrimSpace(k))
		}
	}
	if keys == nil {
		keys = []string{}
	}
	// Unstructured content is JSON values, which always marshal.
	statusJSON, _ := json.MarshalIndent(status, "", "  ")
	keysJSON, _ := json.Marshal(keys)
	files[envoffering.StatusSchemaFile] = append(statusJSON, '\n')
	files[envoffering.ConnectionKeysFile] = append(keysJSON, '\n')
}

// interfaceGroup is the API group of the canonical interfaces' XRDs; a
// major beyond the first is published at v<N>.interfaceGroup.
const interfaceGroup = "catalog.pacto.trianalab.io"

// Candidates are the slugs of the canonical interfaces xrd may implement,
// best first: the one its adapterkit.AnnotationImplements names, then each
// interface XRD among xrds (of interfaceGroup) whose required spec fields
// xrd declares by name, at the top of its spec or under spec.parameters,
// ranked by how many of the interface's fields it declares, then by slug.
// An interface XRD implements none. The class, restore and extensions
// fields are no core input to match.
func Candidates(xrd *unstructured.Unstructured, xrds []unstructured.Unstructured) []string {
	group, _, _ := unstructured.NestedString(xrd.Object, "spec", "group")
	if isInterfaceGroup(group) {
		return nil
	}
	var out []string
	if a := xrd.GetAnnotations()[adapterkit.AnnotationImplements]; contract.ValidServiceName(a) {
		out = append(out, a)
	}
	have, _ := specFields(xrd)
	type ranked struct {
		slug    string
		overlap int
	}
	var found []ranked
	for i := range xrds {
		g, _, _ := unstructured.NestedString(xrds[i].Object, "spec", "group")
		fields, required := specFields(&xrds[i])
		if !isInterfaceGroup(g) || len(fields) == 0 || slices.Contains(out, Slug(&xrds[i])) {
			continue
		}
		if slices.ContainsFunc(required, func(f string) bool { return !slices.Contains(have, f) }) {
			continue
		}
		overlap := len(slices.DeleteFunc(slices.Clone(fields), func(f string) bool { return !slices.Contains(have, f) }))
		if overlap > 0 {
			found = append(found, ranked{Slug(&xrds[i]), overlap})
		}
	}
	slices.SortFunc(found, func(a, b ranked) int {
		if a.overlap != b.overlap {
			return b.overlap - a.overlap
		}
		return strings.Compare(a.slug, b.slug)
	})
	for _, f := range found {
		out = append(out, f.slug)
	}
	return slices.Compact(out)
}

// isInterfaceGroup reports whether g is the group of a canonical
// interface's XRD at any major.
func isInterfaceGroup(g string) bool {
	return g == interfaceGroup || strings.HasSuffix(g, "."+interfaceGroup)
}

// specFields are the field names xrd's served and referenceable spec
// declares, at its top and under spec.parameters, and the required ones,
// leaving out the class, restore and extensions fields; none when xrd
// serves no such version.
func specFields(xrd *unstructured.Unstructured) (fields, required []string) {
	root, err := pickVersion(xrd)
	if err != nil {
		return nil, nil
	}
	spec, _, _ := unstructured.NestedMap(root, "properties", "spec")
	params, _, _ := unstructured.NestedMap(spec, "properties", "parameters")
	skip := []string{"class", adapterRestoreKey, schemax.ExtensionsProperty, "parameters"}
	for _, node := range []map[string]any{spec, params} {
		props, _ := node["properties"].(map[string]any)
		for k := range props {
			if !slices.Contains(skip, k) {
				fields = append(fields, k)
			}
		}
		req, _ := node["required"].([]any)
		for _, r := range req {
			if s, ok := r.(string); ok && !slices.Contains(skip, s) {
				required = append(required, s)
			}
		}
	}
	slices.Sort(fields)
	return slices.Compact(fields), required
}

// digest is data's sha256 as a record source digest.
func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
