/*
Copyright 2026 TrianaLab.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package starterimport

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	metav1ac "k8s.io/client-go/applyconfigurations/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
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

// TestJobPassesTheSeedLadder: the chart's seed ladder reaches the command,
// so the import never replaces a seed of the installation's own with the
// catalog's ladder, and a new seed is a new Job.
func TestJobPassesTheSeedLadder(t *testing.T) {
	c := cfg()
	c.SeedLadder = []string{"dev", "prod"}
	if args := Job(c).Spec.Template.Spec.Containers[0].Args; !slices.Contains(args, "--seed-ladder=dev,prod") {
		t.Fatal(args)
	}
	if JobName(c) == JobName(cfg()) {
		t.Fatal("a new seed ladder is the same Job")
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

// TestImporterAppliesTheJobOnce: Start applies the Job, owned by the
// operator when it names an owner, and never stops the manager when the
// apply fails.
func TestImporterAppliesTheJobOnce(t *testing.T) {
	c := cfg()
	c.OwnerRef = metav1ac.OwnerReference().WithAPIVersion("apps/v1").WithKind("Deployment").WithName("pacto").WithUID("u1")
	if refs := Job(c).OwnerReferences; len(refs) != 1 || *refs[0].Name != "pacto" {
		t.Fatalf("owner references = %+v", refs)
	}
	var applied int
	fail := errors.New("forbidden")
	cl := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		Apply: func(context.Context, client.WithWatch, runtime.ApplyConfiguration, ...client.ApplyOption) error {
			applied++
			return fail
		}}).Build()
	if err := (&Importer{Client: cl, Config: c}).Start(t.Context()); err != nil || applied != 1 {
		t.Fatalf("Start = %v after %d applies, want nil after one", err, applied)
	}
}
