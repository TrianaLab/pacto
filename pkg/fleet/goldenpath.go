package fleet

import (
	"cmp"
	"iter"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/semver"
)

// declaresTemplate reports whether r's contract was read and declares
// service.template.
func declaresTemplate(r *ContractRevision) bool {
	return r != nil && r.Contract != nil && r.Contract.Service.Template != nil
}

// templateShaped reports whether s would be a golden path were its placement
// known: no target and a newest readable revision that declares
// service.template. A restricted view shows it as one (offeringOnly), since
// that shows no target, owner right or ordinary revision.
func templateShaped(snap *FleetSnapshot, s *ServiceRecord) bool {
	return len(s.Targets) == 0 && declaresTemplate(newestReadable(serviceRevisions(snap, s)))
}

// serviceRevisions is every revision of s.
func serviceRevisions(snap *FleetSnapshot, s *ServiceRecord) []*ContractRevision {
	out := make([]*ContractRevision, 0, len(s.Revisions))
	for _, rk := range s.Revisions {
		out = append(out, snap.Revisions[rk])
	}
	return out
}

// deriveTemplate marks s a golden path when its newest readable revision
// declares service.template and the fleet knows s runs nowhere: it has no
// target and placed says no source that reports targets is unavailable or
// partial. While one is, a target-less service stays a service, so an outage never drops a
// running service from impact. Each revision of a golden path that declares
// the template gets its content hash, the digest a service.origin records.
func deriveTemplate(snap *FleetSnapshot, s *ServiceRecord, placed bool) {
	s.Template = placed && templateShaped(snap, s)
	if !s.Template {
		return
	}
	for _, rk := range s.Revisions {
		if r := snap.Revisions[rk]; declaresTemplate(r) && r.BundleFS() != nil {
			r.contentHash, _ = lock.HashFS(r.BundleFS())
		}
	}
}

// resolveOrigins sets each service's Origin from the service.origin of its
// newest readable revision, resolved to the golden path revision whose digest
// or content hash equals the declared digest. It runs after every service is
// classified.
func resolveOrigins(snap *FleetSnapshot) {
	byDigest := map[string][]*ContractRevision{}
	for _, r := range snap.Revisions {
		if !snap.Services[r.ServiceKey].Template || !declaresTemplate(r) {
			continue
		}
		for _, d := range []string{r.Digest, r.contentHash} {
			if d != "" {
				byDigest[d] = append(byDigest[d], r)
			}
		}
	}
	for _, s := range snap.Services {
		newest := newestReadable(serviceRevisions(snap, s))
		if s.Inferred() || newest == nil || newest.Contract.Service.Origin == nil {
			continue
		}
		o := newest.Contract.Service.Origin
		s.Origin = resolveOrigin(byDigest[o.Digest], o.Ref, o.Digest)
	}
}

// resolveOrigin resolves a declared origin among the golden path revisions
// that match its digest: exactly one golden path resolves it, to its lowest
// revision key when several of its revisions match.
func resolveOrigin(matches []*ContractRevision, ref, digest string) *ServiceOrigin {
	out := &ServiceOrigin{Ref: ref, Digest: digest}
	var match *ContractRevision
	paths := map[ServiceKey]bool{}
	for _, r := range matches {
		paths[r.ServiceKey] = true
		if match == nil || r.Key < match.Key {
			match = r
		}
	}
	switch len(paths) {
	case 0:
		out.Reason = "no golden path revision in this snapshot has digest " + digest
	case 1:
		out.GoldenPath, out.Revision = match.ServiceKey, match.Key
	default:
		out.Reason = "the digest matches more than one golden path"
	}
	return out
}

// declaredEdges is every declared and observed edge a revision's own
// references can resolve through: Relationships, then the golden path edges.
func (s *FleetSnapshot) declaredEdges() iter.Seq[*Relationship] {
	return func(yield func(*Relationship) bool) {
		for _, rels := range [][]Relationship{s.Relationships, s.templateEdges} {
			for i := range rels {
				if !yield(&rels[i]) {
					return
				}
			}
		}
	}
}

// goldenPath reports whether the service k is a golden path.
func (q *Query) goldenPath(k ServiceKey) bool {
	s := q.snap.Services[k]
	return s != nil && s.Template
}

