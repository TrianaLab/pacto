package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/chartexport"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/ociindex"
	"github.com/trianalab/pacto/v5/pkg/publish"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/signing"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// OwnershipSelectors are the label selectors that name what Pacto installed
// and governs: what Pacto, the operator and the recorder apply (managed-by
// pacto also covers a chart installed with nameOverride), what the chart
// installs, what carries part-of pacto and the Stages Pacto manages. The
// export lists each kind once per selector; it never reads a kind whole.
var OwnershipSelectors = []string{
	"app.kubernetes.io/managed-by in (pacto,pacto-operator,pacto-delivery-recorder)",
	"app.kubernetes.io/managed-by=Helm,app.kubernetes.io/name in (pacto-operator,pacto-operator-delivery)",
	"app.kubernetes.io/part-of=pacto",
	"delivery.pacto.trianalab.io/managed-by=pacto",
	// The Crossplane the chart installs (platform.crossplane.install) keeps
	// Crossplane's own chart labels; only the pacto-operator release's is
	// kept (chartRelease).
	crossplaneChart,
}

const crossplaneChart = "app.kubernetes.io/managed-by=Helm,app.kubernetes.io/part-of=crossplane"

// pactoKinds are the kinds Pacto writes, by group/resource: the pacto-operator
// chart's, the operator's and the delivery recorder's. A caller who may not
// list one of them where Pacto's objects live is refused; a kind Pacto never
// writes that the caller may not list is no gap in the chart.
var pactoKinds = map[string]bool{"configmaps": true, "secrets": true, "services": true, "serviceaccounts": true, "namespaces": true,
	"deployments.apps": true, "daemonsets.apps": true, "jobs.batch": true, "roles.rbac.authorization.k8s.io": true,
	"rolebindings.rbac.authorization.k8s.io": true, "clusterroles.rbac.authorization.k8s.io": true, "clusterrolebindings.rbac.authorization.k8s.io": true,
	"customresourcedefinitions.apiextensions.k8s.io": true, "validatingadmissionpolicies.admissionregistration.k8s.io": true,
	"validatingadmissionpolicybindings.admissionregistration.k8s.io": true, "networkpolicies.networking.k8s.io": true,
	"ingresses.networking.k8s.io": true, "httproutes.gateway.networking.k8s.io": true, "servicemonitors.monitoring.coreos.com": true,
	"prometheusrules.monitoring.coreos.com": true, "pactos.pacto.trianalab.io": true, "pactorevisions.pacto.trianalab.io": true}

// exportSkippedKinds are runtime state a reinstall recreates: Pacto's
// controllers write them again, so the chart never carries them.
var exportSkippedKinds = map[string]bool{"Event": true, "Lease": true, "Pod": true, "ReplicaSet": true, "ControllerRevision": true,
	"EndpointSlice": true, "Endpoints": true, "NodeRuntimeObservation": true}

// The export's audit record type; it names its action, actor and object
// with the registry index's shared keys (pkg/ociindex).
const (
	ExportRecordType = "application/vnd.pacto.export.v1+json"
	exportedObject   = "installation chart"
)

// ExportHelmOptions selects what pacto export helm renders.
type ExportHelmOptions struct {
	// Contexts are the kubeconfig contexts of the member clusters; the
	// current context is the hub.
	Contexts []string
	// Cluster, when set, exports only the cluster of that name or context.
	Cluster string
	// AllowPartial renders without the clusters that could not be read,
	// listing them in NOTES.txt.
	AllowPartial bool
	// Name and Version name the umbrella chart; empty is the default name
	// and the installation revision.
	Name, Version string
	// Namespaces are where Pacto's objects live, read one by one when the
	// caller may not list a kind cluster-wide; the namespaces of the objects
	// found are added.
	Namespaces []string
	// Members, when set, lists the hub's member clusters (its ClusterJoin
	// records): each approved member no context in Contexts reaches is read
	// through the kubeconfig context that reaches it.
	Members func(context.Context) delivery.ClusterJoinList
}

// ExportHelmResult is the rendered chart and who read it, when and how
// completely.
type ExportHelmResult struct {
	chartexport.Chart
	// Actor is who the hub's API server says read it, "unknown" when it
	// would not say.
	Actor        string             `json:"actor"`
	AsOf         time.Time          `json:"asOf"`
	Completeness fleet.Completeness `json:"completeness"`
}

