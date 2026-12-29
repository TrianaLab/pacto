package fleet

import (
	"cmp"
	"slices"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/evidence"
)

// The join states of an environment's produced cluster (see
// [EnvironmentDetailData.Join]).
const (
	JoinJoined  = "joined"
	JoinWaiting = "waiting"
	JoinUnknown = "unknown"
)

// The readiness of an environment for deliveries (see
// [EnvironmentDetailData.Ready]).
const (
	EnvironmentReady    = "ready"
	EnvironmentNotReady = "not-ready"
	EnvironmentUnknown  = "unknown"
)

// EnvironmentSourceContract is the source of a declaration a contract makes.
const EnvironmentSourceContract = "contract"

// EnvironmentDeclarationView is one service's declaration of an environment,
// read from the newest readable revision of that service.
type EnvironmentDeclarationView struct {
	Source         string          `json:"source" enum:"contract" doc:"Where the declaration comes from: a contract's environments[]"`
	Service        EntityRef       `json:"service"`
	Revision       EntityRef       `json:"revision"`
	Publisher      string          `json:"publisher" doc:"Who signed the declaring revision: the person or agent who asks for the environment"`
	Lifetime       string          `json:"lifetime" enum:"temporary,persistent,not-declared"`
	Expires        string          `json:"expires,omitempty"`
	Expired        bool            `json:"expired,omitempty" doc:"Inferred: expires is at or before this answer's asOf"`
	Owner          *contract.Owner `json:"owner,omitempty"`
	Offering       string          `json:"offering,omitempty" doc:"The reference of the offering that produces the environment's cluster"`
	Compatibility  string          `json:"compatibility,omitempty"`
	OfferingDigest string          `json:"offeringDigest,omitempty" doc:"The digest of the offering revision the reference resolves to; absent when it resolves to none in this snapshot"`
	Provenance     string          `json:"provenance" enum:"declared"`
}

// EnvironmentDetailData is the environment-kind payload: what declares it,
// the offering that produces its cluster and that offering's targets, what
// provisioning reported, the cluster it produced and whether it joined,
// whether it is ready for deliveries and the services placed there. Each
// part keeps its provenance: declarations are declared, provisioning, cluster
// and join observed, Preview and Expired inferred.
type EnvironmentDetailData struct {
	Name         string                       `json:"name"`
	Declarations []EnvironmentDeclarationView `json:"declarations" nullable:"false"`
	Preview      bool                         `json:"preview,omitempty" doc:"Inferred: every declaration says lifetime temporary"`
	Offering     *EntityRef                   `json:"offering,omitempty" doc:"The platform offering the declarations name; absent when none names one or it resolves to none"`
	Targets      *OfferingTargets             `json:"targets,omitempty" doc:"The offering's targets, each with the state of the ProviderConfig it maps to"`
	Provisioning *ProvisioningStatus          `json:"provisioning,omitempty" doc:"What the provider reported of the environment; absent when no declaration names an offering"`
	Cluster      *ClusterSummary              `json:"cluster,omitempty" doc:"The cluster the environment produced, once the hub joined it as a member"`
	Join         string                       `json:"join,omitempty" enum:"joined,waiting,unknown" doc:"joined: the produced cluster is a member; waiting: the provider reports it Ready and it has not joined; unknown: nothing tells. Absent without an offering"`
	Ready        string                       `json:"ready,omitempty" enum:"ready,not-ready,unknown" doc:"Whether deliveries into the environment proceed; unknown never passes. Absent without an offering"`
	ReadyReason  string                       `json:"readyReason,omitempty"`
	Readiness    *ProductReadiness            `json:"readiness,omitempty" doc:"The offering revision's own readiness, when it declares one"`
	Running      int                          `json:"running" doc:"The targets you can see that run in the environment"`
	Hidden       int                          `json:"hidden" doc:"Targets in the environment your permissions hide, counted and never named"`
	Services     *RelatedList                 `json:"services,omitempty" doc:"The services that declare the environment or run there; explain carries them in related instead"`
}

// envDeclaration is one declaration before it is shown: the revision and the
// environment it declares.
type envDeclaration struct {
	rev *ContractRevision
	env contract.Environment
}

