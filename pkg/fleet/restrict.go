package fleet

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/words"
)

// LimitationHiddenByPermissions: the answer leaves out services the caller may
// not read. It never names them, or the namespaces they run in.
const LimitationHiddenByPermissions = "HIDDEN_BY_PERMISSIONS"

// hiddenMessage is what a restricted answer says about what it left out.
const hiddenMessage = "some services are hidden because Kubernetes permissions do not let you read their namespace"

// ClusterNamespace is one namespace of one cluster: what a caller's
// permissions decide. Cluster is "" for an item whose cluster is unknown, such
// as an unqualified caller of a single-cluster snapshot.
type ClusterNamespace struct{ Cluster, Namespace string }

// Namespaces lists, sorted by cluster then namespace, the (cluster, namespace)
// pairs the snapshot's Kubernetes targets, inferred services and k8s
// uncontracted callers run in, the namespaces declared revisions came from,
// the namespaces its Kubernetes sources were told to read and those of its
// namespaced managed resources: the ones a
// caller's permissions decide.
func (q *Query) Namespaces() []ClusterNamespace {
	seen := map[ClusterNamespace]bool{}
	for _, t := range q.snap.Targets {
		if kubeTarget(t) {
			seen[ClusterNamespace{t.Cluster, t.Scope}] = true
		}
	}
	for _, sc := range q.InferredWorkloadScopes() {
		seen[ClusterNamespace{sc.Cluster, sc.Namespace}] = true
	}
	for _, c := range q.snap.UncontractedCallers {
		if cn, ok := callerNamespace(c); ok {
			seen[cn] = true
		}
	}
	for _, r := range q.snap.Revisions {
		if sc, ok := declarationScope(q.snap, r); ok {
			seen[ClusterNamespace{sc.Cluster, sc.Namespace}] = true
		}
	}
	clusters := clusterOfSource(q.snap)
	for _, t := range q.snap.stageTies {
		seen[ClusterNamespace{clusters[t.source], t.Namespace}] = true
	}
	scopeNamespaces(q.snap, clusters, seen)
	providerNamespaces(q.snap.Providers, clusters, seen)
	// A namespaced managed resource (ACK, ASO, Config Connector, Crossplane
	// v2) shows only to a reader of its namespace.
	for _, rec := range q.snap.Externals {
		for _, r := range rec.Resources {
			if r.Namespace != "" {
				seen[ClusterNamespace{r.Cluster, r.Namespace}] = true
			}
		}
	}
	return slices.SortedFunc(maps.Keys(seen), compareClusterNamespace)
}

// ClusterIDs lists, sorted, every cluster id the snapshot holds something of:
// its clusters and the clusters of its targets (Kubernetes or not) and its
// provider rows. A reader's view needs a reviewer for each.
func (q *Query) ClusterIDs() []string {
	seen := map[string]bool{}
	for _, c := range q.snap.Clusters {
		seen[c.ID] = true
	}
	for _, t := range q.snap.Targets {
		seen[t.Cluster] = true
	}
	clusters := clusterOfSource(q.snap)
	for _, p := range q.snap.Providers {
		seen[providerCluster(p, clusters)] = true
	}
	delete(seen, "")
	return slices.Sorted(maps.Keys(seen))
}

func compareClusterNamespace(a, b ClusterNamespace) int {
	return cmp.Or(cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Namespace, b.Namespace))
}

// clusterOfSource maps each source id of s to the id of the cluster it
// reported; a source with no cluster is absent and so reads "".
func clusterOfSource(s *FleetSnapshot) map[string]string {
	out := map[string]string{}
	for _, c := range s.Clusters {
		for _, src := range c.Sources {
			out[src] = c.ID
		}
	}
	return out
}

// providerCluster is the cluster of a provider row: the one it was detected
// in, else its source's.
func providerCluster(p Provider, clusters map[string]string) string {
	return cmp.Or(p.ClusterID, clusters[p.Source])
}

// providerNamespaces adds the namespace of every provider object and count:
// one seen only on a provider row must still be reviewed.
func providerNamespaces(rows []Provider, clusters map[string]string, seen map[ClusterNamespace]bool) {
	for _, p := range rows {
		c := providerCluster(p, clusters)
		for _, o := range p.Objects {
			if o.Namespace != "" {
				seen[ClusterNamespace{c, o.Namespace}] = true
			}
		}
		for _, n := range p.Counts {
			if n.Namespace != "" {
				seen[ClusterNamespace{c, n.Namespace}] = true
			}
		}
	}
}

// WorkloadScope is one namespace and workload kind, in one cluster, that holds
// inferred services: what a caller must be allowed to list to see them.
// Cluster is "" when the cluster is unknown.
type WorkloadScope struct {
	Namespace string
	Kind      string
	Cluster   string
}

// InferredWorkloadScopes lists, sorted and unique, the (namespace, kind) pairs
// of the snapshot's inferred services, of the workloads its declarations
// came from (their cluster facts are workload data), of the workloads its replacements
// replaced or a Pacto target runs as, of the GitOps objects their
// repositories or repository reasons were read from, and of its provider
// counts and workload objects: a count is workload data too, so a caller must
// be allowed to list its kind to see it. A zero count discloses nothing and
// needs no review.
func (q *Query) InferredWorkloadScopes() []WorkloadScope {
	seen := map[WorkloadScope]bool{}
	for _, s := range q.snap.Services {
		if !s.inferredWorkload() {
			continue
		}
		seen[WorkloadScope{s.Workload.Namespace, s.Workload.Kind, s.Workload.Cluster}] = true
		repositoryScopes(s.Workload, seen)
	}
	for _, r := range q.snap.Revisions {
		if sc, ok := declarationScope(q.snap, r); ok {
			seen[sc] = true
		}
	}
	for _, r := range q.snap.Replacements {
		seen[r.workload.scope()] = true
		repositoryScopes(r.Workload, seen)
	}
	for _, r := range q.snap.replacedNames {
		seen[r.workload.scope()] = true
	}
	for _, n := range q.snap.inferredLinkNotes {
		seen[n.workload.scope()] = true
	}
	providerScopes(q.snap.Providers, clusterOfSource(q.snap), seen)
	return slices.SortedFunc(maps.Keys(seen), func(a, b WorkloadScope) int {
		return cmp.Or(cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Namespace, b.Namespace), cmp.Compare(a.Kind, b.Kind))
	})
}

// repositoryScopes adds the (namespace, kind) of every GitOps object w's
// repositories or repository reasons were read from; none for a nil w.
func repositoryScopes(w *InferredWorkload, seen map[WorkloadScope]bool) {
	if w == nil {
		return
	}
	for _, r := range w.Repositories {
		if r.Namespace != "" {
			seen[WorkloadScope{r.Namespace, r.Kind, w.Cluster}] = true
		}
	}
	for _, sc := range w.repositoryUnknownFrom {
		if sc.Namespace != "" {
			seen[WorkloadScope{sc.Namespace, sc.Kind, w.Cluster}] = true
		}
	}
}

// providerScopes adds the (namespace, kind) of every non-zero provider count
// and namespaced workload object of rows to seen.
func providerScopes(rows []Provider, clusters map[string]string, seen map[WorkloadScope]bool) {
	for _, p := range rows {
		cl := providerCluster(p, clusters)
		for _, c := range p.Counts {
			if c.N > 0 {
				seen[WorkloadScope{c.Namespace, c.Kind, cl}] = true
			}
		}
		for _, o := range p.Objects {
			if workloadKind(o.Kind) && o.Namespace != "" {
				seen[WorkloadScope{o.Namespace, o.Kind, cl}] = true
			}
		}
	}
}

// callerNamespace is the cluster and namespace of a k8s caller (see
// [ParseK8sCaller]), false for a caller with no namespace. An unqualified
// caller's cluster is "".
func callerNamespace(c UncontractedCaller) (ClusterNamespace, bool) {
	cluster, ns, _, _, ok := ParseK8sCaller(c.Caller)
	return ClusterNamespace{cluster, ns}, ok
}

// Restrict is the snapshot as a caller who may read only the (cluster,
// namespace) pairs visible says yes to sees it: a grant on a namespace of one
// cluster says nothing about the namespace of the same name in another. A
// Kubernetes target in another namespace is gone, and so is a service none of whose Kubernetes targets they may read,
// with its revisions, its targets everywhere and its edges. A service known
// only from a registry or files, with no Kubernetes target, has no namespace:
// visible("", "") decides it, and a caller who may read every namespace says
// yes. A target of another kind that carries a cluster is gone when the caller
// may read nothing in that cluster: no pair of it, and not visible(cluster,
// ""). Two such services stay for a caller visible("", "") refuses, when every
// Kubernetes source is available, so they truly have no Kubernetes placement:
// a service whose contract revisions declare a platform offering, and a golden
// path. Its revisions, owner and offering show and all its targets are gone
// from the view, so no target name an adapter chose reaches the caller. A
// golden path keeps only the revisions that declare service.template. A
// visible service whose declared origin names a hidden golden path keeps the
// origin's ref and digest without the path, and a visible golden path counts
// the hidden services created from it, never naming them.
//
// An edge between a visible and a hidden service keeps the visible side:
// each visible service counts the hidden services it depends on and that
// depend on it, never naming them. Its own declared dependency on a hidden
// service stays as a Hidden relationship, its resolution blanked. Counts,
// sources, limitations and the snapshot id are recomputed, so nothing is
// derived from what was hidden.
//
// A caller who may not read the cluster scope (visible("", "") false) never sees a
// name with no namespace to check: every uncontracted caller outside
// Kubernetes, whatever source observed it, is hidden and counted into the
// service it calls, and the unresolved observed names of each source become
// one count. Every uncontracted caller Restrict removes from a visible service
// is counted into its hidden dependents.
//
// An inferred service shows only when visible says yes to its cluster and
// namespace and workloadVisible says yes to its cluster, namespace and
// workload kind: Kubernetes
// grants Pacto read and workload read apart, and the image, ports and probes
// of an inferred service are workload data. A nil workloadVisible hides every
// inferred service. A hidden inferred service is counted like any other, on
// the declared service it calls, and a visible one counts the hidden services
// it calls. A replacement shows only when its declared service and the
// workload it replaced are both visible. Restrict returns q when nothing is
// hidden.
func (q *Query) Restrict(visible func(cluster, namespace string) bool, workloadVisible func(cluster, namespace, kind string) bool) *Query {
	r := newRestrictor(q, visible, workloadVisible)
	if r.hidesNothing() {
		if !providersNarrowed(r.s, visible, workloadVisible, r.clusters) {
			return q
		}
		return r.providersOnly()
	}
	r.targets()
	r.revisions()
	r.edges()
	r.services()
	r.clusterData()
	r.indexes()
	r.limitations()
	return q.carried(&r.out)
}

