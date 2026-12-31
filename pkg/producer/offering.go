package producer

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/words"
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
	// Cost is what the producers say an instance costs: none, a monthly
	// price per class and the free allowance it draws from, or unset,
	// which is a cost.
	Cost      Cost    `json:"cost,omitzero" yaml:"cost,omitempty" doc:"none when an instance costs nothing, or a monthly price and the free allowance it draws from per class; unset is a cost"`
	RendersOn string  `json:"rendersOn,omitempty" yaml:"rendersOn,omitempty" doc:"workload (the default) or control-plane"`
	Creates   []GVK   `json:"creates,omitempty" yaml:"creates,omitempty" doc:"The object kinds the producer may create for a claim, by group and kind"`
	Outputs   Outputs `json:"outputs,omitzero" yaml:"outputs,omitempty" doc:"What a claim gives the consuming workload"`
	// AllowedAccounts is the cloud accounts (an AWS account, a GCP project,
	// an Azure subscription) the offering's claims may reach: a producer's
	// generated cloud policy on a member whose identity is in another
	// account leaves the offering out (builder round 10 B7). Empty is every
	// account a producer's identity names.
	AllowedAccounts []string `json:"allowedAccounts,omitempty" yaml:"allowedAccounts,omitempty" doc:"The cloud accounts (AWS account, GCP project, Azure subscription) the offering's claims may reach; empty is every account a producer's identity names"`

	// An implementing offering binds adapters of its interface (D9): the
	// default adapter and its platform values, a default per class, and
	// overrides per environment.
	Adapter        string                    `json:"adapter,omitempty" yaml:"adapter,omitempty" doc:"The adapter ref, pinned to a digest, every environment uses unless it overrides it"`
	AdapterValues  map[string]any            `json:"adapterValues,omitempty" yaml:"adapterValues,omitempty" doc:"The platform-owned extension values of the default adapter"`
	AdapterByClass map[string]string         `json:"adapterByClass,omitempty" yaml:"adapterByClass,omitempty" doc:"The adapter ref, pinned to a digest, per class of the interface"`
	Adapters       map[string]AdapterBinding `json:"adapters,omitempty" yaml:"adapters,omitempty" doc:"The adapter, platform values and per-class adapters of one environment"`
	// Overlay narrows the interface's core for the teams that claim the
	// offering (D2): defaults, limits and hidden fields, a JSON Schema
	// fragment that may only refuse more.
	Overlay map[string]any `json:"overlay,omitempty" yaml:"overlay,omitempty" doc:"The defaults, limits and hidden fields (x-pacto-hidden) the offering sets on its interface's fields for every environment: a JSON Schema fragment over the core that may only narrow it"`

	// An adapter names how it implements its interface (D10): its
	// Crossplane package, the composite kind it writes, the Composition
	// each class picks and where each field lands (empty is identity).
	Producer string                  `json:"producer,omitempty" yaml:"producer,omitempty" doc:"The adapter's Crossplane package ref, pinned to a digest"`
	Target   *AdapterTarget          `json:"target,omitempty" yaml:"target,omitempty" doc:"The composite kind the adapter writes"`
	Classes  map[string]string       `json:"classes,omitempty" yaml:"classes,omitempty" doc:"The Composition each class the adapter serves picks; default for an interface with no class"`
	Fields   map[string]AdapterField `json:"fields,omitempty" yaml:"fields,omitempty" doc:"Where each core or extension field lands on the target"`
}

// AdapterBinding is one environment's override of an implementing
// offering: its adapter, that adapter's platform values and an adapter per
// class.
type AdapterBinding struct {
	Ref     string            `json:"ref,omitempty" yaml:"ref,omitempty" doc:"The adapter ref, pinned to a digest, this environment uses"`
	Values  map[string]any    `json:"values,omitempty" yaml:"values,omitempty" doc:"The platform-owned extension values this environment sets"`
	Classes map[string]string `json:"classes,omitempty" yaml:"classes,omitempty" doc:"The adapter ref, pinned to a digest, per class in this environment"`
	Overlay map[string]any    `json:"overlay,omitempty" yaml:"overlay,omitempty" doc:"The defaults, limits and hidden fields this environment sets on the interface's fields, narrowing the offering's overlay further"`
}

