package fleet

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/trianalab/pacto/v4/pkg/boundio"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// Bounded projections of what a contract revision DECLARES.
//
// The product API previously reduced interfaces, configurations, policies and
// capabilities to four integers, which made a revision page a dead end: a user
// could see "3 interfaces" and never learn what they were. These types carry the
// declared content itself, bounded exactly like every other product preview.
//
// They project the declaration only. Anything that lives in the bundle FILES
// rather than in pacto.yaml (raw OpenAPI/AsyncAPI documents, JSON Schema bodies,
// documentation bodies, skill bodies, SBOM documents) is NOT retained by the
// snapshot and is therefore never claimed here: an interface reports the path it
// declares plus the operations that were actually derived from the bundle at
// build time, and says explicitly when those operations are unknown.

// InterfaceSummary is one declared interface plus the API operations derived
// from its referenced document at build time. OperationsKnown distinguishes "this
// interface has no operations" from "this interface's document was never read",
// so an empty Operations list is never presented as evidence of absence.
type InterfaceSummary struct {
	Name       string `json:"name"`
	Type       string `json:"type,omitempty"`
	Ref        string `json:"ref,omitempty"`
	Visibility string `json:"visibility,omitempty"`
	// Port is the port the interface declares it listens on (pactoVersion 2.5).
	Port            int          `json:"port,omitempty"`
	OperationsKnown bool         `json:"operationsKnown"`
	Operations      ToolsPreview `json:"operations"`
	// Lifecycle is the interface's retirement schedule, nil when it is not
	// deprecated. Guarantees is the behavior it promises its consumers, and
	// CompatibilityEpoch counts its incompatible behavior changes (all three
	// pactoVersion 2.2).
	Lifecycle          *contract.InterfaceLifecycle `json:"lifecycle,omitempty"`
	Guarantees         *contract.Guarantees         `json:"guarantees,omitempty"`
	CompatibilityEpoch int                          `json:"compatibilityEpoch,omitempty"`
}

// InterfacesPreview is a bounded preview of declared interfaces.
type InterfacesPreview struct {
	Total     int                `json:"total"`
	Count     int                `json:"count"`
	Truncated bool               `json:"truncated"`
	Items     []InterfaceSummary `json:"items"`
	// Deprecated counts EVERY deprecated interface, not the preview, and
	// PastSunset those of them whose sunset the snapshot's asOf reached.
	Deprecated int `json:"deprecated"`
	PastSunset int `json:"pastSunset"`
}

// RefResolution is the backend's verdict on a contract reference: does the
// authored ref point at a service this fleet knows, and if so which canonical
// one. It exists so a consumer never has to re-derive a destination by splitting
// the raw ref string — the builder already resolved it against the referring
// revision's own domain, which is the only resolution that respects same-named
// services in different domains.
//
// Resolved false is a real answer, not missing data: the raw Ref is still the
// authored truth and stays visible, and Reason says why nothing was found.
type RefResolution struct {
	Resolved bool `json:"resolved"`
	// Service is the canonical destination, present only when Resolved.
	Service *EntityRef `json:"service,omitempty"`
	// Revision is the destination revision the reference resolves to, present
	// only when Resolved.
	Revision *EntityRef `json:"revision,omitempty"`
	Reason   string     `json:"reason,omitempty"`
}

// ConfigurationSummary is one declared configuration scope. Values is the
// bounded flattening of the inline values map (the same bounded walk used for
// observed runtime facts), so an arbitrarily wide or deep values block can never
// make a detail response unbounded.
type ConfigurationSummary struct {
	Name   string `json:"name"`
	Schema string `json:"schema,omitempty"`
	Ref    string `json:"ref,omitempty"`
	// Configuration is the configuration of the referenced contract a Ref
	// selects, when the scope names one.
	Configuration string         `json:"configuration,omitempty"`
	Required      bool           `json:"required"`
	Values        RuntimePreview `json:"values"`
	// Resolution is present only when this scope declares a Ref, and reports where
	// that ref resolves to (or why it does not).
	Resolution *RefResolution `json:"resolution,omitempty"`
	// Content is the bounded summary of the local Schema file or, for a Ref
	// that resolves, of the schema of the configuration it selects in the
	// referenced revision. Nil when there is neither.
	Content *SchemaContent `json:"content,omitempty"`
}

// ConfigurationsPreview is a bounded preview of declared configuration scopes.
type ConfigurationsPreview struct {
	Total     int                    `json:"total"`
	Count     int                    `json:"count"`
	Truncated bool                   `json:"truncated"`
	Items     []ConfigurationSummary `json:"items"`
}