// ExportHelm reads what Pacto owns on the hub (the current context) and on
// each member context through OwnershipSelectors and renders it as one
// umbrella chart. A namespace of Pacto's the caller may not read refuses with
// ExportNeedsPerson; a cluster-scoped kind of Pacto's it may not list refuses
// with ExportNeedsPerson and a cluster that cannot be read with
// ExportClusterUnreachable, each unless AllowPartial.
func (s *Service) ExportHelm(ctx context.Context, opts ExportHelmOptions) (*ExportHelmResult, error) {
	res := &ExportHelmResult{Actor: "unknown", AsOf: s.env().now().UTC(), Completeness: fleet.CompletenessComplete}
	entries, missing := s.withMembers(ctx, s.ResolveK8sContexts(ctx, true, opts.Contexts), opts)
	r := exportRead{missing: missing, matched: len(missing) > 0 && opts.Cluster != ""}
	for _, e := range entries {
		s.readExportEntry(ctx, e, opts, res, &r)
	}
	switch {
	case !r.matched:
		return nil, refusal.New(refusal.ArgumentInvalid, "--cluster", "no context reaches cluster "+opts.Cluster+": name it with --context")
	case len(r.denied) > 0:
		return nil, refusal.New(refusal.ExportNeedsPerson, "--context",
			"your credentials may not list "+strings.Join(r.denied, ", ")+", so the chart would leave out what Pacto owns there")
	case len(r.leftOut) > 0 && !opts.AllowPartial:
		// A chart without the CRDs or cluster roles cannot reinstall Pacto:
		// it is never produced unless asked for.
		return nil, refusal.New(refusal.ExportNeedsPerson, "--allow-partial", "your credentials may not list "+strings.Join(r.leftOut, ", ")+
			", cluster-scoped kinds Pacto writes, so the chart could not reinstall them: export as a person who may, or pass --allow-partial to list them in NOTES.txt")
	case len(r.missing) > 0 && !opts.AllowPartial:
		var why []string
		for _, m := range r.missing {
			why = append(why, m.Name+": "+m.Reason)
		}
		return nil, refusal.New(refusal.ExportClusterUnreachable, "--context", "could not read "+strings.Join(why, "; "))
	case len(r.missing) > 0 || len(r.leftOut) > 0:
		res.Completeness = fleet.CompletenessPartial
	}
	for _, k := range r.leftOut {
		r.missing = append(r.missing, chartexport.Missing{Name: k, Reason: "a cluster-scoped kind your credentials may not list, left out"})
	}
	res.Chart = chartexport.Render(opts.Name, opts.Version, r.clusters, r.missing)
	return res, nil
}

// exportRead is what an export read of every cluster gathered.
type exportRead struct {
	clusters        []chartexport.Cluster
	missing         []chartexport.Missing
	denied, leftOut []string
	// matched says a cluster --cluster names was found; askedWho that the
	// caller's identity was asked.
	matched, askedWho bool
}

// readExportEntry reads entry e into r unless it aliases another or --cluster
// names another cluster.
func (s *Service) readExportEntry(ctx context.Context, e K8sEntry, opts ExportHelmOptions, res *ExportHelmResult, r *exportRead) {
	name := cmp.Or(e.ClusterName(), "hub")
	if e.Alias != "" || (opts.Cluster != "" && opts.Cluster != name && opts.Cluster != e.Name) {
		return
	}
	r.matched = true
	read, err := s.readOwnedCluster(ctx, e, res, !r.askedWho, opts.Namespaces)
	if err != nil {
		r.missing = append(r.missing, chartexport.Missing{Name: name, Reason: err.Error()})
		return
	}
	r.askedWho = true
	for _, d := range read.denied {
		r.denied = append(r.denied, name+": "+d)
	}
	for _, k := range read.leftOut {
		r.leftOut = append(r.leftOut, name+": "+k)
	}
	r.clusters = append(r.clusters, chartexport.Cluster{Name: name, Objects: read.objects})
}