// AdapterTarget is the composite kind an adapter writes.
type AdapterTarget struct {
	APIVersion string `json:"apiVersion" yaml:"apiVersion" doc:"The composite's API version"`
	Kind       string `json:"kind" yaml:"kind" doc:"The composite's kind"`
}

// Key is t as <group>/<Kind>, the key a cluster's brownfield targets and
// managed resources go by.
func (t AdapterTarget) Key() string {
	group, _, _ := strings.Cut(t.APIVersion, "/")
	return group + "/" + t.Kind
}

// AdapterField is where one core or extension field lands on the target:
// its path, and a string template with a single {} when the value is
// formatted. It reads from a bare path too.
type AdapterField struct {
	To     string `json:"to" yaml:"to" doc:"The target field path"`
	Format string `json:"format,omitempty" yaml:"format,omitempty" doc:"A string template with a single {}"`
}

// UnmarshalYAML reads a bare path or {to, format}.
func (f *AdapterField) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		f.To = n.Value
		return nil
	}
	type plain AdapterField
	return n.Decode((*plain)(f))
}

// Implementing is whether b binds adapters: an implementing offering's
// producers file.
func (b Binding) Implementing() bool {
	return b.Adapter != "" || len(b.AdapterByClass) > 0 || len(b.Adapters) > 0
}

// IsAdapter is whether b names how an adapter implements its interface.
func (b Binding) IsAdapter() bool {
	return b.Producer != "" || b.Target != nil || len(b.Classes) > 0 || len(b.Fields) > 0 || len(b.Outputs.Status) > 0
}

// FieldTarget is where the adapter b lands the core or extension field src
// (a core path, or extensions.<adapterKey>.<field>): its fields entry,
// else the same path under spec (identity).
func (b Binding) FieldTarget(src string) AdapterField {
	if f, ok := b.Fields[src]; ok {
		return f
	}
	return AdapterField{To: "spec." + src}
}

// Composition is the Composition the adapter b picks for class, an absent
// class reading as DefaultClass; "" when b does not serve it.
func (b Binding) Composition(class string) string {
	return b.Classes[cmp.Or(class, DefaultClass)]
}

// DefaultClass is the classes key of an interface with no class: an absent
// class resolves to it.
const DefaultClass = "default"

// AdapterFor is the adapter ref an implementing offering binds in env for
// class ("" for none), and the binding path that names it: the
// environment's class override, else its own adapter, else the default for
// the class, else the default adapter. An empty class reads as
// DefaultClass. "" when b binds none there.
func (b Binding) AdapterFor(env, class string) (ref, at string) {
	class = cmp.Or(class, DefaultClass)
	o := b.Adapters[env]
	switch {
	case o.Classes[class] != "":
		return o.Classes[class], "adapters." + env + ".classes." + class
	case o.Ref != "":
		return o.Ref, "adapters." + env + ".ref"
	case b.AdapterByClass[class] != "":
		return b.AdapterByClass[class], "adapterByClass." + class
	}
	return b.Adapter, "adapter"
}

// ValuesFor is the platform values that apply in env and the path they sit
// at: an environment that names its own adapter sets them alone, at
// adapters.<env>.values; any other merges its values over adapterValues.
// ponytail: one value set per environment, whichever adapter a class picks
// there; the extension schema of each adapter takes the fields it declares.
func (b Binding) ValuesFor(env string) (values map[string]any, at func(field string) string) {
	o, ok := b.Adapters[env]
	if ok && o.Ref != "" {
		return o.Values, func(f string) string { return "adapters." + env + ".values." + f }
	}
	out := maps.Clone(b.AdapterValues)
	if out == nil {
		out = map[string]any{}
	}
	maps.Copy(out, o.Values)
	return out, func(f string) string {
		if _, own := o.Values[f]; own {
			return "adapters." + env + ".values." + f
		}
		return "adapterValues." + f
	}
}

