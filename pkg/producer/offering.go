package producer

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// OfferingFile is the bundle file of an offering that names what makes
// it: one producer per environment it is available in (DM-11), where its
// claims render, what it may create and what it gives a consumer.
const OfferingFile = "producers.yaml"

// MaxOfferingFileBytes is the largest producers file ParseBinding reads,
// charged before decoding.
const MaxOfferingFileBytes = 64 << 10

// maxBindingEntries bounds the producers and creates one file lists.
const maxBindingEntries = 32

// Where an offering's claims render.
const (
	RendersOnWorkload     = "workload"
	RendersOnControlPlane = "control-plane"
)

// Binding is an offering's producers file.
type Binding struct {
	// Producers is the producer ref, pinned to a digest, per environment
	// the offering is available in.
	Producers map[string]string `json:"producers,omitempty" yaml:"producers,omitempty" doc:"The producer ref, pinned to a digest, per environment the offering is available in"`
	// Observed is the producer a detection observed, which Pacto never
	// installs: an offering accepted from what a cluster runs.
	Observed *Observed `json:"observed,omitempty" yaml:"observed,omitempty" doc:"The producer a detection observed, which Pacto never installs"`
	// Adopts says the offering's claims adopt a workload that already runs
	// (pacto block plan offering --start wrap drafts it): what Pacto adopted
	// outlives a removal, so its provisions are always kept on delete.
	Adopts bool `json:"adopts,omitempty" yaml:"adopts,omitempty" doc:"True when the offering's claims adopt a workload that already runs; its provisions are always kept on delete"`
	// Cost is what the producers say an instance costs: none, or unset,
	// which is a cost.
	Cost      string  `json:"cost,omitempty" yaml:"cost,omitempty" doc:"none when an instance costs nothing; unset is a cost"`
	RendersOn string  `json:"rendersOn,omitempty" yaml:"rendersOn,omitempty" doc:"workload (the default) or control-plane"`
	Creates   []GVK   `json:"creates,omitempty" yaml:"creates,omitempty" doc:"The object kinds the producer may create for a claim, by group and kind"`
	Outputs   Outputs `json:"outputs,omitzero" yaml:"outputs,omitempty" doc:"What a claim gives the consuming workload"`
}

// Observed is a producer a detection observed.
type Observed struct {
	Name      string `json:"name" yaml:"name" doc:"The producer's name"`
	Detection string `json:"detection" yaml:"detection" doc:"The detection that observed it"`
}

// Outputs is what a claim gives the consuming workload: connection keys in
// the Secret it names in the service's namespace, or an identity binding.
// Pacto wires a connection only for what they declare (WorkloadSecret).
type Outputs struct {
	Keys []string `json:"keys,omitempty" yaml:"keys,omitempty" doc:"The connection keys a claim's Secret holds"`
	// Secret is the name of the Secret the keys land in, as the producer
	// writes it: SecretNamePlaceholder stands for the claim's resource name,
	// the composite's metadata.name.
	Secret string `json:"secret,omitempty" yaml:"secret,omitempty" doc:"The name of the Secret the keys land in; {name} stands for the claim's resource name"`
	// KeyMap renames: the key of the Secret each connection key the
	// workload reads is read from (the key itself otherwise).
	KeyMap      map[string]string `json:"keyMap,omitempty" yaml:"keyMap,omitempty" doc:"The Secret key each connection key the workload reads is read from"`
	Identity    *IdentityOutput   `json:"identity,omitempty" yaml:"identity,omitempty" doc:"The field the workload's ServiceAccount is passed to"`
	SecretStore string            `json:"secretStore,omitempty" yaml:"secretStore,omitempty" doc:"The secrets-store offering ref the keys of a control-plane offering land in"`
}

// SecretNamePlaceholder stands, in Outputs.Secret, for the claim's
// resource name.
const SecretNamePlaceholder = "{name}"

