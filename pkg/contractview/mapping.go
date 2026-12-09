package contractview

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/trianalab/pacto/v4/pkg/capability"
	"github.com/trianalab/pacto/v4/pkg/contract"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	depgraph "github.com/trianalab/pacto/v4/pkg/graph"
	"github.com/trianalab/pacto/v4/pkg/lock"
	"github.com/trianalab/pacto/v4/pkg/openapi"
	"github.com/trianalab/pacto/v4/pkg/readiness"
	"github.com/trianalab/pacto/v4/pkg/sbom"
	"github.com/trianalab/pacto/v4/pkg/schemax"
	"github.com/trianalab/pacto/v4/pkg/skills"
	"github.com/trianalab/pacto/v4/pkg/textcap"
	"github.com/trianalab/pacto/v4/pkg/validation"
)

// ServiceFromContract builds a Service summary from a parsed contract.
func ServiceFromContract(c *contract.Contract, source string) Service {
	return Service{
		Name:           c.Service.Name,
		Version:        c.Service.Version,
		Owner:          c.Service.Owner,
		Domain:         c.Service.Domain,
		Offering:       c.Service.Offering,
		Summary:        c.Service.Summary,
		Lifecycle:      c.Service.Lifecycle,
		Template:       c.Service.Template,
		Origin:         c.Service.Origin,
		ContractStatus: StatusUnknown,
		Source:         source,
	}
}

// ServiceDetailsFromBundle builds full ServiceDetails from a contract bundle,
// deriving readiness freshness as of now. It resolves no configuration ref:
// the configuration-refs stage warns CONFIG_REF_NOT_ENFORCED for each one
// with values to check.
func ServiceDetailsFromBundle(bundle *contract.Bundle, source string) *ServiceDetails {
	return serviceDetailsAt(context.Background(), bundle, source, time.Now(), nil)
}

// ServiceDetailsFromBundleWith is [ServiceDetailsFromBundle] with configuration
// refs resolved through refs, so its stages match what the fleet reports.
func ServiceDetailsFromBundleWith(ctx context.Context, bundle *contract.Bundle, source string, refs validation.ConfigRefOptions) *ServiceDetails {
	return serviceDetailsAt(ctx, bundle, source, time.Now(), &refs)
}

// serviceDetailsAt is ServiceDetailsFromBundle with readiness evaluated at now
// and configuration refs resolved through refs when it is set.
func serviceDetailsAt(ctx context.Context, bundle *contract.Bundle, source string, now time.Time, refs *validation.ConfigRefOptions) *ServiceDetails {
	c := bundle.Contract

	svc := &ServiceDetails{
		Service: ServiceFromContract(c, source),
	}

	if inf, ok := bundle.NameInferred(); ok {
		svc.NameInferredFrom = inf.Source
	}
	svc.Interfaces = interfacesFromContract(c, bundle.FS)
	for _, b := range c.Breaks {
		svc.Breaks = append(svc.Breaks, BreakInfo{Consumers: slices.Clone(b.Consumers), Reason: b.Reason, Expires: b.Expires})
	}
	svc.Configurations = configsFromContract(c, bundle.FS)
	svc.Dependencies = depsFromContract(c)
	svc.Workload = c.Workload
	svc.State = stateFromContract(c)
	svc.Capabilities = capabilitiesFromContract(c)
	svc.Policies = policiesFromContract(c, bundle.FS)
	svc.Tools = toolsFromContract(c, bundle.FS)
	svc.Skills = skillsFromContract(bundle.FS)
	svc.Docs = docsFromContract(bundle.FS, docLimits{maxDocBytes, maxTotalDocBytes, maxDocCount})
	svc.Readiness = readinessFromContract(c, docPathSet(svc.Docs), now)
	svc.Metadata = metadataFromContract(c)

	// Validation. Ask the bundle for the document rather than reading RawYAML:
	// a bundle fetched from a registry carries it in FS only, and reading the
	// field directly is what left every `pacto doc` dependency Unknown.
	// This is a rendering path, so an unreadable document is not fatal -- the
	// service keeps StatusUnknown from ServiceFromContract and the export still
	// renders, rather than the whole page failing over one bad bundle.
	if raw, rawErr := bundle.Raw(); rawErr == nil {
		doc := contract.DecodeDocument(raw)
		var stages []validation.Stage
		if refs != nil {
			stages = validation.ValidateDocumentStagesWith(ctx, c, doc, bundle.FS, *refs)
		} else {
			stages = validation.ValidateDocumentStages(c, doc, bundle.FS)
		}
		result := validation.Merged(stages)
		svc.Validation = validationInfoFromResult(result)
		svc.Stages = fleet.StageSummaries(stages)
		svc.Environments = fleet.MarkExpired(fleet.EnvironmentResults(c.Environments, stages), now)
		if result.IsValid() {
			// Valid offline/OCI/local bundle with no runtime evaluation is NotEvaluated,
			// not Compliant (B8 fix). A reference-only contract declares no workload.
			if c.Workload == "" {
				svc.ContractStatus = StatusReference
			} else {
				svc.ContractStatus = StatusNotEvaluated
			}
		} else {
			// Structurally invalid bundle.
			svc.ContractStatus = StatusInvalid
		}
	} else {
		svc.Environments = fleet.MarkExpired(fleet.EnvironmentResults(c.Environments, nil), now)
	}
	if len(svc.Environments) > 0 {
		svc.EnvironmentsAsOf = now.UTC().Format(time.RFC3339)
	}

	svc.Compliance = ComputeCompliance(svc.ContractStatus)

	// Apply the embedded lockfile (pacto.lock) when the bundle FS carries one.
	// Since the lock now ships inside the bundle for every source (local, OCI,
	// cache), this single read surfaces pins and lights up dependency drift
	// cluster-wide. A nil FS or absent/malformed lock leaves svc untouched.
	if l, err := lock.ReadFS(bundle.FS); err == nil {
		ApplyLock(svc, l)
	}

	if doc, err := sbom.ParseFromFS(bundle.FS); err == nil {
		svc.SBOM = doc // nil when the bundle has no SBOM; ParseFromFS returns nil,nil then
	}

	return svc
}

