---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Every building block kind is now one row of data in the kernel: where its schema of truth lives, the field each parameter binds to, who uses a block of it and the one in-use code, the objects it writes, the access it grants, the changes that need a person and the record its publish writes. The kernel knows fourteen kinds; a kind whose row is still being filled has no planner. The new [Building blocks](https://pacto.run/latest/building-blocks/) page describes the rules.

- `pacto block get <ref> --detail schema [--path <field>]` explains any field of a block from its kind's schema at the block's exact version, with the field a parameter binds to and the reference page; `pacto block plan --explain <field>` answers the same for the block a start pins and plans nothing.
- `pacto block plan` and `pacto block test` render an offering whose bundle hosts its producer (`xrd.yaml` and `composition.yaml`): the composite the Crossplane adapter writes and the objects its Composition composes from it.
- `pacto block test` also renders every parameter at its minimum, default and maximum, re-applies and rolls back the render as a dry run and checks every object carries the block's labels. A render hides secret data and every `writeOnly` field. With `--intent` or `--plan` it tests the draft a plan would publish; `--sandbox` starts a test instance that carries `pacto.trianalab.io/expires`, which the Crossplane adapter deletes once it has passed. An agent needs a person for a sandbox unless the producer declares that it costs nothing.
- `pacto block list --touched [--relation managed|adopted|wrapped|observed]` lists the Flux objects Pacto wrote, read with your own Kubernetes credentials, with the block, service, environment and relation each carries. The answer is partial while the composites of offerings and observed objects are not listed, and for any resource your credentials cannot list.
- `pacto block plan --start` accepts `upgrade-origin:<ref>` and `revision:<digest>`; a kind with no planner for them refuses them.
- Every object Pacto writes for a block carries `app.kubernetes.io/managed-by: pacto`, `pacto.trianalab.io/block`, `block-version`, `service` and `environment` and the annotation `pacto.trianalab.io/source`.
- New refusal codes: `VersionInUse`, `OfferingInUse`, `GoldenPathInUse`, `LadderInUse`, `EnvironmentInUse`, `CatalogInUse`, `BlockInUse`, `OfferingWithoutProducer`, `ProducerNotFound`, `ProducerVersionMissing`, `NameInvalid`, `NameTaken`, `ObjectNotLabeled`, `SlotRequired`, `SlotTypeMismatch`, `DefaultOutOfRange` and `ParameterPrivileged`. A provision change gains `expires`.

**Breaking:**

- The operator labels what it writes `app.kubernetes.io/managed-by: pacto` instead of `pacto-operator`, and relabels the objects it owns on its next reconcile, with one `PactoRelabeled` Event per batch. Selectors read both values until core 6, and `pacto block list --touched --relation managed` marks an object still labelled `pacto-operator` as legacy. Once the operator has relabelled its objects, downgrading to an earlier operator is unsupported.
- `NameInvalid` and `NameTaken` replace `TemplateNameInvalid` and `TemplateNameTaken`, for every block, service and golden path name (neither old code was in a release).
- Each parameter of a block must bind to a real field: one that binds to none is refused with `ParameterNotDeclared`, one wider than its field with `ParameterOutOfRange`, a default outside its parameter with `DefaultOutOfRange` and one that exposes a field that grants access other than as a fixed value or a tunable enum with `TierNotTunable`. A parameter that exposes such a field at all waits for a person (`ParameterPrivileged`). A schema that cannot be read refuses the block.
- An offering whose bundle names no producer in `producers.yaml` and hosts none is refused with `OfferingWithoutProducer`; a producer the registry does not hold is `ProducerNotFound` or `ProducerVersionMissing`.
- Deleting or retiring a block is refused with the kind's in-use code while anything uses it, when the uses cannot be read and when a kind cannot tell yet, and `pacto block publish` checks the uses again.
- `pacto block publish` refuses a plan with `PlanStale` when the block's head in the registry moved since the plan was made.