// WorkloadSecret is the Secret, in the consumer's namespace, a claim of
// resource gives its workload, and whether b declares one: a workload
// offering whose outputs name keys and the Secret they land in. A nil
// binding declares none.
func (b *Binding) WorkloadSecret(resource string) (string, bool) {
	if b == nil || b.RendersOn == RendersOnControlPlane || len(b.Outputs.Keys) == 0 || b.Outputs.Secret == "" {
		return "", false
	}
	return strings.Replace(b.Outputs.Secret, SecretNamePlaceholder, resource, 1), true
}

// UndeclaredOutputs is why an offering with the producers file b (nil for
// none) gives the workload nothing Pacto can wire, "" when its outputs
// declare what a claim gives: keys and their Secret, an identity binding or
// a secrets-store.
func (b *Binding) UndeclaredOutputs() string {
	switch {
	case b == nil:
		return "it ships no " + OfferingFile
	case b.Outputs.Identity != nil || b.Outputs.SecretStore != "":
		return ""
	case len(b.Outputs.Keys) == 0:
		return "its " + OfferingFile + " declares no outputs"
	case b.Outputs.Secret == "":
		return "its " + OfferingFile + " declares keys but no outputs.secret they land in"
	}
	return ""
}

// UndeclaredOutputsNote is the words of ConnectionOutputsUndeclared for the
// configuration that names offering, whose producers file is b: "" when b
// declares what a claim gives the workload.
func (b *Binding) UndeclaredOutputsNote(configuration, offering string) string {
	why := b.UndeclaredOutputs()
	if why == "" {
		return ""
	}
	return "configuration " + configuration + " names offering " + offering + ", which gives the workload no keys, so Pacto wires no connection for it: " + why
}

// ReadBinding reads the producers file of an offering bundle fsys: nil for
// none.
func ReadBinding(fsys fs.FS) (*Binding, error) {
	if fsys == nil {
		return nil, nil
	}
	data, err := fs.ReadFile(fsys, OfferingFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", OfferingFile, err)
	}
	b, err := ParseBinding(data)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

// IdentityOutput passes the consuming workload's ServiceAccount to a field
// of the claim.
type IdentityOutput struct {
	ServiceAccountField string `json:"serviceAccountField" yaml:"serviceAccountField" doc:"The claim field the workload's ServiceAccount name is set at"`
}

// ParseBinding reads a producers file strictly: its size is charged before
// it is decoded, an unknown key is refused, rendersOn defaults to workload,
// a producer is named either per environment by ref or as observed, and
// the lists are bounded. An empty file names nothing.
func ParseBinding(data []byte) (Binding, error) {
	if len(data) > MaxOfferingFileBytes {
		return Binding{}, fmt.Errorf("%s is %d bytes, at most %d", OfferingFile, len(data), MaxOfferingFileBytes)
	}
	var b Binding
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&b); err != nil && !errors.Is(err, io.EOF) {
		return Binding{}, fmt.Errorf("%s: %w", OfferingFile, err)
	}
	if b.RendersOn == "" {
		b.RendersOn = RendersOnWorkload
	}
	return b, b.valid()
}

// NamesProducer reports whether b says anything of what makes the
// offering: a producer by environment or observed, kinds it creates, an
// adoption or the control plane. A file that declares only outputs (an
// offering a catalog package the platform team installs makes, such as a
// starter) names none, as no file does.
func (b *Binding) NamesProducer() bool {
	return b != nil && (len(b.Producers) > 0 || b.Observed != nil || len(b.Creates) > 0 || b.Adopts || b.RendersOn == RendersOnControlPlane)
}

// Adopted reports whether b's claims adopt what already runs: a wrapped
// workload, or a producer a detection observed. Nil adopts nothing.
func (b *Binding) Adopted() bool { return b != nil && (b.Adopts || b.Observed != nil) }

