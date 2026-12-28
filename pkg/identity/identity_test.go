package identity

import "testing"

func TestOf(t *testing.T) {
	for in, want := range map[string]Identity{
		"alice@example.com":                          {"alice@example.com", Person},
		" oidc:Alice@Example.com ":                   {"alice@example.com", Person},
		"agent:claude on behalf of ana@acme.io":      {"agent:claude", Agent},
		"system:serviceaccount:agents:refunds-agent": {"agent:refunds-agent", Agent},
		"agent:refunds-agent":                        {"agent:refunds-agent", Agent},
		"repo:acme/payments:ref:refs/heads/main":     {"repo:acme/payments:ref:refs/heads/main", CI},
		"project_path:acme/payments:ref_type:branch": {"project_path:acme/payments:ref_type:branch", CI},
		"pacto-promoter":                             {"pacto-promoter", Other},
	} {
		if got := Of(in); got != want {
			t.Errorf("Of(%q) = %+v, want %+v", in, got, want)
		}
	}
}
