package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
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

	"github.com/trianalab/pacto/v4/internal/authn"
	"github.com/trianalab/pacto/v4/pkg/chartexport"
	"github.com/trianalab/pacto/v4/pkg/fleet"
	"github.com/trianalab/pacto/v4/pkg/publish"
	"github.com/trianalab/pacto/v4/pkg/refusal"
)

// OwnershipSelectors are the label selectors that name what Pacto installed
// and governs: what the operator and the recorder apply, what the chart
// installs, what carries part-of pacto and the Stages Pacto manages. The
// export lists each kind once per selector; it never reads a kind whole.
var OwnershipSelectors = []string{
	"app.kubernetes.io/managed-by in (pacto-operator,pacto-delivery-recorder)",
	"app.kubernetes.io/managed-by=Helm,app.kubernetes.io/name in (pacto-operator,pacto-operator-delivery)",
	"app.kubernetes.io/part-of=pacto",
	"delivery.pacto.trianalab.io/managed-by=pacto",
}

// exportSkippedKinds are runtime state a reinstall recreates: Pacto's
// controllers write them again, so the chart never carries them.
var exportSkippedKinds = map[string]bool{"Event": true, "Lease": true, "Pod": true, "ReplicaSet": true, "ControllerRevision": true,
	"EndpointSlice": true, "Endpoints": true, "NodeRuntimeObservation": true}

// The annotations of the export's audit record: the shared action, actor
// and object keys every audit reader classifies a referrer by.
const (
	AnnAction        = "io.pacto.action"
	AnnActor         = "io.pacto.actor"
	AnnObject        = "io.pacto.object"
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
// umbrella chart. A cluster the caller may not read in full refuses with
// ExportNeedsPerson; one that cannot be read refuses with
// ExportClusterUnreachable unless AllowPartial.
func (s *Service) ExportHelm(ctx context.Context, opts ExportHelmOptions) (*ExportHelmResult, error) {
	res := &ExportHelmResult{Actor: "unknown", AsOf: s.env().now().UTC(), Completeness: fleet.CompletenessComplete}
	var clusters []chartexport.Cluster
	var missing []chartexport.Missing
	var denied []string
	matched := false
	for _, e := range s.ResolveK8sContexts(ctx, true, opts.Contexts) {
		name := cmp.Or(e.ClusterName(), "hub")
		if e.Alias != "" || (opts.Cluster != "" && opts.Cluster != name && opts.Cluster != e.Name) {
			continue
		}
		matched = true
		read, err := s.readOwnedCluster(ctx, e, res, len(clusters) == 0 && len(missing) == 0)
		if err != nil {
			missing = append(missing, chartexport.Missing{Name: name, Reason: err.Error()})
			continue
		}
		for _, d := range read.denied {
			denied = append(denied, name+": "+d)
		}
		clusters = append(clusters, chartexport.Cluster{Name: name, Objects: read.objects})
	}
	switch {
	case !matched:
		return nil, refusal.New(refusal.ArgumentInvalid, "--cluster", "no context reaches cluster "+opts.Cluster+": name it with --context")
	case len(denied) > 0:
		return nil, refusal.New(refusal.ExportNeedsPerson, "--context",
			"your credentials may not list "+strings.Join(denied, ", ")+", so the chart would leave out what Pacto owns there")
	case len(missing) > 0 && !opts.AllowPartial:
		var why []string
		for _, m := range missing {
			why = append(why, m.Name+": "+m.Reason)
		}
		return nil, refusal.New(refusal.ExportClusterUnreachable, "--context", "could not read "+strings.Join(why, "; "))
	case len(missing) > 0:
		res.Completeness = fleet.CompletenessPartial
	}
	res.Chart = chartexport.Render(opts.Name, opts.Version, clusters, missing)
	return res, nil
}

// ownedRead is what one cluster holds of Pacto's and the kinds the caller
// may not list.
type ownedRead struct {
	objects []map[string]any
	denied  []string
}

// readOwnedCluster reads entry e; the first cluster read (the hub unless
// --cluster names another) also says who the caller is, for the audit record.
func (s *Service) readOwnedCluster(ctx context.Context, e K8sEntry, res *ExportHelmResult, first bool) (ownedRead, error) {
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
	return readOwned(ctx, dyn, disc)
}

// readOwned lists every listable kind the cluster serves through each
// ownership selector, once per object, leaving out runtime state and what a
// controller owns (its owner recreates it).
func readOwned(ctx context.Context, dyn dynamic.Interface, disc preferredResources) (ownedRead, error) {
	lists, err := disc.ServerPreferredResources()
	if err != nil {
		return ownedRead{}, fmt.Errorf("discovering the kinds it serves: %w", err)
	}
	var out ownedRead
	seen := map[string]bool{}
	for _, l := range lists {
		gv, _ := schema.ParseGroupVersion(l.GroupVersion) // discovery names valid group versions
		for _, r := range l.APIResources {
			if strings.Contains(r.Name, "/") || !slices.Contains(r.Verbs, "list") || exportSkippedKinds[r.Kind] {
				continue
			}
			gvr := gv.WithResource(r.Name)
			items, err := listOwned(ctx, dyn.Resource(gvr))
			switch {
			case apierrors.IsForbidden(err):
				out.denied = append(out.denied, strings.TrimSuffix(r.Name+"."+gv.Group, "."))
				continue
			case err != nil:
				return ownedRead{}, fmt.Errorf("listing %s: %w", r.Name, err)
			}
			for _, it := range items {
				key := gvr.GroupResource().String() + "/" + it.GetNamespace() + "/" + it.GetName()
				if !seen[key] && exported(it) {
					seen[key] = true
					out.objects = append(out.objects, it.Object)
				}
			}
		}
	}
	return out, nil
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
func listOwned(ctx context.Context, ri dynamic.NamespaceableResourceInterface) ([]unstructured.Unstructured, error) {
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

// ExportPushResult is where the chart went and its audit record.
type ExportPushResult struct {
	Ref    string `json:"ref"`
	Digest string `json:"digest"`
	Record string `json:"record"`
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
	loc, ok := strings.CutPrefix(opts.Ref, "oci://")
	if !ok || loc == "" || hasTagOrDigest(loc) {
		return nil, refusal.New(refusal.ArgumentInvalid, "--push", opts.Ref+" is no oci://<registry>/<path> without a tag or digest: the chart is pushed as <path>/"+res.Name+":"+res.Version)
	}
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
	body, _ := json.Marshal(exportRecord{Action: "exported", Actor: res.Actor, Object: exportedObject, Version: res.Version,
		Clusters: res.Clusters, Missing: res.Missing, AsOf: res.AsOf, Completeness: res.Completeness})
	record, err := publish.AttachRecord(ctx, reg, repo, digest, ExportRecordType, body,
		map[string]string{AnnAction: "exported", AnnActor: res.Actor, AnnObject: exportedObject})
	if err != nil {
		return nil, fmt.Errorf("pushed and signed %s@%s, but recording the export failed: %w", repo, digest, err)
	}
	return &ExportPushResult{Ref: repo + ":" + res.Version, Digest: digest, Record: record}, nil
}
