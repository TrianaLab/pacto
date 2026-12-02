---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": minor
---

Declare environments as offerings that produce a cluster. A 2.6 contract names the offering behind a preview with `environments[].offering`, and the chart builds ladder rungs from `delivery.environments.offerings`. `pacto block plan environment-offering/<name>` (and `pacto_block_plan` with kind `environment-offering`) plans the environment as one provision Operation with the offering pinned, its closed parameters and targets checked and a person asked for production, unlisted targets and every delete that is not a declared expiry. A target's ProviderConfig must exist with federated identity (`ProviderConfigMissing`, `StaticCredentialsRefused`, `TargetNotAllowed`), an offering is accepted only with the cluster interface (`ClusterInterfaceMissing`) and a non-expiry delete waits for a person (`EnvironmentDeleteNeedsPerson`). Once the produced cluster reports Ready it joins the hub as a member with no manual step, deliveries into it wait until it is ready and it retires when `expires` passes. `pacto ci --publish --environment <name>` (the GitHub Action's `environment` input) publishes a pull request into any declared environment. The fleet reads environments as entities on every surface, the dashboard shows them with their offering's targets, and the starter catalog gains a vcluster environment offering. Pacto writes only claims and never holds a cloud credential.
