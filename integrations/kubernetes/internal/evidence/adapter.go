/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package evidence

import (
	"context"
	"crypto"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/yaml"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/crossplaneadapter"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	"github.com/trianalab/pacto/v4/pkg/detect"
	"github.com/trianalab/pacto/v4/pkg/evidenceenvelope"
)

const (
	// CrossplaneAPI is the API whose presence turns the adapter on.
	CrossplaneAPI = "apiextensions.crossplane.io/v1"

	// AdapterComponent tags every resource the adapter gate owns.
	AdapterComponent = "crossplane-adapter"

	// ManagedTrustMountPath is where the Evidence Server reads the trust
	// config Pacto writes for the keys it issues (--trust-managed).
	ManagedTrustMountPath = "/etc/pacto/trust-managed"

	// RecordsTrustMountPath is the adapter's --records-trust directory.
	RecordsTrustMountPath = "/etc/pacto/records-trust"

	// managedTrustFile and managedPubFile are the keys of the managed trust
	// Secret: the trust config `pacto evidence serve --trust-managed` reads
	// and the adapter's public key it names.
	managedTrustFile = "trust.yaml"
	managedPubFile   = crossplaneadapter.ProducerID + ".pub"

	volumeManagedTrust = "trust-managed"
	volumeRecordsTrust = "records-trust"

	// checksumManagedTrust rolls the Evidence Server when the managed trust
	// changes; checksumRecordsTrust rolls the adapter when the recorder's
	// identity does.
	checksumManagedTrust = "pacto.trianalab.io/checksum-trust-managed"
	checksumRecordsTrust = "pacto.trianalab.io/checksum-records-trust"
)

// Adapter is the provider adapter the operator runs under profile platform
// (--crossplane-adapter-auto): the crossplane-adapter Deployment, only while
// Crossplane is served, the Evidence Server runs and the delivery recorder
// has published its identity. Off removes the Deployment and nothing else: no
// XR, key or state is deleted. The operator creates the adapter's key Secret
// and state ConfigMap under its own identity, so the adapter only reads and
// updates them, and writes the Pacto-owned trust Secret that scopes the
// adapter's key to ResourceProvisioned reports about ProviderRepos.
type Adapter struct {
	// Fullname is the operator's fullname every adapter object is named after.
	Fullname string
	// Image is the delivery image, which ships /crossplane-adapter.
	Image string
	// RecorderTrust is the ConfigMap the delivery recorder publishes its
	// identity in (in the delivery namespace).
	RecorderTrust client.ObjectKey
	// RecordsRepository is the repository the recorder pushes intents to.
	RecordsRepository string
	// Registry is the installation registry: the provider scope when
	// ProviderRepos is empty.
	Registry string
	// ProviderRepos are the provider repositories the adapter's key may
	// report on (crossplane.adapter.providerRepositories).
	ProviderRepos []string
	// Served reports whether the cluster serves a group/version.
	Served func(gv string) (bool, error)
	// Resources overrides the adapter container's resource requirements.
	Resources ResourcesConfig
	// Off is an adapter this installation does not turn on (no
	// --crossplane-adapter-auto): its gate stays off, so a Deployment an
	// earlier configuration applied is removed and no row is written.
	Off bool
	// Baseline is what a produced cluster's member reads from the
	// EnvironmentConfig MemberBaselineName while the adapter is on; nil
	// writes none.
	Baseline *MemberBaseline
	// KeyAlgorithm is the algorithm of the adapter key the operator
	// creates: the installation key algorithm (empty is ed25519).
	KeyAlgorithm string

	state    atomic.Pointer[detect.Entry]
	checksum atomic.Pointer[string]
}

// Name is the adapter's Deployment and ServiceAccount name.
func (a *Adapter) Name() string { return a.Fullname + "-" + AdapterComponent }

// KeySecret is the adapter's signing key Secret.
func (a *Adapter) KeySecret() string { return a.Name() + "-key" }

// StateConfigMap holds the seq of the last intent the adapter applied.
func (a *Adapter) StateConfigMap() string { return a.Name() + "-state" }

// TrustConfigMap is the operator's copy of the recorder's identity in its
// own namespace, mounted as the adapter's --records-trust.
func (a *Adapter) TrustConfigMap() string { return a.Name() + "-trust" }

// ManagedTrustSecret is the Pacto-owned trust Secret the Evidence Server
// reads with --trust-managed.
func (a *Adapter) ManagedTrustSecret() string { return a.Fullname + "-evidence-managed-trust" }