// restrictor is one Restrict call: what the caller may read, decided once
// from the unrestricted snapshot s, and the view out its stages build in
// order. A stage reads what the stages before it wrote, so the order in
// Restrict is part of the permission boundary.
type restrictor struct {
	s               *FleetSnapshot
	visible         func(cluster, namespace string) bool
	workloadVisible func(cluster, namespace, kind string) bool
	// wlHidden says no to a workload the caller may not list (see workloadHidden).
	wlHidden func(cluster, namespace, kind string) bool
	// clusters maps each source to its cluster, read from s: a cluster whose
	// targets are all hidden still owns its sources' namespaces.
	clusters         map[string]string
	hiddenNS         map[ClusterNamespace]bool
	readable         map[string]bool
	restricted       bool
	hiddenTargets    map[TargetKey]bool
	extensionRecords []extensionRecord
	linkedNames      []string
	hiddenSvc        map[ServiceKey]bool
	offeringOnly     map[ServiceKey]bool

	out         FleetSnapshot
	hiddenNames []string
	// dropped is the revisions out leaves out: nothing visible may resolve to
	// or name them.
	dropped map[RevisionKey]bool
	hidden  hiddenCounts
}

// newRestrictor decides, from q's unrestricted snapshot, every namespace,
// target, extension record and service the caller may not read.
func newRestrictor(q *Query, visible func(cluster, namespace string) bool, workloadVisible func(cluster, namespace, kind string) bool) *restrictor {
	s := q.base
	r := &restrictor{s: s, visible: visible, workloadVisible: workloadVisible, clusters: clusterOfSource(s)}
	r.hiddenNS, r.readable = q.hiddenPairs(visible)
	hideUnreadable(s, visible, r.clusters, r.hiddenNS)
	r.wlHidden = workloadHidden(r.hiddenNS, workloadVisible)
	r.restricted = !visible("", "")
	r.hiddenTargets = unreadableClusterTargets(s, r.readable, visible)
	r.extensionRecords = readableExtensionRecords(s, r.readable, visible)
	r.linkedNames = linkedKindHidden(s, r.wlHidden, r.clusters, r.hiddenTargets)
	r.hiddenSvc, r.offeringOnly = hiddenServices(s, r.hiddenNS, r.hiddenTargets, r.restricted, workloadVisible, stageTied(s, r.clusters, r.hiddenNS))
	hideClusterContributions(s, visible, r.hiddenSvc, r.offeringOnly)
	return r
}

// hidesNothing reports whether the caller may read every service, target,
// name, source row, provider config and extension record of s.
func (r *restrictor) hidesNothing() bool {
	s := r.s
	return len(r.hiddenNS)+len(r.hiddenSvc)+len(r.offeringOnly)+len(r.hiddenTargets)+len(r.linkedNames)+len(s.extensionRecords)-len(r.extensionRecords) == 0 &&
		keepsEveryName(s, r.restricted, r.wlHidden) && !hidesSourceRows(s, r.visible, r.restricted) && !providerConfigsUnreadable(s, r.readable, r.visible) &&
		!hidesOfferingResources(s, r.visible)
}

// providersOnly is s with only its provider rows narrowed: they feed no
// answer's completeness, so the view stays as complete as s.
func (r *restrictor) providersOnly() *Query {
	out := *r.s
	out.Providers = restrictProviders(r.s.Providers, nil, nil, r.visible, r.workloadVisible, r.s.Clusters, r.clusters)
	out.SnapshotID = computeSnapshotID(&out)
	return NewQuery(&out)
}

// targets keeps the targets the caller may read, and the clusters they and
// readable name.
func (r *restrictor) targets() {
	s := r.s
	r.out = *s
	r.hiddenNames = r.linkedNames
	r.out.Targets = make(map[TargetKey]*TargetRecord, len(s.Targets))
	for k, t := range s.Targets {
		if (kubeTarget(t) && r.hiddenNS[ClusterNamespace{t.Cluster, t.Scope}]) || r.hiddenTargets[k] || r.hiddenSvc[t.ServiceKey] || r.offeringOnly[t.ServiceKey] {
			r.hiddenNames = append(r.hiddenNames, t.Name, string(k))
			continue
		}
		r.out.Targets[k] = t
	}
	r.out.Clusters = restrictClusters(s.Clusters, r.out.Targets, r.readable, r.visible)
	r.out.Brownfield = restrictBrownfield(s.Brownfield, r.out.Clusters)
}

// restrictBrownfield is the composite kinds read on a cluster the view
// keeps, or on no named cluster: one read on a hidden cluster would name it.
func restrictBrownfield(bs []BrownfieldTarget, kept []ClusterRecord) []BrownfieldTarget {
	return slices.DeleteFunc(slices.Clone(bs), func(b BrownfieldTarget) bool {
		return b.Cluster != "" && !slices.ContainsFunc(kept, func(c ClusterRecord) bool { return c.ID == b.Cluster })
	})
}

// revisions keeps the revisions of the services the caller may read. The
// older revisions a golden path visible only as one drops are hidden like a
// hidden service's.
func (r *restrictor) revisions() {
	s := r.s
	r.out.Revisions = restrictRevisions(s, r.hiddenSvc, r.offeringOnly, r.wlHidden)
	r.dropped = map[RevisionKey]bool{}
	for k := range s.Revisions {
		if r.out.Revisions[k] == nil {
			r.dropped[k] = true
			r.hiddenNames = append(r.hiddenNames, string(k))
		}
	}
	restrictRevalidation(&r.out, append(slices.Clone(s.Relationships), s.templateEdges...), r.hiddenSvc, r.dropped)
	// A check is derived evidence: read again without the records of clusters
	// the caller may not read, so they neither show nor move a status.
	r.out.extensionRecords = r.extensionRecords
	deriveExtensionChecks(&r.out, false)
}

// edges keeps the declared, template, observed and inferred edges between
// services the caller may read, and counts the hidden ends of the rest.
func (r *restrictor) edges() {
	s, out := r.s, &r.out
	deps, dependents, consumers, referrers := restrictRelationships(out, s.Relationships, r.hiddenSvc, r.dropped)
	r.hidden = hiddenCounts{deps, dependents, referrers}
	dropHiddenDeclarationEdges(out)
	restrictInferredEvidence(out)
	out.hiddenConsumers = consumers
	out.hiddenServices = r.hiddenSvc
	out.templateEdges = restrictTemplateEdges(out, s.templateEdges, r.hiddenSvc, r.dropped)
	out.UncontractedCallers = restrictCallers(s, r.hiddenSvc, r.hiddenNS, r.restricted, deps, dependents)
	out.InferredRelationships = restrictInferredEdges(s.InferredRelationships, r.hiddenSvc, deps, dependents)
	restrictReplacements(out, s, r.hiddenSvc, r.wlHidden)
	out.hiddenDependents = dependents
	out.hiddenReferrers = referrers
}

// services keeps the services the caller may read, with their hidden
// counts and origins, and marks the templates they hold.
func (r *restrictor) services() {
	s, out := r.s, &r.out
	origins, hiddenCreated := restrictOrigins(s, r.hiddenSvc)
	r.hiddenNames = append(r.hiddenNames, restrictServices(out, s.Services, r.hiddenSvc, r.hidden, origins, hiddenCreated, r.workloadVisible)...)
	// A template's marks come from the services the view keeps: a hidden
	// service never shows as the holder of a name.
	markTemplates(out)
}

// clusterData narrows what clusters reported about the services: managed
// resources, repositories, offering drift, provider configs, environments,
// providers and reports.
func (r *restrictor) clusterData() {
	s, out := r.s, &r.out
	restrictExternals(out, s, r.visible)
	out.hiddenRepositoryServices, out.hiddenRepositoryCount = hiddenRepositories(s, out, r.hiddenSvc)
	restrictOfferingDrift(out, s, r.hiddenSvc, r.visible)
	out.providerConfigs = slices.DeleteFunc(slices.Clone(s.providerConfigs), func(o ProviderConfigObservation) bool { return clusterUnreadable(o.Cluster, r.readable, r.visible) })
	out.providerConfigsHidden = len(out.providerConfigs) < len(s.providerConfigs)
	restrictOfferingResources(out, s, r.visible)
	out.targetsHidden = targetsHidden(out, s.Services, r.offeringOnly)
	out.hiddenEnvironmentTargets, out.hiddenEnvironmentServices = hiddenByEnvironment(out, s)
	out.hiddenProviders = hiddenProviders(out, s.Services, r.hiddenSvc)
	out.hiddenProviderMatch = hiddenProviderMatch(s, out.hiddenProviders, r.hiddenSvc)
	restrictReports(out, s)
	placeReports(out, s)
}

// indexes keeps the dependency indexes between services the caller may read
// and recounts the sources.
func (r *restrictor) indexes() {
	s, out := r.s, &r.out
	keep := func(k ServiceKey) bool { return !r.hiddenSvc[k] }
	out.reverseDeps = restrictIndex(s.reverseDeps, keep, keep)
	out.forwardDeps = restrictIndex(s.forwardDeps, keep, keep)
	out.observedReverse = restrictIndex(s.observedReverse, keep, keep)
	out.observedForward = restrictIndex(s.observedForward, keep, keep)
	out.inferredReverse = restrictIndex(s.inferredReverse, keep, keep)
	out.inferredForward = restrictIndex(s.inferredForward, keep, keep)
	out.forwardDepsByRevision = restrictIndex(s.forwardDepsByRevision, func(k RevisionKey) bool { return out.Revisions[k] != nil }, keep)
	recountSources(out)
}

// limitations drops every limitation that names what was hidden, adds
// HIDDEN_BY_PERMISSIONS, narrows the scope and provider rows, and marks the
// view partial with a fresh snapshot id.
func (r *restrictor) limitations() {
	s, out := r.s, &r.out
	r.hiddenNames = appendNamespaces(r.hiddenNames, r.hiddenNS)
	r.hiddenNames = append(r.hiddenNames, hiddenKindlessNames(s, r.hiddenSvc, r.wlHidden)...)
	restrictLimitations(out, s.Limitations, r.hiddenNames, r.restricted)
	restrictScope(out, r.visible, r.clusters)
	out.Providers = restrictedProviders(out, s.Providers, r.hiddenSvc, r.hiddenNames, r.visible, r.workloadVisible, r.clusters)
	out.Limitations = append(out.Limitations, Limitation{Code: LimitationHiddenByPermissions, Message: hiddenMessage + kindHiddenNote(s, r.hiddenSvc, r.hiddenNS)})
	sortSnapshotLimitations(out)
	out.Completeness = CompletenessPartial
	out.workloadOnlyPartial = false
	out.SnapshotID = computeSnapshotID(out)
}