// readinessFromContract derives the readiness assessment from the contract's
// declared readiness section as of now. It returns nil when no readiness is
// declared, so the dashboard treats readiness as an optional dimension. A check
// whose evidence is the path of an in-bundle doc (a key in docPaths) gets DocPath
// set so the UI can render that doc inline.
func readinessFromContract(c *contract.Contract, docPaths map[string]bool, now time.Time) *ReadinessInfo {
	eval := readiness.Evaluate(c.Readiness, now)
	if eval == nil {
		return nil
	}
	info := &ReadinessInfo{
		Score:         eval.Score,
		MinScore:      eval.MinScore,
		TotalWeight:   eval.TotalWeight,
		EarnedWeight:  eval.EarnedWeight,
		PartialCredit: eval.PartialCredit,
		Passing:       eval.Passing,
		Expires:       eval.Expires,
		Expired:       eval.Expired,
		DaysRemaining: eval.DaysRemaining,
		DoneCount:     eval.DoneCount,
		PartialCount:  eval.PartialCount,
		NotDoneCount:  eval.NotDoneCount,
		DeferredCount: eval.DeferredCount,
	}
	for _, ch := range eval.Checks {
		ci := ReadinessCheckInfo{
			ID:           ch.ID,
			Type:         ch.Type,
			Category:     ch.Category,
			Status:       ch.Status,
			Evidence:     ch.Evidence,
			Description:  ch.Description,
			Weight:       ch.Weight,
			EarnedWeight: ch.EarnedWeight,
			Excluded:     ch.Excluded,
		}
		if docPaths[ch.Evidence] {
			ci.DocPath = ch.Evidence
		}
		info.Checks = append(info.Checks, ci)
	}
	// Revision history is authored, not derived: copy it straight from the contract.
	for _, rev := range c.Readiness.History {
		info.Revisions = append(info.Revisions, ReadinessRevisionInfo{
			Date:        rev.Date,
			Version:     rev.Version,
			Author:      rev.Author,
			Description: rev.Description,
		})
	}
	return info
}

// docLimits caps the in-bundle docs surfaced to the dashboard. The dashboard
// is a local read-only tool, so eager inlining within these caps is acceptable.
type docLimits struct {
	docBytes   int // per-doc cap before truncation
	totalBytes int // total cap across all docs
	count      int // safety cap on number of docs
}

// Production doc caps; skills share maxDocCount.
const (
	maxDocBytes      = 256 * 1024
	maxTotalDocBytes = 1024 * 1024
	maxDocCount      = 50
)

