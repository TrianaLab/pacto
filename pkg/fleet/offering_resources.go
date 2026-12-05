package fleet

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Ready values of an [OfferingResource].
const (
	readyTrue    = "true"
	readyFalse   = "false"
	readyUnknown = "unknown"
)

// MaxRowResources bounds the resources an inferred offering's list row
// previews; the offering page previews up to MaxDetailPreview.
const MaxRowResources = 5

// OfferingResource is one instance of the platform API an offering is backed
// by (a Crossplane XR or claim), observed in a cluster, with the services
// whose workloads reference one of its connection Secrets.
type OfferingResource struct {
	Type            string      `json:"type" doc:"The <group>/<Kind> of the XR or claim"`
	Cluster         string      `json:"cluster,omitempty" doc:"The cluster id of the cluster that read it"`
	ClusterName     string      `json:"clusterName,omitempty" doc:"A display name for the cluster that read it; never an identity"`
	Namespace       string      `json:"namespace,omitempty" doc:"Empty for a cluster-scoped XR"`
	Name            string      `json:"name"`
	Ready           string      `json:"ready" enum:"true,false,unknown" doc:"Its Ready condition; unknown when it reports none"`
	Consumers       []EntityRef `json:"consumers,omitempty" doc:"The services whose workloads reference one of its connection Secrets in their pod spec"`
	HiddenConsumers int         `json:"hiddenConsumers,omitempty" doc:"Consumers the caller's permissions hide; never named"`
	Provenance      string      `json:"provenance" enum:"observed"`
	ObservedAt      *time.Time  `json:"observedAt,omitempty" doc:"When the source last read it"`
}

// OfferingResourcesPreview is a bounded preview of an offering's resources;
// Total counts every visible one.
type OfferingResourcesPreview struct {
	Total     int                `json:"total"`
	Count     int                `json:"count"`
	Truncated bool               `json:"truncated"`
	Items     []OfferingResource `json:"items"`
	Hidden    int                `json:"hidden,omitempty" doc:"Resources in namespaces or clusters the caller may not read; never named"`
	// Completeness is partial when a reader kept only some of the resources
	// it found, so a missing one is unknown, never absent.
	Completeness Completeness `json:"completeness" enum:"complete,partial"`
	AsOf         *time.Time   `json:"asOf,omitempty" doc:"When the newest listed resource was read"`
}

// offeringResource is one raw resource with the services its connection
// Secrets join, kept on the snapshot until a query serves it.
type offeringResource struct {
	raw       RawOfferingResource
	consumers []ServiceKey
}

// ingestOfferingResources keeps each offering resource with the services
// whose workloads reference one of its connection Secrets (cluster,
// namespace and name), through the same Secret refs the managed resources
// join. It runs once the targets and the inferred services exist.
func ingestOfferingResources(snap *FleetSnapshot, resources []RawOfferingResource, refs []sourcedSecretRef) {
	services := workloadServices(snap)
	bySecret := map[secretKey][]ServiceKey{}
	for _, sr := range refs {
		r := sr.ref
		if svc := services[workloadKey{r.Cluster, r.Namespace, r.Kind, r.Name}]; svc != "" {
			k := secretKey{r.Cluster, r.Namespace, r.Secret}
			bySecret[k] = append(bySecret[k], svc)
		}
	}
	for _, r := range resources {
		or := offeringResource{raw: r}
		for _, cs := range r.ConnectionSecrets {
			if ns, name, ok := strings.Cut(cs, "/"); ok {
				or.consumers = append(or.consumers, bySecret[secretKey{r.Cluster, ns, name}]...)
			}
		}
		slices.Sort(or.consumers)
		or.consumers = slices.Compact(or.consumers)
		snap.offeringResources = append(snap.offeringResources, or)
	}
	slices.SortFunc(snap.offeringResources, func(a, b offeringResource) int {
		return cmp.Or(cmp.Compare(a.raw.Offering, b.raw.Offering), cmp.Compare(a.raw.Cluster, b.raw.Cluster),
			cmp.Compare(a.raw.Namespace, b.raw.Namespace), cmp.Compare(a.raw.Name, b.raw.Name), cmp.Compare(a.raw.Type, b.raw.Type))
	})
	snap.offeringResourcesCapped = slices.ContainsFunc(snap.Limitations, func(l Limitation) bool { return l.Code == LimitationManagedResourcesCapped })
}