// Entry is the adapter's last provisioner row, unknown before its first check.
func (a *Adapter) Entry() detect.Entry {
	if e := a.state.Load(); e != nil {
		return *e
	}
	return detect.ProvisionerPiece("unknown", "", nil, detect.Unknown, "the provisioner gate has not run yet")
}

// managedChecksum is the managed trust checksum of the last known decision,
// empty while the adapter is off.
func (a *Adapter) managedChecksum() string {
	if s := a.checksum.Load(); s != nil {
		return *s
	}
	return ""
}

func (a *Adapter) setChecksum(s string) { a.checksum.Store(&s) }

// check decides the gate once: on, whether the decision is known, its row and,
// when on, the recorder's published identity.
func (a *Adapter) check(ctx context.Context, r client.Reader, evidenceOn bool, evidence detect.Entry) (bool, bool, detect.Entry, *corev1.ConfigMap) {
	if a.Off {
		return false, true, detect.ProvisionerPiece("off", "the adapter is not turned on", nil, detect.Complete, ""), nil
	}
	if !evidenceOn {
		why := strings.TrimSpace(evidence.Evidence + " " + evidence.Reason)
		return false, true, detect.ProvisionerPiece("off", "the Evidence Server is off", []string{why}, detect.Complete, ""), nil
	}
	served, err := a.Served(CrossplaneAPI)
	switch {
	case err != nil:
		return false, false, adapterUnknown("asking whether " + CrossplaneAPI + " is served failed: " + reason(err)), nil
	case !served:
		return false, true, detect.ProvisionerPiece("off", "Crossplane is not served ("+CrossplaneAPI+")", nil, detect.Complete, ""), nil
	}
	cm := &corev1.ConfigMap{}
	switch err := r.Get(ctx, a.RecorderTrust, cm); {
	case apierrors.IsNotFound(err):
		return false, true, detect.ProvisionerPiece("off", "the delivery recorder has not published its identity yet", nil, detect.Complete, ""), nil
	case err != nil:
		return false, false, adapterUnknown("reading the delivery recorder's identity failed: " + reason(err)), nil
	}
	return true, true, detect.ProvisionerPiece("on", "Crossplane is served and the Evidence Server runs", nil, detect.Complete, ""), cm
}

func adapterUnknown(why string) detect.Entry {
	return detect.ProvisionerPiece("unknown", "", nil, detect.Unknown, why)
}

// syncAdapter runs the adapter gate after the Evidence Server's decision and
// returns the managed trust checksum the Evidence Server mounts, empty when
// the adapter is off. Unknown keeps the last decision.
func (r *Reconciler) syncAdapter(ctx context.Context, evidenceOn bool, evidence detect.Entry) (string, error) {
	a := r.Adapter
	if a == nil {
		return "", nil
	}
	on, known, e, recorder := a.check(ctx, r.APIReader, evidenceOn, evidence)
	a.state.Store(&e)
	switch {
	case !known:
		return a.managedChecksum(), nil
	case !on:
		a.setChecksum("")
		if note := r.syncMemberBaseline(ctx, false); note != "" {
			logf.FromContext(ctx).WithName("evidence").Info(note)
		}
		return "", component.Prune(ctx, AdapterComponent, r.APIReader, r.Client, component.Owned(AdapterComponent),
			[]component.Resource{{Kind: "Deployment", Obj: &appsv1.Deployment{},
				Key: client.ObjectKey{Namespace: r.Config.Namespace, Name: a.Name()}}})
	}
	sum, err := r.ensureAdapter(ctx, recorder)
	if err != nil {
		return a.managedChecksum(), err
	}
	a.setChecksum(sum)
	if note := r.syncMemberBaseline(ctx, true); note != "" {
		e.Details = append(e.Details, note)
		a.state.Store(&e)
	}
	return sum, nil
}