// envIndex is every environment the view knows: the declarations of each
// service's newest readable revision and the targets that run there, by
// environment name.
type envIndex struct {
	decls   map[string][]envDeclaration
	targets map[string][]*TargetRecord
}

// environmentIndex reads every environment of the view.
// ponytail: built per call, O(services + targets); memoize on the Query if
// environment reads get hot.
func (q *Query) environmentIndex() envIndex {
	x := envIndex{decls: map[string][]envDeclaration{}, targets: map[string][]*TargetRecord{}}
	for _, s := range q.snap.Services {
		revs := q.revisionsOf(s)
		rev := newestReadable(revs)
		if s.Template || s.Inferred() || rev == nil {
			continue
		}
		for _, e := range rev.Contract.Environments {
			x.decls[e.Name] = append(x.decls[e.Name], envDeclaration{rev: rev, env: e})
		}
		// a preview runs until it is discarded or ends, whatever the service publishes after it (cold test 6, B4 and C10):
		// the newest revision of each preview id still declares its environment
		for _, pr := range newestPreviews(q.revisionsAndTriesOf(s)) {
			if pr == rev {
				continue
			}
			for _, e := range pr.Contract.Environments {
				if id, _ := block.PreviewOf(pr.Version); e.Name == block.PreviewEnvironment(id) {
					x.decls[e.Name] = append(x.decls[e.Name], envDeclaration{rev: pr, env: e})
				}
			}
		}
	}
	for _, t := range q.snap.Targets {
		if name, conflict := targetEnvironmentName(t); name != "" && !conflict {
			x.targets[name] = append(x.targets[name], t)
		}
	}
	return x
}