// docsFromContract reads the bundle's docs/**/*.md files (sorted by path),
// applying per-doc, total, and count caps. Missing docs/ or an unreadable file
// is skipped rather than failing the whole service.
func docsFromContract(fsys fs.FS, lim docLimits) []DocInfo {
	if fsys == nil {
		return nil
	}
	var docs []DocInfo
	total := 0
	contract.WalkDocs(fsys, func(p string) bool {
		if len(docs) >= lim.count || total >= lim.totalBytes {
			return false
		}
		data, readErr := fs.ReadFile(fsys, p)
		if readErr != nil {
			return true // skip unreadable file
		}
		truncated := false
		if len(data) > lim.docBytes {
			data = data[:lim.docBytes]
			truncated = true
		}
		if total+len(data) > lim.totalBytes {
			data = data[:lim.totalBytes-total]
			truncated = true
		}
		total += len(data)
		content := string(data)
		docs = append(docs, DocInfo{
			Path:      p,
			Title:     docTitle(content, p),
			Content:   content,
			Truncated: truncated,
		})
		return true
	})
	return docs
}

// docTitle returns the first Markdown H1 in content, or a humanized filename.
func docTitle(content, p string) string {
	for _, line := range strings.Split(content, "\n") {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return strings.TrimSpace(t)
		}
	}
	name := strings.TrimSuffix(path.Base(p), path.Ext(p))
	name = strings.ReplaceAll(name, "-", " ")
	return strings.ReplaceAll(name, "_", " ")
}

// docPathSet builds a lookup of the doc paths present in the bundle.
func docPathSet(docs []DocInfo) map[string]bool {
	if len(docs) == 0 {
		return nil
	}
	set := make(map[string]bool, len(docs))
	for _, d := range docs {
		set[d.Path] = true
	}
	return set
}

func interfacesFromContract(c *contract.Contract, fsys fs.FS) []InterfaceInfo {
	var out []InterfaceInfo
	for _, iface := range c.Interfaces {
		info := InterfaceInfo{
			Name:               iface.Name,
			Type:               iface.Type,
			Visibility:         iface.Visibility,
			Port:               iface.Port,
			HasContractFile:    iface.Ref != "",
			ContractFile:       iface.Ref,
			Lifecycle:          iface.Lifecycle,
			Guarantees:         iface.Guarantees,
			CompatibilityEpoch: iface.CompatibilityEpoch,
		}
		if iface.Ref != "" && fsys != nil {
			if iface.Type == contract.InterfaceTypeOpenAPI {
				endpoints, err := openapi.ReadOpenAPIEndpoints(fsys, iface.Ref)
				if err == nil && len(endpoints) > 0 {
					for _, ep := range endpoints {
						info.Endpoints = append(info.Endpoints, InterfaceEndpoint{
							Method:  strings.ToUpper(ep.Method),
							Path:    ep.Path,
							Summary: ep.Summary,
						})
					}
				} else {
					if data, readErr := fs.ReadFile(fsys, iface.Ref); readErr == nil {
						info.ContractContent = truncateContent(string(data))
					}
				}
			} else {
				if data, readErr := fs.ReadFile(fsys, iface.Ref); readErr == nil {
					info.ContractContent = truncateContent(string(data))
				}
			}
		}
		out = append(out, info)
	}
	return out
}

func capabilitiesFromContract(c *contract.Contract) []CapabilityInfo {
	var out []CapabilityInfo
	for _, cap := range c.Capabilities {
		out = append(out, CapabilityInfo{
			Type: cap.Type,
			Ref:  cap.Ref,
		})
	}
	return out
}

// toolsFromContract derives agent-invocable tool descriptors from every
// openapi interface's operations. It surfaces all operations (mutating ones
// flagged); the dashboard only displays them, never invokes. Interface names
// prefix tool names when more than one openapi interface exists, matching the MCP
// runtime. k8s-only services (nil FS) yield nothing.
func toolsFromContract(c *contract.Contract, fsys fs.FS) []CapabilityTool {
	if fsys == nil {
		return nil
	}
	var out []CapabilityTool
	for _, it := range capability.ToolsForContract(c, fsys, true) {
		for _, tool := range it.Tools {
			summary := tool.Summary
			if summary == "" {
				summary = tool.Description
			}
			out = append(out, CapabilityTool{
				Name:     tool.Name,
				Method:   tool.Method,
				Path:     tool.Path,
				Summary:  summary,
				Mutating: tool.Mutating,
			})
		}
	}
	return out
}

