package catalog

import (
	"cmp"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/catalogpack"
	"github.com/trianalab/pacto/v5/pkg/contract"
)

// TestStarterSetupDocsPresent: the adapters that need an external system
// (the DNS zone, the ACME authority, the identity provider) declare it as
// an external dependency with a setup-<name> readiness claim, and ship
// setup steps for every cloud provider (aws, azure, gcp and generic) and
// an agent prompt that the one loader reads; every other external
// dependency of a starter bundle has the steps its own provider needs.
func TestStarterSetupDocsPresent(t *testing.T) {
	s := source(t)
	needs := map[string]string{"dns-record-external-dns": "dns-zone", "certificate-cert-manager": "acme-issuer", "oidc-auth-envoy-gateway": "identity-provider"}
	// The cloud providers these adapters run on, and Cloudflare for the
	// zone and the certificates behind its tunnel; the other recipe-only
	// targets (hetzner, oracle) ship no steps for them.
	onClouds := []string{"aws", "azure", "gcp", block.SetupGeneric}
	withCloudflare := append(slices.Clip(onClouds), "cloudflare")
	clouds := map[string][]string{"dns-record-external-dns": withCloudflare, "certificate-cert-manager": withCloudflare, "oidc-auth-envoy-gateway": onClouds}
	// The adapters whose producer the platform team installs: the external
	// requirement each declares, set up through its generic steps.
	producers := map[string]string{"secrets-store-openbao": "external-secrets", "secrets-store-aws-secrets-manager": "external-secrets",
		"secrets-store-azure-key-vault": "external-secrets", "secrets-store-gcp-secret-manager": "external-secrets",
		"agent-sandbox-gvisor": "agent-sandbox-controller", "agent-sandbox-kata": "agent-sandbox-controller",
		"cache-valkey": "flux", "observability-otel-collector": "opentelemetry-operator", "backup-velero": "velero", "pacto-helm": "flux", "pacto-k3s": "host",
		"model-kserve": "ai-gateway", "model-envoy-ai-gateway": "ai-gateway",
		"postgresql-cloudnativepg": "cloudnativepg", "postgresql-aws-rds": "aws-account", "bucket-cloudflare-r2": "cloudflare-account",
		"postgresql-gcp-cloud-sql": "gcp-project", "postgresql-azure-flexible-server": "azure-subscription", "cache-upstash": "upstash-account"}
	// The offerings that ship steps for a backend the platform does not
	// provision: an external PostgreSQL, and Oracle Cloud Vault, for which
	// the catalog has no adapter. A person follows them, so they carry no
	// agent prompt.
	offerings := map[string][]string{"postgresql": {block.SetupGeneric}, "secrets-store": {"oracle"}}
	seen := map[string]bool{}
	for _, e := range s.Bundles() {
		b, err := s.Bundle(t.Context(), e)
		if err != nil {
			t.Fatal(err)
		}
		blk := starterBlock(b)
		blk.Name = e.Name
		providers := []string{}
		for _, q := range blk.Requires {
			if q.Readiness == "" {
				t.Errorf("%s: external %s has no setup-%s readiness claim", e.Name, q.Name, q.Name)
			}
			providers = append(providers, q.Provider)
		}
		if dep, ok := producers[e.Name]; ok {
			seen[e.Name] = true
			if len(blk.Requires) != 1 || blk.Requires[0].Name != dep {
				t.Errorf("%s: requires %+v, want external %s", e.Name, blk.Requires, dep)
			}
		}
		if dep, ok := needs[e.Name]; ok {
			if e.Kind != catalogpack.KindAdapter || len(blk.Requires) != 1 || blk.Requires[0].Name != dep {
				t.Errorf("%s: requires %+v, want external %s", e.Name, blk.Requires, dep)
			}
			providers = clouds[e.Name]
		}
		if e.Kind == catalogpack.KindOffering {
			providers = append(providers, offerings[e.Name]...)
			seen["offering/"+e.Name] = len(offerings[e.Name]) > 0
		}
		for _, p := range providers {
			doc, err := block.Setup(blk, p)
			if err != nil || !strings.HasPrefix(doc.Steps, "# Set up "+e.Name+" on ") || (doc.AgentPrompt == "" && e.Kind != catalogpack.KindOffering) || !strings.Contains(doc.Steps, "## Check the setup") {
				t.Errorf("%s %s: %v %.60q", e.Name, p, err, doc.Steps)
			}
		}
	}
	for n := range producers {
		if !seen[n] {
			t.Errorf("the catalog has no adapter %s", n)
		}
	}
	for n := range offerings {
		if !seen["offering/"+n] {
			t.Errorf("the catalog has no offering %s", n)
		}
	}
}

// starterBlock is b's files and external requirements as the kernel reads
// them.
func starterBlock(b *contract.Bundle) block.Block {
	blk := block.Block{Files: map[string][]byte{}}
	_ = fs.WalkDir(b.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			blk.Files[path], _ = fs.ReadFile(b.FS, path)
		}
		return nil
	})
	for _, d := range b.Contract.Dependencies {
		if d.External && d.Ref == "" {
			blk.Requires = append(blk.Requires, block.Requirement{Kind: block.RequirementExternal, Name: d.Name,
				Readiness: claim(b.Contract, "setup-"+d.Name), Provider: block.SetupProvider(cmp.Or(d.Identity, d.Name))})
		}
	}
	return blk
}

// claim is id when c declares that readiness claim, "" otherwise.
func claim(c *contract.Contract, id string) string {
	if c.Readiness != nil {
		for _, cl := range c.Readiness.Claims {
			if cl.ID == id {
				return id
			}
		}
	}
	return ""
}
