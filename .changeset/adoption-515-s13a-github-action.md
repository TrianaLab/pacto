---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

The Pacto GitHub Action ships from this repository as `trianalab/pacto`, listed on the GitHub Marketplace as Pacto Contract CI. Its `action.yml` sits at the repository root and moves in lockstep with the CLI: the action at a release commit installs the CLI of that release and checks each download against the release's `checksums.txt` and its SLSA provenance attestation. Each release moves the major tag (`v5`) forward to its commit, so `uses: trianalab/pacto@v5` follows every release of the major, and the GitHub Release notes open with how to use the action.

On a pull request the action keeps one comment updated in place: the verdict, who the change affects with how Pacto knows (observed, declared or inferred), an impact diagram, what changed in each contract, what merging triggers, readiness and compliance, refusals with their catalog code and next step, and a prompt to fix it with an agent. A blocked consumer reads as `DependencyRangeBroken`, `GuaranteeUnmet`, `ConsumerPolicyFailed` or `RangePolicyFailed`; a consumer Pacto cannot verify reads as unknown, never as safe. When Pacto knows the fix, an inline suggestion lands on the `pacto.yaml` line and is never posted twice. A check run named Pacto carries the verdict and one annotation per suggestion and refusal; without `checks: write`, or on a pull request from a fork, the action writes the job summary and workflow-command annotations instead. The comment stays quiet: with no contract change it posts nothing, and a safe change shrinks it to one line. `pacto ci comment <plan.json>` renders the same comment from the plan JSON, so an agent reads the facts a person reads.

What merging triggers comes from the registry: the operator's signed target snapshot now carries the installation ladder's declared and confirmed rungs, so a runner with the delivery trust config and no kubeconfig states each rung. With no trusted snapshot `pacto ci` reads the ladder from the current cluster, and with neither it says the ladder is unknown.

**Breaking:**

- `pacto ci init` writes a two-job caller of `trianalab/pacto` in fifteen lines in place of the `TrianaLab/pacto-actions` reusable workflow: `plan` on pull requests with read access plus `pull-requests: write` and `checks: write`, and `publish` on a push to the default branch with `packages: write` and `id-token: write`. Run `pacto ci init` again, or follow "pacto-actions to trianalab/pacto" in `MIGRATION.md`.
- The action refuses `pacto-version: latest`; set a release, or leave it empty for the release of the action.
- `command: validate`, `diff`, `doc` and `impact` are gone: use `command: setup`, then run `pacto validate`, `pacto diff`, `pacto doc` or `pacto impact` in a `run:` step.

`TrianaLab/pacto-actions` is retired; bundles its v2 workflow signed keep verifying.