// skillsFromContract reads the bundle's skills/*.md domain-knowledge documents,
// capping content size and count like docs. skills.List returns validated
// basenames, so skills.Read cannot fail for them; a zero-value read is harmless.
func skillsFromContract(fsys fs.FS) []SkillInfo {
	if fsys == nil {
		return nil
	}
	names, _ := skills.List(fsys)
	if len(names) > maxDocCount {
		names = names[:maxDocCount]
	}
	out := make([]SkillInfo, 0, len(names))
	for _, name := range names {
		content, _ := skills.Read(fsys, name)
		out = append(out, SkillInfo{Name: name, Content: truncateContent(content)})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func configsFromContract(c *contract.Contract, fsys fs.FS) []ConfigurationInfo {
	if len(c.Configurations) == 0 {
		return nil
	}
	var out []ConfigurationInfo
	for _, cfg := range c.Configurations {
		ci := ConfigurationInfo{
			Name:      cfg.Name,
			HasSchema: cfg.Schema != "",
			Schema:    cfg.Schema,
			Ref:       cfg.Ref,

			Configuration: cfg.ProviderConfiguration,
		}
		if len(cfg.Values) > 0 {
			ci.Values = schemax.Values(cfg.Values)
			for k := range cfg.Values {
				ci.ValueKeys = append(ci.ValueKeys, k)
			}
			sort.Strings(ci.ValueKeys)
		} else if cfg.Schema != "" && fsys != nil {
			ci.Values = extractSchemaProperties(fsys, cfg.Schema)
		}
		out = append(out, ci)
	}
	return out
}

// Why a dependency's requirements were not checked (see [fleet.DependencyBehavior]).
const (
	reasonNotFetched  = "the provider's contract was not fetched"
	reasonNoContract  = "an external dependency has no contract to check against"
	reasonFetchFailed = "the provider's contract could not be fetched: "
)

// depsFromContract maps the declared dependencies. What one requires is
// Unknown until [ApplyDependencyGraph] checks it against a provider contract.
func depsFromContract(c *contract.Contract) []DependencyInfo {
	var out []DependencyInfo
	for _, dep := range c.Dependencies {
		d := DependencyInfo{
			Name:                 dep.Name,
			NameFromRef:          dep.NameFromRef,
			Ref:                  dep.Ref,
			Required:             dep.Required,
			Compatibility:        dep.Compatibility,
			External:             dep.External,
			CompatibilityUnknown: dep.Compatibility == contract.CompatibilityUnknown,
			Version:              dep.Version,
			identity:             dep.Identity,
		}
		d.Requires = dep.Requires
		if len(dep.Requires) > 0 {
			d.GuaranteeStatus, d.GuaranteeReason = fleet.GuaranteeUnknown, reasonNotFetched
			if dep.External && dep.Ref == "" {
				d.GuaranteeReason = reasonNoContract
			}
		}
		out = append(out, d)
	}
	return out
}

// ApplyDependencyGraph checks each dependency of d against the provider
// contract the resolver fetched for it: what the dependency requires is met or
// refused (contract.Unmet, computed by the resolver), and the provider's
// deprecated interfaces are listed. A dependency whose provider was not fetched
// stays Unknown with the reason. gr must be the graph resolved from the same
// contract as d: its root's first edges are that contract's dependencies, in
// order.
func ApplyDependencyGraph(d *ServiceDetails, gr *depgraph.Result) {
	if gr == nil || gr.Root == nil {
		return
	}
	edges := gr.Root.Dependencies
	for i := range d.Dependencies {
		if i >= len(edges) {
			return
		}
		dep, e := &d.Dependencies[i], edges[i]
		if e.Node != nil && e.Node.Contract != nil {
			dep.DeprecatedInterfaces = deprecatedInterfaces(e.Node.Contract)
		}
		switch {
		case len(dep.Requires) == 0:
		case e.Error != "":
			dep.GuaranteeReason = reasonFetchFailed + e.Error
		case e.Node == nil: // not fetched, or external: the default reason stands
		case len(e.Unmet) > 0:
			dep.GuaranteeStatus, dep.GuaranteeReason, dep.Unmet = fleet.GuaranteeUnmet, "", e.Unmet
		default:
			dep.GuaranteeStatus, dep.GuaranteeReason = fleet.GuaranteeMet, ""
		}
	}
}

// deprecatedInterfaces lists a provider's deprecated interfaces. A contract
// does not say which of them it calls, so every deprecated one is listed.
func deprecatedInterfaces(c *contract.Contract) []fleet.InterfaceDeprecation {
	var out []fleet.InterfaceDeprecation
	for _, iface := range c.Interfaces {
		if l := iface.Lifecycle; l != nil {
			out = append(out, fleet.InterfaceDeprecation{Interface: iface.Name, Deprecated: l.Deprecated, Sunset: l.Sunset, Successor: l.Successor})
		}
	}
	return out
}

func stateFromContract(c *contract.Contract) *StateInfo {
	if c.State == nil {
		return nil
	}
	return &StateInfo{
		Type:                  c.State.Type,
		PersistenceScope:      c.State.Persistence.Scope,
		PersistenceDurability: c.State.Persistence.Durability,
		DataCriticality:       c.State.DataCriticality,
	}
}

func policiesFromContract(c *contract.Contract, fsys fs.FS) []PolicyInfo {
	// If the contract declares policies explicitly, use them.
	if len(c.Policies) > 0 {
		var out []PolicyInfo
		for _, pol := range c.Policies {
			pi := PolicyInfo{
				Name:      pol.Name,
				HasSchema: pol.Schema != "",
				Schema:    pol.Schema,
				Ref:       pol.Ref,
			}
			if pol.Ref != "" && fsys != nil {
				enrichPolicyFromFile(&pi, fsys, pol.Ref)
			}
			if len(pi.Values) == 0 && pol.Schema != "" && fsys != nil {
				pi.Values = extractSchemaProperties(fsys, pol.Schema)
			}
			if fsys != nil {
				path := pol.Schema
				if path == "" {
					path = pol.Ref
				}
				if path != "" {
					pi.Title, pi.Description = extractSchemaMeta(fsys, path)
				}
			}
			out = append(out, pi)
		}
		return out
	}

	// Auto-detect: bundle ships policy/schema.json but contract has no policies declared.
	if fsys == nil {
		return nil
	}
	data, err := fs.ReadFile(fsys, validation.PolicySchemaPath)
	if err != nil {
		return nil
	}
	title, desc := extractSchemaMeta(fsys, validation.PolicySchemaPath)
	pi := PolicyInfo{
		Name:        "default",
		HasSchema:   true,
		Schema:      validation.PolicySchemaPath,
		Title:       title,
		Description: desc,
		Content:     truncateContent(string(data)),
		Values:      extractSchemaProperties(fsys, validation.PolicySchemaPath),
	}
	if len(pi.Values) == 0 {
		pi.Values = parseContentAsValues(data, validation.PolicySchemaPath)
	}
	return []PolicyInfo{pi}
}

func enrichPolicyFromFile(pi *PolicyInfo, fsys fs.FS, path string) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return
	}
	pi.Content = truncateContent(string(data))
	pi.Values = extractSchemaProperties(fsys, path)
	if len(pi.Values) == 0 {
		pi.Values = parseContentAsValues(data, path)
	}
}

