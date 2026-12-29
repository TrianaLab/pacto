// Package producer is the document of the block kind producer: what makes
// an offering (a Crossplane provider, function or configuration package, a
// chart, or a producer Pacto hosts), pinned by digest, the members it
// installs on and the cloud identity it runs under on each. A producer is a
// signed declaration, never a contract bundle, and it never holds a
// credential. The package is Kubernetes-free: it is the documented producer
// format and the only core place that names the packages it reads.
package producer

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/semver"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// MediaType is the media type of a producer declaration layer.
const MediaType = "application/vnd.pacto.producer.v1+yaml"

// File is the path of the declaration among a producer block's files.
const File = "producer.yaml"

// MaxBytes is the largest declaration Parse reads, charged before decoding.
const MaxBytes = 256 << 10

// FileMediaType is the media type of each hosted file's layer in a
// producer artifact, beside the declaration's.
const FileMediaType = "application/vnd.pacto.producer.file.v1"

// The bounds of a hosted producer's files, charged before any is read.
const (
	MaxHostedFiles = 32
	MaxHostedBytes = 1 << 20
)

// The producer types.
const (
	TypeProvider      = "provider"
	TypeFunction      = "function"
	TypeConfiguration = "configuration"
	TypeChart         = "chart"
	TypeHosted        = "hosted"
)

// RemovalFile is the file a published delete or retire adds beside the
// declaration it removes, signed with it: one line, "action: delete" or
// "action: retire". An installer removes what it installed for a producer
// only when the producer's head carries it.
const RemovalFile = "removal.yaml"

// RemovalYAML is the RemovalFile content that publishes action.
func RemovalYAML(action string) []byte { return []byte("action: " + action + "\n") }

// Removal is the action files publish ("delete" or "retire"), "" when
// they hold no RemovalFile or one of another shape.
func Removal(files map[string][]byte) string {
	switch a := string(files[RemovalFile]); a {
	case "action: delete\n", "action: retire\n":
		return strings.TrimSuffix(strings.TrimPrefix(a, "action: "), "\n")
	}
	return ""
}

// SourceSecret is the identity source that reads a static credential
// through a secrets-store reference.
const SourceSecret = "Secret"

//go:embed schema/producer.schema.json
var schemaBytes []byte

// SchemaBytes is the closed JSON Schema of a producer declaration.
func SchemaBytes() []byte { return bytes.Clone(schemaBytes) }

// Doc is one producer declaration.
type Doc struct {
	Kind    string `json:"kind" doc:"Always Producer"`
	Name    string `json:"name" doc:"The producer's name, a DNS label unique across producers"`
	Version string `json:"version" doc:"The declaration's semver version"`
	Spec    Spec   `json:"spec" doc:"What the producer is, where it installs and who it runs as"`
}

// Spec is what a producer is, where it installs and who it runs as.
type Spec struct {
	Type         string     `json:"type" doc:"provider, function, configuration, chart or hosted"`
	Package      string     `json:"package,omitempty" doc:"The OCI reference of the package or chart, pinned with @sha256; absent only for a hosted producer"`
	Dependencies []Package  `json:"dependencies,omitempty" doc:"Every package the package depends on, each pinned; dependency resolution is always off"`
	Install      []Install  `json:"install,omitempty" doc:"The members the producer installs on"`
	Identity     []Identity `json:"identity,omitempty" doc:"The cloud identity the producer runs under on each member, a principal and never a credential"`
	Hosted       *Hosted    `json:"hosted,omitempty" doc:"The files of a producer Pacto hosts, published in the same artifact"`
}

// Package is one dependency, pinned by digest.
type Package struct {
	Type    string `json:"type" doc:"provider, function or configuration"`
	Package string `json:"package" doc:"The OCI reference, pinned with @sha256"`
}

// Install is one member the producer installs on.
type Install struct {
	Member   string `json:"member" doc:"A member cluster's name or UID, as pacto cluster list or pacto_fleet_clusters names it"`
	Identity string `json:"identity,omitempty" doc:"The member's installation key name, resolved at plan time so a renamed or spoofed member never matches"`
}

// Identity is the cloud identity a producer runs under on one member.
type Identity struct {
	Member    string `json:"member" doc:"The member the identity applies on"`
	Cloud     string `json:"cloud" doc:"aws, gcp or azure"`
	Source    string `json:"source" doc:"IRSA, PodIdentity, InjectedIdentity, OIDCTokenFile or Secret"`
	Principal string `json:"principal,omitempty" doc:"The role, service account or managed identity the provider runs as"`
	SecretRef string `json:"secretRef,omitempty" doc:"The secrets-store path of a static credential, for source Secret only"`
}

// Hosted is a producer Pacto hosts: its base and its files.
type Hosted struct {
	Base  string   `json:"base" doc:"composition, chart or own"`
	Files []string `json:"files,omitempty" doc:"The paths of the hosted files in the artifact"`
}