// apart reports whether k is a service the population leaves out: a golden
// path, an interface or an adapter. A key no service has is no service,
// so nothing is left out for it.
func (q *Query) apart(k ServiceKey) bool {
	s := q.snap.Services[k]
	return s != nil && (s.Template || !s.listed())
}

// populationService reports whether k is a service the population summaries
// count: one in the snapshot that is no golden path, interface or adapter.
func (q *Query) populationService(k ServiceKey) bool {
	s := q.snap.Services[k]
	return s != nil && !s.Template && s.listed()
}

// deployedTemplateAttention reports each service whose newest readable
// revision declares service.template while it runs: service.template is
// self-declared, so the service stays a service and a careless marker never
// silences impact.
func (q *Query) deployedTemplateAttention() []AttentionItem {
	var out []AttentionItem
	for _, s := range q.snap.Services {
		if len(s.Targets) == 0 || s.Inferred() || !declaresTemplate(newestReadable(serviceRevisions(q.snap, s))) {
			continue
		}
		targets := strconv.Itoa(len(s.Targets)) + " operational targets"
		if len(s.Targets) == 1 {
			targets = "1 operational target"
		}
		out = append(out, AttentionItem{
			Entity: serviceEntityRef(s), Service: string(s.Key), Label: s.Name,
			Severity: severityWarning, Code: "GOLDEN_PATH_DEPLOYED", Category: categoryGoldenPath, NextAction: editContract(),
			Summary:  "Running service declares service.template",
			Reason:   s.Name + " declares service.template but runs in " + targets + "; it is treated as a service",
			NextStep: "Remove service.template from the contract of " + s.Name + ", or stop running the golden path",
		})
	}
	return out
}

// Created-from filter values that name no golden path (see
// [EntityFilter.CreatedFrom]): services that declare no origin, and services
// whose declared origin resolves to no golden path in this view. A golden
// path's name is a DNS label, so neither names one.
const (
	NoOrigin         = "(none)"
	UnresolvedOrigin = "(unresolved)"
)

// validCreatedFrom reports whether s is a created-from filter value.
func validCreatedFrom(s string) bool {
	return s == NoOrigin || s == UnresolvedOrigin || validServiceKey(s)
}

// originBucket is the created-from bucket of s: the golden path its origin
// resolves to, NoOrigin or UnresolvedOrigin.
func originBucket(s *ServiceRecord) string {
	switch {
	case s.Origin == nil:
		return NoOrigin
	case s.Origin.GoldenPath == "":
		return UnresolvedOrigin
	}
	return string(s.Origin.GoldenPath)
}

// createdCounts is, per golden path, how many services of the snapshot
// declare an origin that resolves to it and how many of those are
// non-compliant. A golden path derived from another is left out, like the
// Services list the count opens leaves it out.
func (q *Query) createdCounts() map[ServiceKey]OriginCount {
	out := map[ServiceKey]OriginCount{}
	for _, s := range q.snap.Services {
		if !s.Template && !s.Inferred() && s.Origin != nil && s.Origin.GoldenPath != "" {
			c := out[s.Origin.GoldenPath]
			c.add(s)
			out[s.Origin.GoldenPath] = c
		}
	}
	return out
}

// createdFrom reports whether the service k is in the created-from bucket
// want: a golden path key, NoOrigin or UnresolvedOrigin.
func (q *Query) createdFrom(k ServiceKey, want string) bool {
	return originBucket(q.snap.Services[k]) == want
}

// pathSignature is the signature status of the newest readable revision of
// the golden path s, not-checked when no source that read it checks
// signatures.
func (q *Query) pathSignature(s *ServiceRecord) string {
	if r := newestReadable(serviceRevisions(q.snap, s)); r != nil && r.Provenance != nil {
		return r.Provenance.Signature.Status
	}
	return SignatureNotChecked
}

// checkedSignature is what a golden path's signature check proves.
const checkedSignature = "The signer was checked against a publisher rule, pin or policy; the golden path's own contract never decides who may sign it."