// ensureAdapter creates the adapter's key and state, copies the recorder's
// identity, writes the managed trust and applies the Deployment, in that
// order, and returns the managed trust checksum.
func (r *Reconciler) ensureAdapter(ctx context.Context, recorder *corev1.ConfigMap) (string, error) {
	a, ns := r.Adapter, r.Config.Namespace
	key, err := installkey.Ensure(ctx, r.APIReader, r.Client, ns, a.KeySecret(), a.KeyAlgorithm)
	if err != nil {
		return "", err
	}
	if err := r.ensureState(ctx); err != nil {
		return "", err
	}
	labels := component.Labels(AdapterComponent, a.Name())
	trust := corev1ac.ConfigMap(a.TrustConfigMap(), ns).WithLabels(labels).WithData(recorder.Data)
	if err := r.apply(ctx, trust); err != nil {
		return "", err
	}
	data := a.managedTrust(key, r.Config)
	secret := corev1ac.Secret(a.ManagedTrustSecret(), ns).WithLabels(Labels()).WithType(corev1.SecretTypeOpaque).WithData(data)
	if err := r.apply(ctx, secret); err != nil {
		return "", err
	}
	if err := r.apply(ctx, a.deploymentAC(r.Config, checksum(recorder.Data))); err != nil {
		return "", err
	}
	return checksum(data), nil
}

// ensureState creates the adapter's empty state ConfigMap when it is absent;
// the adapter only reads and updates it.
func (r *Reconciler) ensureState(ctx context.Context) error {
	key := client.ObjectKey{Namespace: r.Config.Namespace, Name: r.Adapter.StateConfigMap()}
	switch err := r.APIReader.Get(ctx, key, &corev1.ConfigMap{}); {
	case apierrors.IsNotFound(err):
	case err != nil:
		return err
	default:
		return nil
	}
	cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: key.Namespace, Name: key.Name,
		Labels: component.Labels(AdapterComponent, r.Adapter.Name())}}
	if err := r.Create(ctx, cm); err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return nil
}

// managedTrustKey is one key of a pacto.dev/evidence-trust/v1 config.
type managedTrustKey struct {
	KeyID                   string   `json:"keyId"`
	ProducerID              string   `json:"producerId"`
	PublicKeyFile           string   `json:"publicKeyFile"`
	AllowedContractRepos    []string `json:"allowedContractRepos,omitempty"`
	AllowedObservationKinds []string `json:"allowedObservationKinds"`
	AllowedProviderRepos    []string `json:"allowedProviderRepos,omitempty"`
}

// managedTrust is the managed trust Secret's data: the adapter's key, which
// may report ResourceProvisioned only, about the contracts under the
// Evidence Server's subjects and the providers of ProviderRepos (the
// installation registry when none is set).
func (a *Adapter) managedTrust(key crypto.Signer, cfg Config) map[string][]byte {
	providers := a.ProviderRepos
	if len(providers) == 0 && a.Registry != "" {
		providers = []string{a.Registry}
	}
	cfgYAML, _ := yaml.Marshal(map[string]any{ // strings only; marshalling cannot fail
		"apiVersion": "pacto.dev/evidence-trust/v1",
		"keys": []managedTrustKey{{KeyID: crossplaneadapter.KeyID(key), ProducerID: crossplaneadapter.ProducerID,
			PublicKeyFile: managedPubFile, AllowedContractRepos: contractRepos(cfg),
			AllowedObservationKinds: []string{"ResourceProvisioned"}, AllowedProviderRepos: providers}},
	})
	pub := base64.StdEncoding.EncodeToString(evidenceenvelope.PublicKeyBytes(key.Public()))
	return map[string][]byte{managedTrustFile: cfgYAML, managedPubFile: []byte(pub)}
}

// contractRepos are the bare repository prefixes of cfg's subjects (their
// repository) and subject prefixes, sorted and unique. A subject prefix ends
// in "/" and a contract-repo grant matches on segment boundaries, so the "/"
// is dropped: kept, the grant would match no repository.
func contractRepos(cfg Config) []string {
	out := make([]string, 0, len(cfg.Subjects)+len(cfg.SubjectPrefixes))
	for _, s := range cfg.Subjects {
		repo, _, _ := strings.Cut(strings.TrimPrefix(s, "oci://"), "@")
		out = append(out, repo)
	}
	for _, p := range cfg.SubjectPrefixes {
		out = append(out, strings.TrimSuffix(strings.TrimPrefix(p, "oci://"), "/"))
	}
	sort.Strings(out)
	return slices.Compact(out)
}

// checksum is the sha256 of data's keys and values in key order.
func checksum[V string | []byte](data map[string]V) string {
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(data)) {
		h.Write([]byte(k + "\x00" + string(data[k]) + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// defaultAdapterResources are the adapter container's built-in requirements.
func defaultAdapterResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("64Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")},
	}
}

