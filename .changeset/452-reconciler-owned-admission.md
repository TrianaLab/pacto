---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

Every object the installation reconciles from OCI is guarded by admission (`WrittenOutsideBlock`). `stage-writes` lets only the promoter write a Stage, through any served version (break-glass and `system:masters` aside); a Stage written by hand is adopted by a Stage block plan. The promoter owns every field of a Stage block's Stage, so a direct write to its gates, approval or deadlines is put back; on a Stage it creates from a placement it puts back the fields the placement derives and keeps the approval the autonomy ramp lifts. `pacto-writes` lets only what applies a published service version (the GitOps controllers, Flux's helm-controller, the `<service>-deployer` identity), the operator and break-glass write a Pacto resource, and refuses `spec.contractRef.inline` unless `delivery.admissionPolicies.allowInlineContracts` is set. `composite-writes` lets only the Crossplane provider adapter, Crossplane core and the promoter write a composite of the Pacto catalog group, such as a PactoInstallation. A Stage block no longer published retires its Stage, `helm uninstall` deletes the Stages blocks created, and deleting or retiring a Stage block with an open operation on its Stage is refused with `BlockInUse`. A `--set`-only plan of the platform map publishes the map it produced.
