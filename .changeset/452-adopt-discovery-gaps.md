---
"@pacto/core": patch
---

`pacto init` reads what a platform monorepo really runs.

- A folder that is only a Helm chart is read like a Dockerfile folder: what it cannot tell is Unknown, with no invented OpenAPI, state or capabilities. A library chart is refused.
- A wrapper chart's values under each dependency's alias or name give the image, ports and environment keys; several images there are several components, one contract each.
- A cluster URL in Helm values becomes a dependency, matched against `--fleet` with compatibility unknown, like one in the workload's environment.
- A Crossplane claim or composite resource proposes the offering contract in `--fleet` whose `service.offering` is its kind, lowercased.
- `tests/`, `test/`, `testdata/`, `fixtures/`, `__fixtures__/` and `examples/` folders are never read as the service, and `pacto init` lists them.
- Several folders that would get one name are named `<parent>-<name>`, and a name another contract in `--fleet` has is Unknown.
- `pacto ci` and `pacto migrate` skip a chart's `templates/`, `charts/` and `crds/` folders, and a blocked row in a test folder names the `.pactoignore` line that leaves it out.
- At a monorepo root, `pacto init` names the service folders to pass instead.
