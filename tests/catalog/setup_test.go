package catalog

import (
	"cmp"
	"io/fs"
	"strings"
	"testing"

	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/catalogpack"
	"github.com/trianalab/pacto/v4/pkg/contract"
)

// TestStarterSetupDocsPresent: the offerings that need an external system
// (the DNS zone, the ACME authority, the identity provider) declare it as
// an external dependency with a setup-<name> readiness claim, and ship
// setup steps for every provider and an agent prompt that the one loader
// reads; every other external dependency of a starter bundle has the steps
// its own provider needs.
func TestStarterSetupDocsPresent(t *testing.T) {
	s := source(t)
	needs := map[string]string{"dns-record": "dns-zone", "certificate": "acme-issuer", "oidc-auth": "identity-provider"}
	// The starters whose producer the platform team installs: the external
	// requirement each declares, set up through its generic steps. Once a
	// starter implements an interface its adapters declare it.
	producers := map[string]string{"secrets-store": "external-secrets", "agent-sandbox": "agent-sandbox-controller",
		"cache": "flux", "observability": "opentelemetry-operator", "backup": "velero", "pacto": "flux",
		"model-kserve": "ai-gateway", "model-envoy-ai-gateway": "ai-gateway",
		"postgresql-cloudnativepg": "cloudnativepg", "postgresql-aws-rds": "aws-account"}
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
			if e.Kind != catalogpack.KindOffering || len(blk.Requires) != 1 || blk.Requires[0].Name != dep {
				t.Errorf("%s: requires %+v, want external %s", e.Name, blk.Requires, dep)
			}
			providers = block.SetupProviders
		}
		for _, p := range providers {
			doc, err := block.Setup(blk, p)
			if err != nil || !strings.HasPrefix(doc.Steps, "# Set up "+e.Name+" on ") || doc.AgentPrompt == "" || !strings.Contains(doc.Steps, "## Check the setup") {
				t.Errorf("%s %s: %v %.60q", e.Name, p, err, doc.Steps)
			}
		}
	}
	for n := range producers {
		if !seen[n] {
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