// hiddenPairs is the pairs of q.Namespaces visible refuses, and the clusters
// of which it says yes to some pair.
func (q *Query) hiddenPairs(visible func(cluster, namespace string) bool) (hidden map[ClusterNamespace]bool, readable map[string]bool) {
	hidden, readable = map[ClusterNamespace]bool{}, map[string]bool{}
	for _, cn := range q.Namespaces() {
		if visible(cn.Cluster, cn.Namespace) {
			readable[cn.Cluster] = true
		} else {
			hidden[cn] = true
		}
	}
	return hidden, readable
}

// unreadableClusterTargets is the targets of s other than Kubernetes targets
// that carry a cluster the caller may read nothing in (see clusterUnreadable).
func unreadableClusterTargets(s *FleetSnapshot, readable map[string]bool, visible func(cluster, namespace string) bool) map[TargetKey]bool {
	out := map[TargetKey]bool{}
	for k, t := range s.Targets {
		if !kubeTarget(t) && clusterUnreadable(t.Cluster, readable, visible) {
			out[k] = true
		}
	}
	return out
}

// readableExtensionRecords is s's extension records but those accepted in a
// cluster the caller may read nothing in.
func readableExtensionRecords(s *FleetSnapshot, readable map[string]bool, visible func(cluster, namespace string) bool) []extensionRecord {
	return slices.DeleteFunc(slices.Clone(s.extensionRecords), func(rec extensionRecord) bool { return clusterUnreadable(rec.cluster, readable, visible) })
}

// clusterUnreadable reports whether c names a cluster the caller may read
// nothing in: no pair of it is in readable and visible(c, "") says no.
func clusterUnreadable(c string, readable map[string]bool, visible func(cluster, namespace string) bool) bool {
	return c != "" && !readable[c] && !visible(c, "")
}

// linkedKindHidden adds to hiddenTargets the linked targets whose workload
// kind hidden says no to: a linked target has no Pacto behind it, so its
// link, workload and runtime are workload data, gated like an inferred
// service. It returns the k8s: names of such workloads that the limitations
// of a linked or target-snapshot source carry (an invalid or unreadable
// annotation, a refused link).
func linkedKindHidden(s *FleetSnapshot, hidden func(cluster, namespace, kind string) bool, clusters map[string]string, hiddenTargets map[TargetKey]bool) []string {
	for k, t := range s.Targets {
		if t.Link != nil && t.workload != nil && hidden(t.Cluster, t.Scope, t.workload.Kind) {
			hiddenTargets[k] = true
		}
	}
	linked := map[string]bool{}
	for _, src := range s.Sources {
		linked[src.ID] = src.Kind == SourceKindLinked || src.Kind == SourceKindTargetSnapshot
	}
	var names []string
	for _, l := range s.Limitations {
		if !linked[l.Source] {
			continue
		}
		for _, f := range strings.Fields(l.Message) {
			f = strings.TrimRight(f, ",.;:)")
			if c, ns, kind, _, ok := ParseK8sCaller(f); ok && hidden(cmp.Or(c, clusters[l.Source]), ns, kind) {
				names = append(names, f)
			}
		}
	}
	return names
}

// appendNamespaces appends the namespace of each pair of pairs to names.
func appendNamespaces(names []string, pairs map[ClusterNamespace]bool) []string {
	for cn := range pairs {
		names = append(names, cn.Namespace)
	}
	return names
}

// kindHiddenNote is the sentence a restricted answer adds when it hides an
// inferred service whose namespace the viewer may read: only workload read of
// its kind is missing, so the namespace sentence alone would be wrong.
func kindHiddenNote(s *FleetSnapshot, hiddenSvc map[ServiceKey]bool, hiddenNS map[ClusterNamespace]bool) string {
	for k := range hiddenSvc {
		if svc := s.Services[k]; svc.inferredWorkload() && !hiddenNS[ClusterNamespace{svc.Workload.Cluster, svc.Workload.Namespace}] {
			return "; some inferred services are hidden because you may not list their workload kind"
		}
	}
	return ""
}

// placeReports stamps each report of out with the cluster s, the
// unrestricted snapshot, attributes it to: a view that lost the target or
// cluster that places a report must never place it elsewhere.
func placeReports(out, s *FleetSnapshot) {
	clusters, envs := clusterOfSource(s), envClusterIndex(s)
	for i := range out.Provisioning {
		out.Provisioning[i].cluster = reportCluster(&out.Provisioning[i], clusters, envs)
	}
	out.reportsPlaced, out.knownClusters = true, len(s.Clusters)
}

// restrictReports keeps the provider reports a restricted view may hold.
func restrictReports(out, s *FleetSnapshot) {
	// An allowlist: a report stays only when its consumer is visible, so an
	// orphaned report or one about a hidden service never reaches the view.
	// A visible consumer's report about a provider the viewer may not see
	// keeps its phase, which raises attention, but never names the provider:
	// its adapter, external reference and signing identity go. Each hidden
	// producer gets an opaque name instead, so two of them stay two origins
	// and can still disagree. Its usage and cost go whole, since no surface
	// shows a resource of a hidden provider.
	hiddenUse := hiddenUseKeys(out)
	out.Provisioning = slices.DeleteFunc(slices.Clone(s.Provisioning), func(rec ProvisioningRecord) bool { return out.Services[rec.ServiceKey] == nil })
	hidden := func(rec *ProvisioningRecord) bool {
		return hiddenUse[provisioningKey{rec.ServiceKey, rec.Digest, rec.Kind, rec.Name}]
	}
	producers := map[string]bool{}
	for i := range out.Provisioning {
		if rec := &out.Provisioning[i]; hidden(rec) {
			producers[rec.Producer] = true
		}
	}
	alias := map[string]string{}
	for i, p := range slices.Sorted(maps.Keys(producers)) {
		alias[p] = fmt.Sprintf("hidden producer %d", i+1)
	}
	for i := range out.Provisioning {
		if rec := &out.Provisioning[i]; hidden(rec) {
			rec.Provider, rec.ExternalRef, rec.Producer, rec.ProducerKeyID, rec.Reason = "", "", alias[rec.Producer], "", ""
		}
	}
	out.Usage = slices.DeleteFunc(slices.Clone(s.Usage), func(rec UsageRecord) bool {
		return out.Services[rec.ServiceKey] == nil || hiddenUse[provisioningKey{rec.ServiceKey, rec.Digest, rec.Kind, rec.Name}]
	})
	// A restricted reader sees the spend of the services it may see only:
	// unattributed and idle spend may be a hidden namespace's.
	out.Spend = slices.DeleteFunc(slices.Clone(s.Spend), func(rec SpendRecord) bool { return out.Services[rec.ServiceKey] == nil })
	// A child's services are the child's, read with its credential, never
	// this view's: a restricted reader sees each child as hidden.
	out.Installations = nil
}

// hiddenUseKeys is every entry a visible consumer's report may name on a
// provider the viewer may not see: its hidden, declared dependency or
// configuration reference edges, keyed as a report names them.
func hiddenUseKeys(out *FleetSnapshot) map[provisioningKey]bool {
	keys := map[provisioningKey]bool{}
	for i := range out.Relationships {
		rel := &out.Relationships[i]
		if r := out.Revisions[rel.FromRevision]; r != nil && hiddenProviderEdge(rel, rel.FromService) {
			keys[provisioningKey{rel.FromService, r.Digest, provisioningKind(rel.Type), rel.To}] = true
		}
	}
	return keys
}

// dropHiddenDeclarationEdges removes from out every inferred edge read from
// the cluster of a declaration whose namespace the viewer may not read: its
// source names that namespace, so it goes with the cluster fields.
// out.Relationships is the view's own list.
func dropHiddenDeclarationEdges(out *FleetSnapshot) {
	out.Relationships = slices.DeleteFunc(out.Relationships, func(r Relationship) bool {
		rev := out.Revisions[r.FromRevision]
		return rev != nil && rev.declarationHidden && slices.ContainsFunc(r.InferredSources, func(s InferredSource) bool { return clusterFact(s.Where) })
	})
}

// restrictRevisions is the revisions of s's visible services. A golden path
// visible only as one keeps only the revisions that declare service.template.
// A declared revision whose source workload hidden says no to is a clone
// without its cluster facts; one whose cluster facts name a hidden service's
// dependency is a clone without those fields.
func restrictRevisions(s *FleetSnapshot, hiddenSvc, offeringOnly map[ServiceKey]bool, hidden func(cluster, namespace, kind string) bool) map[RevisionKey]*ContractRevision {
	out := make(map[RevisionKey]*ContractRevision, len(s.Revisions))
	for k, r := range s.Revisions {
		if !hiddenSvc[r.ServiceKey] && (!offeringOnly[r.ServiceKey] || !templateShaped(s, s.Services[r.ServiceKey]) || declaresTemplate(r)) {
			out[k] = r
			if declarationSourceHidden(s, r, hidden) {
				out[k] = hideDeclarationSource(r)
			} else if c := hideClusterDependencies(s, r, hiddenSvc); c != nil {
				out[k] = c
			}
			if gitopsRepositoryHidden(s, out[k], hidden) {
				out[k] = withoutDeclarationRepository(out[k])
			}
			if offeringOnly[r.ServiceKey] {
				out[k] = withoutOwnerRightMessage(out[k])
			}
			out[k] = withoutHiddenBreaks(out[k], hiddenSvc)
		}
	}
	return out
}

// withoutHiddenBreaks is r without the accepted breaks of hidden providers,
// counted in HiddenBreaks; r itself when it accepts none.
func withoutHiddenBreaks(r *ContractRevision, hiddenSvc map[ServiceKey]bool) *ContractRevision {
	if r.Provenance == nil || r.Provenance.Acceptances == nil || !slices.ContainsFunc(r.Provenance.Acceptances.Breaks, func(b RevisionAcceptance) bool { return hiddenSvc[b.Provider] }) {
		return r
	}
	c := *r
	c.Provenance = cloneProvenance(r.Provenance)
	a := c.Provenance.Acceptances
	n := len(a.Breaks)
	a.Breaks = slices.DeleteFunc(a.Breaks, func(b RevisionAcceptance) bool { return hiddenSvc[b.Provider] })
	a.HiddenBreaks += n - len(a.Breaks)
	return &c
}

