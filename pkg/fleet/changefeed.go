package fleet

import (
	"cmp"
	"maps"
	"slices"
	"time"
)

// Change topics: what an agent subscribes to.
const (
	TopicFleet     = "fleet"
	TopicDelivery  = "delivery"
	TopicClusters  = "clusters"
	TopicAttention = "attention"
)

// Change kinds.
const (
	ChangePublished = "published"
	// ChangeAppeared is a service new to the fleet that holds no revision:
	// it only runs, such as a Kubernetes target with an inline contract.
	ChangeAppeared    = "appeared"
	ChangePromoted    = "promoted"
	ChangeUnreachable = "unreachable"
	ChangeReachable   = "reachable"
	ChangeOpened      = "opened"
	ChangeClosed      = "closed"
	// ChangeConcluded and ChangeBlocked come from delivery reads, never from
	// a snapshot: an operation an agent proposed concluded, or Pacto refused
	// a publish, promote or provision.
	ChangeConcluded = "concluded"
	ChangeBlocked   = "blocked"
	// ChangeTruncated says a diff held more changes of its topic than
	// MaxChangesPerDiff let through: read the entities again.
	ChangeTruncated = "truncated"
)

// MaxChangesPerDiff bounds the changes one diff of two snapshots returns.
const MaxChangesPerDiff = 500

// Change is one thing that changed between two snapshots: identities only,
// never the entity itself.
type Change struct {
	Topic       string    `json:"topic"`
	Kind        string    `json:"kind"`
	Entity      EntityRef `json:"entity,omitzero"`
	Revision    string    `json:"revision,omitempty"`
	Environment string    `json:"environment,omitempty"`
	Cluster     string    `json:"cluster,omitempty"`
	Code        string    `json:"code,omitempty"`
	AsOf        time.Time `json:"asOf"`
	// Operation (namespace/name), Stage, Outcome, CorrelationID and Record
	// name the delivery operation a concluded or blocked change is about.
	Operation     string `json:"operation,omitempty"`
	Stage         string `json:"stage,omitempty"`
	Outcome       string `json:"outcome,omitempty"`
	CorrelationID string `json:"correlationId,omitempty"`
	Record        string `json:"record,omitempty"`
	// Scope is where the entity runs, from the snapshot that held it, so a
	// change is judged against a caller's view after its entity left: the
	// namespaces of its Kubernetes targets, or the cluster itself (empty
	// namespace) for a cluster change.
	Scope []ClusterNamespace `json:"-"`
}

// Changes is what changed from prev to next, by topic: revisions published,
// environments promoted to another revision, clusters crossing reachability
// and attention items opened or closed. A nil prev (the first snapshot)
// yields nothing; more than MaxChangesPerDiff changes end with one
// ChangeTruncated per topic that lost some.
func Changes(prev, next *Query) []Change {
	if prev == nil {
		return nil
	}
	out := slices.Concat(publishedChanges(prev, next), promotedChanges(prev, next), clusterChanges(prev, next), attentionChanges(prev, next))
	if len(out) > MaxChangesPerDiff {
		kept, cut := out[:MaxChangesPerDiff:MaxChangesPerDiff], map[string]bool{}
		for _, c := range out[MaxChangesPerDiff:] {
			if !cut[c.Topic] {
				cut[c.Topic] = true
				kept = append(kept, Change{Topic: c.Topic, Kind: ChangeTruncated})
			}
		}
		out = kept
	}
	for i := range out {
		out[i].AsOf = next.snap.GeneratedAt
	}
	return out
}

// publishedChanges are the revisions next holds and prev does not, by key,
// then the services new to next that hold no revision, which no revision
// announces.
func publishedChanges(prev, next *Query) []Change {
	var out []Change
	for _, k := range slices.Sorted(maps.Keys(next.snap.Revisions)) {
		if prev.snap.Revisions[k] == nil {
			r := next.snap.Revisions[k]
			out = append(out, Change{Topic: TopicFleet, Kind: ChangePublished, Entity: next.serviceRefOf(r.ServiceKey), Revision: string(k), Scope: next.serviceScope(r.ServiceKey)})
		}
	}
	for _, k := range slices.Sorted(maps.Keys(next.snap.Services)) {
		if s := next.snap.Services[k]; prev.snap.Services[k] == nil && len(s.Revisions) == 0 {
			out = append(out, Change{Topic: TopicFleet, Kind: ChangeAppeared, Entity: serviceEntityRef(s), Scope: next.serviceScope(k)})
		}
	}
	return out
}

// promotedChanges are the targets labelled with an environment whose
// revision (or environment) next reads other than prev, or new to next.
func promotedChanges(prev, next *Query) []Change {
	var out []Change
	for _, k := range slices.Sorted(maps.Keys(next.snap.Targets)) {
		t := next.snap.Targets[k]
		if t.Environment == "" || t.ContractRevision == "" {
			continue
		}
		if p := prev.snap.Targets[k]; p != nil && p.ContractRevision == t.ContractRevision && p.Environment == t.Environment {
			continue
		}
		out = append(out, Change{Topic: TopicDelivery, Kind: ChangePromoted, Entity: next.serviceRefOf(t.ServiceKey),
			Revision: string(t.ContractRevision), Environment: t.Environment, Cluster: t.Cluster, Scope: targetScope(t)})
	}
	return out
}

