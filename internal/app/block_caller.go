package app

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"

	"k8s.io/client-go/discovery"
	"k8s.io/client-go/dynamic"

	"github.com/trianalab/pacto/v5/internal/authn"
	"github.com/trianalab/pacto/v5/internal/fleetsrc"
	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/delivery"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"github.com/trianalab/pacto/v5/pkg/kubecluster"
	"github.com/trianalab/pacto/v5/pkg/refusal"
	"github.com/trianalab/pacto/v5/pkg/validation"
)

// What a block change reads before it plans (go-internal-05): the one caller
// builder pacto block plan, pacto_block_plan and the dashboard share.

// BackstageTokenEnv holds the Backstage catalog reader token: never a flag,
// so it stays out of argv.
const BackstageTokenEnv = "PACTO_BACKSTAGE_TOKEN"

// NewBlockCaller is the BlockCaller change c runs with, reading the cluster
// through dyn (nil reads none: the ambient one on this machine, or an HTTP
// caller's own): req with the cluster client and, for a template accepted as
// a golden path, the template read from its catalog; a golden-path start
// creates with the keys run.Key names and the allowed lists of req.Detected,
// a detection not read whole said on warn, and the facts of the installation
// --detected names. pacto block plan, pacto_block_plan and the dashboard
// share it.
func NewBlockCaller(ctx context.Context, svc *Service, req DeclareRequest, c block.Change, run RunTrust, warn io.Writer, dyn dynamic.Interface) (BlockCaller, error) {
	var err error
	req.Dynamic = dyn
	joins := producerJoins(c, dyn, req.Registry)
	if n := c.Start.Name(); n == "golden-path" || n == "upgrade-origin" {
		if req.Create, err = goldenPathCreate(ctx, warn, svc, cmp.Or(run.Key, req.DeliveryTrust), req.Detected); err != nil {
			return BlockCaller{}, err
		}
	}
	if req.Proposed, err = workloadProposals(ctx, svc, req, c); err != nil {
		return BlockCaller{}, err
	}
	if c.Kind == block.KindGoldenPath && c.Start.Name() == "inferred" && req.Registry != "" {
		subject := "template:" + c.Start.Inferred.Repo
		if req.Template, err = svc.InferredTemplate(ctx, req.BackstageURL, os.Getenv(BackstageTokenEnv), subject); err != nil {
			return BlockCaller{}, err
		}
	}
	bc := BlockCaller{Declare: req, RunTrust: run, Seen: &BlockSeen{}, Joins: joins}
	if req.Detected != "" {
		// The trust list the import and catalog starts judge publishers by,
		// read the same on every surface.
		bc.Facts = InstallationFacts(svc.InstallationConfig(req.Detected)(ctx))
	}
	if c.Kind == block.KindEnvironmentOffering && dyn != nil {
		// ponytail: the default delivery namespace; take --delivery-namespace when a hub moves it.
		// Its trust judges the revisions the plan reads as the promoter does: under
		// the installation's publisher config, verified with --trusted-root.
		bc.Delivery = &Delivery{Dynamic: dyn, PolicyNamespace: delivery.PolicyNamespace, Policy: delivery.DefaultClassPolicy(),
			Detected: req.Detected, TrustedRoot: req.Signing.TrustedRoot, Now: time.Now}
	}
	if c.Kind == block.KindSettings {
		return bc, settingsCaller(ctx, svc, req, &bc)
	}
	if c.Kind == block.KindStage {
		bc.Objects = dyn // whether a Stage of this name was written by hand
	}
	return bc, installedPlatform(ctx, svc, c, &bc)
}

// callerNeed is what a change of one kind reads, beyond the kernel, before
// it plans (go-internal-05: one table instead of a kind switch per read).
type callerNeed struct {
	// cluster is why it reads the ambient cluster; detected is why it does
	// only under a k8s: detection.
	cluster, detected string
	// joins: it reads the hub's members; platform: it is checked against the
	// installed platform map and gate types.
	joins, platform bool
}

// callerNeeds is the callerNeed of every kind that reads more than the kernel.
var callerNeeds = map[block.Kind]callerNeed{
	block.KindProducer:      {cluster: "resolving the producer's members", joins: true},
	block.KindClusterMember: {cluster: "reading the hub's members", joins: true},
	block.KindSettings:      {detected: "reading who applies the release of "},
	block.KindLadder:        {platform: true},
	block.KindPolicy:        {platform: true},
	block.KindPlacement:     {platform: true},
}

// ClusterNeed is why change c reads the ambient cluster, "" when it reads
// none.
func ClusterNeed(c block.Change, req DeclareRequest) string {
	k8s := strings.HasPrefix(req.Detected, "k8s:")
	n := callerNeeds[c.Kind]
	switch {
	case c.Start.Name() == "workload" && req.Dir == "":
		return "planning a workload"
	case c.Start.Name() == "inferred" && k8s:
		return "reading the detection " + req.Detected
	case n.detected != "" && k8s:
		return n.detected + req.Detected
	}
	return n.cluster
}

