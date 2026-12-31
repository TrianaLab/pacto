package app

import (
	"context"
	"crypto/rand"
	"fmt"
	"github.com/trianalab/pacto/v5/pkg/fleet"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"oras.land/oras-go/v2/registry/remote"

	"github.com/trianalab/pacto/v5/internal/k8sclient"
	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contractview"
	"github.com/trianalab/pacto/v5/pkg/deliveryrecord"
	"github.com/trianalab/pacto/v5/pkg/doc"
	"github.com/trianalab/pacto/v5/pkg/graph"
	"github.com/trianalab/pacto/v5/pkg/lock"
	"github.com/trianalab/pacto/v5/pkg/oci"
	"github.com/trianalab/pacto/v5/pkg/publish"
)

// Service is the application service container. It holds injected dependencies
// and provides methods for each CLI command.
type Service struct {
	BundleStore  oci.BundleStore
	PluginRunner PluginRunner
	// Availability, when set, replaces the platform map's offerings per
	// environment of each ladder; nil reads the map the caller read, or the
	// one published under the caller's registry.
	Availability func(context.Context) (block.Availability, error)
	// Version is the running CLI version, recorded into pacto.lock provenance.
	// Empty reads as "dev".
	Version string
	// GitCommit is the commit the running CLI was built from; empty when
	// the build did not record one.
	GitCommit string
	// ExternalCatalogRef is the organization external catalog every local
	// completion merges over the default, as oci://REPOSITORY@sha256:DIGEST
	// (pacto init --external-catalog, PACTO_EXTERNAL_CATALOG). Empty is the
	// default catalog alone.
	ExternalCatalogRef string
	// OwnerPolicyPath is the mounted owner policy a server reads (the
	// dashboard's PACTO_DASHBOARD_OWNER_POLICY, the HTTP MCP server's
	// --owner-policy). Empty reads the policy from the signed target
	// snapshots beside the registry.
	OwnerPolicyPath string
	// TrustPath is the delivery trust config the process was given (a
	// command's --trust or --delivery-trust); empty reads
	// $PACTO_DELIVERY_TRUST. Every owner-policy read of the process (the
	// fleet list, the binding base, the provision plan) verifies the target
	// snapshots with it, so they read one policy.
	TrustPath string
	// BlockRender renders a block's fixtures against its committed golden
	// for suite check 9 (gencatalogpack's crossplane render); nil leaves
	// the check not run.
	BlockRender block.RenderFunc
	// RegistryIndex makes the fleet's registry sources read a repository's
	// tags through one shared registry index (pkg/ociindex) over the
	// environment's credentials, synced by delta, instead of listing it on
	// every build. The pacto binary sets it; a Service over a test store
	// leaves it off and lists through its store.
	RegistryIndex bool

	// sys holds the side effects the methods reach for; read it through env.
	sys sysDeps
	// catalogs remembers the external catalog checks and pulls across builds.
	catalogs catalogLoader
	// fleetState is what the fleet build remembers across builds.
	fleetState
}

// fleetState holds the caches the operational-graph build reads through: the
// fleet sub-service of Service. Its zero value is ready, so a Service built as
// a struct literal has it; the methods that orchestrate a build stay on
// Service because they read its exported dependencies.
type fleetState struct {
	// snapshots remembers the target snapshot bundles read across builds.
	snapshots targetSnapshotCache
	// policyMarks is, per cluster, the newest asOf of a target snapshot
	// whose owner policy counted: an older one never counts after it.
	policyMarks asOfMarks
	// acceptedMarks is, per repository, the newest version this machine
	// judged accepted (marks): no edit starts below it, whatever the
	// registry lists.
	acceptedMarks fleet.AcceptedMarks
	// joinRecords remembers the cluster join records read across builds, and
	// those that never verify.
	joinRecords deliveryrecord.Reader
	// joinVerdicts remembers, for a minute, whether a user may approve a
	// member.
	joinVerdicts joinVerdictCache
	// indexListings remembers organization index reads and, with no cache
	// directory, their entries.
	indexListings indexMemo
	// registryListings remembers registry discovery listings and the kinds
	// of the bundles they classified.
	registryListings registryMemo
	// contributionsVerified remembers which contributed digests a
	// producer's key verified, across builds.
	contributionsVerified verifiedMemo
	// k8sLast remembers, per kubeconfig context, the last cluster identity
	// and the last collection of each live source read through it, so a
	// long-running process serves an unreachable cluster stale.
	k8sLast sync.Map
	// revisions is the registry index the fleet's registry sources read
	// tags through, so a long-running process syncs it by delta.
	revisions revisionIndex
}