// withMembers is entries plus the hub's approved members opts.Members lists
// that no entry reaches, each through the kubeconfig context that reaches
// it, and the members it could not reach: one no context reaches, and the
// list itself when it was read partly (an unread member is unknown, never
// absent). --cluster keeps only the member it names.
func (s *Service) withMembers(ctx context.Context, entries []K8sEntry, opts ExportHelmOptions) ([]K8sEntry, []chartexport.Missing) {
	if opts.Members == nil {
		return entries, nil
	}
	list := opts.Members(ctx)
	var missing []chartexport.Missing
	if list.Completeness != fleet.CompletenessComplete && opts.Cluster == "" {
		why := []string{"the hub's member list was read partly"}
		for _, l := range list.Limitations {
			why = append(why, l.Message)
		}
		missing = append(missing, chartexport.Missing{Name: "members", Reason: strings.Join(why, ": ")})
	}
	want, named := unreachedMembers(list, entries, opts.Cluster)
	if len(want) == 0 {
		return entries, missing
	}
	// ponytail: reads the identity of every other kubeconfig context once per
	// export; a context-to-UID cache if kubeconfigs grow to hundreds.
	others := slices.DeleteFunc(s.kubeContextsFn()(), func(c string) bool { return named[c] })
	candidates := s.ResolveK8sContexts(ctx, false, others)
	for _, m := range want {
		i := slices.IndexFunc(candidates, func(e K8sEntry) bool { return e.UID == m.UID && e.Err == nil && e.Conflict == "" })
		if i < 0 {
			missing = append(missing, chartexport.Missing{Name: cmp.Or(m.Name, m.UID),
				Reason: "no kubeconfig context reaches approved member " + m.UID + ": add one, or name it with --context"})
			continue
		}
		e := candidates[i]
		e.Alias = ""
		entries = append(entries, e)
	}
	return entries, missing
}

// unreachedMembers are the approved members of list no entry reaches (only
// the one cluster names, when set), and the contexts entries name.
func unreachedMembers(list delivery.ClusterJoinList, entries []K8sEntry, cluster string) ([]delivery.ClusterJoinState, map[string]bool) {
	reached, named := map[string]bool{}, map[string]bool{}
	for _, e := range entries {
		reached[e.UID], named[e.Name] = e.UID != "", true
	}
	var want []delivery.ClusterJoinState
	for _, m := range list.Clusters {
		if m.State == delivery.JoinApproved && !reached[m.UID] && (cluster == "" || cluster == m.Name || cluster == m.UID) {
			want = append(want, m)
		}
	}
	return want, named
}

// ownedRead is what one cluster holds of Pacto's, the namespaced kinds of
// Pacto's the caller may not list where Pacto's objects live (denied) and
// the cluster-scoped ones it may not list (leftOut).
type ownedRead struct {
	objects         []map[string]any
	denied, leftOut []string
}

// readOwnedCluster reads entry e; the first cluster read (the hub unless
// --cluster names another) also says who the caller is, for the audit record.
func (s *Service) readOwnedCluster(ctx context.Context, e K8sEntry, res *ExportHelmResult, first bool, namespaces []string) (ownedRead, error) {
	switch {
	case e.Err != nil:
		return ownedRead{}, e.Err
	case e.Conflict != "":
		return ownedRead{}, fmt.Errorf("it reports the cluster id of context %s from another server, so it is read as no cluster", e.Conflict)
	case e.Config == nil:
		return ownedRead{}, fmt.Errorf("context %s has no config", e.label())
	}
	dyn, disc, err := s.exportClientsFn()(e.Config)
	if err != nil {
		return ownedRead{}, err
	}
	if first {
		if who, _, err := authn.ReviewSelf(ctx, dyn); err == nil && who.User != "" {
			res.Actor = who.User
		}
	}
	return readOwned(ctx, dyn, disc, namespaces)
}