// valid is what the decoder cannot say about b.
func (b Binding) valid() error {
	switch {
	case b.RendersOn != RendersOnWorkload && b.RendersOn != RendersOnControlPlane:
		return fmt.Errorf("%s: rendersOn is %q, either %s or %s", OfferingFile, b.RendersOn, RendersOnWorkload, RendersOnControlPlane)
	case len(b.Producers) > maxBindingEntries || len(b.Creates) > maxBindingEntries:
		return fmt.Errorf("%s names %d producers and %d kinds it creates, at most %d each", OfferingFile, len(b.Producers), len(b.Creates), maxBindingEntries)
	case b.Observed != nil && (b.Observed.Name == "" || b.Observed.Detection == "" || len(b.Producers) > 0):
		return fmt.Errorf("%s: an observed producer names its name and detection, and the file names no producer by ref beside it", OfferingFile)
	}
	if err := b.Outputs.valid(); err != nil {
		return err
	}
	return b.validEntries()
}

// valid is what the decoder cannot say about o.
func (o Outputs) valid() error {
	if o.Secret != "" && strings.Count(o.Secret, SecretNamePlaceholder) != 1 {
		return fmt.Errorf("%s: outputs.secret %q names the claim's resource as %s exactly once",
			OfferingFile, o.Secret, SecretNamePlaceholder)
	}
	for k, from := range o.KeyMap {
		if from == "" || !slices.Contains(o.Keys, k) {
			return fmt.Errorf("%s: outputs.keyMap maps %s, which is no key of outputs.keys, or from no Secret key", OfferingFile, k)
		}
	}
	return nil
}

// validEntries is what the decoder cannot say about b's producers and creates.
func (b Binding) validEntries() error {
	for env, ref := range b.Producers {
		if env == "" || ref == "" {
			return fmt.Errorf("%s: producers maps each environment to a producer ref", OfferingFile)
		}
	}
	for i, g := range b.Creates {
		if g.Kind == "" {
			return fmt.Errorf("%s: creates[%d] names no kind", OfferingFile, i)
		}
	}
	return nil
}

// CheckBinding is what an offering's producers file must hold: a producer
// for every environment in available (nil when the availability was not
// read, which checks nothing here), no kind that grants access in creates,
// and, for an offering whose claims render on the control plane and give
// connection keys, the secrets-store the keys land in (keys never cross
// the member link).
func CheckBinding(b Binding, available []string) []refusal.Refusal {
	var out []refusal.Refusal
	for _, env := range available {
		if b.Producers[env] == "" {
			out = append(out, *refusal.New(refusal.OfferingWithoutProducer, "producers."+env,
				"the offering is available in "+env+" and names no producer for it in "+OfferingFile))
		}
	}
	for i, g := range b.Creates {
		if why := Denied(g); why != "" {
			out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, fmt.Sprintf("creates[%d]", i), why))
		}
	}
	if b.RendersOn == RendersOnControlPlane && len(b.Outputs.Keys) > 0 && b.Outputs.SecretStore == "" {
		out = append(out, *refusal.New(refusal.ParameterRequired, "outputs.secretStore",
			"a control-plane offering's connection keys never cross the member link: name the secrets-store offering they land in, or give an identity output instead"))
	}
	return out
}

// accessGroups are the API groups whose kinds grant access to a cluster.
var accessGroups = []string{"rbac.authorization.k8s.io", "admissionregistration.k8s.io", "apiextensions.k8s.io", "certificates.k8s.io"}

// Denied is why an offering may never create g, "" when it may: a kind
// that grants access, or a Secret, which only outputs.keys gives.
func Denied(g GVK) string {
	switch {
	case slices.Contains(accessGroups, g.Group) || g.Group == "" && (g.Kind == "Namespace" || g.Kind == "ServiceAccount"):
		return KindName(g) + " grants access, and Pacto never lets an offering create access"
	case g.Group == "" && g.Kind == "Secret":
		return "a Secret comes only through outputs.keys, never through creates"
	}
	return ""
}

// KindName is g as group/kind, the kind alone for the core group.
func KindName(g GVK) string {
	if g.Group == "" {
		return g.Kind
	}
	return g.Group + "/" + g.Kind
}
