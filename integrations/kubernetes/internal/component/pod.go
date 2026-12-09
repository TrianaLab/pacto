/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package component

import (
	"github.com/trianalab/pacto/integrations/kubernetes/v7/internal/loader"
	corev1 "k8s.io/api/core/v1"
	corev1ac "k8s.io/client-go/applyconfigurations/core/v1"
)

// RegistryMountPath is where the optional Docker config Secret is mounted:
// a DOCKER_CONFIG directory, so a workload reads the registry through exactly
// the credential policy `pacto pull` uses.
const RegistryMountPath = "/etc/pacto/registry"

// DockerConfigEnvVar points go-containerregistry's docker keychain at the
// mounted Secret.
const DockerConfigEnvVar = "DOCKER_CONFIG"

const volumeRegistry = "registry-credentials"

// nonRootUID is the distroless nonroot user every restricted workload runs as.
const nonRootUID = 65532

// PodSpec is the pod of a restricted workload: non-root as the distroless
// nonroot user, the runtime's default seccomp profile, pulling its image with
// pullSecrets (the operator's own, which must exist in its namespace).
func PodSpec(pullSecrets []string) *corev1ac.PodSpecApplyConfiguration {
	return corev1ac.PodSpec().
		WithImagePullSecrets(PullSecrets(pullSecrets)...).
		WithSecurityContext(corev1ac.PodSecurityContext().WithRunAsNonRoot(true).WithRunAsUser(nonRootUID).
			WithSeccompProfile(corev1ac.SeccompProfile().WithType(corev1.SeccompProfileTypeRuntimeDefault)))
}

// RegistryAccess is what a workload reading the registry adds to its
// container and pod: the insecure registry hosts, when set, and the Docker
// config Secret creds, when set, mounted read-only as config.json.
func RegistryAccess(insecure, creds string) ([]*corev1ac.EnvVarApplyConfiguration,
	[]*corev1ac.VolumeMountApplyConfiguration, []*corev1ac.VolumeApplyConfiguration) {
	var env []*corev1ac.EnvVarApplyConfiguration
	if insecure != "" {
		env = append(env, corev1ac.EnvVar().WithName(loader.InsecureRegistriesEnvVar).WithValue(insecure))
	}
	if creds == "" {
		return env, nil, nil
	}
	env = append(env, corev1ac.EnvVar().WithName(DockerConfigEnvVar).WithValue(RegistryMountPath))
	return env,
		[]*corev1ac.VolumeMountApplyConfiguration{
			corev1ac.VolumeMount().WithName(volumeRegistry).WithMountPath(RegistryMountPath).WithReadOnly(true)},
		[]*corev1ac.VolumeApplyConfiguration{
			corev1ac.Volume().WithName(volumeRegistry).WithSecret(corev1ac.SecretVolumeSource().WithSecretName(creds).
				WithItems(corev1ac.KeyToPath().WithKey(corev1.DockerConfigJsonKey).WithPath("config.json")))}
}