// gitopsRepositoryHidden reports whether rev's declaration records a
// repository or folder its GitOps rung read from objects the viewer may not
// list, so the record never tells what the live view hides. With the live
// workload it came from in s, every GitOps object read for it must be
// listable. Without one, every GitOps kind must be listable where the
// declare run reads them: the workload's namespace, argocd and flux-system.
// An inferredFrom that does not parse hides it: unknown is never positive.
func gitopsRepositoryHidden(s *FleetSnapshot, rev *ContractRevision, hidden func(cluster, namespace, kind string) bool) bool {
	if rev.Record == nil || rev.Record.Declaration == nil || !gitopsAnswer(rev.Record.Declaration.Repository) {
		return false
	}
	_, ns, kind, name, ok := ParseK8sCaller(rev.Record.Declaration.InferredFrom)
	if !ok {
		return true
	}
	sc, _ := declarationScope(s, rev)
	listed := func(c, n, k string) bool { return n != "" && !hidden(c, n, k) }
	sc.Namespace, sc.Kind = ns, kind
	if w := liveWorkload(s, sc, name); w != nil {
		return restrictRepositories(w, listed) != w
	}
	for _, n := range []string{ns, "argocd", "flux-system"} {
		for _, k := range []string{"Application", "GitRepository", "Kustomization", "HelmRelease"} {
			if !listed(sc.Cluster, n, k) {
				return true
			}
		}
	}
	return false
}

// gitopsAnswer reports whether r's repository or folder came from the GitOps rung.
func gitopsAnswer(r *contract.InferredSourceRepository) bool {
	return r != nil && (r.Rung == contract.RepositoryRungGitOps || r.FolderRung == contract.RepositoryRungGitOps)
}

// liveWorkload is the inferred service's or replacement's workload of s at
// sc named name, nil when s read none.
func liveWorkload(s *FleetSnapshot, sc WorkloadScope, name string) *InferredWorkload {
	is := func(w *InferredWorkload) bool {
		return w != nil && w.Cluster == sc.Cluster && w.Namespace == sc.Namespace && w.Kind == sc.Kind && w.Name == name
	}
	for _, svc := range s.Services {
		if is(svc.Workload) {
			return svc.Workload
		}
	}
	if i := slices.IndexFunc(s.Replacements, func(r Replacement) bool { return is(r.Workload) }); i >= 0 {
		return s.Replacements[i].Workload
	}
	return nil
}

// withoutDeclarationRepository is a clone of rev with no declaration
// repository; the snapshot's revision and record are never changed.
func withoutDeclarationRepository(rev *ContractRevision) *ContractRevision {
	c, rec := *rev, *rev.Record
	d := *rec.Declaration
	d.Repository = nil
	rec.Declaration, c.Record = &d, &rec
	return &c
}

// withoutOwnerRightMessage is r with a refused owner verdict's sentence
// replaced by one that names nobody: it was judged against the owner of
// every revision, and the view may have dropped the one that names it. The
// code stays, so the owner is still ignored.
func withoutOwnerRightMessage(r *ContractRevision) *ContractRevision {
	if r.Provenance == nil || r.Provenance.OwnerRight == nil || r.Provenance.OwnerRight.Allowed {
		return r
	}
	c := *r
	c.Provenance = cloneProvenance(r.Provenance)
	c.Provenance.OwnerRight.Message = "the owner rule did not accept the owner this version sets"
	return &c
}

// targetsHidden is offeringOnly plus every visible service of out that lost a
// target to the view. out.Services must already be restricted.
func targetsHidden(out *FleetSnapshot, services map[ServiceKey]*ServiceRecord, offeringOnly map[ServiceKey]bool) map[ServiceKey]bool {
	for k, svc := range out.Services {
		if !svc.Inferred() && len(svc.Targets) != len(services[k].Targets) {
			offeringOnly[k] = true
		}
	}
	return offeringOnly
}

// hiddenByEnvironment counts, per environment, the targets of s the view out
// dropped and the services that run there with no target out shows there.
func hiddenByEnvironment(out, s *FleetSnapshot) (targets, services map[string]int) {
	targets, services = map[string]int{}, map[string]int{}
	shown := map[string]map[ServiceKey]bool{}
	for _, t := range out.Targets {
		if shown[t.Environment] == nil {
			shown[t.Environment] = map[ServiceKey]bool{}
		}
		shown[t.Environment][t.ServiceKey] = true
	}
	counted := map[string]map[ServiceKey]bool{}
	for k, t := range s.Targets {
		if t.Environment == "" || out.Targets[k] != nil {
			continue
		}
		targets[t.Environment]++
		if counted[t.Environment] == nil {
			counted[t.Environment] = map[ServiceKey]bool{}
		}
		if !shown[t.Environment][t.ServiceKey] && !counted[t.Environment][t.ServiceKey] {
			counted[t.Environment][t.ServiceKey] = true
			services[t.Environment]++
		}
	}
	return targets, services
}

// keepsEveryName reports whether a caller restricted or not may see every
// name with no namespace, every provisioning and usage report of s and every
// workload its replacements replaced (hidden says which workloads they may
// not see).
func keepsEveryName(s *FleetSnapshot, restricted bool, hidden func(cluster, namespace, kind string) bool) bool {
	return (!restricted || !hasBareNames(s)) && provisioningVisible(s) && !replacementHidden(s, hidden) && !repositoryHidden(s, hidden) &&
		!slices.ContainsFunc(slices.Collect(maps.Values(s.Revisions)), func(r *ContractRevision) bool {
			return declarationSourceHidden(s, r, hidden) || gitopsRepositoryHidden(s, r, hidden)
		})
}

// repositoryHidden reports whether some inferred service or replacement of s holds a
// repository, or a repository reason, read from an object hidden says no to,
// or from one with no namespace to check.
func repositoryHidden(s *FleetSnapshot, hidden func(cluster, namespace, kind string) bool) bool {
	listed := func(c, ns, kind string) bool { return ns != "" && !hidden(c, ns, kind) }
	for _, svc := range s.Services {
		if svc.Inferred() && restrictRepositories(svc.Workload, listed) != svc.Workload {
			return true
		}
	}
	return slices.ContainsFunc(s.Replacements, func(r Replacement) bool { return restrictRepositories(r.Workload, listed) != r.Workload })
}

// provisioningVisible reports whether every provisioning and usage report of
// s is about a service s holds.
func provisioningVisible(s *FleetSnapshot) bool {
	return !slices.ContainsFunc(s.Provisioning, func(rec ProvisioningRecord) bool { return s.Services[rec.ServiceKey] == nil }) &&
		!slices.ContainsFunc(s.Usage, func(rec UsageRecord) bool { return s.Services[rec.ServiceKey] == nil })
}

// restrictCallers is s's uncontracted callers without those of a hidden
// service, those in a hidden namespace and those a hidden service shares a name
// with: such a caller may be that service's call, and its ambiguity counts it.
// With hideBare, every caller with no namespace goes. A k8s: caller that does
// not parse names a namespace no permission check can read, so it always goes.
// A caller that is a hidden inferred service goes too. Each caller removed
// from a visible service is counted into its dependents, and a hidden callee
// into the dependencies of the visible inferred service that called it.
func restrictCallers(s *FleetSnapshot, hiddenSvc map[ServiceKey]bool, hiddenNS map[ClusterNamespace]bool, hideBare bool, hiddenDeps, dependents map[ServiceKey]map[ServiceKey]bool) []UncontractedCaller {
	hiddenNames := map[string]bool{}
	for k := range hiddenSvc {
		hiddenNames[s.Services[k].Name] = true
	}
	return slices.DeleteFunc(slices.Clone(s.UncontractedCallers), func(c UncontractedCaller) bool {
		if hiddenSvc[c.ToService] {
			if c.Entity != "" && !hiddenSvc[c.Entity] {
				if hiddenDeps[c.Entity] == nil {
					hiddenDeps[c.Entity] = map[ServiceKey]bool{}
				}
				hiddenDeps[c.Entity][c.ToService] = true
			}
			return true
		}
		cn, k8s := callerNamespace(c)
		malformed := !k8s && strings.HasPrefix(c.Caller, "k8s:")
		if !hiddenSvc[c.Entity] && ((k8s && !hiddenNS[cn]) || (!k8s && !malformed && !hideBare && !hiddenNames[c.Caller])) {
			return false
		}
		if dependents[c.ToService] == nil {
			dependents[c.ToService] = map[ServiceKey]bool{}
		}
		dependents[c.ToService][hiddenCallerKey(c)] = true
		return true
	})
}

// hiddenCallerKey is the key a hidden uncontracted caller counts by: its
// inferred service, so its inferred edge to the same service counts it once.
func hiddenCallerKey(c UncontractedCaller) ServiceKey {
	if c.Entity != "" {
		return c.Entity
	}
	// ponytail: a pseudo key only counted, never emitted, for a caller with
	// no entity, so it and a service of the same name count twice.
	return ServiceKey("caller:" + c.Caller)
}

// restrictInferredEdges is rels without the edges a hidden service ends. A
// hidden caller counts in the visible callee's dependents and a hidden callee
// in the visible caller's dependencies, both by the hidden end's key, so a
// workload also counted as an uncontracted caller counts once. An external
// end is never hidden; an edge from a hidden caller to one goes uncounted,
// as its record drops the caller. An edge only service facts back goes
// uncounted too: an inferred value never moves a hidden count.
func restrictInferredEdges(rels []Relationship, hiddenSvc map[ServiceKey]bool, deps, dependents map[ServiceKey]map[ServiceKey]bool) []Relationship {
	count := func(m map[ServiceKey]map[ServiceKey]bool, at, other ServiceKey) {
		if m[at] == nil {
			m[at] = map[ServiceKey]bool{}
		}
		m[at][other] = true
	}
	return slices.DeleteFunc(slices.Clone(rels), func(rel Relationship) bool {
		from, to := hiddenSvc[rel.FromService], hiddenSvc[rel.ToService]
		switch {
		case from && to, serviceFactOnly(rel):
		case from && rel.ToService != "":
			count(dependents, rel.ToService, rel.FromService)
		case to:
			count(deps, rel.FromService, rel.ToService)
		}
		return from || to
	})
}

// bareCaller reports whether c carries no namespace to check permissions
// against: any caller outside Kubernetes, whatever source observed it, and a
// k8s: caller that does not parse.
func bareCaller(c UncontractedCaller) bool {
	_, ok := callerNamespace(c)
	return !ok
}

// hasBareNames reports whether s holds a name with no namespace: a bare
// caller or a limitation a restricted view counts. A cluster-scoped provider
// object is left to providersNarrowed: it hides from a row, never from an
// answer.
func hasBareNames(s *FleetSnapshot) bool {
	return slices.ContainsFunc(s.UncontractedCallers, bareCaller) ||
		slices.ContainsFunc(s.Limitations, func(l Limitation) bool { return countedLimitations[l.Code] != nil })
}