// templateDetail is the golden path detail of s, nil when s is no golden path.
// It reads the newest readable revision: what it names, what it requires and
// how to create a service from exactly its bytes.
func (q *Query) templateDetail(s *ServiceRecord) *TemplateDetail {
	rev := newestReadable(serviceRevisions(q.snap, s))
	if !s.Template || rev == nil {
		return nil
	}
	edges, hidden := q.revisionTemplateEdges(rev)
	reqs := requestedOnce(q.templateRequirements(s, edges))
	createdRefs := []EntityRef{}
	usage := map[string]int{}
	behind := map[string]*OriginBehind{}
	for _, c := range q.snap.Services {
		if !c.Template && !c.Inferred() && q.createdFrom(c.Key, string(s.Key)) {
			ref := serviceEntityRef(c)
			createdRefs = append(createdRefs, ref)
			if r := q.snap.Revisions[c.Origin.Revision]; r != nil {
				usage[r.Version]++
				if b := q.behind(c, r); b != nil {
					behind[ref.Key] = b
				}
			}
		}
	}
	sortEntityRefs(createdRefs)
	d := &TemplateDetail{
		Plugins:                append([]contract.TemplatePlugin{}, rev.Contract.Service.Template.Plugins...),
		Requirements:           offeringUsesPreview(reqs),
		UnresolvedRequirements: unresolvedDependencyItems(serviceEntityRef(s), edges),
		CreatedServices:        refPreview(createdRefs),
		HiddenCreatedServices:  s.HiddenCreated,
		HiddenRequirements:     len(hidden),
		SignatureNote:          checkedSignature,
		Provenance:             ProvenanceDeclared,
		NoReadiness:            rev.Contract.Readiness == nil,
		Ladder:                 rev.Contract.Service.Template.Ladder,
		Skeletons:              slices.Clone(rev.Contract.Service.Template.Skeletons),
		ImportedFrom:           q.offeringImports([]*ServiceRecord{s}),
	}
	for _, it := range d.CreatedServices.Items {
		if b := behind[it.Key]; b != nil {
			if d.CreatedBehind == nil {
				d.CreatedBehind = map[string]*OriginBehind{}
			}
			d.CreatedBehind[it.Key] = b
		}
	}
	d.Rows = templateRows(d)
	for _, v := range slices.SortedFunc(maps.Keys(usage), semver.Compare) {
		d.ByRevision = append(d.ByRevision, RevisionUsage{Version: v, Services: usage[v]})
	}
	if rev.Provenance != nil {
		sig := rev.Provenance.Signature
		d.Signature = &sig
	}
	d.Instantiate, d.InstantiateReason = instantiation(rev)
	return d
}

// revisionSignature is r's signature check, unknown when no source that read
// it checks signatures.
func revisionSignature(r *ContractRevision) BundleSignature {
	if r.Provenance == nil {
		return BundleSignature{Status: SignatureUnknown, Reason: "no source that read this revision checks signatures"}
	}
	return r.Provenance.Signature
}

// revisionTemplateEdges are the template edges of rev and the services the
// hidden ones point to.
func (q *Query) revisionTemplateEdges(rev *ContractRevision) ([]Relationship, map[ServiceKey]bool) {
	var edges []Relationship
	hidden := map[ServiceKey]bool{}
	for _, rel := range q.snap.templateEdges {
		if rel.FromRevision == rev.Key {
			edges = append(edges, rel)
		}
		if rel.FromRevision == rev.Key && rel.Hidden {
			hidden[rel.hiddenTo] = true
		}
	}
	return edges, hidden
}

// OfferingServing is the offering a use of the service key reaches: the
// offering it provides, else, for a canonical interface, the offering the
// published platform map names for it under environments[].interfaces (the
// first environment that names one, the resolver block.ResolveInterface
// reads per environment); "" when neither names one. A golden path that
// references the starter interfaces bundles the offerings the map serves
// them with, never "nothing" (cold test W8).
func (q *Query) OfferingServing(key ServiceKey) string {
	p := q.snap.Services[key]
	if p == nil {
		return ""
	}
	if p.Offering != "" {
		return p.Offering
	}
	rev := newestReadable(q.revisionsOf(p))
	if rev == nil || rev.Contract.Interface == nil || q.snap.PlatformMap == nil {
		return ""
	}
	for _, e := range q.snap.PlatformMap.Environments {
		if o := e.Interfaces[p.Name]; o != "" {
			return o
		}
	}
	return ""
}

