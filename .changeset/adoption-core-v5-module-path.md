---
"@pacto/core": major
---

The core Go module path moves to `github.com/trianalab/pacto/v5`. Go importers require `github.com/trianalab/pacto/v5@v5.0.0` and rewrite their import paths, and `go install github.com/trianalab/pacto/v5/cmd/pacto@latest` installs the CLI. The operator module `github.com/trianalab/pacto/integrations/kubernetes/v7` requires core `v5.0.0`.

Core 5 writes every building block through one family, `pacto block` on the CLI and `pacto_block_*` over MCP, and the per-kind write commands and tools are removed with no alias:

- `pacto declare <workload>` is `pacto block plan service --start workload:<name>`; an external system is `--start external:<identity> --owner <team>` and an inferred offering `pacto block plan offering/<name> --start inferred:<ref>`.
- `pacto accept <service>` is `pacto block plan service/<ref-or-dir>` with `--proposed`, `--accept`, `--break` or `--from-draft`. `pacto block publish` publishes the plan a person reviewed.
- `pacto tui` is the dashboard, or `pacto fleet -o table`.
- `pacto_create` is `pacto_block_plan` with kind `service` and start `scratch`; `pacto_declare` is `pacto_block_plan` with start `workload`, `external` or `inferred`, then `pacto_block_publish`; `pacto_accept` is `pacto_block_plan` with `accept`, then `pacto_block_publish`; `pacto_create_service` is `pacto_block_plan` with kind `golden-path` and start `golden_path`, then `pacto_block_publish`.
- Every refusal carries one code from `refusal-catalog/v1`. The codes renamed while the catalog was built (`OfferingNotConsumable` is `OfferingNotAccepted`, `OfferingUnknown` is `OfferingAcceptanceUnknown`) were never in a release.

MIGRATION.md, "Core 5: one building-block tool family", has the command, tool and code maps and the import rewrite.