// AdapterRefs is every adapter ref b binds, keyed by the path that names
// it, in path order.
func (b Binding) AdapterRefs() map[string]string {
	out := map[string]string{}
	if b.Adapter != "" {
		out["adapter"] = b.Adapter
	}
	for c, ref := range b.AdapterByClass {
		out["adapterByClass."+c] = ref
	}
	for env, o := range b.Adapters {
		if o.Ref != "" {
			out["adapters."+env+".ref"] = o.Ref
		}
		for c, ref := range o.Classes {
			out["adapters."+env+".classes."+c] = ref
		}
	}
	return out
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
	// workload reads is read from (the key itself otherwise). An adapter
	// maps its interface's canonical keys to the platform's.
	KeyMap      map[string]string `json:"keyMap,omitempty" yaml:"keyMap,omitempty" doc:"The Secret key each connection key the workload reads is read from"`
	Identity    *IdentityOutput   `json:"identity,omitempty" yaml:"identity,omitempty" doc:"The field the workload's ServiceAccount is passed to"`
	SecretStore string            `json:"secretStore,omitempty" yaml:"secretStore,omitempty" doc:"The secrets-store offering ref the keys of a control-plane offering land in"`
	// Status is an adapter's projection of its interface's status: the XR
	// status path each core status path is read from.
	Status map[string]string `json:"status,omitempty" yaml:"status,omitempty" doc:"The XR status path each core status path is read from"`
	// Endpoint is where a consumer's workload reaches what an adapter
	// makes: a default-deny environment allows the consumer's egress there.
	Endpoint *Endpoint `json:"endpoint,omitempty" yaml:"endpoint,omitempty" doc:"Where a consumer's workload reaches what the adapter makes, for its egress NetworkPolicy"`
}

