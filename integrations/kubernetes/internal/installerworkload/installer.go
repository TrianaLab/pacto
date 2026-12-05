/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

// Package installerworkload runs the producer installer under profile
// platform: the producer-installer Deployment and the accepted ConfigMap the
// operator, never the installer, writes.
package installerworkload

import (
	"cmp"
	"context"
	"crypto"
	"strings"
	"sync"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/runtime"
	appsv1ac "k8s.io/client-go/applyconfigurations/apps/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/component"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/evidence"
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/producerinstaller"
	"github.com/trianalab/pacto/v4/pkg/signing"
)

const (
	// FieldManager is the server-side apply field manager of the
	// installer's objects; releases before core 7 applied them as
	// evidence.FieldManager.
	FieldManager = "pacto-operator-producer-installer"

	// InstallerComponent tags every resource the producer installer gate owns.
	InstallerComponent = "producer-installer"

	// PackagesAPI is the API whose presence turns the producer installer on.
	PackagesAPI = "pkg.crossplane.io/v1"

	// AcceptedPackagesKey is the key of the accepted ConfigMap listing, one
	// per line, every package a verified producer naming this cluster
	// installs; the installer admission policy reads it.
	AcceptedPackagesKey = "packages"

	// PublishersMountPath is where the installer reads the signers trusted
	// for producer, from the ConfigMap the chart renders.
	PublishersMountPath = "/etc/pacto/producer-publishers"

	// PublishersFile is that ConfigMap's key.
	PublishersFile = "publishers.yaml"

	// TrustedRootFile is the same ConfigMap's key holding the Sigstore
	// trusted root producer signatures chain to; empty uses public-good
	// Sigstore.
	TrustedRootFile = "trusted_root.json"

	volumePublishers = "producer-publishers"
)

// Installer is the producer installer the operator runs under profile platform
// (--producer-installer-auto): the producer-installer Deployment, only
// while Crossplane's package API is served. The operator, never the
// installer, writes the accepted ConfigMap: this cluster's installation
// identity and the packages the verified producers naming it install, so a
// stolen installer token can install nothing the operator did not see
// verified. Off removes the Deployment and nothing else: every package
// stays installed.
type Installer struct {
	// Reader reads uncached; Client applies and deletes.
	Reader client.Reader
	Client client.Client
	// Config is the Evidence Server's: its namespace, registry access, pull
	// secrets and owner.
	Config evidence.Config
	// Fullname is the operator's fullname every installer object is named after.
	Fullname string
	// Image is the delivery image, which ships /producer-installer.
	Image string
	// Registry is the installation registry producers are published under.
	Registry string
	// Key is the installation key; its hint is this cluster's identity.
	Key crypto.Signer
	// Packages reads the packages the verified producers naming an identity
	// install (producerinstaller.Runner.Packages).
	Packages func(ctx context.Context, id string) ([]string, error)
	// Served reports whether the cluster serves a group/version.
	Served    func(gv string) (bool, error)
	Resources component.Resources
	Interval  time.Duration
	// Off is an installer this installation does not turn on: a Deployment
	// an earlier configuration applied is removed.
	Off bool

	once    sync.Once
	applier component.Applier
}

// Name is the installer's Deployment and ServiceAccount name.
func (i *Installer) Name() string { return i.Fullname + "-" + InstallerComponent }

// AcceptedConfigMap is the ConfigMap the operator writes for the installer.
func (i *Installer) AcceptedConfigMap() string { return i.Name() + "-accepted" }

// PublishersConfigMap is the ConfigMap the chart renders with the signers
// trusted for producer.
func (i *Installer) PublishersConfigMap() string { return i.Name() + "-publishers" }

// Start implements manager.Runnable. It ticks with the installer
// (producerinstaller.DefaultInterval) unless Interval is set, so a producer
// the installer verified is accepted within a tick of it.
func (i *Installer) Start(ctx context.Context) error {
	return component.Run(ctx, InstallerComponent, !i.Off, cmp.Or(i.Interval, producerinstaller.DefaultInterval), i.Sync)
}

// Sync runs the gate once. It never fails, so a registry that cannot be
// read at start does not stop the operator: what it cannot tell keeps the
// last state and is logged.
func (i *Installer) Sync(ctx context.Context) error {
	log := logf.FromContext(ctx).WithName(InstallerComponent)
	on := !i.Off
	if on {
		served, err := i.Served(PackagesAPI)
		if err != nil {
			log.Error(err, "asking whether the package API is served failed; keeping the current state", "api", PackagesAPI)
			return nil
		}
		on = served
	}
	if !on {
		// While Crossplane is not served an enabled gate still writes its
		// accepted ConfigMap, empty: the installer-accepted binding denies
		// every Crossplane write while its params are missing, Crossplane's
		// own core init among them, so Crossplane could never come up.
		if !i.Off {
			if err := i.apply(ctx, i.acceptedAC(nil)); err != nil {
				log.Error(err, "writing the empty accepted ConfigMap failed")
			}
		}
		// Only the Deployment: never a package, a runtime config or a composition.
		if err := component.Prune(ctx, InstallerComponent, i.Reader, i.Client, component.Owned(InstallerComponent),
			[]component.Resource{{Kind: "Deployment", Obj: &appsv1.Deployment{}, Key: client.ObjectKey{Namespace: i.Config.Namespace, Name: i.Name()}}}); err != nil {
			log.Error(err, "removing the producer installer failed")
		}
		return nil
	}
	if err := i.ensure(ctx); err != nil {
		log.Error(err, "the producer installer was not reconciled; retrying on the next tick")
	}
	return nil
}

