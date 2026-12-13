/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package starterimport

import (
	"slices"
	"strings"
	"testing"
)

func cfg() Config {
	return Config{Namespace: "pacto-system", Deployment: "pacto", ServiceAccount: "pacto", Image: "ghcr.io/trianalab/pacto/dashboard:4.7.0",
		Registry: "zot.example/acme", Insecure: "zot.example"}
}

// TestJobRunsPactoBlockStarter: the Job runs pacto block starter from the
// dashboard image against the registry, signed with the mounted
// installation key, never with the ServiceAccount's token.
func TestJobRunsPactoBlockStarter(t *testing.T) {
	j := Job(cfg())
	pod := j.Spec.Template.Spec
	c := pod.Containers[0]
	if *c.Image != "ghcr.io/trianalab/pacto/dashboard:4.7.0" {
		t.Fatal(*c.Image)
	}
	if want := []string{"block", "starter", "--registry=zot.example/acme", "--sign-key=/etc/pacto/installation-key/key.pem"}; !slices.Equal(c.Args, want) {
		t.Fatal(c.Args)
	}
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken || *pod.ServiceAccountName != "pacto" {
		t.Fatal("the Job must not mount the operator's token")
	}
	secret := ""
	for _, v := range pod.Volumes {
		if v.Secret != nil {
			secret = *v.Secret.SecretName
		}
	}
	if secret != "pacto-installation-key" || *c.SecurityContext.ReadOnlyRootFilesystem != true {
		t.Fatal(secret)
	}
	if *j.Spec.TTLSecondsAfterFinished <= 0 || *pod.RestartPolicy != "Never" {
		t.Fatal("a finished Job is left forever or restarts in place")
	}
}

// TestJobReadsAMirrorWithItsKey: a catalog reference and its trust
// ConfigMap reach the command.
func TestJobReadsAMirrorWithItsKey(t *testing.T) {
	c := cfg()
	c.Ref, c.TrustConfigMap = "mirror.example/starter-catalog:4.7.0", "pacto-starter-catalog"
	args := Job(c).Spec.Template.Spec.Containers[0].Args
	if !slices.Contains(args, "--catalog=mirror.example/starter-catalog:4.7.0") || !slices.Contains(args, "--trust-key=/etc/pacto/starter-trust/trust.pem") {
		t.Fatal(args)
	}
}

// TestJobNameFollowsWhatItRuns: a new Pacto version or catalog is a new
// Job, the same one the same Job: a Job's pod template never changes.
func TestJobNameFollowsWhatItRuns(t *testing.T) {
	a, b := cfg(), cfg()
	b.Image = "ghcr.io/trianalab/pacto/dashboard:4.8.0"
	if JobName(a) != JobName(cfg()) || JobName(a) == JobName(b) || !strings.HasPrefix(JobName(a), "pacto-starter-") || len(JobName(a)) > 63 {
		t.Fatal(JobName(a), JobName(b))
	}
}