// deploymentAC is the adapter Deployment: one replica (one writer of its
// state), the delivery image's /crossplane-adapter under the adapter's own
// ServiceAccount, the recorder's identity at --records-trust and, when set,
// the registry credentials. trustSum rolls it when that identity changes.
func (a *Adapter) deploymentAC(cfg Config, trustSum string) *appsv1ac.DeploymentApplyConfiguration {
	labels := component.Labels(AdapterComponent, a.Name())
	args := []string{"--records-repository=" + a.RecordsRepository, "--records-trust=" + RecordsTrustMountPath,
		"--evidence-url=" + evidenceURL(cfg), "--key-secret=" + a.KeySecret(), "--state-configmap=" + a.StateConfigMap(),
		"--namespace=" + cfg.Namespace}
	mounts := []*corev1ac.VolumeMountApplyConfiguration{
		corev1ac.VolumeMount().WithName(volumeRecordsTrust).WithMountPath(RecordsTrustMountPath).WithReadOnly(true),
	}
	volumes := []*corev1ac.VolumeApplyConfiguration{
		corev1ac.Volume().WithName(volumeRecordsTrust).WithConfigMap(corev1ac.ConfigMapVolumeSource().WithName(a.TrustConfigMap())),
	}
	var env []*corev1ac.EnvVarApplyConfiguration
	if cfg.InsecureRegistries != "" {
		env = append(env, corev1ac.EnvVar().WithName(loader.InsecureRegistriesEnvVar).WithValue(cfg.InsecureRegistries))
	}
	if cfg.CredentialsSecret != "" {
		mounts = append(mounts, corev1ac.VolumeMount().WithName(volumeRegistry).WithMountPath(RegistryMountPath).WithReadOnly(true))
		volumes = append(volumes, registryVolume(cfg.CredentialsSecret))
		env = append(env, corev1ac.EnvVar().WithName(DockerConfigEnvVar).WithValue(RegistryMountPath))
	}
	res := a.Resources.Build(defaultAdapterResources())
	container := corev1ac.Container().WithName(AdapterComponent).WithImage(a.Image).
		WithCommand("/crossplane-adapter").WithArgs(args...).WithEnv(env...).WithVolumeMounts(mounts...).
		WithSecurityContext(component.RestrictedContainerSecurityContext()).
		WithResources(corev1ac.ResourceRequirements().WithRequests(res.Requests).WithLimits(res.Limits))
	deploy := appsv1ac.Deployment(a.Name(), cfg.Namespace).WithLabels(labels).
		WithSpec(appsv1ac.DeploymentSpec().WithReplicas(1).
			WithStrategy(appsv1ac.DeploymentStrategy().WithType(appsv1.RecreateDeploymentStrategyType)).
			WithSelector(metav1ac.LabelSelector().WithMatchLabels(component.SelectorLabels(AdapterComponent, a.Name()))).
			WithTemplate(corev1ac.PodTemplateSpec().WithLabels(labels).
				WithAnnotations(map[string]string{checksumRecordsTrust: trustSum}).
				WithSpec(corev1ac.PodSpec().WithServiceAccountName(a.Name()).
					WithImagePullSecrets(component.PullSecrets(cfg.ImagePullSecrets)...).
					WithSecurityContext(corev1ac.PodSecurityContext().WithRunAsNonRoot(true).WithRunAsUser(65532).
						WithSeccompProfile(corev1ac.SeccompProfile().WithType(corev1.SeccompProfileTypeRuntimeDefault))).
					WithContainers(container).WithVolumes(volumes...))))
	if cfg.OwnerRef != nil {
		deploy.WithOwnerReferences(cfg.OwnerRef)
	}
	return deploy
}

// registryVolume projects the Docker config Secret name as config.json, so
// the mount is a DOCKER_CONFIG directory.
func registryVolume(name string) *corev1ac.VolumeApplyConfiguration {
	return corev1ac.Volume().WithName(volumeRegistry).WithSecret(corev1ac.SecretVolumeSource().WithSecretName(name).
		WithItems(corev1ac.KeyToPath().WithKey(corev1.DockerConfigJsonKey).WithPath("config.json")))
}

// evidenceURL is the managed Evidence Server's internal URL.
func evidenceURL(cfg Config) string {
	return fmt.Sprintf("http://%s.%s.svc:%d", Name, cfg.Namespace, EvidencePort)
}

// ProvisionerPiece is the profile platform provisioner row: the adapter gate's
// under --crossplane-adapter-auto (a set), else none.
func ProvisionerPiece(a *Adapter) []detect.Entry {
	if a == nil || a.Off {
		return nil
	}
	return []detect.Entry{a.Entry()}
}
