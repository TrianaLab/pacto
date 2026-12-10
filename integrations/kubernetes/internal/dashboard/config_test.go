/*
Copyright 2026.

Licensed under the MIT License.
See LICENSE file in the project root for full license text.
*/

package dashboard

import (
	"testing"
)

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
		errMsg  string
	}{
		{
			name:    "disabled config is always valid",
			cfg:     Config{Enabled: false},
			wantErr: false,
		},
		{
			name:    "disabled with empty image is valid",
			cfg:     Config{Enabled: false, Image: ""},
			wantErr: false,
		},
		{
			name:    "enabled without image fails",
			cfg:     Config{Enabled: true, Namespace: "ns"},
			wantErr: true,
			errMsg:  "dashboard image must be set at build time",
		},
		{
			name:    "enabled without namespace fails",
			cfg:     Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2"},
			wantErr: true,
			errMsg:  "dashboard namespace must be set",
		},
		{
			name: "sign-in without a client id fails",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{IssuerURL: "https://idp", RedirectURL: "https://d/cb"}},
			wantErr: true,
			errMsg:  "needs a client id and a redirect URL",
		},
		{
			name: "an issuer CA from both a ConfigMap and a Secret fails",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb", CAConfigMap: "ca", CASecret: "ca"}},
			wantErr: true,
			errMsg:  "not both",
		},
		{
			name: "an MCP URL whose path is not /mcp fails",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{TokenLogin: true, MCP: true, MCPURL: "https://h/prefix/mcp"}},
			wantErr: true,
			errMsg:  "whose path is /mcp",
		},
		{
			name: "an MCP exchange audience without an issuer fails",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{TokenLogin: true, MCP: true, MCPExchangeAudience: "k8s", MCPURL: "https://h/mcp"}},
			wantErr: true,
			errMsg:  "needs --dashboard-oidc-issuer-url and --dashboard-mcp-url",
		},
		{
			name: "an MCP exchange audience without a URL fails",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb", TokenLogin: true, MCP: true, MCPExchangeAudience: "k8s"}},
			wantErr: true,
			errMsg:  "needs --dashboard-oidc-issuer-url and --dashboard-mcp-url",
		},
		{
			name: "MCP with an exchange audience, an issuer and a /mcp URL succeeds",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb", TokenLogin: true, MCP: true, MCPExchangeAudience: "k8s", MCPURL: "https://h/mcp"}},
		},
		{
			name: "MCP off ignores its other flags",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{TokenLogin: true, MCPExchangeAudience: "k8s", MCPURL: "https://h/prefix/mcp"}},
		},
		{
			name: "sign-in fully configured succeeds",
			cfg: Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:0.24.2", Namespace: "ns",
				Auth: AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb"}},
		},
		{
			name:    "enabled with latest tag fails",
			cfg:     Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:latest", Namespace: "ns"},
			wantErr: true,
			errMsg:  "must not use 'latest'",
		},
		{
			name:    "enabled with no tag fails (implicit latest)",
			cfg:     Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard", Namespace: "ns"},
			wantErr: true,
			errMsg:  "must not use 'latest'",
		},
		{
			name: "enabled with valid config succeeds",
			cfg: Config{
				Enabled:   true,
				Image:     "ghcr.io/trianalab/pacto/dashboard:0.24.2",
				Namespace: "pacto-system",
			},
			wantErr: false,
		},
		{
			name: "enabled with OCI secret is valid",
			cfg: Config{
				Enabled:    true,
				Image:      "ghcr.io/trianalab/pacto/dashboard:1.0.0",
				Namespace:  "pacto-system",
				OCISecrets: []string{"registry-creds"},
			},
			wantErr: false,
		},
		{
			name: "enabled with invalid resource quantity fails",
			cfg: Config{
				Enabled:   true,
				Image:     "ghcr.io/trianalab/pacto/dashboard:1.0.0",
				Namespace: "pacto-system",
				Resources: ResourcesConfig{MemoryRequest: "not-a-quantity"},
			},
			wantErr: true,
			errMsg:  "invalid dashboard memory-request quantity",
		},
		{
			name: "enabled with valid resource overrides succeeds",
			cfg: Config{
				Enabled:   true,
				Image:     "ghcr.io/trianalab/pacto/dashboard:1.0.0",
				Namespace: "pacto-system",
				Resources: ResourcesConfig{CPURequest: "100m", CPULimit: "1", MemoryRequest: "256Mi", MemoryLimit: "1Gi"},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.errMsg)
				}
				if tt.errMsg != "" && !containsString(err.Error(), tt.errMsg) {
					t.Fatalf("expected error containing %q, got %q", tt.errMsg, err.Error())
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestBuildResources_Defaults(t *testing.T) {
	rc := ResourcesConfig{}
	res := rc.Build(DefaultResources())
	if res.Requests.Cpu().String() != "100m" {
		t.Errorf("expected default CPU request 100m, got %s", res.Requests.Cpu().String())
	}
	if res.Requests.Memory().String() != "128Mi" {
		t.Errorf("expected default memory request 128Mi, got %s", res.Requests.Memory().String())
	}
	if res.Limits.Memory().String() != "512Mi" {
		t.Errorf("expected default memory limit 512Mi, got %s", res.Limits.Memory().String())
	}
}

func TestBuildResources_AllOverrides(t *testing.T) {
	rc := ResourcesConfig{
		CPURequest:    "100m",
		CPULimit:      "500m",
		MemoryRequest: "256Mi",
		MemoryLimit:   "1Gi",
	}
	res := rc.Build(DefaultResources())
	if res.Requests.Cpu().String() != "100m" {
		t.Errorf("expected CPU request 100m, got %s", res.Requests.Cpu().String())
	}
	if res.Limits.Cpu().String() != "500m" {
		t.Errorf("expected CPU limit 500m, got %s", res.Limits.Cpu().String())
	}
	if res.Requests.Memory().String() != "256Mi" {
		t.Errorf("expected memory request 256Mi, got %s", res.Requests.Memory().String())
	}
	if res.Limits.Memory().String() != "1Gi" {
		t.Errorf("expected memory limit 1Gi, got %s", res.Limits.Memory().String())
	}
}

func containsString(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// TestConfigRefusesSignClientEqualToClient: the signing client must be a second
// client, so the session token never reaches Fulcio.
func TestConfigRefusesSignClientEqualToClient(t *testing.T) {
	cfg := Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:1.0.0", Namespace: "ns",
		Auth: AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb", SignClientID: "c",
			SignRedirectURL: "https://d/auth/sign/callback"}}
	if err := cfg.Validate(); err == nil || !containsString(err.Error(), "differ") {
		t.Fatalf("a sign client equal to the sign-in client: %v", err)
	}
	cfg.Auth.SignClientID = "c-sign"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("a separate sign client is valid: %v", err)
	}
}

