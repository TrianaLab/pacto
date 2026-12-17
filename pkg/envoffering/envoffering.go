// Package envoffering is the version-1 interface of an offering that
// produces a cluster: the capability that marks it, the composite status
// fields and connection key Pacto reads from what it produces, and the
// configuration parameter whose closed enum names the ProviderConfigs a
// target maps to. It reads contracts and schemas only; it never names a
// provider.
package envoffering

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/adapterkit"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// Capability is the extension capability an offering declares when it
// produces a cluster. It is a marker: no producer checks it.
const Capability = "pacto.trianalab.io/cluster"

// InferredField is the inferred-record field of a contribution inferred to
// produce a cluster: a contribution declares no capabilities, so acceptance
// declares Capability from it.
const InferredField = "capabilities[" + Capability + "]"

// AnnotationProduces, set to ProducesCluster on a resource definition, marks
// the offering mapped from it as one that produces a cluster.
const (
	AnnotationProduces = "pacto.trianalab.io/produces"
	ProducesCluster    = "cluster"
)

// AnnotationConnectionKeys, on a resource definition that may not list its
// connection secret keys in its spec, names them, comma-separated: the keys
// of the Secret created with each resource.
const AnnotationConnectionKeys = "pacto.trianalab.io/connection-secret-keys"

// The bundle files of an offering that produces a cluster: the schema of
// the status its composite reports, and the keys of its connection secret
// (a JSON list of strings).
const (
	StatusSchemaFile   = "cluster/status.schema.json"
	ConnectionKeysFile = "cluster/connection-keys.json"
)

// Interface is what Pacto reads from a produced cluster: three string
// fields of the composite status and the key of the connection secret
// holding its kubeconfig, which Pacto names and never reads. IssuerCA is an
// optional fourth field, the PEM certificate authority the issuer serves
// with, which an offering whose issuer a public CA signs leaves out.
type Interface struct {
	UID           string
	Issuer        string
	MemberKey     string
	IssuerCA      string
	ConnectionKey string
}

// InterfaceV1 is version 1 of the interface.
var InterfaceV1 = Interface{
	UID:           "status.cluster.uid",
	Issuer:        "status.cluster.oidcIssuer",
	MemberKey:     "status.cluster.memberKeyID",
	IssuerCA:      "status.cluster.issuerCA",
	ConnectionKey: "kubeconfig",
}

// Produces reports whether c declares that it produces a cluster.
func Produces(c *contract.Contract) bool {
	return c != nil && slices.ContainsFunc(c.Capabilities, func(cap contract.Capability) bool {
		return cap.Type == contract.CapabilityExtension && cap.Ref == Capability
	})
}

// CheckInterface lists what statusSchema (the schema of the composite's
// status) and connectionKeys lack of InterfaceV1: each status path not
// typed string, then the connection key when absent. Empty when complete.
// It is the conformance kit's output check with InterfaceV1 as its data.
func CheckInterface(statusSchema map[string]any, connectionKeys []string) []string {
	var paths []string
	for _, p := range []string{InterfaceV1.UID, InterfaceV1.Issuer, InterfaceV1.MemberKey} {
		paths = append(paths, strings.TrimPrefix(p, "status.")) // the schema is status's own
	}
	return adapterkit.MissingOutputs(statusSchema, connectionKeys, paths, []string{InterfaceV1.ConnectionKey}, "string")
}

// CheckBundle is CheckInterface over the bundle files of fsys; a file that
// is absent or no JSON of its shape lacks everything it would hold.
func CheckBundle(fsys fs.FS) []string {
	var status map[string]any
	var keys []string
	if raw, err := fs.ReadFile(fsys, StatusSchemaFile); err == nil {
		_ = json.Unmarshal(raw, &status) // unreadable is empty
	}
	if raw, err := fs.ReadFile(fsys, ConnectionKeysFile); err == nil {
		_ = json.Unmarshal(raw, &keys)
	}
	return CheckInterface(status, keys)
}

// KeywordProviderConfig marks a configuration parameter whose enum values
// each name one ProviderConfig of {apiVersion, kind}: the closed target list.
const KeywordProviderConfig = "x-pacto-provider-config"

// Target is one value of a marked parameter and the ProviderConfig it names.
type Target struct {
	Parameter  string
	Name       string
	APIVersion string
	Kind       string
}

// TargetParameters are the targets of every parameter of schema marked
// KeywordProviderConfig, by parameter path then enum order. A marked
// parameter with no string enum, or whose mark names no apiVersion and
// kind, is an error: its target list is open.
func TargetParameters(schema map[string]any) ([]Target, error) {
	var out []Target
	var errs []string
	targetWalk(schema, "", &out, &errs)
	if len(errs) > 0 {
		return out, errors.New(strings.Join(errs, "; "))
	}
	return out, nil
}

// targetWalk appends the targets of node's properties, at prefix, and of
// theirs.
func targetWalk(node map[string]any, prefix string, out *[]Target, errs *[]string) {
	props, _ := node["properties"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		p, _ := props[name].(map[string]any)
		path := prefix + name
		if mark, ok := p[KeywordProviderConfig]; ok {
			ts, err := targets(path, mark, p["enum"])
			*out = append(*out, ts...)
			if err != nil {
				*errs = append(*errs, err.Error())
			}
		}
		targetWalk(p, path+".", out, errs)
	}
}

// targets are the targets of the parameter at path marked mark with enum.
func targets(path string, mark, enum any) ([]Target, error) {
	m, _ := mark.(map[string]any)
	apiVersion, _ := m["apiVersion"].(string)
	kind, _ := m["kind"].(string)
	values, _ := enum.([]any)
	if apiVersion == "" || kind == "" || len(values) == 0 {
		return nil, errors.New(path + ": " + KeywordProviderConfig + " needs apiVersion, kind and an enum of ProviderConfig names")
	}
	out := make([]Target, 0, len(values))
	for _, v := range values {
		name, ok := v.(string)
		if !ok || name == "" {
			return nil, errors.New(path + ": each enum value names a ProviderConfig")
		}
		out = append(out, Target{Parameter: path, Name: name, APIVersion: apiVersion, Kind: kind})
	}
	return out, nil
}