// readOwned lists every listable kind the cluster serves through each
// ownership selector, once per object, leaving out runtime state and what a
// controller owns (its owner recreates it). A kind the caller may not list
// cluster-wide is read in each namespace where Pacto's objects live
// (namespaces plus those of the objects found) when a
// SelfSubjectAccessReview says the caller may list and get it there; only
// a kind Pacto writes counts as a gap.
func readOwned(ctx context.Context, dyn dynamic.Interface, disc preferredResources, namespaces []string) (ownedRead, error) {
	lists, err := disc.ServerPreferredResources()
	if err != nil {
		return ownedRead{}, fmt.Errorf("discovering the kinds it serves: %w", err)
	}
	o := &owned{dyn: dyn, seen: map[string]bool{}, kinds: maps.Clone(pactoKinds), namespaces: map[string]bool{}, releases: pactoReleases(ctx, dyn)}
	for _, ns := range namespaces {
		o.namespaces[ns] = true
	}
	var forbidden []metav1.APIResource
	plurals := map[string]string{} // group/Kind -> resource
	for _, l := range lists {
		gv, _ := schema.ParseGroupVersion(l.GroupVersion) // discovery names valid group versions
		for _, r := range l.APIResources {
			if strings.Contains(r.Name, "/") || !slices.Contains(r.Verbs, "list") || exportSkippedKinds[r.Kind] {
				continue
			}
			r.Group, r.Version = gv.Group, gv.Version
			plurals[r.Group+"/"+r.Kind] = r.Name
			items, err := listOwned(ctx, dyn.Resource(gv.WithResource(r.Name)))
			switch {
			case apierrors.IsForbidden(err):
				forbidden = append(forbidden, r)
				continue
			case err != nil:
				return ownedRead{}, fmt.Errorf("listing %s: %w", r.Name, err)
			}
			if err := o.add(ctx, r, items); err != nil {
				return ownedRead{}, err
			}
		}
	}
	for _, r := range forbidden {
		if err := o.perNamespace(ctx, r); err != nil {
			return ownedRead{}, err
		}
	}
	if err := o.addMounted(ctx); err != nil {
		return ownedRead{}, err
	}
	if err := o.addCRDs(ctx, plurals); err != nil {
		return ownedRead{}, err
	}
	return o.ownedRead, nil
}

// addMounted adds each Secret and ConfigMap a workload read mounts or reads
// in its own namespace and no selector read: one a person created (the
// Evidence Server's trust Secret) moves with the chart, its values supplied
// at install. A missing one (an optional mount) is no gap; one the caller
// may not read is denied.
func (o *owned) addMounted(ctx context.Context) error {
	for _, obj := range slices.Clone(o.objects) {
		u := unstructured.Unstructured{Object: obj}
		for _, m := range podRefs(u) {
			gvr := schema.GroupVersionResource{Version: "v1", Resource: strings.ToLower(m.kind) + "s"}
			key := gvr.GroupResource().String() + "/" + u.GetNamespace() + "/" + m.name
			if o.seen[key] {
				continue
			}
			o.seen[key] = true
			it, err := o.dyn.Resource(gvr).Namespace(u.GetNamespace()).Get(ctx, m.name, metav1.GetOptions{})
			switch {
			case apierrors.IsNotFound(err):
			case apierrors.IsForbidden(err):
				o.denied = append(o.denied, gvr.Resource+" "+u.GetNamespace()+"/"+m.name)
			case err != nil:
				return fmt.Errorf("reading %s %s/%s, which %s mounts: %w", m.kind, u.GetNamespace(), m.name, u.GetName(), err)
			case exported(*it):
				o.objects = append(o.objects, it.Object)
			}
		}
	}
	return nil
}

// podRef is a Secret or ConfigMap a pod template names.
type podRef struct{ kind, name string }

// podRefs are the Secrets and ConfigMaps the pod template of workload u
// names: its volumes (projected sources too), and each container's envFrom
// and env valueFrom. None for an object with no pod template.
func podRefs(u unstructured.Unstructured) []podRef {
	pod, _, _ := unstructured.NestedMap(u.Object, "spec", "template", "spec")
	var out []podRef
	add := func(kind string, m map[string]any, field string) {
		if name, _ := m[field].(string); name != "" {
			out = append(out, podRef{kind, name})
		}
	}
	for _, v := range objectList(pod["volumes"]) {
		add("Secret", childMap(v, "secret"), "secretName")
		add("ConfigMap", childMap(v, "configMap"), "name")
		for _, src := range objectList(childMap(v, "projected")["sources"]) {
			add("Secret", childMap(src, "secret"), "name")
			add("ConfigMap", childMap(src, "configMap"), "name")
		}
	}
	for _, c := range append(objectList(pod["initContainers"]), objectList(pod["containers"])...) {
		for _, e := range objectList(c["envFrom"]) {
			add("Secret", childMap(e, "secretRef"), "name")
			add("ConfigMap", childMap(e, "configMapRef"), "name")
		}
		for _, e := range objectList(c["env"]) {
			add("Secret", childMap(childMap(e, "valueFrom"), "secretKeyRef"), "name")
			add("ConfigMap", childMap(childMap(e, "valueFrom"), "configMapKeyRef"), "name")
		}
	}
	return out
}