// offeringResourceVisible reports whether a viewer visible says yes to may
// read r, as [resourceVisible] decides for a managed resource.
func offeringResourceVisible(r offeringResource, visible func(cluster, namespace string) bool) bool {
	if r.raw.Cluster == "" {
		return visible("", "")
	}
	return visible(r.raw.Cluster, r.raw.Namespace)
}

// hidesOfferingResources reports whether visible hides any offering resource of s.
func hidesOfferingResources(s *FleetSnapshot, visible func(cluster, namespace string) bool) bool {
	return slices.ContainsFunc(s.offeringResources, func(r offeringResource) bool { return !offeringResourceVisible(r, visible) })
}

// restrictOfferingResources keeps the offering resources visible says yes
// to and counts the rest per offering.
func restrictOfferingResources(out, s *FleetSnapshot, visible func(cluster, namespace string) bool) {
	out.offeringResources, out.hiddenOfferingResources = nil, nil
	for _, r := range s.offeringResources {
		if offeringResourceVisible(r, visible) {
			out.offeringResources = append(out.offeringResources, r)
			continue
		}
		if out.hiddenOfferingResources == nil {
			out.hiddenOfferingResources = map[string]int{}
		}
		out.hiddenOfferingResources[r.raw.Offering]++
	}
}

// offeringResources is the preview of the resources of offering, at most
// limit. A consumer the view hides is counted, never named.
func (q *Query) offeringResources(offering string, limit int) OfferingResourcesPreview {
	var items []OfferingResource
	var asOf *time.Time
	for _, r := range q.snap.offeringResources {
		if r.raw.Offering != offering {
			continue
		}
		item := OfferingResource{Type: r.raw.Type, Cluster: r.raw.Cluster, ClusterName: r.raw.ClusterName, Namespace: r.raw.Namespace,
			Name: r.raw.Name, Ready: readyOf(r.raw.Ready), Provenance: ProvenanceObserved, ObservedAt: copyTime(r.raw.ObservedAt)}
		for _, k := range r.consumers {
			if s := q.snap.Services[k]; s != nil {
				item.Consumers = append(item.Consumers, serviceEntityRef(s))
			} else {
				item.HiddenConsumers++
			}
		}
		if t := r.raw.ObservedAt; t != nil && (asOf == nil || t.After(*asOf)) {
			asOf = copyTime(t)
		}
		items = append(items, item)
	}
	shown, total, trunc := boundSlice(items, limit)
	p := OfferingResourcesPreview{Total: total, Count: len(shown), Truncated: trunc, Items: shown, Hidden: q.snap.hiddenOfferingResources[offering],
		Completeness: CompletenessComplete, AsOf: asOf}
	if p.Items == nil {
		p.Items = []OfferingResource{}
	}
	if q.snap.offeringResourcesCapped {
		p.Completeness = CompletenessPartial
	}
	return p
}

// readyOf is the Ready value of a raw Ready condition status.
func readyOf(status string) string {
	switch status {
	case "True":
		return readyTrue
	case "False":
		return readyFalse
	}
	return readyUnknown
}

// Lines renders p as text, one header then one line per listed resource:
// its kind, namespace/name, Ready and the services that read its connection
// Secret. Empty when p lists and hides none.
func (p OfferingResourcesPreview) Lines() []string {
	if p.Total+p.Hidden == 0 {
		return nil
	}
	head := "Resources (observed): " + strconv.Itoa(p.Total)
	if p.Completeness == CompletenessPartial {
		head += " (partial: a reader kept only some)"
	}
	out := []string{head}
	for _, r := range p.Items {
		_, kind, _ := strings.Cut(r.Type, "/")
		l := "  " + ManagedObjectRef(kind, r.Namespace, r.Name) + " ready " + r.Ready
		if len(r.Consumers) > 0 {
			keys := make([]string, len(r.Consumers))
			for i, c := range r.Consumers {
				keys[i] = c.Key
			}
			l += ", used by " + strings.Join(keys, ", ")
		}
		if r.HiddenConsumers > 0 {
			l += fmt.Sprintf(" (+%d you may not see)", r.HiddenConsumers)
		}
		out = append(out, l)
	}
	if p.Truncated {
		out = append(out, fmt.Sprintf("  ... and %d more", p.Total-p.Count))
	}
	if p.Hidden > 0 {
		out = append(out, fmt.Sprintf("Resources you may not see: %d", p.Hidden))
	}
	return out
}