// TemplateClaims are the offerings the golden path key requests through its
// configuration references, each through OfferingServing, sorted and once:
// what a service created from it requests beside its dependencies, the list
// its page's drawing and its Bundled offerings both read (cold test W8:
// http-postgres drew backup and objectstore and said it bundled nothing).
func (q *Query) TemplateClaims(key ServiceKey) []string {
	s := q.snap.Services[key]
	if s == nil || !s.Template {
		return nil
	}
	rev := newestReadable(serviceRevisions(q.snap, s))
	if rev == nil {
		return nil
	}
	edges, _ := q.revisionTemplateEdges(rev)
	var out []string
	for _, u := range q.templateRequirements(s, edges) {
		if u.Via == RelationshipConfigRef && u.Offering != "" && !slices.Contains(out, u.Offering) {
			out = append(out, u.Offering)
		}
	}
	slices.Sort(out)
	return out
}

// requestedOnce is reqs with each offering requested once: a golden path
// that depends on an offering and references its interface asks for one
// instance of it, so its page lists and draws it once (cold test W8: "2
// queues"). The dependency's use stands for both (it carries the range);
// a use that reaches no offering is kept as it is.
func requestedOnce(reqs []OfferingUse) []OfferingUse {
	at := map[string]int{}
	var out []OfferingUse
	for _, u := range reqs {
		i, seen := at[u.Offering]
		switch {
		case u.Offering == "":
			out = append(out, u)
		case !seen:
			at[u.Offering] = len(out)
			out = append(out, u)
		case u.Via == RelationshipDependency:
			out[i] = u
		}
	}
	return out
}

// templateRequirements are the offering uses the golden path s requires
// through edges.
func (q *Query) templateRequirements(s *ServiceRecord, edges []Relationship) []OfferingUse {
	reqs, _ := q.offeringUsesIn(edges, func(*ServiceRecord) bool { return true }, s.Key, false)
	for i := range reqs {
		if reqs[i].Offering == "" {
			reqs[i].Offering = q.OfferingServing(ServiceKey(reqs[i].Provider.Key))
		}
	}
	return reqs
}

// pinnedRef is rev's digest-pinned registry reference, empty when it has
// none: the only reference a service is created from over the network.
func pinnedRef(rev *ContractRevision) string {
	if strings.HasPrefix(rev.ResolvedRef, "oci://") && strings.Contains(rev.ResolvedRef, "@sha256:") {
		return rev.ResolvedRef
	}
	return ""
}

// instantiation is how to create a service from rev: only from its
// digest-pinned registry reference, so the copied command creates from the
// bytes shown, or from the directory a file:// reference names.
func instantiation(rev *ContractRevision) (*TemplateInstantiation, string) {
	ref := pinnedRef(rev)
	switch {
	case ref != "":
	case strings.HasPrefix(rev.RequestedRef, "file://"):
		ref = strings.TrimPrefix(rev.RequestedRef, "file://")
	default:
		return nil, "no digest-pinned reference: publish the golden path to get a copyable command"
	}
	out := &TemplateInstantiation{Ref: ref, CLI: "pacto init <name> --from " + ref + " --owner <team>"}
	if strings.HasPrefix(ref, "oci://") {
		// The golden-path start takes a pinned registry reference only.
		out.MCP = "pacto_block_plan with kind golden-path, start golden_path: " + ref + ", name and owner"
	}
	if len(rev.Contract.Service.Template.Skeletons) > 1 {
		out.CLI += " --language <" + skeletonIDs(rev.Contract.Service.Template.Skeletons) + ">"
		if out.MCP != "" {
			out.MCP += " and language"
		}
	}
	return out, ""
}

// originDetail is the declared origin of s, nil when it declares none.
func (q *Query) originDetail(s *ServiceRecord) *OriginDetail {
	o := s.Origin
	if o == nil {
		return nil
	}
	d := &OriginDetail{Ref: o.Ref, Digest: o.Digest, Provenance: ProvenanceDeclared, Reason: o.Reason}
	if o.GoldenPath != "" {
		d.GoldenPath = new(q.serviceRef(o.GoldenPath))
	}
	if r := q.snap.Revisions[o.Revision]; r != nil {
		d.Revision = new(revisionEntityRef(r))
		d.Behind = q.behind(s, r)
	}
	return d
}