// objectList is the objects of the list v, nil when v is none.
func objectList(v any) []map[string]any {
	l, _ := v.([]any)
	var out []map[string]any
	for _, it := range l {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// childMap is m's object field f, nil when it is none.
func childMap(m map[string]any, f string) map[string]any {
	c, _ := m[f].(map[string]any)
	return c
}

var gvrCRD = schema.GroupVersionResource{Group: "apiextensions.k8s.io", Version: "v1", Resource: "customresourcedefinitions"}

// addCRDs adds the CRD of every custom resource read whose CRD is not read
// yet: a kind another component installed (Crossplane's EnvironmentConfig)
// must exist before Helm can install the resource. A kind no CRD serves
// (a built-in or aggregated API) has none to add; one the caller may not
// read is left out.
func (o *owned) addCRDs(ctx context.Context, plurals map[string]string) error {
	for _, obj := range slices.Clone(o.objects) {
		u := unstructured.Unstructured{Object: obj}
		group := u.GroupVersionKind().Group
		plural, ok := plurals[group+"/"+u.GetKind()]
		name := plural + "." + group
		key := gvrCRD.GroupResource().String() + "//" + name
		if group == "" || !ok || o.seen[key] {
			continue
		}
		o.seen[key] = true
		crd, err := o.dyn.Resource(gvrCRD).Get(ctx, name, metav1.GetOptions{})
		switch {
		case apierrors.IsNotFound(err):
		case apierrors.IsForbidden(err):
			o.leftOut = append(o.leftOut, gvrCRD.GroupResource().String()+" "+name)
		case err != nil:
			return fmt.Errorf("reading CRD %s: %w", name, err)
		default:
			o.objects = append(o.objects, crd.Object)
		}
	}
	return nil
}

// owned gathers one cluster's read: the objects seen, the kinds Pacto
// writes or was found with and the namespaces its objects live in.
type owned struct {
	ownedRead
	dyn        dynamic.Interface
	seen       map[string]bool
	kinds      map[string]bool
	namespaces map[string]bool
	// releases are the Helm releases (namespace/name) of the pacto-operator
	// chart: what else they installed is Pacto's.
	releases map[string]bool
}

// pactoReleases are the Helm releases of the pacto-operator chart's
// Deployments, none when they cannot be listed.
func pactoReleases(ctx context.Context, dyn dynamic.Interface) map[string]bool {
	out := map[string]bool{}
	l, err := dyn.Resource(schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}).
		List(ctx, metav1.ListOptions{LabelSelector: OwnershipSelectors[1]})
	if err != nil {
		return out
	}
	for _, it := range l.Items {
		out[releaseOf(it)] = true
	}
	return out
}

// releaseOf is the Helm release (namespace/name) that installed it, "" for
// none.
func releaseOf(it unstructured.Unstructured) string {
	a := it.GetAnnotations()
	if a["meta.helm.sh/release-name"] == "" {
		return ""
	}
	return a["meta.helm.sh/release-namespace"] + "/" + a["meta.helm.sh/release-name"]
}

// foreign reports whether it is a Crossplane chart object another Helm
// release installed: not Pacto's.
func (o *owned) foreign(it unstructured.Unstructured) bool {
	l := it.GetLabels()
	return l["app.kubernetes.io/part-of"] == "crossplane" && l["app.kubernetes.io/managed-by"] == "Helm" && !o.releases[releaseOf(it)]
}

// add keeps the items of r that belong in the chart, and the ExternalSecret
// that owns a Secret among them, so the chart reads it from its store.
func (o *owned) add(ctx context.Context, r metav1.APIResource, items []unstructured.Unstructured) error {
	gr := schema.GroupResource{Group: r.Group, Resource: r.Name}.String()
	for _, it := range items {
		key := gr + "/" + it.GetNamespace() + "/" + it.GetName()
		if o.seen[key] || o.foreign(it) {
			continue
		}
		o.seen[key] = true
		o.kinds[gr] = true
		if ns := it.GetNamespace(); ns != "" {
			o.namespaces[ns] = true
		}
		if ref := metav1.GetControllerOf(&it); it.GetKind() == "Secret" && ref != nil && ref.Kind == "ExternalSecret" {
			if err := o.addExternalSecret(ctx, it.GetNamespace(), ref); err != nil {
				return err
			}
		}
		if exported(it) {
			o.objects = append(o.objects, it.Object)
		}
	}
	return nil
}

// addExternalSecret adds the ExternalSecret ref names in ns, once.
func (o *owned) addExternalSecret(ctx context.Context, ns string, ref *metav1.OwnerReference) error {
	gv, err := schema.ParseGroupVersion(ref.APIVersion)
	if err != nil || gv.Group != "external-secrets.io" {
		return nil // ponytail: not External Secrets' kind, so the Secret's owner recreates it
	}
	key := "externalsecrets." + gv.Group + "/" + ns + "/" + ref.Name
	if o.seen[key] {
		return nil
	}
	o.seen[key] = true
	es, err := o.dyn.Resource(gv.WithResource("externalsecrets")).Namespace(ns).Get(ctx, ref.Name, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("reading ExternalSecret %s/%s, which owns a Secret of Pacto's: %w", ns, ref.Name, err)
	}
	if metav1.GetControllerOf(es) == nil {
		o.objects = append(o.objects, es.Object)
	}
	return nil
}

// perNamespace reads r, which the caller may not list cluster-wide, in each
// namespace where Pacto's objects live. A kind Pacto never writes is skipped;
// a cluster-scoped one Pacto writes is left out; a namespace where the caller
// may not list and get it, or none known, is denied.
func (o *owned) perNamespace(ctx context.Context, r metav1.APIResource) error {
	gr := schema.GroupResource{Group: r.Group, Resource: r.Name}.String()
	switch {
	case !o.kinds[gr]:
		return nil
	case !r.Namespaced:
		o.leftOut = append(o.leftOut, gr)
		return nil
	case len(o.namespaces) == 0:
		o.denied = append(o.denied, gr+" (no namespace of Pacto's is known: name them with --pacto-namespace)")
		return nil
	}
	ri := o.dyn.Resource(schema.GroupVersionResource{Group: r.Group, Version: r.Version, Resource: r.Name})
	for _, ns := range slices.Sorted(maps.Keys(o.namespaces)) {
		if !selfCan(ctx, o.dyn, "list", r.Group, r.Name, ns) || !selfCan(ctx, o.dyn, "get", r.Group, r.Name, ns) {
			o.denied = append(o.denied, gr+" in "+ns)
			continue
		}
		items, err := listOwned(ctx, ri.Namespace(ns))
		if err != nil {
			return fmt.Errorf("listing %s in %s: %w", gr, ns, err)
		}
		if err := o.add(ctx, r, items); err != nil {
			return err
		}
	}
	return nil
}

var gvrSelfAccessReview = schema.GroupVersionResource{Group: "authorization.k8s.io", Version: "v1", Resource: "selfsubjectaccessreviews"}

// selfCan asks, with a SelfSubjectAccessReview, whether the caller may verb
// resource of group in ns. A review that fails is no.
func selfCan(ctx context.Context, dyn dynamic.Interface, verb, group, resource, ns string) bool {
	review := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "authorization.k8s.io/v1", "kind": "SelfSubjectAccessReview",
		"spec": map[string]any{"resourceAttributes": map[string]any{"namespace": ns, "verb": verb, "group": group, "resource": resource}}}}
	out, err := dyn.Resource(gvrSelfAccessReview).Create(ctx, review, metav1.CreateOptions{})
	if err != nil {
		return false
	}
	ok, _, _ := unstructured.NestedBool(out.Object, "status", "allowed")
	return ok
}