// countedLimitations are the limitations a restricted view replaces with one
// per source, by the message each builds from the source and its count. Each
// names something no permission check can read: an observed name with no
// namespace, or an index entry or inferred contract a hidden service may be
// the one to name.
var countedLimitations = map[string]func(src string, n int) string{
	LimitationObservedIdentityUnresolved: func(src string, n int) string {
		return words.Count(n, "name", "names") + " observed by " + src + " are not shown: they carry no namespace to check permissions against"
	},
	LimitationInferredContractUnread: func(src string, _ int) string {
		return "source " + src + " left inferred contracts unread; a restricted view does not name them, since a service you may not see can be the one to name them"
	},
	LimitationIndexEntryInvalid: func(src string, _ int) string {
		return "source " + src + " did not use some index entries; a restricted view does not name them, since they can be services you may not see"
	},
	LimitationRegistryListingEntryUnreadable: func(src string, _ int) string {
		return "source " + src + " left some listed bundles unread; a restricted view does not count them, since they can be services you may not see"
	},
}

// limitationCounts drops the countedLimitations from limitations and returns
// them rebuilt, one per code and source.
func limitationCounts(limitations []Limitation) ([]Limitation, []Limitation) {
	counts := map[[2]string]int{}
	limitations = slices.DeleteFunc(limitations, func(l Limitation) bool {
		if countedLimitations[l.Code] != nil {
			counts[[2]string{l.Code, l.Source}]++
			return true
		}
		return false
	})
	var out []Limitation
	for _, k := range slices.SortedFunc(maps.Keys(counts), func(a, b [2]string) int { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) }) {
		out = append(out, Limitation{Code: k[0], Source: k[1], Message: countedLimitations[k[0]](k[1], counts[k])})
	}
	return limitations, out
}

// rebuiltLimitation reports whether restrictLimitations rebuilds l from what
// a restricted view still holds rather than keeping it.
func rebuiltLimitation(l Limitation) bool {
	switch l.Code {
	// A conflict lists values hidden targets may have reported.
	case LimitationDomainConflict, LimitationOfferingConflict, LimitationOwnerConflict,
		// A fleet-wide count of reports, counts of clusterless targets and
		// per-source counts of inferred records.
		LimitationProvisioningTruncated, LimitationUsageTruncated, LimitationClusterUnknown, LimitationClusterConflict, LimitationDeclarationUnverified, LimitationServiceGroupAmbiguous,
		LimitationOwnerDeclarationRefused, LimitationOwnerDeclarationUnverified,
		// The clusters one reader may not see: WithClusterAccess adds them again.
		LimitationClusterHidden,
		// A mismatch names an external identity and a pacto-inferred ref the
		// view may hide; it becomes a count per source.
		LimitationInferredIdentityMismatch,
		// Sets of services a service fact matched, some maybe hidden.
		LimitationServiceFactAmbiguous,
		// A count of contracts that won over contributions, some maybe hidden.
		LimitationContributionSuperseded:
		return true
	case LimitationSourceRecordInvalid:
		// Per-source counts of records that may be hidden.
		return strings.Contains(l.Message, clusterInvalidPhrase) || strings.Contains(l.Message, droppedFieldsPhrase)
	}
	return false
}

// unavailableSources are the ids of out's unavailable sources.
func unavailableSources(out *FleetSnapshot) map[string]bool {
	ids := map[string]bool{}
	for _, st := range out.Sources {
		if st.Status == SourceUnavailable {
			ids[st.ID] = true
		}
	}
	return ids
}

// sourceLevelCluster reports whether l is a CLUSTER_UNKNOWN or
// CLUSTER_CONFLICT about a whole source that read nothing (a refused
// kubeconfig context): it counts no target, so nothing rebuilds it, and it
// names only context names, which are server configuration, so the hidden
// namespace scrub never applies to it.
func sourceLevelCluster(l Limitation, unavailable map[string]bool) bool {
	return (l.Code == LimitationClusterUnknown || l.Code == LimitationClusterConflict) && unavailable[l.Source]
}

// registryListingGap reports whether l is a registry listing limitation whose
// whole message Pacto writes from server configuration (the host, the prefix
// and its index repository): a hidden name it contains is the prefix's
// coincidence, so the hidden-name scrub never applies to it. An unavailable
// listing quotes the registry's error, so it stays scrubbed.
func registryListingGap(l Limitation) bool {
	switch l.Code {
	case LimitationRegistryListingIndexOnly, LimitationRegistryListingNone, LimitationRegistryListingTruncated, LimitationRegistryListingEntryUnreadable:
		return true
	}
	return false
}

// restrictLimitations keeps the limitations that name nothing hidden and
// rebuilds the domain, offering and owner conflicts from what out still holds.
// With hideBare, each source's countedLimitations of one code become one.
func restrictLimitations(out *FleetSnapshot, limitations []Limitation, hiddenNames []string, hideBare bool) {
	limitations = slices.Clone(limitations)
	var counted []Limitation
	if hideBare {
		limitations, counted = limitationCounts(limitations)
	}
	// ponytail: a limitation's subject is only in its prose, so any that mentions
	// a hidden name goes, even where the match is a coincidence. It costs
	// limitations x hidden names substring checks, once per snapshot and set of
	// visible namespaces. Structured subjects on Limitation would make it exact
	// and linear.
	unavailable := unavailableSources(out)
	mismatches := inferredMismatchCounts(limitations)
	out.Limitations = slices.DeleteFunc(limitations, func(l Limitation) bool {
		// CLUSTERS_UNREAD counts clusters and names none.
		if sourceLevelCluster(l, unavailable) || registryListingGap(l) || l.Code == LimitationClustersUnread {
			return false
		}
		return rebuiltLimitation(l) || slices.Contains(out.hiddenLinkNotes, l) || slices.ContainsFunc(hiddenNames, func(n string) bool { return n != "" && strings.Contains(l.Message, n) })
	})
	for _, svc := range out.Services {
		_, _, dc := businessDomainOf(out, svc)
		_, _, oc := offeringOf(out, svc)
		out.Limitations = append(append(append(out.Limitations, domainConflict(svc.Name, dc)...), offeringConflict(svc.Name, oc)...), ownerConflict(out, svc)...)
		out.Limitations = append(out.Limitations, ownerBlockedLimitations(out, svc)...)
	}
	out.Limitations = append(out.Limitations, droppedReports(out, out.provisioningDropped, LimitationProvisioningTruncated, "provisioning", MaxProvisioningRecords)...)
	out.Limitations = append(out.Limitations, droppedReports(out, out.usageDropped, LimitationUsageTruncated, "usage", MaxUsageRecords)...)
	out.Limitations = append(out.Limitations, clusterUnknownOf(out)...)
	out.Limitations = append(out.Limitations, clusterRecordProblemsOf(out)...)
	out.Limitations = append(out.Limitations, inferredSnapshotLimitations(out)...)
	out.Limitations = append(out.Limitations, serviceFactAmbiguity(out)...)
	out.Limitations = append(out.Limitations, mismatches...)
	out.Limitations = append(out.Limitations, counted...)
	out.Limitations = append(out.Limitations, supersededLimitations(out.supersededBy, func(k ServiceKey) bool { return out.Services[k] != nil })...)
}

// clusterHiddenReasons is the CLUSTER_HIDDEN message of each access mark.
var clusterHiddenReasons = map[string]string{
	ClusterNoAccess:      "you may read no namespace there",
	ClusterReviewFailed:  "the review failed or took longer than 5s, so its services are hidden",
	ClusterNotReviewable: "Pacto cannot review you there, so its services are hidden",
}

// joinedHidden is the CLUSTER_HIDDEN message of a member read only through
// the registry: no live channel reviews a person there yet.
const joinedHidden = " joined through the registry and has no live channel yet, so its services are hidden from signed-in readers"

// PartialViewNote is what a refusal of a missing block adds in a view that
// hides clusters: that the view is partial and why (each CLUSTER_HIDDEN
// message its meta already carries), so a block of a service there may be
// hidden rather than missing; "" in a view that hides none. It is added
// whether or not such a block exists, so it reveals none.
func (q *Query) PartialViewNote() string {
	var why []string
	for _, l := range q.base.Limitations {
		if l.Code == LimitationClusterHidden {
			why = append(why, l.Message)
		}
	}
	if len(why) == 0 {
		return ""
	}
	return "; your view is partial (" + strings.Join(why, "; ") + "), so a block of a service there may be hidden from you rather than missing"
}

// clusterLabel names a cluster in a limitation; "" is the one cluster whose
// id was never read.
func clusterLabel(name string) string {
	if name == "" {
		return "the Kubernetes cluster"
	}
	return "cluster " + name
}

// WithClusterAccess marks the reviewed clusters a restricted view q shows
// nothing of: access maps a cluster id to ClusterNoAccess, ClusterReviewFailed
// or ClusterNotReviewable. Each marked cluster a Kubernetes source of full read,
// or a member joined through the registry, is listed again with its mark (a cluster only another source reported stays
// shown only while a visible target carries it), gets one CLUSTER_HIDDEN
// limitation and makes the view partial; a member that joined through the
// registry and that Pacto cannot review is named so. Cluster names are the server's
// configuration, so a reader learns which clusters exist, never what is
// inside. An empty access returns q.
func (q *Query) WithClusterAccess(full *Query, access map[string]string) *Query {
	if len(access) == 0 {
		return q
	}
	out := *q.base
	shown := map[string]bool{}
	for _, c := range out.Clusters {
		shown[c.ID] = true
	}
	kind, member := map[string]string{}, map[string]bool{}
	for _, st := range full.base.Sources {
		// A member snapshot verifies under the key its approval names.
		kind[st.ID], member[st.ID] = st.Kind, st.Kind == SourceKindTargetSnapshot && strings.HasPrefix(st.Signer, "member:")
	}
	kube := func(s string) bool { return kind[s] == SourceKindKubernetes }
	names, joined := map[string]string{}, map[string]bool{}
	out.Clusters = nil
	for _, c := range full.base.Clusters {
		names[c.ID] = cmp.Or(c.Name, c.ID)
		joined[c.ID] = !slices.ContainsFunc(c.Sources, kube) && slices.ContainsFunc(c.Sources, func(s string) bool { return member[s] })
		if shown[c.ID] || access[c.ID] != "" && (joined[c.ID] || slices.ContainsFunc(c.Sources, kube)) {
			c.Access = access[c.ID]
			out.Clusters = append(out.Clusters, c)
		}
	}
	out.Limitations = slices.Clone(out.Limitations)
	for _, id := range slices.Sorted(maps.Keys(access)) {
		msg := clusterLabel(cmp.Or(names[id], id)) + ": " + clusterHiddenReasons[access[id]]
		if joined[id] && access[id] == ClusterNotReviewable {
			msg = clusterLabel(cmp.Or(names[id], id)) + joinedHidden
		}
		out.Limitations = append(out.Limitations, Limitation{Code: LimitationClusterHidden, Source: id, Message: msg})
	}
	sortSnapshotLimitations(&out)
	out.Completeness = CompletenessPartial
	out.SnapshotID = computeSnapshotID(&out)
	return q.carried(&out)
}