// producerJoins is how a producer or cluster-member change c reads the
// hub's members through dyn, nil for any other change or with no cluster.
func producerJoins(c block.Change, dyn dynamic.Interface, registry string) *JoinOptions {
	if !callerNeeds[c.Kind].joins || dyn == nil {
		return nil
	}
	return &JoinOptions{Resolve: func(ctx context.Context) (JoinOptions, error) {
		return JoinsOn(ctx, dyn, registry, "", delivery.PolicyNamespace)
	}}
}

// settingsCaller fills bc for a settings plan: a lowering of the write
// scale hands what Pacto manages over first (the kernel's inventory says
// what that is, or that it cannot tell), and a detected release adds its
// live values for the declared-versus-live drift.
func settingsCaller(ctx context.Context, svc *Service, req DeclareRequest, bc *BlockCaller) error {
	k := svc.BlockKernel()
	bc.Managed = func(ctx context.Context) (block.TouchedPage, error) {
		return k.Touched(ctx, block.ListQuery{Relation: block.RelationManaged})
	}
	if !strings.HasPrefix(req.Detected, "k8s:") || req.Dynamic == nil {
		return nil
	}
	var err error
	if bc.Release, err = PactoRelease(ctx, req.Dynamic, req.Detected); err == nil {
		if rel := bc.Release.Labels["app.kubernetes.io/instance"]; rel != "" {
			// ponytail: a release Pacto cannot read (no rights on its
			// Secrets) shows no drift rather than refusing the plan.
			bc.Live, _ = ReadLiveValues(ctx, req.Dynamic, bc.Release.Namespace, rel)
		}
	}
	return err
}

// installedPlatform fills bc with what the installation published under
// c's registry that a ladder or gate plan is checked against: the platform
// map and the gate types, and for a service the map its NetworkPolicies
// render by. Nothing is read without a registry.
// ponytail: an offering plan still reads no map (its availability per
// environment stays unjudged); read it here once offering plans run
// against a reachable registry everywhere.
func installedPlatform(ctx context.Context, svc *Service, c block.Change, bc *BlockCaller) error {
	if c.Kind == block.KindPlacement {
		bc.OpenAPI, bc.Objects = placementOpenAPI(placementCluster(c)), placementObjects(placementCluster(c))
	}
	if c.Kind == block.KindService {
		serviceMap(ctx, svc, c, bc)
		return nil
	}
	if c.Registry == "" || !readsPlatform(c) {
		return nil
	}
	var err error
	if bc.Map, bc.MapBase, err = svc.InstalledMap(ctx, c.Registry); err == nil {
		bc.Gates, err = svc.InstalledGates(ctx, c.Registry)
	}
	if err == nil && bc.Map == nil && c.Kind == block.KindPolicy {
		bc.Map = &block.PlatformMap{} // none published: no ladder step references the gate
	}
	return err
}

// serviceMap fills bc with the platform map published under c's registry
// (the caller's when c names none), the environments a service's
// NetworkPolicies render in: a map that does not read leaves every
// environment allowing all, as with none.
func serviceMap(ctx context.Context, svc *Service, c block.Change, bc *BlockCaller) {
	if reg := cmp.Or(c.Registry, bc.Declare.Registry); reg != "" && svc != nil { // a dashboard test runs with no service
		bc.Map, bc.MapBase, _ = svc.InstalledMap(ctx, reg)
	}
}

// readsPlatform reports whether change c is checked against the installed
// platform map and gate types: a ladder, gate or placement, or a golden path
// that names a ladder.
func readsPlatform(c block.Change) bool {
	return callerNeeds[c.Kind].platform || c.Kind == block.KindGoldenPath && c.Edit != nil && c.Edit.Values["ladder"] != nil
}

// workloadProposals are, for a workload start with --backstage-url, the
// owner and domain the catalog reports for the workload: the fields its
// declaration proposes.
func workloadProposals(ctx context.Context, svc *Service, req DeclareRequest, c block.Change) ([]ProposedField, error) {
	if c.Start.Name() != "workload" || req.BackstageURL == "" {
		return nil, nil
	}
	_, name := path.Split(*c.Start.Workload)
	return svc.CatalogProposals(ctx, req.BackstageURL, os.Getenv(BackstageTokenEnv), name)
}

// goldenPathCreate is what a golden-path start creates with: the template
// keys --trust-key (or $PACTO_DELIVERY_TRUST) names, as pacto init --from reads
// them, and the allowed lists of the detection --detected names.
func goldenPathCreate(ctx context.Context, warn io.Writer, svc *Service, trustRef, detected string) (*CreateFrom, error) {
	trust, err := TemplateTrust(trustRef)
	if err != nil {
		return nil, refusal.New(refusal.ArgumentInvalid, "--trust-key", err.Error())
	}
	create := &CreateFrom{Trust: trust}
	if detected != "" {
		create.AllowedFor = detectedAllowed(ctx, warn, detected, svc.InstallationConfig(detected))
	}
	return create, nil
}