// ensure writes the accepted ConfigMap, then applies the Deployment. A
// package list that cannot be read writes neither, so a partial list never
// narrows or widens what the installer may write.
func (i *Installer) ensure(ctx context.Context) error {
	pkgs, err := i.Packages(ctx, signing.Hint(i.Key.Public()))
	if err != nil {
		return err
	}
	if err := i.apply(ctx, i.acceptedAC(pkgs)); err != nil {
		return err
	}
	return i.apply(ctx, i.deploymentAC())
}

// acceptedAC is the accepted ConfigMap naming the installation's identity
// and pkgs, the packages the installer may write.
func (i *Installer) acceptedAC(pkgs []string) *corev1ac.ConfigMapApplyConfiguration {
	return corev1ac.ConfigMap(i.AcceptedConfigMap(), i.Config.Namespace).WithLabels(component.Labels(InstallerComponent, i.Name())).
		WithData(map[string]string{producerinstaller.IdentityKey: signing.Hint(i.Key.Public()), AcceptedPackagesKey: strings.Join(pkgs, "\n")})
}

// apply applies ac as FieldManager, taking over what evidence.FieldManager
// applied before.
func (i *Installer) apply(ctx context.Context, ac runtime.ApplyConfiguration) error {
	i.once.Do(func() {
		i.applier = component.Applier{Reader: i.Reader, Client: i.Client, Manager: FieldManager, From: evidence.FieldManager}
	})
	return i.applier.Apply(ctx, ac)
}

// defaultInstallerResources are the installer container's built-in requirements.
func defaultInstallerResources() corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("64Mi")},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("256Mi")},
	}
}

// deploymentAC is the installer Deployment: one replica, the delivery
// image's /producer-installer under the installer's own ServiceAccount, the
// trusted publishers at --publishers, their trusted root at --trusted-root
// and, when set, the registry credentials.
func (i *Installer) deploymentAC() *appsv1ac.DeploymentApplyConfiguration {
	cfg := i.Config
	labels := component.Labels(InstallerComponent, i.Name())
	args := []string{"--registry=" + i.Registry, "--publishers=" + PublishersMountPath + "/" + PublishersFile,
		"--trusted-root=" + PublishersMountPath + "/" + TrustedRootFile,
		"--accepted-configmap=" + i.AcceptedConfigMap(), "--namespace=" + cfg.Namespace}
	env, regMounts, regVolumes := component.RegistryAccess(cfg.InsecureRegistries, cfg.CredentialsSecret)
	mounts := append([]*corev1ac.VolumeMountApplyConfiguration{
		corev1ac.VolumeMount().WithName(volumePublishers).WithMountPath(PublishersMountPath).WithReadOnly(true),
	}, regMounts...)
	volumes := append([]*corev1ac.VolumeApplyConfiguration{
		corev1ac.Volume().WithName(volumePublishers).WithConfigMap(corev1ac.ConfigMapVolumeSource().WithName(i.PublishersConfigMap())),
	}, regVolumes...)
	res := i.Resources.Build(defaultInstallerResources())
	container := corev1ac.Container().WithName(InstallerComponent).WithImage(i.Image).
		WithCommand("/producer-installer").WithArgs(args...).WithEnv(env...).WithVolumeMounts(mounts...).
		WithSecurityContext(component.RestrictedContainerSecurityContext()).
		WithResources(corev1ac.ResourceRequirements().WithRequests(res.Requests).WithLimits(res.Limits))
	deploy := appsv1ac.Deployment(i.Name(), cfg.Namespace).WithLabels(labels).
		WithSpec(appsv1ac.DeploymentSpec().WithReplicas(1).
			WithStrategy(appsv1ac.DeploymentStrategy().WithType(appsv1.RecreateDeploymentStrategyType)).
			WithSelector(metav1ac.LabelSelector().WithMatchLabels(component.SelectorLabels(InstallerComponent, i.Name()))).
			WithTemplate(corev1ac.PodTemplateSpec().WithLabels(labels).
				WithSpec(component.PodSpec(cfg.ImagePullSecrets).WithServiceAccountName(i.Name()).
					WithContainers(container).WithVolumes(volumes...))))
	if cfg.OwnerRef != nil {
		deploy.WithOwnerReferences(cfg.OwnerRef)
	}
	return deploy
}