// carried is the query of out, a restricted view of q's snapshot, whose
// managed resources keep the contract state q gives them (carryContracts):
// a provisioning record the view hides never turns a resource outside.
func (q *Query) carried(out *FleetSnapshot) *Query {
	rq := NewQuery(out)
	rq.contracts = sync.OnceValue(func() map[ExternalKey][]ManagedResource { return carryContracts(rq.resourceContracts(), q.contracts()) })
	return rq
}

// inferredMismatchCounts is one INFERRED_IDENTITY_MISMATCH per source that
// raised any, counting them and naming neither identity nor ref: a
// restricted view cannot tell which of them it may see.
func inferredMismatchCounts(limitations []Limitation) []Limitation {
	counts := map[string]int{}
	for _, l := range limitations {
		if l.Code == LimitationInferredIdentityMismatch {
			counts[l.Source]++
		}
	}
	var out []Limitation
	for _, src := range slices.Sorted(maps.Keys(counts)) {
		out = append(out, Limitation{Code: LimitationInferredIdentityMismatch, Source: src,
			Message: words.Count(counts[src], "contract", "contracts") + " from source " + src + " read under " + contract.InferredRepository + " " + words.Plural(counts[src], "describes an external other than its repository's; it is", "describe an external other than their repository's; they are") + " attached to no external system and not named in a restricted view"})
	}
	return out
}

// restrictClusters is the clusters some target of targets carries, and those
// the caller may read in (a pair in readable or the cluster scope): a cluster
// that holds no Pacto yet still names the Installation row a reader of it may
// see.
func restrictClusters(clusters []ClusterRecord, targets map[TargetKey]*TargetRecord, readable map[string]bool, visible func(cluster, namespace string) bool) []ClusterRecord {
	carried := map[string]bool{}
	for _, t := range targets {
		carried[t.Cluster] = true
	}
	return slices.DeleteFunc(slices.Clone(clusters), func(c ClusterRecord) bool {
		return !carried[c.ID] && !readable[c.ID] && !visible(c.ID, "")
	})
}

// clusterUnknownOf rebuilds CLUSTER_UNKNOWN from the targets out holds, by
// the rule Build applies: with several clusters one per source that delivered
// a clusterless target; with one, one per source whose clusterless targets
// merged into clustered ones, or a single informational count when none did.
func clusterUnknownOf(out *FleetSnapshot) []Limitation {
	counts, merged, clusterName, total := map[string]int{}, map[string][]string{}, "", 0
	for k, t := range out.Targets {
		for _, src := range t.clusterUnknownFrom {
			counts[src]++
			total++
			if t.Cluster != "" {
				merged[src], clusterName = append(merged[src], string(k)), t.ClusterName
			}
		}
	}
	var lims []Limitation
	switch {
	case out.clusterKeyed:
		for _, src := range slices.Sorted(maps.Keys(counts)) {
			lims = append(lims, clusterUnknownMulti(src, counts[src]))
		}
	case len(merged) > 0:
		for _, src := range slices.Sorted(maps.Keys(merged)) {
			lims = append(lims, clusterUnknownMerged(src, clusterName, slices.Sorted(slices.Values(merged[src]))))
		}
	case total > 0:
		lims = append(lims, clusterUnknownInfo(total))
	}
	return lims
}

// clusterRecordProblemsOf rebuilds CLUSTER_CONFLICT and the invalid cluster
// id SOURCE_RECORD_INVALID from the targets out holds, one per source that
// reported a visible affected target.
func clusterRecordProblemsOf(out *FleetSnapshot) []Limitation {
	conflicts, invalid := map[string]int{}, map[string]int{}
	for _, t := range out.Targets {
		for _, src := range t.clusterConflictFrom {
			conflicts[src]++
		}
		for _, src := range t.clusterInvalidFrom {
			invalid[src]++
		}
	}
	var lims []Limitation
	for _, src := range slices.Sorted(maps.Keys(conflicts)) {
		lims = append(lims, clusterConflict(src, conflicts[src]))
	}
	for _, src := range slices.Sorted(maps.Keys(invalid)) {
		lims = append(lims, clusterInvalid(src, strconv.Itoa(invalid[src])+" on targets you can see"))
	}
	return lims
}

// droppedReports is the truncation limitation (code) of a restricted view:
// how many reports of the kind what about its visible consumers the fleet-wide
// bound dropped, none when it dropped none of theirs.
func droppedReports(out *FleetSnapshot, dropped map[ServiceKey]int, code, what string, limit int) []Limitation {
	n := 0
	for k := range out.Services {
		n += dropped[k]
	}
	if n == 0 {
		return nil
	}
	return []Limitation{{Code: code, Message: fmt.Sprintf(
		"%d %s reports about the services you can see were dropped: the fleet holds more than the limit of %d", n, what, limit)}}
}

// hiddenKindlessNames are the kind-free names ("k8s:ns//name") of every
// workload the viewer may not see: a hidden inferred service's and a
// replaced one's. A limitation naming one (an ambiguous kindless name)
// would tell the viewer a workload of a kind they may not list exists.
func hiddenKindlessNames(s *FleetSnapshot, hiddenSvc map[ServiceKey]bool, hidden func(cluster, namespace, kind string) bool) []string {
	var out []string
	add := func(cluster, ns, name string) {
		out = append(out, K8sCaller(cluster, ns, "", name), K8sCaller("", ns, "", name))
	}
	for k, svc := range s.Services {
		if w := svc.Workload; w != nil && svc.Inferred() && hiddenSvc[k] {
			add(w.Cluster, w.Namespace, w.Name)
		}
	}
	for _, r := range s.replacedNames {
		if w := r.workload; hiddenSvc[r.to] || hidden(w.cluster, w.namespace, w.kind) {
			add(w.cluster, w.namespace, w.name)
		}
	}
	return out
}

// workloadHidden reports whether the viewer may not see the workloads of a
// kind in a namespace of a cluster: an inferred service's or a replaced
// one's. It is the one place workload visibility is decided.
func workloadHidden(hiddenNS map[ClusterNamespace]bool, workloadVisible func(cluster, namespace, kind string) bool) func(cluster, namespace, kind string) bool {
	return func(cluster, namespace, kind string) bool {
		return hiddenNS[ClusterNamespace{cluster, namespace}] || workloadVisible == nil || !workloadVisible(cluster, namespace, kind)
	}
}

// kubeTarget reports whether t is a Kubernetes target with a namespace, the
// only kind a caller's permissions decide.
func kubeTarget(t *TargetRecord) bool { return t.Kind == SourceKindKubernetes && t.Scope != "" }

// hiddenServices is the services whose Kubernetes targets all run in a hidden
// namespace, and with hideUnscoped the services with no Kubernetes target. Of
// those, a service tied (a Stage in a namespace the caller reads delivers it)
// stays visible, a golden path (shown only as one: no target, owner right or
// ordinary revision) stays visible, and a service that declares its offering
// stays visible when the snapshot knows it has no Kubernetes placement; they
// are returned in offeringOnly. An inferred service has no target: its
// namespace and workloadVisible (nil hides it) decide it alone.
func hiddenServices(s *FleetSnapshot, hiddenNS map[ClusterNamespace]bool, hiddenTargets map[TargetKey]bool, hideUnscoped bool, workloadVisible func(cluster, namespace, kind string) bool, tied map[ServiceKey]bool) (hiddenSvc, offeringOnly map[ServiceKey]bool) {
	hiddenSvc, offeringOnly = map[ServiceKey]bool{}, map[ServiceKey]bool{}
	placed := kubePlacementKnown(s)
	for k, svc := range s.Services {
		if svc.inferredWorkload() {
			if workloadHidden(hiddenNS, workloadVisible)(svc.Workload.Cluster, svc.Workload.Namespace, svc.Workload.Kind) {
				hiddenSvc[k] = true
			}
			continue
		}
		hidden, shown, scoped := kubeScope(s, svc, hiddenNS, hiddenTargets)
		switch {
		case hidden && !shown:
			hiddenSvc[k] = true
		case !scoped && tied[k]:
		case !scoped && hideUnscoped && (templateShaped(s, svc) || svc.OfferingProvenance == ProvenanceDeclared && placed):
			offeringOnly[k] = true
		case !scoped && hideUnscoped:
			hiddenSvc[k] = true
		}
	}
	return hiddenSvc, offeringOnly
}

// sourcedStageTie is a StageTie and the source that read it.
type sourcedStageTie struct {
	source string
	StageTie
}

// stageTied is the services a Stage in a namespace hiddenNS does not hold
// delivers. A Stage names its service by name and, optionally, domain; it ties
// only when exactly one service of s matches, so a name two domains share
// widens nothing.
func stageTied(s *FleetSnapshot, clusters map[string]string, hiddenNS map[ClusterNamespace]bool) map[ServiceKey]bool {
	tied := map[ServiceKey]bool{}
	for _, t := range s.stageTies {
		if hiddenNS[ClusterNamespace{clusters[t.source], t.Namespace}] {
			continue
		}
		var match []ServiceKey
		for k := range s.Services {
			if d, n := ParseServiceKey(k); n == t.Service && (t.Domain == "" || d == "" || d == t.Domain) {
				match = append(match, k)
			}
		}
		if len(match) == 1 {
			tied[match[0]] = true
		}
	}
	return tied
}

// kubeScope reports whether some Kubernetes target of svc runs in a hidden
// namespace (or is one of hiddenTargets), whether some runs in a visible one,
// and whether it has any.
func kubeScope(s *FleetSnapshot, svc *ServiceRecord, hiddenNS map[ClusterNamespace]bool, hiddenTargets map[TargetKey]bool) (hidden, shown, scoped bool) {
	for _, tk := range svc.Targets {
		if t := s.Targets[tk]; kubeTarget(t) {
			h := hiddenNS[ClusterNamespace{t.Cluster, t.Scope}] || hiddenTargets[tk]
			scoped = true
			hidden = hidden || h
			shown = shown || !h
		}
	}
	return hidden, shown, scoped
}