// detectedAllowed is, for every environment, the allowed lists of the one
// installation the detection cfg reads: nil when it is not read whole or
// advertises none, so the gate checks the values at plan. A detection not
// read whole is said on w, with why: the person named it.
func detectedAllowed(ctx context.Context, w io.Writer, ref string, cfg func(context.Context) (*fleet.InstallationDeclared, fleet.SourceState)) func(string) *validation.AllowedLists {
	var lists *validation.AllowedLists
	d, st := cfg(ctx)
	if d != nil && st.Status == fleet.SourceAvailable {
		lists = d.Allowed
	} else {
		why := string(st.Status)
		if st.Error != nil {
			why += ": " + st.Error.Message
		}
		_, _ = fmt.Fprintf(w, "--detected %s was not read whole (%s): its allowed lists are unchecked here and the Stage gate checks them\n", ref, cmp.Or(why, "nothing read"))
	}
	return func(string) *validation.AllowedLists { return lists }
}

// placementCluster is the cluster member the placement c plans targets,
// "" when it names none.
func placementCluster(c block.Change) string {
	if c.Edit == nil {
		return ""
	}
	t, _ := c.Edit.Values["target"].(map[string]any)
	s, _ := t["cluster"].(string)
	return s
}

// placementObjects is the dynamic client of the kubeconfig context named
// like the target cluster, which a placement's objects are compared with;
// nil when no such context is configured, which leaves the drift unknown.
func placementObjects(cluster string) dynamic.Interface {
	if cluster == "" {
		return nil
	}
	var dyn *dynamic.DynamicClient
	cfg, err := k8sclient.ConfigFor(cluster)
	if err == nil {
		dyn, err = dynamic.NewForConfig(cfg)
	}
	if err != nil {
		return nil
	}
	return dyn
}

// placementOpenAPI reads the OpenAPI v3 of the kubeconfig context named
// like the target cluster, which a placement's limits are judged against;
// nil when no such context is configured, which leaves them unchecked.
func placementOpenAPI(cluster string) block.OpenAPIReader {
	if cluster == "" {
		return nil
	}
	var dc *discovery.DiscoveryClient
	cfg, err := k8sclient.ConfigFor(cluster)
	if err == nil {
		dc, err = discovery.NewDiscoveryClientForConfig(cfg)
	}
	if err != nil {
		return nil
	}
	return func(_ context.Context, path string) ([]byte, error) {
		paths, err := dc.OpenAPIV3().Paths()
		if err != nil {
			return nil, err
		}
		gv, ok := paths[path]
		if !ok {
			return nil, fmt.Errorf("cluster %s serves no %s", cluster, path)
		}
		return gv.Schema("application/json")
	}
}

// TemplateTrust reads the trust config a golden path is verified with. A bare
// PEM key given to --trust is a template key for every repository, since the
// flag says what it is for; one in $PACTO_DELIVERY_TRUST stays a record key.
func TemplateTrust(flag string) (*delivery.TrustConfig, error) {
	t, err := DeliveryTrust(flag)
	if err != nil || t == nil || flag == "" {
		return t, err
	}
	raw, _ := os.ReadFile(flag) // ponytail: DeliveryTrust just read it
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("-----BEGIN")) {
		t.Keys[0].Role = delivery.RoleTemplate
	}
	return t, nil
}

// JoinsOn are how the hub dyn reaches reads its joins, asking with dyn's
// credentials and reading its approver signers in policyNS.
func JoinsOn(ctx context.Context, dyn dynamic.Interface, registry, detected, policyNS string) (JoinOptions, error) {
	hub, err := kubecluster.ID(ctx, dyn)
	if err != nil {
		return JoinOptions{}, err
	}
	repo := targetsRepository(registry)
	if repo == "" && detected != "" {
		if repo, err = AdvertisedTargets(ctx, dyn, detected, time.Now); err != nil {
			return JoinOptions{}, err
		}
	}
	d := &Delivery{Dynamic: dyn, PolicyNamespace: policyNS, Now: time.Now}
	opts := JoinOptions{Repository: repo, Hub: hub, Authorize: authn.SubjectAccessReview(dyn), Delivery: d,
		Provisioned: HubProvisioned(d, hub)}
	if detected != "" {
		opts.Candidates = fleetsrc.ClustersReader(dyn, detected, time.Now)
		opts.Member = AdvertisedMember(ctx, dyn, detected, time.Now)
	}
	return opts, nil
}

// targetsRepository is the pacto-targets repository of registry, which
// may name it already; "" for none.
func targetsRepository(registry string) string {
	registry = strings.TrimSuffix(strings.TrimPrefix(registry, "oci://"), "/")
	if registry == "" || strings.HasSuffix(registry, "/"+delivery.TargetSnapshotRepository) {
		return registry
	}
	return registry + "/" + delivery.TargetSnapshotRepository
}
