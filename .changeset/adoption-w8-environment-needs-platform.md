---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Under `scope: namespace` the chart renders no composition installer (no ServiceAccount, Role or RoleBinding `pacto-composition-installer`), as it renders no Crossplane adapter and no producer installer there, and `platform.compositionInstaller.namespaces` does nothing. `pacto block plan environment-offering/<name>`, `pacto_block_plan` and `POST /api/block/plan` refuse an environment planned against an installation that advertises scope namespace with the new code `EnvironmentNeedsPlatform`: environment offerings need profile platform at scope cluster.