// names are the environments x knows, sorted.
func (x envIndex) names() []string {
	var out []string
	for n := range x.decls {
		out = append(out, n)
	}
	for n := range x.targets {
		if x.decls[n] == nil {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// environmentListRefs is one row per environment of the view.
func (q *Query) environmentListRefs() []EntityRef {
	x := q.environmentIndex()
	out := []EntityRef{} // no capacity from a sum: CodeQL go/allocation-size-overflow
	for _, n := range x.names() {
		ref := environmentEntityRef(n, x.decls[n])
		ref.Offering = q.declaredOffering(x.decls[n])
		out = append(out, ref)
	}
	return out
}

// declaredOffering is the platform offering the first of decls that names
// one resolves to, empty for none.
func (q *Query) declaredOffering(decls []envDeclaration) string {
	for _, dc := range decls {
		if _, off := q.declarationView(dc); off != nil {
			return q.snap.Services[off.ServiceKey].Offering
		}
	}
	return ""
}

// environmentEntityRef is the reference to environment name; Secondary says
// preview when every declaration is temporary.
func environmentEntityRef(name string, decls []envDeclaration) EntityRef {
	return EntityRef{Kind: KindEnvironment, Key: name, Label: name, Environment: name, Secondary: previewLabel(previewOf(decls))}
}

// previewOf reports whether decls is not empty and every one is temporary.
func previewOf(decls []envDeclaration) bool {
	return len(decls) > 0 && !slices.ContainsFunc(decls, func(d envDeclaration) bool { return d.env.Lifetime != contract.EnvironmentTemporary })
}

// environmentDetail is the detail of environment key: a NotFoundError when no
// visible revision declares it and no visible target runs there.
func (q *Query) environmentDetail(key string) (*EntityDetail, error) {
	d, services, err := q.environmentData(key)
	if err != nil {
		return nil, err
	}
	meta := q.environmentMeta(d)
	page := pageRelated(services, 0, RelatedSummaryItems, meta.Completeness)
	d.Services = &page
	return &EntityDetail{Meta: meta, Entity: environmentDetailRef(d), Status: d.Ready, Environment: d}, nil
}

// environmentMeta is the answer's meta for d, partial when a target of its
// offering is unknown, with d judged against it.
func (q *Query) environmentMeta(d *EnvironmentDetailData) ProductMeta {
	meta := q.productMeta()
	if d.Targets != nil && d.Targets.Completeness == CompletenessPartial {
		meta.Completeness = CompletenessPartial
	}
	judgeEnvironment(d, meta.Completeness)
	return meta
}

// environmentDetailRef is the reference to d, its status whether it is ready.
func environmentDetailRef(d *EnvironmentDetailData) EntityRef {
	return EntityRef{Kind: KindEnvironment, Key: d.Name, Label: d.Name, Environment: d.Name, Secondary: previewLabel(d.Preview), Status: d.Ready}
}

// previewLabel is an environment reference's Secondary: preview or empty.
func previewLabel(preview bool) string {
	if preview {
		return "preview"
	}
	return ""
}

// environmentData reads environment key from the view, unjudged, and the
// services that declare it or run there.
func (q *Query) environmentData(key string) (*EnvironmentDetailData, relatedSource, error) {
	x := q.environmentIndex()
	decls, targets := x.decls[key], x.targets[key]
	if len(decls) == 0 && len(targets) == 0 {
		return nil, relatedSource{}, &NotFoundError{Kind: string(KindEnvironment), ID: key}
	}
	d := &EnvironmentDetailData{Name: key, Declarations: []EnvironmentDeclarationView{}, Preview: previewOf(decls), Running: len(targets), Hidden: q.snap.hiddenEnvironmentTargets[key]}
	slices.SortFunc(decls, func(a, b envDeclaration) int { return cmp.Compare(a.rev.ServiceKey, b.rev.ServiceKey) })
	var offering *ContractRevision
	for _, dc := range decls {
		v, off := q.declarationView(dc)
		d.Declarations = append(d.Declarations, v)
		offering = cmp.Or(offering, off)
	}
	if offering != nil {
		if s := q.snap.Services[offering.ServiceKey]; s.Offering != "" {
			ref := OfferingRef(q.snap, s.Offering)
			d.Offering, d.Targets = &ref, q.EnvironmentTargets(s.Offering)
		}
		d.Readiness = productReadiness(offering.Readiness)
	}
	if slices.ContainsFunc(decls, func(dc envDeclaration) bool { return dc.env.Offering != nil }) {
		d.Provisioning = q.environmentProvisioning(key, decls)
		d.Cluster, d.Join = q.environmentCluster(key, d.Provisioning)
	}
	return d, q.environmentServices(key, decls, targets), nil
}

// declarationView shows dc and returns the offering revision its reference
// resolves to, nil for none.
func (q *Query) declarationView(dc envDeclaration) (EnvironmentDeclarationView, *ContractRevision) {
	s := q.snap.Services[dc.rev.ServiceKey]
	v := EnvironmentDeclarationView{
		Source: EnvironmentSourceContract, Service: serviceEntityRef(s), Revision: revisionEntityRef(dc.rev),
		Publisher: PublisherLabel(revisionSignature(dc.rev)), Lifetime: cmp.Or(dc.env.Lifetime, LifetimeNotDeclared),
		Expires: dc.env.Expires, Expired: dc.env.ExpiredAt(q.snap.GeneratedAt), Owner: cloneOwnerPtr(dc.env.Owner), Provenance: ProvenanceDeclared,
	}
	o := dc.env.Offering
	if o == nil {
		return v, nil
	}
	v.Offering, v.Compatibility = o.Ref, o.Compatibility
	ref := contract.ReferenceRef{Kind: contract.ReferenceKindEnvironmentOffering, Name: dc.env.Name, Ref: o.Ref}
	locked, note := lockReference(dc.rev, ref)
	target, _ := resolveRefRevision(q.snap, dc.rev, ref, locked, note)
	if target != nil {
		v.OfferingDigest = target.Digest
	}
	return v, target
}

// environmentProvisioning is the status of the provider's reports of
// environment name about a revision of a service in decls; Unknown with a
// reason when no provider reported it.
func (q *Query) environmentProvisioning(name string, decls []envDeclaration) *ProvisioningStatus {
	revs := map[string]*ContractRevision{}
	for _, dc := range decls {
		for _, r := range q.revisionsAndTriesOf(q.snap.Services[dc.rev.ServiceKey]) {
			revs[string(r.ServiceKey)+"@"+r.Digest] = r
		}
	}
	var recs []*ProvisioningRecord
	byDigest := map[string]*ContractRevision{}
	for i := range q.snap.Provisioning {
		r := &q.snap.Provisioning[i]
		rev := revs[string(r.ServiceKey)+"@"+r.Digest]
		if r.Name == EnvironmentUse && r.Environment == name && rev != nil {
			recs, byDigest[r.Digest] = append(recs, r), rev
		}
	}
	if len(recs) == 0 {
		return &ProvisioningStatus{Environment: name, Phase: StatusUnknown, Provenance: ProvenanceObserved, Reason: "no provisioner reported this environment"}
	}
	st := q.provisioningStatus(name, recs, byDigest, nil)
	return &st
}

// environmentCluster is the member cluster environment name produced and its
// join state: joined when a member says name produced it, waiting when the
// provider reports it Ready with a cluster that has not joined, unknown
// otherwise.
func (q *Query) environmentCluster(name string, p *ProvisioningStatus) (*ClusterSummary, string) {
	for _, c := range allClusterSummaries(q.snap) {
		if c.ProducedBy != nil && c.ProducedBy.Name == name {
			return &c, JoinJoined
		}
	}
	if p.Phase == string(evidence.PhaseReady) {
		return nil, JoinWaiting
	}
	return nil, JoinUnknown
}

// judgeEnvironment says whether deliveries into d proceed: only a joined,
// fresh member whose provider reports Ready and whose offering readiness
// passes, on a complete answer, is ready. Anything not known is unknown,
// which never passes.
func judgeEnvironment(d *EnvironmentDetailData, c Completeness) {
	if d.Provisioning == nil {
		return
	}
	p := d.Provisioning
	d.Ready, d.ReadyReason = EnvironmentUnknown, ""
	switch {
	case p.Phase == string(evidence.PhaseFailed):
		d.Ready, d.ReadyReason = EnvironmentNotReady, cmp.Or(p.Reason, "the provider reports the environment Failed")
	case d.Readiness != nil && !d.Readiness.Passing:
		d.Ready, d.ReadyReason = EnvironmentNotReady, "the offering's readiness is below its minimum"
	case p.Phase != string(evidence.PhaseReady):
		d.ReadyReason = cmp.Or(p.Reason, "the provider reports the environment "+p.Phase)
	case d.Join != JoinJoined:
		d.ReadyReason = "the produced cluster has not joined as a member"
	case d.Cluster.Status != SourceAvailable:
		d.ReadyReason = "the produced cluster's snapshot is not fresh"
	case c != CompletenessComplete:
		d.ReadyReason = "some sources are partial, stale or unavailable, so readiness is unknown"
	default:
		d.Ready = EnvironmentReady
	}
}

// environmentServices are the services that declare environment or run
// there: declared, observed or both.
func (q *Query) environmentServices(name string, decls []envDeclaration, targets []*TargetRecord) relatedSource {
	prov := map[ServiceKey]string{}
	for _, dc := range decls {
		prov[dc.rev.ServiceKey] = ProvenanceDeclared
	}
	for _, t := range targets {
		switch prov[t.ServiceKey] {
		case ProvenanceDeclared:
			prov[t.ServiceKey] = ProvenanceDeclaredObserved
		case "":
			prov[t.ServiceKey] = ProvenanceObserved
		}
	}
	items := make([]RelatedItem, 0, len(prov))
	for k, p := range prov {
		if s := q.snap.Services[k]; s != nil {
			items = append(items, RelatedItem{Entity: serviceEntityRef(s), Provenance: p})
		}
	}
	return relatedSource{items: items, total: len(items), hidden: q.snap.hiddenEnvironmentServices[name]}
}

// newestPreviews is the newest readable revision of each preview id among
// revs: an extend's .<n> and a discard's .discarded supersede the revision
// before them.
func newestPreviews(revs []*ContractRevision) []*ContractRevision {
	by := map[string]*ContractRevision{}
	for _, r := range revs {
		if id, ok := block.PreviewOf(r.Version); ok && readableRevision(r) && (by[id] == nil || LessRevisionChrono(by[id], r)) {
			by[id] = r
		}
	}
	out := make([]*ContractRevision, 0, len(by))
	for _, r := range by {
		out = append(out, r)
	}
	return out
}