// GVK is one object kind, spelled without importing Kubernetes.
type GVK struct {
	Group   string `json:"group,omitempty"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
}

// Writes is the object kinds the producer installer writes.
func Writes() []GVK {
	return []GVK{
		{"pkg.crossplane.io", "v1", "Provider"}, {"pkg.crossplane.io", "v1", "Function"},
		{"pkg.crossplane.io", "v1", "Configuration"}, {"pkg.crossplane.io", "v1beta1", "DeploymentRuntimeConfig"},
		{"apiextensions.crossplane.io", "v1", "CompositeResourceDefinition"}, {"apiextensions.crossplane.io", "v1", "Composition"},
	}
}

// Repository is where the producer name is published under registry.
func Repository(registry, name string) string {
	return path.Join(registry, "platform", "producers", name)
}

// IsRepository is whether repo is where Repository publishes a producer.
func IsRepository(repo string) bool {
	return strings.HasSuffix(path.Dir(repo), "/platform/producers")
}

var compiled = sync.OnceValue(func() *jsonschema.Schema {
	// The schema is embedded: a malformed one fails MustCompile in every test.
	doc, _ := jsonschema.UnmarshalJSON(bytes.NewReader(schemaBytes))
	c := jsonschema.NewCompiler()
	_ = c.AddResource("producer.schema.json", doc) // the one resource of a fresh compiler
	return c.MustCompile("producer.schema.json")
})

// Parse reads one declaration strictly: its size is charged before it is
// decoded, it holds one YAML document, the closed schema admits it and
// it decodes into Doc.
func Parse(b []byte) (Doc, error) {
	if len(b) > MaxBytes {
		return Doc{}, fmt.Errorf("%s is %s, at most %d", File, words.Count(len(b), "byte", "bytes"), MaxBytes)
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return Doc{}, fmt.Errorf("%s: %w", File, err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Doc{}, fmt.Errorf("%s holds more than one document", File)
	}
	j, err := json.Marshal(raw)
	if err != nil {
		return Doc{}, fmt.Errorf("%s: %w", File, err)
	}
	inst, _ := jsonschema.UnmarshalJSON(bytes.NewReader(j)) // j was just marshalled
	if err := compiled().Validate(inst); err != nil {
		return Doc{}, fmt.Errorf("%s: %w", File, err)
	}
	var d Doc
	_ = json.Unmarshal(j, &d) // the closed schema admitted j, field for field (TestProducerSchemaMatchesDoc)
	return d, nil
}

// DraftVersion is the version a producer draft declares: the change's,
// else the semver the package's tag spells, else the head's. Every planner
// drafts with it, so a draft that changes only its package or install never
// loses the version the schema requires.
func DraftVersion(change, pkg, head string) string {
	if change == "" && pkg != "" {
		_, tag, _ := contract.SplitOCIRef(contract.TrimOCIScheme(pkg))
		change = strings.TrimPrefix(tag, "v")
	}
	if change != "" {
		return change
	}
	return head
}

// Check is what the schema cannot say: a semver version, every package
// pinned to a digest, a package for every type but hosted and a hosted
// block for hosted, at least one member to install on, and a secrets-store
// reference for an identity that reads a static credential.
func Check(d Doc) []refusal.Refusal {
	var out []refusal.Refusal
	if _, err := semver.Parse(d.Version, semver.Strict); err != nil {
		out = append(out, *refusal.New(refusal.ContractInvalid, "version", fmt.Sprintf("The producer %s declares version %q, which is no semver version.", d.Name, d.Version)))
	}
	out = append(out, typeAndPackage(d.Spec)...)
	for i, p := range d.Spec.Dependencies {
		out = append(out, pin("spec.dependencies["+strconv.Itoa(i)+"].package", p.Package)...)
	}
	if len(d.Spec.Install) == 0 {
		out = append(out, *refusal.New(refusal.ParameterRequired, "spec.install", "The producer "+d.Name+" names no member to install on: set install to [{member: <a member cluster's name or UID>}], as pacto cluster list or pacto_fleet_clusters names it."))
	}
	for i, id := range d.Spec.Identity {
		if id.Source == SourceSecret && id.SecretRef == "" {
			out = append(out, *refusal.New(refusal.ParameterRequired, "spec.identity["+strconv.Itoa(i)+"].secretRef",
				"The identity source Secret on "+id.Member+" names no secrets-store reference: Pacto never holds the credential."))
		}
	}
	return out
}

// typeAndPackage: a hosted producer has its hosted block and no package;
// every other type has a pinned package and no hosted block.
func typeAndPackage(s Spec) []refusal.Refusal {
	if s.Type == TypeHosted {
		var out []refusal.Refusal
		if s.Package != "" {
			out = append(out, *refusal.New(refusal.ContractInvalid, "spec.package", "a hosted producer is published with its files and names no package"))
		}
		if s.Hosted == nil {
			out = append(out, *refusal.New(refusal.ParameterRequired, "spec.hosted", "A hosted producer names its base and files in spec.hosted."))
		}
		return out
	}
	if s.Hosted != nil {
		return []refusal.Refusal{*refusal.New(refusal.ContractInvalid, "spec.hosted", "a "+s.Type+" producer installs its package and hosts no files: use type hosted")}
	}
	if s.Package == "" {
		return []refusal.Refusal{*refusal.New(refusal.ContractInvalid, "spec.package", "a "+s.Type+" producer names the package it installs")}
	}
	return pin("spec.package", s.Package)
}

// pinned reports whether ref names a sha256 digest.
func pinned(ref string) bool {
	r, err := contract.ParseOCIReference(contract.TrimOCIScheme(ref))
	return err == nil && r.RequireDigest() == nil
}

// pin refuses ref at at unless it names a sha256 digest.
func pin(at, ref string) []refusal.Refusal {
	if pinned(ref) {
		return nil
	}
	return []refusal.Refusal{*refusal.New(refusal.BlockRefNotPinned, at, "The reference "+ref+" names no sha256 digest, so what it installs may change: pin it with @sha256:<digest>")}
}