// exported reports whether it belongs in the chart: not a controller's
// object and not a ServiceAccount token the cluster mints.
func exported(it unstructured.Unstructured) bool {
	if metav1.GetControllerOf(&it) != nil {
		return false
	}
	t, _, _ := unstructured.NestedString(it.Object, "type")
	return it.GetKind() != "Secret" || t != "kubernetes.io/service-account-token"
}

// listOwned lists ri through every ownership selector, page by page.
func listOwned(ctx context.Context, ri dynamic.ResourceInterface) ([]unstructured.Unstructured, error) {
	var out []unstructured.Unstructured
	for _, sel := range OwnershipSelectors {
		opts := metav1.ListOptions{LabelSelector: sel, Limit: 500}
		for {
			l, err := ri.List(ctx, opts)
			if err != nil {
				return nil, err
			}
			out = append(out, l.Items...)
			if opts.Continue = l.GetContinue(); opts.Continue == "" {
				break
			}
		}
	}
	return out, nil
}

// preferredResources lists the kinds a cluster serves, at the version it
// prefers (a discovery client).
type preferredResources interface {
	ServerPreferredResources() ([]*metav1.APIResourceList, error)
}

// exportClientsFn is sys.exportClients, or exportClients when unset. It
// lives outside env to keep env under the cyclomatic budget.
func (s *Service) exportClientsFn() func(*rest.Config) (dynamic.Interface, preferredResources, error) {
	if s.sys.exportClients != nil {
		return s.sys.exportClients
	}
	return exportClients
}