// Endpoint is the port and protocol a consumer reaches an adapter's
// instance on, and the pods (Selector, in any namespace) or the address
// range (CIDR) it runs at; with neither, the egress the port allows goes
// anywhere. A port left out is the interface's network port.
type Endpoint struct {
	Port     int               `json:"port,omitempty" yaml:"port,omitempty" minimum:"1" maximum:"65535" doc:"The port a consumer connects to; the interface's network port when absent"`
	Protocol string            `json:"protocol,omitempty" yaml:"protocol,omitempty" enum:"TCP,UDP,SCTP" doc:"The transport protocol; TCP when absent"`
	Selector map[string]string `json:"selector,omitempty" yaml:"selector,omitempty" doc:"The labels of the pods that serve it, in any namespace"`
	CIDR     string            `json:"cidr,omitempty" yaml:"cidr,omitempty" doc:"The address range it is reached at, outside the cluster"`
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

// WorkloadKeys is every connection key b gives the workload: outputs.keys,
// then each key outputs.keyMap renames that they leave out (an adapter's
// keyMap may rename a key of its interface its own keys omit), sorted. A
// nil binding gives none.
func (b *Binding) WorkloadKeys() []string {
	if b == nil {
		return nil
	}
	keys := slices.Clone(b.Outputs.Keys)
	for _, k := range slices.Sorted(maps.Keys(b.Outputs.KeyMap)) {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	return keys
}

// ComposedSecretAllowed is the one rule for a core Secret a producer
// composes, which Allowed (before apply), the conformance kit's render and
// live legs and the provider adapter (after apply) all apply: the Secret
// named name is allowed only when it is connection, the connection Secret
// the outputs declare for the claim (WorkloadSecret, "" when they declare
// none). Any other composed Secret, an internal one included, is
// ProducerResourceNotAllowed: a producer writes no Secret its outputs do
// not name.
func ComposedSecretAllowed(name, connection string) bool {
	return connection != "" && name == connection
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
// the lists are bounded. The file holds one of three shapes: a standalone
// offering's producers, an implementing offering's adapter bindings (D9:
// no producers, creates, outputs.keys or rendersOn, which its adapters
// carry) or an adapter's own file (D10). An empty file names nothing.
func ParseBinding(data []byte) (Binding, error) {
	if len(data) > MaxOfferingFileBytes {
		return Binding{}, fmt.Errorf("%s is %s, at most %d", OfferingFile, words.Count(len(data), "byte", "bytes"), MaxOfferingFileBytes)
	}
	var b Binding
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&b); err != nil && !errors.Is(err, io.EOF) {
		return Binding{}, fmt.Errorf("%s: %w", OfferingFile, err)
	}
	if err := b.shape(); err != nil {
		return Binding{}, err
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

// shape refuses a file that mixes the three shapes, checked before
// rendersOn defaults.
func (b Binding) shape() error {
	producers := len(b.Producers) > 0 || b.Observed != nil
	switch {
	case b.Implementing() && b.IsAdapter():
		return fmt.Errorf("%s: an offering binds adapters and an adapter names its target; the file does both", OfferingFile)
	case b.Implementing() && (producers || len(b.Creates) > 0 || len(b.Outputs.Keys) > 0 || b.Outputs.Secret != "" || len(b.Outputs.KeyMap) > 0 ||
		b.Outputs.Identity != nil || b.RendersOn != ""):
		return fmt.Errorf("%s: an offering that binds adapters names no producers, creates, outputs.keys, outputs.secret, outputs.keyMap, outputs.identity or rendersOn: its adapters carry them", OfferingFile)
	case b.IsAdapter() && (producers || b.Outputs.SecretStore != ""):
		return fmt.Errorf("%s: an adapter names no producers or outputs.secretStore: the offering that binds it does", OfferingFile)
	}
	return nil
}

// valid is what the decoder cannot say about b.
func (b Binding) valid() error {
	switch {
	case b.RendersOn != RendersOnWorkload && b.RendersOn != RendersOnControlPlane:
		return fmt.Errorf("%s: rendersOn is %q, either %s or %s", OfferingFile, b.RendersOn, RendersOnWorkload, RendersOnControlPlane)
	case len(b.AllowedAccounts) > maxBindingEntries:
		return fmt.Errorf("%s allows %d cloud accounts, at most %d", OfferingFile, len(b.AllowedAccounts), maxBindingEntries)
	case len(b.Producers) > maxBindingEntries || len(b.Creates) > maxBindingEntries:
		return fmt.Errorf("%s names %s and %s it creates, at most %d each", OfferingFile, words.Count(len(b.Producers), "producer", "producers"), words.Count(len(b.Creates), "kind", "kinds"), maxBindingEntries)
	case len(b.AdapterRefs()) > maxBindingEntries || len(b.Classes) > maxBindingEntries || len(b.Fields) > maxBindingEntries*4:
		return fmt.Errorf("%s binds %s, %s and %s, at most %d, %d and %d", OfferingFile, words.Count(len(b.AdapterRefs()), "adapter", "adapters"), words.Count(len(b.Classes), "class", "classes"), words.Count(len(b.Fields), "field", "fields"), maxBindingEntries, maxBindingEntries, maxBindingEntries*4)
	case b.Observed != nil && (b.Observed.Name == "" || b.Observed.Detection == "" || len(b.Producers) > 0):
		return fmt.Errorf("%s: an observed producer names its name and detection, and the file names no producer by ref beside it", OfferingFile)
	}
	return b.validParts()
}

// validParts is what the decoder cannot say about b's target, outputs,
// producers and creates.
func (b Binding) validParts() error {
	if b.Target != nil && (b.Target.APIVersion == "" || b.Target.Kind == "") {
		return fmt.Errorf("%s: target names its apiVersion and kind", OfferingFile)
	}
	if err := b.Outputs.valid(b.IsAdapter()); err != nil {
		return err
	}
	if err := b.Cost.valid(b.Classes); err != nil {
		return err
	}
	return b.validEntries()
}

// valid is what the decoder cannot say about o. An adapter's keyMap names
// its interface's keys, which the kit judges (AdapterOutputUndeclared);
// any other keyMap names keys of outputs.keys.
func (o Outputs) valid(adapter bool) error {
	if o.Secret != "" && strings.Count(o.Secret, SecretNamePlaceholder) != 1 {
		return fmt.Errorf("%s: outputs.secret %q names the claim's resource as %s exactly once",
			OfferingFile, o.Secret, SecretNamePlaceholder)
	}
	for k, from := range o.KeyMap {
		if from == "" || !adapter && !slices.Contains(o.Keys, k) {
			return fmt.Errorf("%s: outputs.keyMap maps %s, which is no key of outputs.keys, or from no Secret key", OfferingFile, k)
		}
	}
	return o.Endpoint.valid()
}

// valid is what the decoder cannot say about an endpoint: a port in
// range, a NetworkPolicy protocol, and pods or an address range, never
// both.
func (e *Endpoint) valid() error {
	if e == nil {
		return nil
	}
	_, _, cidrErr := net.ParseCIDR(e.CIDR)
	switch {
	case e.Port < 0 || e.Port > 65535:
		return fmt.Errorf("%s: outputs.endpoint.port %d is outside 1-65535", OfferingFile, e.Port)
	case e.Protocol != "" && !slices.Contains([]string{"TCP", "UDP", "SCTP"}, e.Protocol):
		return fmt.Errorf("%s: outputs.endpoint.protocol %q is none of TCP, UDP and SCTP", OfferingFile, e.Protocol)
	case e.CIDR != "" && len(e.Selector) > 0:
		return fmt.Errorf("%s: outputs.endpoint names pods (selector) or an address range (cidr), never both", OfferingFile)
	case e.CIDR != "" && cidrErr != nil:
		return fmt.Errorf("%s: outputs.endpoint.cidr %q is no address range", OfferingFile, e.CIDR)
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
	for at, ref := range b.AdapterRefs() {
		if ref == "" {
			return fmt.Errorf("%s: %s names no adapter ref", OfferingFile, at)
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
// the member link). An implementing offering instead resolves an adapter,
// pinned to a digest, for every class of classes (the interface's enum;
// none reads as the classes b binds per class, else DefaultClass) in every environment in available; its adapters'
// rules together are [CheckAdapters].
func CheckBinding(b Binding, available, classes []string) []refusal.Refusal {
	out := checkAccounts(b)
	if b.Implementing() {
		return append(out, checkImplementing(b, available, classes)...)
	}
	for _, env := range available {
		if b.Producers[env] == "" {
			out = append(out, *refusal.New(refusal.OfferingWithoutProducer, "producers."+env,
				"the offering is available in "+env+" and names no producer for it in "+OfferingFile))
		}
	}
	for i, g := range b.Creates {
		if why := Denied(g); why.String() != "" {
			out = append(out, *refusal.New(refusal.ProducerResourceNotAllowed, fmt.Sprintf("creates[%d]", i), why.String()))
		}
	}
	if b.RendersOn == RendersOnControlPlane && len(b.Outputs.Keys) > 0 && b.Outputs.SecretStore == "" {
		out = append(out, secretStoreRequired())
	}
	return out
}

// account is an AWS account ID, a GCP project ID or an Azure subscription ID.
var account = regexp.MustCompile(`^[a-z0-9][-a-z0-9]{4,61}[a-z0-9]$`)

// checkAccounts refuses an allowed cloud account that names none, at its
// index.
func checkAccounts(b Binding) []refusal.Refusal {
	var out []refusal.Refusal
	for i, a := range b.AllowedAccounts {
		if !account.MatchString(a) {
			out = append(out, *refusal.New(refusal.ParameterOutOfRange, fmt.Sprintf("allowedAccounts[%d]", i),
				fmt.Sprintf("The account %q is no cloud account: use an AWS account ID such as 123456789012, a GCP project ID or an Azure subscription ID", a)))
		}
	}
	return out
}

// Allows reports whether b lets its claims reach the cloud account: every
// account when it names none.
func (b Binding) Allows(account string) bool {
	return len(b.AllowedAccounts) == 0 || slices.Contains(b.AllowedAccounts, account)
}

func secretStoreRequired() refusal.Refusal {
	return *refusal.New(refusal.ParameterRequired, "outputs.secretStore",
		"A control-plane offering's connection keys never cross the member link: name the secrets-store offering they land in, or give an identity output instead.")
}

// checkImplementing is CheckBinding of an offering that binds adapters.
func checkImplementing(b Binding, available, classes []string) []refusal.Refusal {
	var out []refusal.Refusal
	if len(classes) == 0 {
		classes = b.boundClasses()
	}
	for _, env := range available {
		for _, c := range classes {
			if ref, _ := b.AdapterFor(env, c); ref == "" {
				out = append(out, *refusal.New(refusal.OfferingWithoutProducer, "adapters."+env+".classes."+c,
					"the offering is available in "+env+" and binds no adapter for class "+c+" there in "+OfferingFile))
			}
		}
	}
	refs := b.AdapterRefs()
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		if !pinned(refs[at]) {
			out = append(out, *refusal.New(refusal.OfferingRefNotPinned, at, "The reference "+refs[at]+" names no sha256 digest, so the adapter it binds may change: pin it with @sha256:<digest>"))
		}
	}
	return out
}

// boundClasses is every class b binds an adapter for, in order, for an
// interface whose classes are no enum (a model's class is its name):
// DefaultClass when b binds none per class.
func (b Binding) boundClasses() []string {
	set := slices.Collect(maps.Keys(b.AdapterByClass))
	for _, o := range b.Adapters {
		set = slices.AppendSeq(set, maps.Keys(o.Classes))
	}
	if len(set) == 0 {
		return []string{DefaultClass}
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// BoundAdapter is one adapter an implementing offering binds, as read from
// its bundle: its adapter key (service.implements.adapter) and its own
// producers file.
type BoundAdapter struct {
	Key     string
	Binding Binding
}

// CheckAdapters is what the adapters an implementing offering b binds must
// hold together, adapters keyed by the refs b binds: one adapter key names
// one adapter repository in every environment (AdapterKeyConflict, so one
// key always means one extensions schema), and an adapter whose claims
// render on the control plane and give connection keys needs the offering
// to name the secrets-store they land in. A ref adapters lacks was not read
// and is judged by none of these.
func CheckAdapters(b Binding, adapters map[string]BoundAdapter) []refusal.Refusal {
	var out []refusal.Refusal
	repos := map[string]string{} // adapter key -> the first repository bound under it
	refs := b.AdapterRefs()
	needsStore := false
	for _, at := range slices.Sorted(maps.Keys(refs)) {
		a, read := adapters[refs[at]]
		if !read {
			continue
		}
		repo, _, _ := strings.Cut(refs[at], "@")
		switch first, seen := repos[a.Key]; {
		case !seen:
			repos[a.Key] = repo
		case first != repo:
			out = append(out, *refusal.New(refusal.AdapterKeyConflict, at, "adapter key "+a.Key+" names "+first+" and "+repo+
				": within one offering a key resolves to one adapter repository in every environment"))
		}
		needsStore = needsStore || a.Binding.RendersOn == RendersOnControlPlane && len(a.Binding.Outputs.Keys) > 0
	}
	if needsStore && b.Outputs.SecretStore == "" {
		out = append(out, secretStoreRequired())
	}
	return out
}

// accessGroups are the API groups whose kinds grant access to a cluster.
var accessGroups = []string{"rbac.authorization.k8s.io", "admissionregistration.k8s.io", "apiextensions.k8s.io", "certificates.k8s.io"}

// Denied is why an offering may never create g, no words when it may: a
// kind that grants access, or a Secret, which only outputs.keys gives.
func Denied(g GVK) refusal.Text {
	switch {
	case slices.Contains(accessGroups, g.Group) || g.Group == "" && (g.Kind == "Namespace" || g.Kind == "ServiceAccount"):
		return refusal.Sentence("The kind " + KindName(g) + " grants access, and Pacto never lets an offering create access")
	case g.Group == "" && g.Kind == "Secret":
		return refusal.Sentence("a Secret comes only through outputs.keys, never through creates")
	}
	return refusal.Text{}
}

// KindName is g as group/kind, the kind alone for the core group.
func KindName(g GVK) string {
	if g.Group == "" {
		return g.Kind
	}
	return g.Group + "/" + g.Kind
}