// PolicySummary is one declared policy: its identity, the schema it declares
// inline or the contract reference it resolves against, and its target.
type PolicySummary struct {
	Name   string `json:"name"`
	Schema string `json:"schema,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Target string `json:"target,omitempty"`
	// Resolution is present only when this policy declares a Ref; see [RefResolution].
	Resolution *RefResolution `json:"resolution,omitempty"`
	// Content is the bounded summary of the local Schema file, nil when the
	// policy declares none.
	Content *SchemaContent `json:"content,omitempty"`
}

// SchemaContent is the bounded summary of a JSON Schema file a configuration
// scope or policy declares in its own bundle. It is read from the bundle files
// when the detail is requested (a local bundle reflects the files at that
// moment), never stored in the snapshot.
type SchemaContent struct {
	Title       string             `json:"title,omitempty"`
	Description string             `json:"description,omitempty"`
	Properties  []schemax.Property `json:"properties"`
	Total       int                `json:"total"`
	Truncated   bool               `json:"truncated"`
	// Unavailable says why the file could not be read or parsed; Properties is
	// then empty and means unknown.
	Unavailable string `json:"unavailable,omitempty"`
}

// maxSchemaBytes bounds a schema read, like MaxDocumentBytes bounds a document.
const maxSchemaBytes = 1 << 20

// revisionSchema reads the schema at path from rev's bundle files. rev must be
// the SNAPSHOT record: a JSON clone has lost the bundle and the doc conflict.
func revisionSchema(rev *ContractRevision, path string) *SchemaContent {
	data, reason := readBundleFile(rev, path, maxSchemaBytes)
	var doc schemax.Doc
	if reason == "" {
		var err error
		if doc, err = schemax.Parse(data, path); err != nil {
			reason = "the schema file could not be parsed: " + err.Error()
		}
	}
	if reason != "" {
		return &SchemaContent{Properties: []schemax.Property{}, Unavailable: capLen(reason, maxRuntimeValueLen)}
	}
	src, total, trunc := boundSlice(doc.Properties(), MaxDetailPreview)
	props := make([]schemax.Property, len(src))
	for i, p := range src {
		props[i] = schemax.Property{
			Key: capLen(p.Key, maxRuntimeValueLen), Value: capLen(p.Value, maxRuntimeValueLen), Type: capLen(p.Type, maxRuntimeValueLen),
			Required: p.Required, Description: capLen(p.Description, maxRuntimeValueLen),
		}
	}
	title, desc := doc.Meta()
	return &SchemaContent{
		Title: capLen(title, maxRuntimeValueLen), Description: capLen(desc, maxRuntimeValueLen),
		Properties: props, Total: total, Truncated: trunc,
	}
}

// readBundleFile reads one file of rev's bundle, at most max bytes, or says
// why it cannot. rev must be the SNAPSHOT record (see [revisionSchema]).
func readBundleFile(rev *ContractRevision, path string, max int) ([]byte, string) {
	if rev.docConflict != "" {
		return nil, rev.docConflict
	}
	if rev.bundle == nil || rev.bundle.FS == nil {
		return nil, "this revision's bundle filesystem is not retained in the snapshot"
	}
	f, err := rev.bundle.FS.Open(path)
	if err != nil {
		return nil, "the file could not be read: " + err.Error()
	}
	defer f.Close() //nolint:errcheck // read-only
	// One byte past the bound, so "exactly at the bound" and "over it" are
	// distinguishable without trusting a reported file size.
	data, err := boundio.ReadAll(f, int64(max))
	if errors.Is(err, boundio.ErrTooLarge) {
		return nil, fmt.Sprintf("it exceeds the %d-byte read bound", max)
	}
	if err != nil {
		return nil, "the file could not be read: " + err.Error()
	}
	return data, ""
}

// withSchemaContent returns copies of the previews with each schema's content
// attached: a local schema's, and a resolved configuration ref's (see
// refSchema). The item slices are copied for the same reason as in
// withConfigResolutions.
func withSchemaContent(snap *FleetSnapshot, rev *ContractRevision, cfgs ConfigurationsPreview, pols PoliciesPreview) (ConfigurationsPreview, PoliciesPreview) {
	cfgs.Items = slices.Clone(cfgs.Items)
	for i := range cfgs.Items {
		switch it := &cfgs.Items[i]; {
		case it.Schema != "":
			it.Content = revisionSchema(rev, it.Schema)
		case it.Ref != "" && it.Resolution != nil && it.Resolution.Resolved:
			it.Content = refSchema(snap, rev, it.Name)
		}
	}
	pols.Items = slices.Clone(pols.Items)
	for i := range pols.Items {
		if pols.Items[i].Schema != "" {
			pols.Items[i].Content = revisionSchema(rev, pols.Items[i].Schema)
		}
	}
	return cfgs, pols
}

// refSchema reads the schema of the configuration that rev's configuration ref
// name selects in the revision its edge resolves to, by the rule validation
// selects it, following a selected configuration that is itself a ref. Nil when
// a hop does not resolve, the selection fails or the chain cycles.
func refSchema(snap *FleetSnapshot, rev *ContractRevision, name string) *SchemaContent {
	if to, path := refSchemaFile(snap, rev, name); to != nil {
		return revisionSchema(to, path)
	}
	return nil
}

// refSchemaFile is the revision and path of the schema refSchema reads; a nil
// revision when there is none.
func refSchemaFile(snap *FleetSnapshot, rev *ContractRevision, name string) (*ContractRevision, string) {
	entry := rev.Contract.Configurations[slices.IndexFunc(rev.Contract.Configurations, func(c contract.Configuration) bool { return c.Name == name })]
	type hop struct {
		rev  RevisionKey
		name string
	}
	seen := map[hop]bool{}
	for !seen[hop{rev.Key, entry.Name}] {
		seen[hop{rev.Key, entry.Name}] = true
		to := snap.Revisions[configRefTarget(snap, rev.Key, entry.Name)]
		if to == nil {
			return nil, ""
		}
		sel, code, _ := validation.SelectConfiguration(entry, to.Contract)
		switch {
		case code != "" || sel.Ref == "" && sel.Schema == "":
			return nil, ""
		case sel.Ref == "":
			return to, sel.Schema
		}
		rev, entry = to, sel
	}
	return nil, ""
}

// configRefTarget is the revision the configuration ref name declared by from
// resolves to, "" when its edge does not resolve.
func configRefTarget(snap *FleetSnapshot, from RevisionKey, name string) RevisionKey {
	for rel := range snap.declaredEdges() {
		if rel.FromRevision == from && rel.Type == RelationshipConfigRef && rel.To == name && rel.Resolved {
			return rel.ResolvedRevision
		}
	}
	return ""
}

// PoliciesPreview is a bounded preview of declared policies.
type PoliciesPreview struct {
	Total     int             `json:"total"`
	Count     int             `json:"count"`
	Truncated bool            `json:"truncated"`
	Items     []PolicySummary `json:"items"`
}

// CapabilityBindingSummary is how a standard capability is reached: the binding
// protocol, the declared interface it binds to and the path on it.
type CapabilityBindingSummary struct {
	Type      string `json:"type,omitempty"`
	Interface string `json:"interface,omitempty"`
	Path      string `json:"path,omitempty"`
}

// CapabilitySummary is one declared capability (health, metrics or a namespaced
// extension) with its binding. The binding is the part the legacy dashboard DTO
// silently discarded.
type CapabilitySummary struct {
	Type    string                    `json:"type,omitempty"`
	Ref     string                    `json:"ref,omitempty"`
	Binding *CapabilityBindingSummary `json:"binding,omitempty"`
	// Check is what trusted producers report on an extension capability; nil
	// when none has a report on it (the extension is unverified).
	Check *ExtensionCheck `json:"check,omitempty" doc:"What trusted producers report on this extension capability; absent when none has a report on it, so it stays unverified."`
}

// CapabilitiesPreview is a bounded preview of declared capabilities.
type CapabilitiesPreview struct {
	Total     int                 `json:"total"`
	Count     int                 `json:"count"`
	Truncated bool                `json:"truncated"`
	Items     []CapabilitySummary `json:"items"`
}

// StateSummary is the declared state block, flattened one level so a consumer
// does not have to know the nested persistence shape.
type StateSummary struct {
	Type                  string `json:"type,omitempty"`
	PersistenceScope      string `json:"persistenceScope,omitempty"`
	PersistenceDurability string `json:"persistenceDurability,omitempty"`
	DataCriticality       string `json:"dataCriticality,omitempty"`
}

// RevisionProvenance records where a revision's content came from and when it
// was fetched, so identity questions ("is this what the registry has?") can be
// answered on the revision page instead of only in the sources workspace.
type RevisionProvenance struct {
	Source    string         `json:"source,omitempty"`
	Sources   StringsPreview `json:"sources"`
	FetchedAt *time.Time     `json:"fetchedAt,omitempty"`
	// Bundle is the signature and referrers a registry source found attached
	// to the bundle digest; nil when no source that read it checks signatures.
	Bundle *BundleProvenance `json:"bundle,omitempty"`
}

func interfacesPreview(ifaces []contract.Interface, tools []ToolSummary, specsRead []string, asOf time.Time) InterfacesPreview {
	read := make(map[string]bool, len(specsRead))
	for _, n := range specsRead {
		read[n] = true
	}
	byIface := map[string][]ToolSummary{}
	for _, t := range tools {
		byIface[t.Interface] = append(byIface[t.Interface], t)
	}
	src, total, trunc := boundSlice(ifaces, MaxDetailPreview)
	items := make([]InterfaceSummary, 0, len(src))
	for _, i := range src {
		items = append(items, InterfaceSummary{
			Name: i.Name, Type: i.Type, Ref: i.Ref, Visibility: i.Visibility, Port: i.Port,
			OperationsKnown: read[i.Name], Operations: toolsPreview(byIface[i.Name]),
			Lifecycle: clonePtr(i.Lifecycle), Guarantees: clonePtr(i.Guarantees), CompatibilityEpoch: i.CompatibilityEpoch,
		})
	}
	p := InterfacesPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
	for _, i := range ifaces {
		if i.Lifecycle != nil {
			p.Deprecated++
			if i.Lifecycle.SunsetReached(asOf) {
				p.PastSunset++
			}
		}
	}
	return p
}

// configurationsPreview projects the declared configuration scopes. It is called
// ONCE per revision at Build time (see ContractRevision.configurations): each
// scope's Values map is author-controlled and unbounded, so flattening it belongs
// at the source boundary, not on the request path. Resolutions are joined on
// afterwards by withConfigResolutions because they are a property of the
// snapshot's relationships, not of the contract.
func configurationsPreview(cfgs []contract.Configuration) ConfigurationsPreview {
	src, total, trunc := boundSlice(cfgs, MaxDetailPreview)
	items := make([]ConfigurationSummary, 0, len(src))
	for _, c := range src {
		items = append(items, ConfigurationSummary{
			Name: c.Name, Schema: c.Schema, Ref: c.Ref, Configuration: c.ProviderConfiguration, Required: c.Required,
			Values: runtimePreview(c.Values),
		})
	}
	return ConfigurationsPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
}

// withConfigResolutions returns a copy of the precomputed projection with each
// scope's resolution attached. resolved is keyed by the DECLARED NAME, which is
// exactly what the reference relationship records as its To, so the join needs no
// ref-string parsing. The item slice is copied because the projection is shared
// snapshot state: writing Resolution into it in place would publish one caller's
// join to every later reader.
func withConfigResolutions(p ConfigurationsPreview, resolved map[string]*RefResolution) ConfigurationsPreview {
	items := make([]ConfigurationSummary, len(p.Items))
	copy(items, p.Items)
	for i := range items {
		items[i].Resolution = resolved[items[i].Name]
	}
	p.Items = items
	return p
}

func policiesPreview(ps []contract.Policy, resolved map[string]*RefResolution) PoliciesPreview {
	src, total, trunc := boundSlice(ps, MaxDetailPreview)
	items := make([]PolicySummary, 0, len(src))
	for _, p := range src {
		items = append(items, PolicySummary{
			Name: p.Name, Schema: p.Schema, Ref: p.Ref, Target: p.Target, Resolution: resolved[p.Name],
		})
	}
	return PoliciesPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
}

func capabilitiesPreview(cs []contract.Capability, checks []ExtensionCheck) CapabilitiesPreview {
	src, total, trunc := boundSlice(cs, MaxDetailPreview)
	items := make([]CapabilitySummary, 0, len(src))
	for _, c := range src {
		item := CapabilitySummary{Type: c.Type, Ref: c.Ref}
		if i := slices.IndexFunc(checks, func(chk ExtensionCheck) bool { return chk.Ref == c.Ref }); i >= 0 && c.Type == contract.CapabilityExtension {
			chk := checks[i]
			item.Check = &chk
		}
		if c.Binding != nil {
			item.Binding = &CapabilityBindingSummary{
				Type: c.Binding.Type, Interface: c.Binding.Interface, Path: c.Binding.Path,
			}
		}
		items = append(items, item)
	}
	return CapabilitiesPreview{Total: total, Count: len(items), Truncated: trunc, Items: items}
}

func stateSummary(s *contract.State) *StateSummary {
	if s == nil {
		return nil
	}
	return &StateSummary{
		Type:                  s.Type,
		PersistenceScope:      s.Persistence.Scope,
		PersistenceDurability: s.Persistence.Durability,
		DataCriticality:       s.DataCriticality,
	}
}

func revisionProvenance(rev *ContractRevision) RevisionProvenance {
	return RevisionProvenance{
		Source: rev.Source, Sources: stringsPreview(rev.Sources), FetchedAt: rev.FetchedAt,
		Bundle: cloneProvenance(rev.Provenance),
	}
}