// sysDeps are the clock, filesystem, entropy and network the Service touches. A
// nil field is the production default, so a Service built as a struct literal
// behaves like one from NewService; a test sets fields on its own Service.
type sysDeps struct {
	// keyIsPerson reads a key signer as a person in block.Decide: a test
	// seam standing in for a person's Sigstore login, which no offline
	// test can run. Never set outside tests.
	keyIsPerson bool
	writeFile   func(name string, data []byte, perm os.FileMode) error
	rename      func(oldpath, newpath string) error
	mkdirTemp   func(dir, pattern string) (string, error)
	absPath     func(path string) (string, error)
	now         func() time.Time
	rand        io.Reader
	generateDoc func(*contractview.ServiceDetails, *graph.Result) (string, error)
	marshalLock func(*lock.Lock) ([]byte, error)
	// newK8s builds the client of one kubeconfig context, "" the current one.
	newK8s func(context string) (k8sclient.K8sClient, error)
	// contextConfig is the config of one kubeconfig context, "" the current
	// one; its server and CA tell two clusters with one id apart.
	contextConfig func(context string) (*rest.Config, error)
	// newDynamic builds the client a k8s: detection ref is read with.
	newDynamic func() (dynamic.Interface, error)
	// exportClients builds the clients pacto export helm reads a cluster with.
	exportClients func(*rest.Config) (dynamic.Interface, preferredResources, error)
	// kubeContexts lists the kubeconfig's context names, for the export to
	// find the one that reaches a member.
	kubeContexts func() []string
	kubeContext  func() string
	// snapshotTimeout bounds one target snapshot resolution; zero is
	// delivery.TargetSnapshotReadTimeout.
	snapshotTimeout time.Duration
	// readinessTimeout bounds ONE Evidence Server readiness preflight; zero is
	// defaultReadinessTimeout.
	readinessTimeout time.Duration
	// httpClient posts evidence envelopes.
	httpClient *http.Client
	// run runs the program publish hands work to (docker buildx).
	run runner
	// lookPath finds the program a publish build runs.
	lookPath func(file string) (string, error)
	// scanPath finds the SBOM generators and scanners publish runs.
	scanPath func(file string) (string, error)
	// publishRegistry is the registry publish reads and writes.
	publishRegistry func() publish.Registry
	// refusalRepo opens a contract registry repository with the CLI's
	// credentials: the refusal store and the organization index.
	refusalRepo func(path string) (*remote.Repository, error)
	// statsRepo opens the stats repository run records are read from.
	statsRepo func(path string) (*remote.Repository, error)
	// login is the person's interactive Sigstore login `pacto block publish` signs with.
	login func(context.Context, declareLogin) (string, error)
	// droppedInUse is the composite resources of the cluster dyn reads that
	// name a Composition the Configuration installed and pkg no longer
	// ships; nil reads them through the producer package reader.
	droppedInUse func(ctx context.Context, dyn dynamic.Interface, configuration, pkg string) ([]string, error)
}

// env is sys with every unset field at its production default.
func (s *Service) env() sysDeps {
	d := s.sys
	if d.writeFile == nil {
		d.writeFile = os.WriteFile
	}
	if d.rename == nil {
		d.rename = os.Rename
	}
	if d.mkdirTemp == nil {
		d.mkdirTemp = os.MkdirTemp
	}
	if d.absPath == nil {
		d.absPath = filepath.Abs
	}
	if d.now == nil {
		d.now = time.Now
	}
	if d.rand == nil {
		d.rand = rand.Reader
	}
	if d.generateDoc == nil {
		d.generateDoc = doc.Generate
	}
	if d.marshalLock == nil {
		d.marshalLock = (*lock.Lock).Marshal
	}
	if d.newK8s == nil {
		d.newK8s = k8sclient.NewGoClientFor
	}
	if d.contextConfig == nil {
		d.contextConfig = k8sclient.ConfigFor
	}
	if d.newDynamic == nil {
		d.newDynamic = k8sclient.NewDynamic
	}
	if d.kubeContext == nil {
		d.kubeContext = k8sclient.CurrentKubeContext
	}
	if d.readinessTimeout == 0 {
		d.readinessTimeout = defaultReadinessTimeout
	}
	if d.httpClient == nil {
		d.httpClient = evidenceClient
	}
	publishDefaults(&d)
	return d
}

// publishDefaults sets the publish path's unset fields of d to their
// production defaults.
func publishDefaults(d *sysDeps) {
	if d.run == nil {
		d.run = execRun
	}
	if d.lookPath == nil {
		d.lookPath = exec.LookPath
	}
	if d.scanPath == nil {
		d.scanPath = defaultScanPath
	}
	if d.publishRegistry == nil {
		d.publishRegistry = defaultPublishRegistry
	}
	if d.refusalRepo == nil {
		d.refusalRepo = defaultRefusalRepo
	}
	if d.statsRepo == nil {
		d.statsRepo = defaultStatsRepo
	}
	if d.login == nil {
		d.login = interactiveLogin
	}
}

// NewService creates a new application service with the given dependencies.
func NewService(store oci.BundleStore, pluginRunner PluginRunner) *Service {
	return &Service{
		BundleStore:  store,
		PluginRunner: pluginRunner,
	}
}

// requireBundleStore returns an error if the BundleStore is not configured.
func (s *Service) requireBundleStore() error {
	if s.BundleStore == nil {
		return fmt.Errorf("OCI registry client not configured")
	}
	return nil
}