// TestConfigRefusesSignClientWithoutIssuer: the signing login runs at the
// sign-in issuer and returns to its own redirect URL.
func TestConfigRefusesSignClientWithoutIssuer(t *testing.T) {
	cfg := Config{Enabled: true, Image: "ghcr.io/trianalab/pacto/dashboard:1.0.0", Namespace: "ns",
		Auth: AuthConfig{SignClientID: "c-sign", SignRedirectURL: "https://d/auth/sign/callback"}}
	if err := cfg.Validate(); err == nil || !containsString(err.Error(), "issuer") {
		t.Fatalf("a sign client without an issuer: %v", err)
	}
	cfg.Auth = AuthConfig{IssuerURL: "https://idp", ClientID: "c", RedirectURL: "https://d/cb", SignClientID: "c-sign"}
	if err := cfg.Validate(); err == nil || !containsString(err.Error(), "redirect URL") {
		t.Fatalf("a sign client without a redirect URL: %v", err)
	}
}

// TestValidateImageAndResourceErrors (R2.5, operator-11) pins the dashboard's
// image and resource errors verbatim: component.Workload words them for every
// managed workload.
func TestValidateImageAndResourceErrors(t *testing.T) {
	for _, tc := range []struct {
		cfg  Config
		want string
	}{
		{Config{Enabled: true, Image: "r/dashboard:latest", Namespace: "ns"}, "dashboard image must not use 'latest' tag: r/dashboard:latest"},
		{Config{Enabled: true, Image: "r/dashboard", Namespace: "ns"}, "dashboard image must not use 'latest' tag: r/dashboard"},
		{Config{Enabled: true, Image: "r/dashboard:v1", Namespace: "ns", Resources: ResourcesConfig{MemoryRequest: "not-a-quantity"}}, ""},
	} {
		err := tc.cfg.Validate()
		if err == nil {
			t.Fatalf("%+v validated", tc.cfg)
		}
		if tc.want == "" {
			tc.want = (ResourcesConfig{MemoryRequest: "not-a-quantity"}).Validate("dashboard").Error()
		}
		if err.Error() != tc.want {
			t.Errorf("Validate() = %q, want %q", err, tc.want)
		}
	}
}
