package app

import (
	"gopkg.in/yaml.v3"

	"github.com/trianalab/pacto/v5/pkg/block"
	"github.com/trianalab/pacto/v5/pkg/contract"
	"github.com/trianalab/pacto/v5/pkg/producer"
)

// withPreview is req for c: a new service c previews (block.PreviewChanges)
// carries the preview's id and the environments its edit adds, which the
// declare engine writes into the draft (previewContract).
func withPreview(req DeclareRequest, c block.Change) DeclareRequest {
	if c.Preview != "" {
		req.Preview, req.PreviewEnvironments = c.Preview, previewEnvironments(c)
	}
	return req
}

// previewEnvironments are the environments[] entries preview change c adds:
// its add_environments, which block.PreviewChanges always sets.
func previewEnvironments(c block.Change) []any {
	envs, _ := c.Edit.Set["add_environments"].([]any)
	return envs
}

// previewPactoVersion is the first pactoVersion whose environments name an
// offering, which keeps every older field: a draft at an older one is
// raised to it.
const previewPactoVersion = "2.6"

// previewContract is raw, a new service's contract as its start drafted
// it, as preview id publishes it: add appended to its environments[] and
// its version a prerelease of the preview, at pactoVersion 2.6 or newer. Every start's draft takes this
// one step: the scratch draft in planScratch, the declare engine's
// (workload, external, golden path) in finish.
func previewContract(raw []byte, id string, add []any) []byte {
	var doc struct {
		PactoVersion string `yaml:"pactoVersion"`
		Service      struct {
			Version string `yaml:"version"`
		} `yaml:"service"`
		Environments []any `yaml:"environments"`
	}
	// ponytail: raw is a contract its engine drafted, so it decodes and its
	// root and service are mappings producer.SetYAML sets.
	_ = yaml.Unmarshal(raw, &doc)
	raw, _ = producer.SetYAML(raw, []string{"environments"}, append(doc.Environments, add...))
	raw, _ = producer.SetYAML(raw, []string{"service", "version"}, block.PreviewVersion(doc.Service.Version, "", id, false))
	if contract.Older(doc.PactoVersion, previewPactoVersion) {
		raw, _ = producer.SetYAML(raw, []string{"pactoVersion"}, previewPactoVersion)
	}
	return raw
}