// kubePlacementKnown reports whether a service with no Kubernetes target in s
// truly has none: every Kubernetes source is available, or there is none. An
// unavailable or partial source contributes no records, so the absence of a
// target proves nothing.
func kubePlacementKnown(s *FleetSnapshot) bool {
	return !slices.ContainsFunc(s.Sources, func(src SourceState) bool {
		return src.Kind == SourceKindKubernetes && src.Status != SourceAvailable
	})
}

// targetPlacementKnown reports whether a service with no target in s truly
// runs nowhere: no source that reports operational targets (Kubernetes, the
// Evidence Server, a target state file or a target snapshot) is unavailable or
// partial.
func targetPlacementKnown(s *FleetSnapshot) bool {
	id, _ := firstIncompleteTargetSource(s)
	return id == ""
}

// hasTargetSource reports whether any source in s reports operational targets:
// one of a target kind, or any that contributed a target. With none, Pacto
// looked at no runtime and a missing target proves nothing.
func hasTargetSource(s *FleetSnapshot) bool {
	return len(s.Targets) > 0 || slices.ContainsFunc(s.Sources, func(src SourceState) bool { return slices.Contains(targetSourceKinds, src.Kind) })
}

// targetSourceKinds are the source kinds that report operational targets.
var targetSourceKinds = []string{SourceKindKubernetes, SourceKindEvidenceHTTP, SourceKindTargetState, SourceKindTargetSnapshot, SourceKindLinked}

// firstIncompleteTargetSource is the first source reporting operational
// targets that is not available, and its status; "" when there is none.
func firstIncompleteTargetSource(s *FleetSnapshot) (id, status string) {
	for _, src := range s.Sources {
		if src.Status != SourceAvailable && slices.Contains(targetSourceKinds, src.Kind) {
			return src.ID, string(src.Status)
		}
	}
	return "", ""
}

// hiddenProviders counts, per offering that keeps a visible provider in out,
// its providers among hiddenSvc. An offering only hidden services provide is
// never revealed.
func hiddenProviders(out *FleetSnapshot, services map[ServiceKey]*ServiceRecord, hiddenSvc map[ServiceKey]bool) map[string]int {
	visible := map[string]bool{}
	for _, svc := range out.Services {
		visible[svc.Offering] = true
	}
	counts := map[string]int{}
	for k := range hiddenSvc {
		if o := services[k].Offering; o != "" && visible[o] {
			counts[o]++
		}
	}
	return counts
}

// hiddenProviderMatch is, per offering counted in hidden, what its hidden
// providers in s may be named by.
func hiddenProviderMatch(s *FleetSnapshot, hidden map[string]int, hiddenSvc map[ServiceKey]bool) map[string]providerMatch {
	keys := map[string][]ServiceKey{}
	for k := range hiddenSvc {
		if o := s.Services[k].Offering; hidden[o] > 0 {
			keys[o] = append(keys[o], k)
		}
	}
	if len(keys) == 0 {
		return map[string]providerMatch{}
	}
	out, revs := make(map[string]providerMatch, len(keys)), revisionsByService(s)
	for o, ks := range keys {
		out[o] = providerMatchOf(revs, ks)
	}
	return out
}

// restrictRelationships sets out.Relationships to rels without the hidden
// services, and returns, per visible service, the hidden services it depends
// on, that depend on it and that consume it (see [ConsumesEdge]; observed
// callers depend on a service without consuming it). An edge to a visible
// service that resolved to a dropped revision loses that resolution. It also
// returns the hidden services that reference each one through a policy
// reference.
func restrictRelationships(out *FleetSnapshot, rels []Relationship, hiddenSvc map[ServiceKey]bool, dropped map[RevisionKey]bool) (deps, dependents, consumers, referrers map[ServiceKey]map[ServiceKey]bool) {
	deps, dependents, consumers = map[ServiceKey]map[ServiceKey]bool{}, map[ServiceKey]map[ServiceKey]bool{}, map[ServiceKey]map[ServiceKey]bool{}
	referrers = map[ServiceKey]map[ServiceKey]bool{}
	count := func(m map[ServiceKey]map[ServiceKey]bool, at, other ServiceKey) {
		if m[at] == nil {
			m[at] = map[ServiceKey]bool{}
		}
		m[at][other] = true
	}
	out.Relationships = make([]Relationship, 0, len(rels))
	out.hiddenUnresolvedRefs = slices.Clip(out.hiddenUnresolvedRefs) // never appends into the source snapshot's list
	for _, rel := range rels {
		from, to := hiddenSvc[rel.FromService], hiddenSvc[rel.ToService]
		switch {
		case from && to:
			continue
		case from:
			// Observed callers count too: they are dependents the viewer cannot see.
			if rel.ToService != "" && (rel.Type == RelationshipDependency || ConsumesEdge(rel)) {
				count(dependents, rel.ToService, rel.FromService)
			}
			if ConsumesEdge(rel) {
				count(consumers, rel.ToService, rel.FromService)
			}
			countPolicyReferrer(referrers, rel)
			out.hiddenUnresolvedRefs = appendHiddenUnresolved(out.hiddenUnresolvedRefs, rel)
			continue
		case to:
			if rel.Provenance == ProvenanceObserved {
				continue // runtime evidence about the hidden service, not the caller's declaration
			}
			if ConsumesEdge(rel) {
				count(deps, rel.FromService, rel.ToService)
			}
			hideProvider(&rel)
		case dropped[rel.ResolvedRevision]:
			rel.ResolvedRevision, rel.LockedDigest = "", ""
		}
		out.Relationships = append(out.Relationships, rel)
	}
	return deps, dependents, consumers, referrers
}

// countPolicyReferrer records rel, an edge from a hidden service, in
// referrers when it is a resolved policy reference.
func countPolicyReferrer(referrers map[ServiceKey]map[ServiceKey]bool, rel Relationship) {
	if rel.Type != RelationshipPolicyRef || rel.ToService == "" {
		return
	}
	if referrers[rel.ToService] == nil {
		referrers[rel.ToService] = map[ServiceKey]bool{}
	}
	referrers[rel.ToService][rel.FromService] = true
}

// hideProvider blanks what rel, an edge to a hidden service, says about it.
func hideProvider(rel *Relationship) {
	rel.hiddenTo = rel.ToService // keeps tallyServiceEdges collapsing it like a visible provider
	rel.ToService, rel.ResolvedRevision, rel.Hidden, rel.Reason, rel.RangeStatus, rel.RangeReason = "", "", true, hiddenMessage, "", ""
	// What the hidden provider offers and deprecates is its own contract.
	rel.Unmet, rel.DeprecatedInterfaces, rel.ProviderLifecycle = nil, nil, nil
	if rel.GuaranteeStatus != "" {
		rel.GuaranteeStatus, rel.GuaranteeReason = GuaranteeUnknown, hiddenMessage
	}
}

// restrictRevalidation validates again, against out, each visible revision
// whose configuration references resolve to a hidden service, directly or
// through a provider's own configuration ref, so no finding carries what the
// hidden provider declares: the reference becomes unverified. A revision is
// copied, never changed in place. out.Services must not be restricted yet: its
// statuses read the revalidated revisions.
func restrictRevalidation(out *FleetSnapshot, rels []Relationship, hiddenSvc map[ServiceKey]bool, dropped map[RevisionKey]bool) {
	stale := map[RevisionKey]bool{}
	// ponytail: a fixpoint costing config refs x chain depth passes.
	for changed := true; changed; {
		changed = false
		for _, rel := range rels {
			if rel.Type == RelationshipConfigRef && !stale[rel.FromRevision] && out.Revisions[rel.FromRevision] != nil &&
				(hiddenSvc[rel.ToService] || stale[rel.ResolvedRevision] || dropped[rel.ResolvedRevision]) {
				stale[rel.FromRevision], changed = true, true
			}
		}
	}
	if len(stale) == 0 {
		return
	}
	revs := make(map[RevisionKey]*ContractRevision, len(out.Revisions))
	for k, r := range out.Revisions {
		if stale[k] {
			cp := *r
			r = &cp
		}
		revs[k] = r
	}
	out.Revisions = revs
	for k := range stale {
		revalidateRevision(out, revs[k])
	}
}

// restrictTemplateEdges is the golden path edges of the visible revisions of
// out, restricted like Relationships. A golden path consumes nothing, so its
// edges to hidden services count nowhere. out.Revisions must already be
// restricted.
func restrictTemplateEdges(out *FleetSnapshot, edges []Relationship, hiddenSvc map[ServiceKey]bool, dropped map[RevisionKey]bool) []Relationship {
	var scratch FleetSnapshot
	restrictRelationships(&scratch, edges, hiddenSvc, dropped)
	return slices.DeleteFunc(scratch.Relationships, func(rel Relationship) bool { return out.Revisions[rel.FromRevision] == nil })
}

// restrictOrigins reads only s, never writing to it: for each visible service
// whose declared origin resolves to a hidden golden path, a fresh origin
// without that path, and per visible golden path the number of hidden services
// created from it.
func restrictOrigins(s *FleetSnapshot, hiddenSvc map[ServiceKey]bool) (map[ServiceKey]*ServiceOrigin, map[ServiceKey]int) {
	origins, hiddenCreated := map[ServiceKey]*ServiceOrigin{}, map[ServiceKey]int{}
	for k, svc := range s.Services {
		o := svc.Origin
		switch {
		case o == nil || svc.Inferred() || o.GoldenPath == "" || hiddenSvc[k] == hiddenSvc[o.GoldenPath]:
		case hiddenSvc[k]:
			hiddenCreated[o.GoldenPath]++
		default:
			cp := *o
			cp.GoldenPath, cp.Revision, cp.Reason = "", "", "the golden path it names is not in this view"
			origins[k] = &cp
		}
	}
	return origins, hiddenCreated
}

// hiddenCounts are, per visible service, the hidden services it depends on,
// that depend on it and that reference it through a policy reference.
type hiddenCounts struct {
	deps, dependents, referrers map[ServiceKey]map[ServiceKey]bool
}

// referrersBeyondDependents counts the hidden policy referrers of k that are
// not already counted as its hidden dependents.
func (h hiddenCounts) referrersBeyondDependents(k ServiceKey) int {
	n := 0
	for r := range h.referrers[k] {
		if !h.dependents[k][r] {
			n++
		}
	}
	return n
}

