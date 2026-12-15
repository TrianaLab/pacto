---
"@pacto/core": major
"@pacto/k8s-module": major
---

The core Go module path moves to `github.com/trianalab/pacto/v5`. Go importers require `github.com/trianalab/pacto/v5@v5.0.0` and rewrite their import paths, and `go install github.com/trianalab/pacto/v5/cmd/pacto@latest` installs the CLI. The operator module `github.com/trianalab/pacto/integrations/kubernetes/v7` requires core `v5.0.0`, and the Kubernetes integration supports Pacto core `>=5.0.0`.

Core 5 also ships the breaking changes listed in this release: one building-block tool family (`pacto block` on the CLI and `pacto_block_*` over MCP) replaces `pacto declare`, `pacto accept`, `pacto tui`, `pacto_create`, `pacto_declare`, `pacto_accept` and `pacto_create_service`, with no alias. MIGRATION.md, "Core 5: one building-block tool family", has the command and tool maps and the import rewrite.