// behind is how far the revision r the service s came from is behind the
// newest readable revision of its golden path, nil when it is the newest.
func (q *Query) behind(s *ServiceRecord, r *ContractRevision) *OriginBehind {
	path := q.snap.Services[r.ServiceKey]
	if path == nil {
		return nil
	}
	newest := newestReadable(serviceRevisions(q.snap, path))
	if newest == nil || semver.Compare(newest.Version, r.Version) <= 0 {
		return nil
	}
	repo := contract.OCIRepository(s.Origin.Ref)
	return &OriginBehind{Version: r.Version, Newest: newest.Version,
		Upgrade: "pacto block plan golden-path/" + s.Name + " --start upgrade-origin:" + repo + ":" + newest.Version + " --dir <checkout of " + s.Name + ">"}
}

// creationChecklist derives the creation steps of a service with an origin
// from what the fleet holds, nil for any other service. A step is done only on
// its signal; the golden path's signature never is (only creation checks it
// against a publisher rule, pin or policy).
func (q *Query) creationChecklist(s *ServiceRecord, view *ServiceView, consumed []OfferingUse) []CreationStep {
	if s.Origin == nil {
		return nil
	}
	path := q.snap.Revisions[s.Origin.Revision]
	steps := []CreationStep{pathSignatureStep(path)}
	// view holds detached copies; validated lives on the snapshot record.
	newest := q.snap.Revisions[newestInUse(nil, view.Revisions).Key]
	steps = append(steps,
		CreationStep{Step: StepContract, Status: StepStatusDone, Detail: "revision " + newest.Version + " read from " + newest.Source},
		validationStep(newest))
	if path != nil && path.Contract.Service.Template != nil {
		for _, p := range path.Contract.Service.Template.Plugins {
			steps = append(steps, CreationStep{Step: StepPlugin, Name: p.Name, Status: StepStatusUnknown, Detail: "Pacto does not observe what a plugin wrote"})
		}
	}
	return append(steps, publishedStep(view.Revisions), q.fleetStep(view), deployedStep(view.Targets), provisioningStep(consumed))
}

// pathSignatureStep is the signature step of the golden path revision path.
func pathSignatureStep(path *ContractRevision) CreationStep {
	st := CreationStep{Step: StepSignature, Status: StepStatusUnknown}
	if path == nil {
		st.Detail = "the golden path is not in this snapshot"
		return st
	}
	sig := revisionSignature(path)
	switch sig.Status {
	case SignatureVerified:
		st.Detail = "signed by " + sig.Signer + " (" + sig.Issuer + "), which " + signatureSourceName(sig.Source) + " accepted"
	case SignatureUnverified:
		// A signer no rule covers is not a broken signature: the step stays unknown.
		st.Detail = "signed by " + sig.Signer + " (" + sig.Issuer + "), which no publisher rule, pin or policy covers"
	case SignatureUnsigned:
		st.Detail = "the golden path is unsigned"
	default:
		st.Detail = cmp.Or(sig.Reason, "the golden path's signature was not checked")
	}
	return st
}

// signatureSourceName names what accepted a verified signer in step copy.
func signatureSourceName(source string) string {
	switch source {
	case "pin":
		return "a person's pin"
	case "policy":
		return "the signed delivery policy"
	case "release":
		return "the Pacto release signer check"
	}
	return "the installation's publisher rule"
}

// validationStep is how the validation of r ended. A valid revision is done
// only when no reference was left unchecked, the same rule the creation-time
// step applies.
func validationStep(r *ContractRevision) CreationStep {
	switch {
	case !r.validated:
		return CreationStep{Step: StepValidation, Status: StepStatusUnknown, Detail: "the contract was not validated"}
	case !r.Valid:
		return CreationStep{Step: StepValidation, Status: StepStatusFailed, Detail: "revision " + r.Version + " is invalid"}
	}
	var codes []string
	for _, f := range r.Validation {
		if c := string(f.Code); strings.HasSuffix(c, "_UNVERIFIED") || strings.HasSuffix(c, "_NOT_ENFORCED") {
			codes = append(codes, c)
		}
	}
	if len(codes) == 0 {
		return CreationStep{Step: StepValidation, Status: StepStatusDone, Detail: "revision " + r.Version + " is valid"}
	}
	slices.Sort(codes)
	return CreationStep{Step: StepValidation, Status: StepStatusUnknown,
		Detail: "revision " + r.Version + " is valid, with references left unchecked: " + strings.Join(slices.Compact(codes), ", ")}
}