// restrictServices sets out.Services to the visible services, copying any
// that lost a target or a revision, gained a hidden count or changed origin,
// and returns the names and keys of the hidden ones. It never writes through a
// record of services. out.Targets and out.Revisions must already be restricted.
func restrictServices(out *FleetSnapshot, services map[ServiceKey]*ServiceRecord, hiddenSvc map[ServiceKey]bool, hidden hiddenCounts, origins map[ServiceKey]*ServiceOrigin, hiddenCreated map[ServiceKey]int, workloadVisible func(cluster, namespace, kind string) bool) []string {
	var hiddenNames []string
	out.Services = make(map[ServiceKey]*ServiceRecord, len(services))
	out.revisionsHidden = map[ServiceKey]bool{}
	for k, svc := range services {
		if hiddenSvc[k] {
			hiddenNames = append(hiddenNames, svc.Name, string(k))
			continue
		}
		if svc.inferredWorkload() {
			out.Services[k] = restrictInferred(svc, hidden, workloadVisible)
			continue
		}
		targets := slices.DeleteFunc(slices.Clone(svc.Targets), func(tk TargetKey) bool { return out.Targets[tk] == nil })
		revisions := slices.DeleteFunc(slices.Clone(svc.Revisions), func(rk RevisionKey) bool { return out.Revisions[rk] == nil })
		out.revisionsHidden[k] = len(revisions) != len(svc.Revisions)
		origin, reorigin := origins[k]
		// A revision revalidated against the view may change the status; it is
		// read last, once every revision of svc is known to be in out.
		referrers := hidden.referrersBeyondDependents(k)
		if len(targets) == len(svc.Targets) && len(revisions) == len(svc.Revisions) && hidden.deps[k] == nil && hidden.dependents[k] == nil && referrers == 0 &&
			!reorigin && hiddenCreated[k] == 0 && serviceStatus(out, svc) == svc.Status {
			out.Services[k] = svc
			continue
		}
		cp := *svc
		cp.Targets, cp.Revisions, cp.HiddenDependencies, cp.HiddenDependents = targets, revisions, len(hidden.deps[k]), len(hidden.dependents[k])
		cp.HiddenPolicyReferrers = referrers
		cp.HiddenCreated = hiddenCreated[k]
		if reorigin {
			cp.Origin = origin
		}
		cp.Status = serviceStatus(out, &cp)
		restrictBusinessDomain(out, &cp)
		restrictOffering(out, &cp)
		// A target-only owner may have come from a hidden target.
		cp.Owner, cp.OwnerProvenance, cp.OwnerSource = contract.Owner{}, "", ""
		deriveOwner(out, &cp)
		out.Services[k] = &cp
	}
	return hiddenNames
}

// restrictInferred is a visible inferred service as a restricted view holds
// it: a copy carrying its hidden counts when it has any, and without the
// repositories read from an object workloadVisible says no to (or one with no
// namespace), which then reads "hidden by your permissions". A repository
// reason read from such an object reads the same. The repository is another
// object's content the dashboard read, so the workload's own read never
// decides it. Nothing else of it was derived from what the view may hide.
func restrictInferred(svc *ServiceRecord, hidden hiddenCounts, workloadVisible func(cluster, namespace, kind string) bool) *ServiceRecord {
	listed := func(c, ns, kind string) bool {
		return ns != "" && workloadVisible != nil && workloadVisible(c, ns, kind)
	}
	w := restrictRepositories(svc.Workload, listed)
	if hidden.deps[svc.Key] == nil && hidden.dependents[svc.Key] == nil && w == svc.Workload {
		return svc
	}
	cp := *svc
	cp.HiddenDependencies, cp.HiddenDependents = len(hidden.deps[svc.Key]), len(hidden.dependents[svc.Key])
	cp.Workload = w
	return &cp
}

// restrictRepositories is w without the repositories read from an object
// listed says no to, reading "hidden by your permissions" when it drops one
// or a repository reason was read from such an object; w itself otherwise.
// An inferred service and a replacement's twin go through it alike.
func restrictRepositories(w *InferredWorkload, listed func(cluster, namespace, kind string) bool) *InferredWorkload {
	if w == nil {
		return nil
	}
	repos := slices.DeleteFunc(slices.Clone(w.Repositories), func(r InferredRepository) bool { return !listed(w.Cluster, r.Namespace, r.Kind) })
	if len(repos) == len(w.Repositories) && !slices.ContainsFunc(w.repositoryUnknownFrom, func(sc WorkloadScope) bool { return !listed(w.Cluster, sc.Namespace, sc.Kind) }) {
		return w
	}
	cp := *w
	cp.Repositories, cp.RepositoryUnknown = repos, "hidden by your permissions"
	return &cp
}

// restrictBusinessDomain recomputes a service's business domain from what out
// still holds, so a domain a hidden target reported never shows, and restamps the
// visible targets, copied, when it changes.
func restrictBusinessDomain(out *FleetSnapshot, s *ServiceRecord) {
	d, unknown, _ := businessDomainOf(out, s)
	if d == s.BusinessDomain && unknown == s.BusinessDomainUnknown {
		return
	}
	s.BusinessDomain, s.BusinessDomainUnknown = d, unknown
	for _, tk := range s.Targets {
		t := *out.Targets[tk]
		t.BusinessDomain, t.BusinessDomainUnknown = d, unknown
		out.Targets[tk] = &t
	}
}

// restrictOffering recomputes a service's platform offering and summary from
// what out still holds, so a value only a hidden target reported never shows.
func restrictOffering(out *FleetSnapshot, s *ServiceRecord) {
	s.Offering, s.OfferingProvenance, _ = offeringOf(out, s)
	s.Summary, s.SummaryUnknown = summaryOf(out, s)
}

// recountSources recomputes each source's revision, target and inferred
// service counts from what out still holds, and drops the cluster of a source
// whose cluster out hides.
func recountSources(out *FleetSnapshot) {
	out.Sources = slices.Clone(out.Sources)
	countInferred(out)
	shown := map[string]bool{}
	for _, c := range out.Clusters {
		shown[c.ID] = true
	}
	for i := range out.Sources {
		id := out.Sources[i].ID
		// a source of a cluster the view hides does not name it
		if c := out.Sources[i].Cluster; c != nil && !shown[c.ID] {
			out.Sources[i].Cluster = nil
		}
		out.Sources[i].RevisionCount, out.Sources[i].TargetCount = 0, 0
		for _, r := range out.Revisions {
			if slices.Contains(r.Sources, id) {
				out.Sources[i].RevisionCount++
			}
		}
		for _, t := range out.Targets {
			if slices.Contains(t.Sources, id) {
				out.Sources[i].TargetCount++
			}
		}
	}
}

// restrictIndex copies an adjacency index without the keys keyOK refuses and
// the neighbours neighbourOK refuses.
func restrictIndex[K comparable](m map[K][]ServiceKey, keyOK func(K) bool, neighbourOK func(ServiceKey) bool) map[K][]ServiceKey {
	out := make(map[K][]ServiceKey, len(m))
	for k, vs := range m {
		if !keyOK(k) {
			continue
		}
		if kept := slices.DeleteFunc(slices.Clone(vs), func(v ServiceKey) bool { return !neighbourOK(v) }); len(kept) > 0 {
			out[k] = kept
		}
	}
	return out
}

// hideClusterContributions hides every contributed service whose records an
// installation of a cluster advertised (ServiceContribution.Cluster) from a
// caller who may not read that cluster's scope: the source objects it was
// read from are cluster data. A contribution with no cluster keeps the rule
// every other service follows.
func hideClusterContributions(s *FleetSnapshot, visible func(cluster, namespace string) bool, hiddenSvc, offeringOnly map[ServiceKey]bool) {
	for k, svc := range s.Services {
		if c := svc.Contribution; c != nil && c.Cluster != "" && !visible(c.Cluster, "") {
			hiddenSvc[k] = true
			delete(offeringOnly, k)
		}
	}
}

// restrictOfferingDrift turns the drift of every visible declared offering
// whose inferred source the caller may not see into unknown, naming no
// record: what changed in a hidden source object, or what a hidden cluster's
// installation advertised of it, is cluster data too.
func restrictOfferingDrift(out, s *FleetSnapshot, hiddenSvc map[ServiceKey]bool, visible func(cluster, namespace string) bool) {
	for k, svc := range out.Services {
		if svc.offeringFrom == "" || !offeringFromHidden(s, svc.offeringFrom, hiddenSvc, visible) {
			continue
		}
		producer, _, _ := strings.Cut(svc.offeringFrom, "/")
		cp := *svc
		cp.OfferingDrift = &OfferingDrift{State: DriftUnknown, Producer: producer,
			AcceptedDigest: svc.offeringDigest, Reason: "the inferred offering is outside your view"}
		out.Services[k] = &cp
	}
}

// providerConfigsUnreadable reports whether a ProviderConfig observation of
// s comes from a cluster the caller may read nothing in.
func providerConfigsUnreadable(s *FleetSnapshot, readable map[string]bool, visible func(cluster, namespace string) bool) bool {
	return slices.ContainsFunc(s.providerConfigs, func(o ProviderConfigObservation) bool { return clusterUnreadable(o.Cluster, readable, visible) })
}

// offeringFromHidden reports whether the caller may not see the producer's
// newest record of from (<producer>/<service>), or the cluster that
// advertised it or the producer's observation, whether or not a record was
// read.
func offeringFromHidden(s *FleetSnapshot, from string, hiddenSvc map[ServiceKey]bool, visible func(cluster, namespace string) bool) bool {
	if head := s.contributedHeads[from]; head != nil && (hiddenSvc[head.ServiceKey] || headHidden(head, visible)) {
		return true
	}
	producer, _, _ := strings.Cut(from, "/")
	obs, ok := s.offeringObs[producer]
	return ok && obs.Cluster != "" && !visible(obs.Cluster, "")
}

// headHidden reports whether the cluster that advertised head's records is
// one the caller may not read the scope of.
func headHidden(head *ContractRevision, visible func(cluster, namespace string) bool) bool {
	return head.contributor.Cluster != "" && !visible(head.contributor.Cluster, "")
}

// hidesSourceRows reports whether the view hides an offering source, a
// managed resource or, for a restricted reader, a child installation.
func hidesSourceRows(s *FleetSnapshot, visible func(cluster, namespace string) bool, restricted bool) bool {
	return offeringSourceHidden(s, visible) || hidesResources(s, visible) || restricted && len(s.Installations) > 0
}

// offeringSourceHidden reports whether some declared offering of s was
// accepted from records, or a producer observation, a cluster the caller may
// not read advertised.
func offeringSourceHidden(s *FleetSnapshot, visible func(cluster, namespace string) bool) bool {
	for _, svc := range s.Services {
		if svc.offeringFrom != "" && offeringFromHidden(s, svc.offeringFrom, nil, visible) {
			return true
		}
	}
	return false
}