// kubeContextsFn is sys.kubeContexts, or k8sclient.KubeContexts when unset.
func (s *Service) kubeContextsFn() func() []string {
	if s.sys.kubeContexts != nil {
		return s.sys.kubeContexts
	}
	return k8sclient.KubeContexts
}

// exportClients are the clients one export read uses: a copy of cfg with
// room for one list per kind and selector.
func exportClients(cfg *rest.Config) (dynamic.Interface, preferredResources, error) {
	c := rest.CopyConfig(cfg)
	c.QPS, c.Burst, c.Timeout = 50, 100, 30*time.Second
	dyn, err := dynamic.NewForConfig(c)
	if err != nil {
		return nil, nil, err
	}
	disc, err := discovery.NewDiscoveryClientForConfig(c)
	return dyn, disc, err
}

// ExportPushOptions say where pacto export helm --push writes and how it
// signs.
type ExportPushOptions struct {
	// Ref is oci://<registry>/<path>; the chart goes to <path>/<name>,
	// tagged with its version, as helm push writes it.
	Ref    string
	Signer publish.Signer
	Verify publish.BundleVerifier
}

// ExportPushResult is where the chart went, its audit record and everyone
// who exported it.
type ExportPushResult struct {
	Ref    string   `json:"ref"`
	Digest string   `json:"digest"`
	Record string   `json:"record"`
	Actors []string `json:"actors"`
}

// exportRecord is the body of the export's audit record.
type exportRecord struct {
	Action       string                `json:"action"`
	Actor        string                `json:"actor"`
	Object       string                `json:"object"`
	Version      string                `json:"version"`
	Clusters     []string              `json:"clusters"`
	Missing      []chartexport.Missing `json:"missing,omitempty"`
	AsOf         time.Time             `json:"asOf"`
	Completeness fleet.Completeness    `json:"completeness"`
}

