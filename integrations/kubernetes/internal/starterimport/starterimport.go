/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package starterimport makes a fresh installation offer the starter
// catalog's canonical offerings. At start the operator applies one Job per
// Pacto version (and catalog reference) in its own namespace that runs
// `pacto block starter` from the dashboard image, the Pacto CLI of the
// version this operator bundles, signed with the installation key: the
// first run copies the catalog into the installation registry through the
// catalog start of the offering kind and records the import for the Audit
// log; a run after an upgrade only stores the newer catalog as a pending
// draft a person publishes. The command decides from the registry, so a
// Job that runs again changes nothing.
package starterimport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	batchv1ac "k8s.io/client-go/applyconfigurations/batch/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/installkey"
)

// Name is the component the Job is labelled with.
const Name = "starter-catalog"

// FieldOwner is the field manager the Job is applied as.
const FieldOwner = "pacto-starter-catalog"

// TrustKey is the key of the trust ConfigMap that holds the PEM public key
// a mirrored catalog is signed with.
const TrustKey = "trust.pem"

// Where the Job mounts what it reads.
const (
	keyDir   = "/etc/pacto/installation-key"
	trustDir = "/etc/pacto/starter-trust"
)

// ttl is how long a finished Job stays readable; one the TTL removed runs
// again at the operator's next start and does nothing.
const ttl = 7 * 24 * 60 * 60

// Config is what the Job is built from.
type Config struct {
	Namespace string
	// Deployment is the operator Deployment: the installation key Secret is
	// named after it, and so is the Job.
	Deployment string
	// ServiceAccount is the operator's: a cloud workload identity bound to
	// it reaches the registry. Its token is never mounted.
	ServiceAccount string
	// Image is the dashboard image, the Pacto CLI of the bundled version.
	Image    string
	Registry string
	// Ref is the catalog pack (repository:version); empty imports the Pacto
	// starter catalog of the CLI's own version.
	Ref string
	// TrustConfigMap holds TrustKey, the key a mirror at Ref is signed with;
	// empty verifies the Pacto release workflow.
	TrustConfigMap string
	// SeedLadder is the installation's seed ladder (the chart's
	// delivery.environments.ladder), in promotion order: the catalog's
	// ladder is published only when it names these environments. Empty:
	// no seed.
	SeedLadder []string
	// RegistrySecret is a Docker config Secret the Job pushes with.
	RegistrySecret string
	// Insecure is the plain-HTTP registries, as the operator reads them.
	Insecure    string
	PullSecrets []string
	OwnerRef    *metav1ac.OwnerReferenceApplyConfiguration
}

// JobName is the Job of cfg: a new Pacto version, catalog reference or
// registry setting is a new Job (a Job's pod template never changes), the
// same ones the Job applied before.
func JobName(cfg Config) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{cfg.Image, cfg.Ref, cfg.Registry, cfg.TrustConfigMap, cfg.RegistrySecret, cfg.Insecure,
		cfg.ServiceAccount, strings.Join(cfg.PullSecrets, ","), strings.Join(cfg.SeedLadder, ",")}, "\n")))
	return cfg.Deployment + "-starter-" + hex.EncodeToString(sum[:])[:10]
}

// Job is the apply configuration of the import Job.
func Job(cfg Config) *batchv1ac.JobApplyConfiguration {
	args := []string{"block", "starter", "--registry=" + cfg.Registry, "--sign-key=" + keyDir + "/" + installkey.KeyName}
	if cfg.Ref != "" {
		args = append(args, "--catalog="+cfg.Ref)
	}
	if len(cfg.SeedLadder) > 0 {
		args = append(args, "--seed-ladder="+strings.Join(cfg.SeedLadder, ","))
	}
	env, mounts, vols := component.RegistryAccess(cfg.Insecure, cfg.RegistrySecret)
	mounts = append(mounts,
		corev1ac.VolumeMount().WithName("installation-key").WithMountPath(keyDir).WithReadOnly(true),
		// The root filesystem is read-only: the home (the OCI cache and the
		// Sigstore TUF cache a keyless verification writes) and /tmp are scratch.
		corev1ac.VolumeMount().WithName("home").WithMountPath("/home/pacto"),
		corev1ac.VolumeMount().WithName("tmp").WithMountPath("/tmp"))
	vols = append(vols,
		corev1ac.Volume().WithName("installation-key").WithSecret(corev1ac.SecretVolumeSource().
			WithSecretName(installkey.SecretName(cfg.Deployment)).WithItems(corev1ac.KeyToPath().WithKey(installkey.KeyName).WithPath(installkey.KeyName))),
		corev1ac.Volume().WithName("home").WithEmptyDir(corev1ac.EmptyDirVolumeSource()),
		corev1ac.Volume().WithName("tmp").WithEmptyDir(corev1ac.EmptyDirVolumeSource().WithSizeLimit(resource.MustParse("256Mi"))))
	if cfg.TrustConfigMap != "" {
		args = append(args, "--trust-key="+trustDir+"/"+TrustKey)
		mounts = append(mounts, corev1ac.VolumeMount().WithName("trust").WithMountPath(trustDir).WithReadOnly(true))
		vols = append(vols, corev1ac.Volume().WithName("trust").WithConfigMap(corev1ac.ConfigMapVolumeSource().
			WithName(cfg.TrustConfigMap).WithItems(corev1ac.KeyToPath().WithKey(TrustKey).WithPath(TrustKey))))
	}
	container := corev1ac.Container().WithName("import").WithImage(cfg.Image).WithImagePullPolicy(corev1.PullIfNotPresent).
		WithArgs(args...).WithEnv(env...).WithVolumeMounts(mounts...).
		WithSecurityContext(component.RestrictedContainerSecurityContext()).
		WithResources(corev1ac.ResourceRequirements().
			WithRequests(corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m"), corev1.ResourceMemory: resource.MustParse("128Mi")}).
			WithLimits(corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("512Mi")}))
	name := JobName(cfg)
	pod := component.PodSpec(cfg.PullSecrets).WithServiceAccountName(cfg.ServiceAccount).WithAutomountServiceAccountToken(false).
		WithRestartPolicy(corev1.RestartPolicyNever).WithContainers(container).WithVolumes(vols...)
	job := batchv1ac.Job(name, cfg.Namespace).WithLabels(component.Labels(Name, name)).
		WithSpec(batchv1ac.JobSpec().WithBackoffLimit(3).WithTTLSecondsAfterFinished(ttl).
			WithTemplate(corev1ac.PodTemplateSpec().WithLabels(component.Labels(Name, name)).WithSpec(pod)))
	if cfg.OwnerRef != nil {
		job.WithOwnerReferences(cfg.OwnerRef)
	}
	return job
}

// Importer applies the import Job once at start. It never stops the
// manager: an installation that cannot import the catalog still runs, and
// the Job's log says why it failed.
type Importer struct {
	Client client.Client
	Config Config
}

// Start is the manager.Runnable body.
func (i *Importer) Start(ctx context.Context) error {
	if err := i.Client.Apply(ctx, Job(i.Config), client.FieldOwner(FieldOwner), client.ForceOwnership); err != nil {
		logf.FromContext(ctx).WithName(Name).Error(err, "Applying the starter catalog import Job failed", "job", JobName(i.Config))
	}
	return nil
}
