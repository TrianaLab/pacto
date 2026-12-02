package envoffering

import "testing"

// TestCredentialSourceTable: one row per credential source Decision 5 names.
func TestCredentialSourceTable(t *testing.T) {
	for source, want := range map[string]Federation{
		"Secret":                        Static,
		"InjectedIdentity":              Federated,
		"IRSA":                          Federated,
		"WebIdentity":                   Federated,
		"PodIdentity":                   Federated,
		"Upbound":                       Federated,
		"OIDCTokenFile":                 Federated,
		"ImpersonateServiceAccount":     Federated,
		"UserAssignedManagedIdentity":   Federated,
		"SystemAssignedManagedIdentity": Federated,
	} {
		if got := FederationOf(source); got != want {
			t.Errorf("%s: %s, want %s", source, got, want)
		}
	}
}

// TestUnknownSourceIsNeverFederated: no source, a lower-cased listed one
// and an unlisted one read unknown.
func TestUnknownSourceIsNeverFederated(t *testing.T) {
	for _, source := range []string{"", "irsa", "secret", "Filesystem", "Environment", "None"} {
		if got := FederationOf(source); got != FederationUnknown {
			t.Errorf("%q: %s", source, got)
		}
	}
	if KindOf("aws.upbound.io/v1beta1", "ProviderConfig") != "aws.upbound.io/v1beta1/ProviderConfig" {
		t.Error(KindOf("aws.upbound.io/v1beta1", "ProviderConfig"))
	}
}
