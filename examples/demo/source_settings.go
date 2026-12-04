package main

import (
	"github.com/trianalab/pacto/v4/pkg/block"
	"github.com/trianalab/pacto/v4/pkg/delivery"
	"github.com/trianalab/pacto/v4/pkg/oci"
)

// The demo installation's settings history (511-S9): three signed settings
// declarations, newest first, as GET /api/block/list?kind=settings answers
// them on a real installation (pacto-settings:settings-<n>). Version 1 is
// what the install wrote, version 2 turned break-glass on and version 3
// widened the operator to two replicas. The history lives in the tab's
// block registry: nothing here is a published demo bundle. Its level and
// registry are what the installation detection reads (detected.json).

var demoSettingsDocs = []string{
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 2\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  mcp:\n    enabled: true\n  backstage:\n    url: https://backstage.northwind.example\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  breakGlass:\n    enabled: true\n    windowMinutes: 60\n  admissionPolicies:\n    enabled: true\n" +
		"crossplane:\n  offerings:\n    enabled: true\n",
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 1\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  mcp:\n    enabled: true\n  backstage:\n    url: https://backstage.northwind.example\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  breakGlass:\n    enabled: true\n    windowMinutes: 60\n  admissionPolicies:\n    enabled: true\n" +
		"crossplane:\n  offerings:\n    enabled: true\n",
	"profile: govern\nscope: cluster\nregistry: ghcr.io/acme\nreplicaCount: 1\nleaderElection:\n  enabled: true\n" +
		"dashboard:\n  mcp:\n    enabled: true\n" +
		"delivery:\n  enabled: true\n  environments:\n    enabled: true\n  admissionPolicies:\n    enabled: true\n" +
		"crossplane:\n  offerings:\n    enabled: true\n",
}

var demoSettingsSigners = []string{"oidc:alice@northwind.example", "oidc:carol@northwind.example", "helm install (platform-ci)"}

// demoSettingsHistory is the history, newest first.
func demoSettingsHistory() []block.Block {
	out := make([]block.Block, len(demoSettingsDocs))
	for i, doc := range demoSettingsDocs {
		tag := delivery.SettingsTagPrefix + string(rune('0'+len(demoSettingsDocs)-i))
		out[i] = block.Block{Ref: block.Ref{Repo: demoProducerRegistry + "/" + oci.SettingsRepository, Version: tag, Digest: makerDigest("settings " + tag)},
			Kind: block.KindSettings, Name: oci.SettingsRepository, Version: tag, Files: map[string][]byte{"settings.yaml": []byte(doc)},
			Provenance: block.Provenance{Signer: demoSettingsSigners[i]}}
	}
	return out
}