// publishedStep is done when a registry served a revision.
func publishedStep(revs []*ContractRevision) CreationStep {
	for _, r := range revs {
		for _, ref := range []string{r.ResolvedRef, r.RequestedRef} {
			if strings.HasPrefix(ref, "oci://") {
				return CreationStep{Step: StepPublished, Status: StepStatusDone, Detail: "read from " + ref}
			}
		}
	}
	return CreationStep{Step: StepPublished, Status: StepStatusUnknown, Detail: "seen only in local files"}
}

// fleetStep names the sources that saw the service.
func (q *Query) fleetStep(view *ServiceView) CreationStep {
	var ids []string
	for _, src := range q.serviceSources(view) {
		ids = append(ids, src.Label)
	}
	return CreationStep{Step: StepFleet, Status: StepStatusDone, Detail: "seen by " + strings.Join(ids, ", ")}
}

// deployedStep is done when the fleet observes an operational target.
func deployedStep(targets []*TargetRecord) CreationStep {
	switch len(targets) {
	case 0:
		return CreationStep{Step: StepDeployed, Status: StepStatusUnknown, Detail: "no operational target observed"}
	case 1:
		return CreationStep{Step: StepDeployed, Status: StepStatusDone, Detail: "1 operational target"}
	}
	return CreationStep{Step: StepDeployed, Status: StepStatusDone, Detail: strconv.Itoa(len(targets)) + " operational targets"}
}

// provisioningStep folds what providers report about the offerings the
// service consumes: any Failed fails it, all Ready makes it done.
func provisioningStep(consumed []OfferingUse) CreationStep {
	ready, reported, total := 0, 0, 0
	for _, u := range consumed {
		for _, p := range u.Provisioning {
			total++
			if p.ReportedPhase != "" {
				reported++
			}
			switch p.Phase {
			case string(evidence.PhaseFailed):
				return CreationStep{Step: StepProvisioning, Status: StepStatusFailed, Detail: "a provider reports " + u.Provider.Label + " failed to provision"}
			case string(evidence.PhaseReady):
				ready++
			}
		}
	}
	switch {
	case total == 0:
		return CreationStep{Step: StepProvisioning, Status: StepStatusNotApplicable, Detail: "the service consumes no offering that provisions"}
	case ready == total:
		return CreationStep{Step: StepProvisioning, Status: StepStatusDone, Detail: "every provider reports Ready"}
	case reported == 0:
		return CreationStep{Step: StepProvisioning, Status: StepStatusUnknown, Detail: "no provider has reported provisioning for what the service consumes"}
	}
	return CreationStep{Step: StepProvisioning, Status: StepStatusUnknown, Detail: strconv.Itoa(total-ready) + " of " + strconv.Itoa(total) + " provisioning statuses are not Ready"}
}

// skeletonIDs is the ids of skeletons, joined with |.
func skeletonIDs(skeletons []contract.TemplateSkeleton) string {
	ids := make([]string, len(skeletons))
	for i, s := range skeletons {
		ids[i] = s.ID
	}
	return strings.Join(ids, "|")
}

// stacksShown is how many created services a golden path's Stacks row names.
const stacksShown = 5

// templateRows are a golden path's rows (block.SummaryRows): Needs from the
// offerings it requests and "Stacks: obs-platform 1.0.0 · obs-payments
// 1.0.0 Behind · and 3 more", the services created from it, the first
// stacksShown named with the version each came from and Behind when it is.
func templateRows(d *TemplateDetail) []string {
	var needs []string
	for _, r := range d.Requirements.Items {
		needs = append(needs, r.Offering)
	}
	out := block.SummaryRows(needs, nil)
	items := d.CreatedServices.Items
	if len(items) == 0 {
		return out
	}
	shown := items[:min(len(items), stacksShown)]
	said := make([]string, len(shown))
	for i, v := range shown {
		b := d.CreatedBehind[v.Key]
		ver := v.Version
		if ver == "" && b != nil {
			ver = b.Version
		}
		said[i] = strings.TrimSpace(v.Label + " " + ver)
		if b != nil {
			said[i] += " Behind"
		}
	}
	row := "Stacks: " + strings.Join(said, " · ")
	if rest := d.CreatedServices.Total - len(shown); rest > 0 {
		row += " · and " + strconv.Itoa(rest) + " more"
	}
	return append(out, row)
}
