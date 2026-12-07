package schemax

import "testing"

// TestPrivilegedPaths: a field of a privileged class at any depth is
// privileged, as is one a producer's extra list names; a plain field is not.
func TestPrivilegedPaths(t *testing.T) {
	for path, want := range map[string]bool{
		"spec.serviceAccountName":            true,
		"x.iam.role":                         true,
		"rbac.create":                        true,
		"securityContext.privileged":         true,
		"hostNetwork":                        true,
		"service.type":                       true,
		"spec.forProvider.ingressClassName":  true,
		"spec.containers[0].SecurityContext": true,
		"spec.bucketPolicy":                  false,
		"storageGi":                          false,
		"replicas":                           false,
		"spec.service.typed":                 false,
		"spec.kms.keyId":                     true,
		"spec.template.spec.hostPID":         true,
		"spec.hostIPC":                       true,
		"spec.automountServiceAccountToken":  true,
		"metadata.annotations":               true,
		"metadata.annotations[eks.amazonaws.com/role-arn]": true,
		"spec.forProvider.manifest.metadata.labels":        true,
	} {
		if got := Privileged(path, []string{"*.kms.keyId"}); got != want {
			t.Errorf("Privileged(%q) = %v, want %v", path, got, want)
		}
	}
	if Privileged("spec.kms.keyId", nil) {
		t.Error("an extra pattern applies only where it is passed")
	}
}