func metadataFromContract(c *contract.Contract) map[string]string {
	if len(c.Metadata) == 0 {
		return nil
	}
	m := make(map[string]string, len(c.Metadata))
	for k, v := range c.Metadata {
		if s, ok := v.(string); ok {
			m[k] = s
		}
	}
	return m
}

// truncateContent is content cut to 10240 characters.
func truncateContent(content string) string {
	return textcap.Runes(content, 10240, "\n... (truncated)")
}

func validationInfoFromResult(r validation.ValidationResult) *ValidationInfo {
	vi := &ValidationInfo{Valid: r.IsValid()}
	for _, e := range r.Errors {
		vi.Errors = append(vi.Errors, ValidationIssue{
			Code:    e.Code,
			Path:    e.Path,
			Message: e.Message,
		})
	}
	for _, w := range r.Warnings {
		vi.Warnings = append(vi.Warnings, ValidationIssue{
			Code:    w.Code,
			Path:    w.Path,
			Message: w.Message,
		})
	}
	return vi
}

// parseContentAsValues tries to parse raw file content as YAML/JSON key-value pairs.
func parseContentAsValues(data []byte, path string) []ConfigValue {
	// Reuse the OpenAPI spec parser's unmarshal logic: JSON for .json, YAML otherwise.
	spec, err := openapi.UnmarshalSpec(data, path)
	if err != nil || len(spec) == 0 {
		return nil
	}
	return schemax.Values(spec)
}

// extractSchemaMeta reads title and description from a JSON Schema file in the
// bundle FS. Extraction itself lives in pkg/schemax so the operator produces
// identical results from the same bundle.
func extractSchemaMeta(fsys fs.FS, path string) (title, description string) {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return "", ""
	}
	return schemax.Meta(data, path)
}

// extractSchemaProperties reads a JSON Schema file from the bundle FS and
// extracts its flattened properties (shared with the operator via pkg/schemax).
func extractSchemaProperties(fsys fs.FS, path string) []ConfigValue {
	data, err := fs.ReadFile(fsys, path)
	if err != nil {
		return nil
	}
	return schemax.Properties(data, path)
}