// clusterChanges are the clusters both snapshots know whose status crossed
// reachability (unavailable is unreachable), in next's order.
func clusterChanges(prev, next *Query) []Change {
	was := map[string]bool{}
	for _, c := range prev.ClusterSummaries() {
		was[cmp.Or(c.ID, c.Name)] = c.Status != SourceUnavailable
	}
	var out []Change
	for _, c := range next.ClusterSummaries() {
		id := cmp.Or(c.ID, c.Name)
		reachable, known := was[id]
		if now := c.Status != SourceUnavailable; known && now != reachable {
			kind := ChangeUnreachable
			if now {
				kind = ChangeReachable
			}
			out = append(out, Change{Topic: TopicClusters, Kind: kind, Cluster: id, Scope: []ClusterNamespace{{Cluster: id}}})
		}
	}
	return out
}

// attentionChanges are the attention items, keyed by code and entity, next
// holds and prev does not (opened), then those prev holds and next does not
// (closed), each scoped from the snapshot that holds it.
func attentionChanges(prev, next *Query) []Change {
	before, after := attentionByKey(prev), attentionByKey(next)
	return append(attentionDiff(next, after, before, ChangeOpened), attentionDiff(prev, before, after, ChangeClosed)...)
}

// attentionDiff is a change of kind for every item of in (held by q) that
// out lacks, by key.
func attentionDiff(q *Query, in, out map[string]AttentionItem, kind string) []Change {
	var changes []Change
	for _, k := range slices.Sorted(maps.Keys(in)) {
		if _, ok := out[k]; !ok {
			it := in[k]
			changes = append(changes, Change{Topic: TopicAttention, Kind: kind, Entity: it.Entity, Code: it.Code, Scope: q.attentionScope(it)})
		}
	}
	return changes
}

// attentionByKey is q's attention items keyed by code and entity.
func attentionByKey(q *Query) map[string]AttentionItem {
	out := map[string]AttentionItem{}
	for _, it := range q.collectAttention() {
		out[it.Code+"|"+string(it.Entity.Kind)+"|"+it.Entity.Key] = it
	}
	return out
}

// attentionScope is where an item's service runs, or its target when it
// names no service.
func (q *Query) attentionScope(it AttentionItem) []ClusterNamespace {
	if it.Service != "" {
		return q.serviceScope(ServiceKey(it.Service))
	}
	if t := q.snap.Targets[TargetKey(it.Entity.Key)]; it.Entity.Kind == KindTarget && t != nil {
		return targetScope(t)
	}
	return nil
}

// serviceRefOf is the reference of service key, its bare key when q holds no
// record of it.
func (q *Query) serviceRefOf(key ServiceKey) EntityRef {
	if s := q.snap.Services[key]; s != nil {
		return serviceEntityRef(s)
	}
	return EntityRef{Kind: KindService, Key: string(key)}
}

// serviceScope is the sorted namespaces the Kubernetes targets of service key
// run in.
func (q *Query) serviceScope(key ServiceKey) []ClusterNamespace {
	seen := map[ClusterNamespace]bool{}
	if s := q.snap.Services[key]; s != nil {
		for _, tk := range s.Targets {
			for _, cn := range targetScope(q.snap.Targets[tk]) {
				seen[cn] = true
			}
		}
	}
	return slices.SortedFunc(maps.Keys(seen), compareClusterNamespace)
}

// targetScope is the namespace a Kubernetes target runs in, nil for any
// other target.
func targetScope(t *TargetRecord) []ClusterNamespace {
	if t == nil || !kubeTarget(t) {
		return nil
	}
	return []ClusterNamespace{{t.Cluster, t.Scope}}
}

// ChangeFilter reports, for q a caller's view, whether the caller may see a
// change: every pair of its scope is a namespace q holds a Kubernetes target
// in or a cluster q reads in. A change with no scope shows only when it is
// about a service q shows, the decision Restrict made; anything else is
// dropped, so an unknown place never shows.
func (q *Query) ChangeFilter() func(Change) bool {
	shown := map[ClusterNamespace]bool{}
	for _, t := range q.snap.Targets {
		for _, cn := range targetScope(t) {
			shown[cn] = true
		}
	}
	for _, c := range q.snap.Clusters {
		if c.Access == "" {
			shown[ClusterNamespace{Cluster: c.ID}] = true
		}
	}
	return func(c Change) bool {
		if len(c.Scope) == 0 {
			return c.Entity.Kind == KindService && q.snap.Services[ServiceKey(c.Entity.Key)] != nil
		}
		return !slices.ContainsFunc(c.Scope, func(cn ClusterNamespace) bool { return !shown[cn] })
	}
}
