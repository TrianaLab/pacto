---
"@pacto/core": minor
"@pacto/starter-catalog": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/k8s-docs": patch
---

The starter catalog ships its golden paths under one name, its gates and a starting path to production.

- Golden path entries are `kind: golden-path` under `golden-paths/`. A pack that still says `template` is read as `golden-path`, and the catalog plan notes it.
- The catalog ships the gates `impact`, `readiness`, `approval` and `vulnerability` and the ladder `default`: staging, then production, with the offerings and interfaces the starter golden paths use and the impact, readiness and approval gates on the step into production. `pacto block starter` publishes each one as the installation's own, signed with the installation key, unless the installation already has a gate of that name or a path to production. The ladder is also left out when `--seed-ladder` (the chart's `delivery.environments.ladder`, which the operator now passes) names other environments, so the promoter keeps following that seed. After an upgrade, a gate or the path to production the import published and nobody changed since takes the newer catalog's values in the pending draft. A person's own catalog copy skips them.
- The `observability-stack` golden path (1.1.0) takes a `gateway` variable, `shared-gateway` by default, for its routes and DNS records.
- `catalog/starter/README.md` lists every entry with its version and the page that documents it.