// PushExport pushes res as an OCI Helm chart, signs it, checks the
// signature and attaches the audit record the audit log reads.
func (s *Service) PushExport(ctx context.Context, res *ExportHelmResult, opts ExportPushOptions) (*ExportPushResult, error) {
	if r := validation.ChartRepoRefusal("--push", opts.Ref); r != nil {
		return nil, r
	}
	loc := strings.TrimPrefix(strings.TrimSpace(opts.Ref), "oci://")
	repo := strings.TrimRight(loc, "/") + "/" + res.Name
	art, _ := publish.ChartArtifact(chartexport.Package(res.Chart), nil) // Package always writes Chart.yaml
	reg := s.env().publishRegistry()
	digest, err := reg.Write(ctx, repo, art)
	if err == nil {
		err = reg.Tag(ctx, repo, digest, res.Version)
	}
	if err != nil {
		return nil, fmt.Errorf("pushing the chart to %s: %w", repo, err)
	}
	if err := publish.VerifyDigest(ctx, reg, opts.Verify, repo, digest); err != nil {
		err = publish.SignDigest(ctx, reg, opts.Signer, repo, digest)
		if err == nil {
			err = publish.VerifyDigest(ctx, reg, opts.Verify, repo, digest)
		}
		if err != nil {
			return nil, fmt.Errorf("pushed %s@%s, but signing it failed: %w; run the export again to sign it", repo, digest, err)
		}
	}
	// One record per chart digest: pushing the same chart again adds the
	// exporter to that record's actors (a referrer of the record naming them)
	// when they are not there yet.
	recs, err := reg.Referrers(ctx, repo, digest, ExportRecordType)
	if err != nil {
		return nil, fmt.Errorf("pushed and signed %s@%s, but reading its export records failed: %w", repo, digest, err)
	}
	out := &ExportPushResult{Ref: repo + ":" + res.Version, Digest: digest}
	subject := digest
	if len(recs) > 0 {
		out.Record, subject = recs[0], recs[0]
		if out.Actors, err = exportActors(ctx, reg, repo, recs[0]); err != nil {
			return nil, fmt.Errorf("pushed and signed %s@%s, but reading who exported it failed: %w", repo, digest, err)
		}
		if slices.Contains(out.Actors, res.Actor) {
			return out, nil
		}
	}
	body, _ := json.Marshal(exportRecord{Action: "exported", Actor: res.Actor, Object: exportedObject, Version: res.Version,
		Clusters: res.Clusters, Missing: res.Missing, AsOf: res.AsOf, Completeness: res.Completeness})
	record, err := publish.AttachRecord(ctx, reg, repo, subject, ExportRecordType, body,
		ociindex.Record(ociindex.NoOwner, map[string]string{ociindex.AnnAction: "exported", ociindex.AnnActor: res.Actor, ociindex.AnnObject: exportedObject})) // the fleet export is the platform's, no team's
	if err != nil {
		return nil, fmt.Errorf("pushed and signed %s@%s, but recording the export failed: %w", repo, digest, err)
	}
	out.Record = cmp.Or(out.Record, record)
	out.Actors = append(out.Actors, res.Actor)
	return out, nil
}

// exportActors are who exported the chart whose export record is rec: the
// record's actor, then the actor of each referrer of the record that added
// a later exporter.
func exportActors(ctx context.Context, reg publish.Registry, repo, rec string) ([]string, error) {
	added, err := reg.Referrers(ctx, repo, rec, ExportRecordType)
	if err != nil {
		return nil, err
	}
	var actors []string
	for _, r := range append([]string{rec}, added...) {
		_, ann, err := reg.Layer(ctx, repo, r)
		if err != nil {
			return nil, err
		}
		if a := ann[ociindex.AnnActor]; !slices.Contains(actors, a) {
			actors = append(actors, a)
		}
	}
	return actors, nil
}

// detectionSelector selects the operator's <release>-detected ConfigMap.
const detectionSelector = "app.kubernetes.io/part-of=pacto,app.kubernetes.io/component=detection"

// FindDetection is the k8s:<namespace>/<name> reference of the one operator
// detection dyn's cluster holds, read cluster-wide or, when the caller may
// not, in each of namespaces; "" when it holds none the caller may read.
// Several installations refuse: the caller names one with --detected.
func FindDetection(ctx context.Context, dyn dynamic.Interface, namespaces []string) (string, error) {
	cm := dyn.Resource(schema.GroupVersionResource{Version: "v1", Resource: "configmaps"})
	opts := metav1.ListOptions{LabelSelector: detectionSelector}
	var found []string
	add := func(l *unstructured.UnstructuredList) {
		for _, it := range l.Items {
			found = append(found, "k8s:"+it.GetNamespace()+"/"+it.GetName())
		}
	}
	l, err := cm.List(ctx, opts)
	switch {
	case err == nil:
		add(l)
	case !apierrors.IsForbidden(err):
		return "", fmt.Errorf("listing the operator's detections: %w", err)
	default:
		for _, ns := range namespaces {
			l, err := cm.Namespace(ns).List(ctx, opts)
			switch {
			case err == nil:
				add(l)
			case !apierrors.IsForbidden(err):
				return "", fmt.Errorf("listing the operator's detections in %s: %w", ns, err)
			}
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	slices.Sort(found)
	return "", fmt.Errorf("the hub holds %d operator detections (%s): name one with --detected", len(found), strings.Join(found, ", "))
}

// KeyedExportSigning is how pacto export helm --sign-key signs a pushed
// chart with kp, and the verifier that checks the signature it wrote: the
// signer is made here, in the engine, never by the command.
func KeyedExportSigning(kp *signing.Keypair) (publish.Signer, publish.BundleVerifier) {
	return signing.Keyed(kp, ""), publish.PolicyVerifier(signing.Policy{Key: kp.GetPublicKey()})
}
