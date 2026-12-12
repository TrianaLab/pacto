# Pacto v1 to v2 Migration Guide

This guide migrates Pacto contracts from v1.0 to v2.0, a clean break that refines the contract model and adds compliance evaluation. Three principles hold: workload lifecycle is a service concern, capabilities are extensible and interface-bound, and configuration and dependency requirements are explicit.

## Why v2 moves runtime data out of the contract

Most shape changes below follow one principle: **the contract defines stable operational intent; runtime-specific observation and execution belong to integrations.** A contract says what a service *is*. Deployment detail and cluster state belong elsewhere, or the contract drifts with every deployment change.

v2 sorts each v1 field into its home:

| v1 field | Belongs to | v2 home |
|---|---|---|
| `service.image` | Delivery (which artifact to run) | Deployment manifests / CI, not the contract |
| `interfaces[].port` | Deployment (where it is bound) | Deployment manifests; the contract keeps the interface `ref` |
| `runtime.lifecycle` (upgrade strategy, graceful shutdown) | Deployment (how it rolls out) | Deployment manifests |
| `scaling` (replicas, min/max) | Deployment (how it scales) | Deployment manifests / autoscaler config |
| `runtime.workload`, `runtime.state` | Intent (what it is) | Promoted to top-level `workload`, `state` |
| `runtime.health`, `runtime.metrics` | Intent (what it exposes) | The discriminated `capabilities[]` array |
| *(new in v2)* runtime observations | Observation (what it looks like now) | External `Evidence`, evaluated against the contract — never stored in it |

Service-specific data with no first-class field goes in `metadata` (free-form) or `extensions` (namespaced tooling data). Runtime *state* is never declared: the evaluation engine collects it as evidence and compares it with the contract.

## Quick Reference

| Aspect | v1 | v2 |
|--------|----|----|
| **Schema version** | `pactoVersion: "1.0"` | `pactoVersion: "2.0"` |
| **Top-level structure** | Nested `runtime` section | Top-level `workload`, `state`, `capabilities` |
| **Interfaces** | `type: http`, `contract:` | `type: openapi`, `ref:` |
| **Capabilities** | Flat `health`/`metrics` under `runtime` | Discriminated `capabilities[]` with optional `binding` |
| **Dependencies** | Had optional `required` field | Mandatory `required: true/false` |
| **Configurations** | No `required` field | Mandatory `required: true/false` |
| **Removed fields** | `runtime.lifecycle`, `scaling`, `service.image` | Removed (out of scope for contracts) |
| **Readiness** | `checks` array | `claims` array |

## Contract Shape Changes

### 1. Schema Version

Update the schema version:

```yaml
# v1
pactoVersion: "1.0"

# v2
pactoVersion: "2.0"
```

### 2. Service Section

**Remove `service.image`** (deployment artifact, not contract concern):

```yaml
# v1
service:
  name: my-service
  version: 1.0.0
  image: ghcr.io/org/my-service:1.0.0  # REMOVE THIS

# v2
service:
  name: my-service
  version: 1.0.0
  # image removed
```

### 3. Interfaces

Change interface `type` from `http` to spec-kind (`openapi`, `asyncapi`, `grpc`) and rename `contract` to `ref`. Remove `port` (runtime binding, not contract concern):

```yaml
# v1
interfaces:
  - name: http-api
    type: http
    port: 8080              # REMOVE
    contract: interfaces/openapi.json  # RENAME to ref
    visibility: public

# v2
interfaces:
  - name: http-api
    type: openapi           # spec-kind: openapi, asyncapi, grpc
    ref: interfaces/openapi.json
    visibility: public
```

### 4. Workload and State (Top-Level)

Move `runtime.workload` and `runtime.state` to top level:

```yaml
# v1
runtime:
  workload: service
  state:
    type: stateless
    persistence:
      scope: local
      durability: ephemeral
    dataCriticality: low

# v2
workload: service

state:
  type: stateless
  persistence:
    scope: local
    durability: ephemeral
  dataCriticality: low
```

Valid `workload` values: `service`, `job`, `scheduled`.

Valid `state.type` values: `stateless`, `stateful`, `hybrid`.

### 5. Capabilities (Health and Metrics)

Convert flat `runtime.health` and `runtime.metrics` to the discriminated `capabilities` array with optional `binding`:

```yaml
# v1
runtime:
  health:
    interface: http-api
    path: /health
  metrics:
    interface: http-api
    path: /metrics

# v2
capabilities:
  - type: health
    binding:
      type: http
      interface: http-api
      path: /health
  - type: metrics
    binding:
      type: http
      interface: http-api
      path: /metrics
```

Standard capability types: `health`, `metrics`.

Extension capabilities require a namespaced `ref` (e.g., `example.com/custom`) and do NOT support `binding` this release:

```yaml
# Extension capability (v2)
capabilities:
  - type: extension
    ref: example.com/custom-capability
```

### 6. Dependencies (Mandatory `required` Field)

Every dependency MUST declare `required: true` or `required: false`:

```yaml
# v1
dependencies:
  - name: postgresql
    ref: oci://ghcr.io/org/postgresql-pacto
    compatibility: "^16.0.0"
    # required was optional in v1

# v2
dependencies:
  - name: postgresql
    ref: oci://ghcr.io/org/postgresql-pacto
    required: true          # MANDATORY in v2
    compatibility: "^16.0.0"
```

`required: true` means the service cannot function without it; `required: false` means the service degrades gracefully when unavailable.

### 7. Configurations (Mandatory `required` Field)

Every configuration MUST declare `required: true` or `required: false`:

```yaml
# v1
configurations:
  - name: app
    schema: configuration/schema.json
    # required was not present in v1

# v2
configurations:
  - name: app
    schema: configuration/schema.json
    required: true          # MANDATORY in v2
```

`required: true` means confirmed absence at runtime is a violation; `required: false` means the configuration is optional.

### 8. Readiness (Rename `checks` to `claims`)

Rename the `readiness.checks` array to `readiness.claims`:

```yaml
# v1
readiness:
  minScore: 80
  expires: "2027-01-31"
  checks:
    - id: dashboard
      # ...

# v2
readiness:
  minScore: 80
  expires: "2027-01-31"
  claims:              # RENAMED from checks
    - id: dashboard
      # ...
```

### 9. Removed Fields

v2 REMOVES these v1 fields (out of contract scope):

- `runtime.lifecycle` (deployment strategy, belongs in deployment manifests)
- `scaling` (runtime scaling behavior, belongs in deployment manifests)
- `service.image` (deployment artifact reference, belongs in deployment manifests)

## Compliance Model Changes

Pacto 2.0 evaluates contracts against runtime evidence to determine compliance status.

### Contract Status

Contracts have a validity axis and a runtime evaluation axis:

- **Validity**: `Valid` or `Invalid` (structural validation)
- **Runtime Evaluation** (for valid contracts only):
  - `Compliant`: all required assertions satisfied
  - `NonCompliant`: confirmed runtime drift from contract
  - `Unknown`: required assertion could not be evaluated (missing/insufficient evidence)
  - `Warning`: only advisory issues (optional assertions or non-blocking findings)
  - `Reference`: contract declares no workload (reference-only bundle)
  - `NotEvaluated`: the contract declares a workload but was never runtime-evaluated at all — what an offline OCI, cache or local source looks like. The operator never emits it; a targeted contract it evaluated but could not decide is `Unknown`.

### Findings and Evidence

Runtime evaluation produces **findings** with severities:

- `error`: confirmed violation (e.g., `DEPENDENCY_UNREACHABLE`, `CAPABILITY_ABSENT`)
- `unknown`: insufficient or missing evidence (e.g., `EVIDENCE_MISSING`, `COLLECTION_FAILED`)
- `warning`: advisory issues only
- `info`: informational findings

Findings reference **evidence** collected from runtime observations (workload type, persistence, capability endpoints, dependency reachability, configuration presence).

### Evaluation Coverage

Coverage is a metadata metric separate from compliance status: the share of required assertions with conclusive observations (outcome: observed) versus inconclusive or missing evidence.

## Operator CR Changes

The `pacto.trianalab.io/v1alpha1` `Pacto` CR gains runtime bindings that let the operator observe interfaces and configurations under the compliance model. Bindings nest under `spec.target`.

### Spec Changes

**Interface Bindings** (new, optional):

```yaml
spec:
  target:
    serviceName: my-service
    interfaceBindings:
      - interface: http-api      # contract interfaces[].name
        servicePort: 8080        # Service port name or number
```

Binds declared interface names to Kubernetes Service ports for interface availability observation.

**Config Bindings** (new, optional):

```yaml
spec:
  target:
    serviceName: my-service
    configBindings:
      - configuration: app       # contract configurations[].name
        kind: ConfigMap          # ConfigMap or Secret
        name: my-service-config
      - configuration: secrets
        kind: Secret
        name: my-service-secrets
```

Binds declared configuration names to the ConfigMap/Secret backing each for configuration presence observation.

**Flags**:

- `--stabilization-window`: grace period before a sustained negative becomes a confirmed finding (default 2m)
- `--enable-metrics-observation`: opt-in metrics endpoint probing (default false)

### Status Changes

`status` now reports:

```yaml
status:
  contractStatus: Compliant  # or NonCompliant, Unknown, Warning, Invalid, Reference, NotEvaluated
  findings:
    - code: CAPABILITY_ABSENT
      severity: error
      category: RuntimeDrift
      subject: health           # plain string identifying the assertion
      message: "health capability not observed"
  evaluationCoverage:           # metadata only; never changes contractStatus
    required: 5
    evaluated: 4
  observationWindows:           # a list; one entry per assertion with an open negative streak
    - kind: capability
      subject: health
      firstObservedNegativeAt: "2026-07-25T10:00:00Z"
```

## Before and After Example

### v1 Contract

```yaml
pactoVersion: "1.0"

service:
  name: acme-widget
  version: 2.1.0
  image: ghcr.io/org/acme-widget:2.1.0
  owner:
    team: acme-team

interfaces:
  - name: http
    type: http
    port: 8080
    contract: interfaces/openapi.json
    visibility: internal

configurations:
  - name: platform
    ref: oci://ghcr.io/org/platform-config
  - name: app
    schema: configuration/schema.json

dependencies:
  - name: postgresql
    ref: oci://ghcr.io/org/postgresql-pacto
    required: true
    compatibility: "^16.0.0"

runtime:
  workload: service
  state:
    type: stateful
    persistence:
      scope: shared
      durability: persistent
    dataCriticality: high
  lifecycle:
    upgradeStrategy: rolling
    gracefulShutdownSeconds: 30
  health:
    interface: http
    path: /health
  metrics:
    interface: http
    path: /metrics

scaling:
  replicas: 3

readiness:
  minScore: 80
  expires: "2027-01-31"
  checks:
    - id: dashboard
      type: url
      status: done
      evidence: https://grafana.acme.com/d/acme-widget
      weight: 30
```

### v2 Contract

```yaml
pactoVersion: "2.0"

service:
  name: acme-widget
  version: 2.1.0
  owner:
    team: acme-team

interfaces:
  - name: http
    type: openapi
    ref: interfaces/openapi.json
    visibility: internal

configurations:
  - name: platform
    ref: oci://ghcr.io/org/platform-config
    required: true
  - name: app
    schema: configuration/schema.json
    required: true

dependencies:
  - name: postgresql
    ref: oci://ghcr.io/org/postgresql-pacto
    required: true
    compatibility: "^16.0.0"

workload: service

state:
  type: stateful
  persistence:
    scope: shared
    durability: persistent
  dataCriticality: high

capabilities:
  - type: health
    binding:
      type: http
      interface: http
      path: /health
  - type: metrics
    binding:
      type: http
      interface: http
      path: /metrics

readiness:
  minScore: 80
  expires: "2027-01-31"
  claims:
    - id: dashboard
      type: url
      category: observability
      status: done
      evidence: https://grafana.acme.com/d/acme-widget
      weight: 30
```

### Key Changes

1. `pactoVersion` updated to `"2.0"`
2. `service.image` removed
3. Interface `type` changed from `http` to `openapi`
4. Interface `contract` renamed to `ref`
5. Interface `port` removed
6. Configuration and dependency `required` fields added (both `true`)
7. `runtime` section removed; `workload` and `state` moved to top level
8. `runtime.lifecycle` removed
9. `runtime.health` and `runtime.metrics` converted to `capabilities` array with discriminated `binding`
10. `scaling` section removed
11. `readiness.checks` renamed to `readiness.claims`

## Migration Checklist

- [ ] Update `pactoVersion` to `"2.0"`
- [ ] Remove `service.image` if present
- [ ] Update interface `type` from `http` to spec-kind (`openapi`, `asyncapi`, `grpc`)
- [ ] Rename interface `contract` to `ref`
- [ ] Remove interface `port`
- [ ] Add `required: true/false` to every dependency
- [ ] Add `required: true/false` to every configuration
- [ ] Move `runtime.workload` to top-level `workload`
- [ ] Move `runtime.state` to top-level `state`
- [ ] Convert `runtime.health` and `runtime.metrics` to `capabilities` array
- [ ] Remove `runtime.lifecycle` if present
- [ ] Remove `scaling` if present
- [ ] Rename `readiness.checks` to `readiness.claims` if present
- [ ] Run `pacto validate <bundle>` to verify migration
- [ ] Regenerate lock files if using dependency resolution (`pacto lock` in each bundle)
- [ ] Update operator CRs to add `interfaceBindings` and `configBindings` if runtime evaluation is needed

## Further Reading

- **Schema reference**: `pkg/validation/schema/pacto-v2.0.schema.json` and `pkg/validation/schema/pacto-v2.1.schema.json` (JSON Schema, one per `pactoVersion`)
- **Contract model**: `pkg/contract/contract.go` (Go types)
- **Findings and evidence**: `pkg/finding/finding.go`, `pkg/evidence/evidence.go`
- **Evaluation model**: `pkg/validation/evaluate.go` (pure `Evaluate(contract, evidence) -> (findings, coverage)`)
- **Operator integration**: `integrations/kubernetes/api/v1/pacto_types.go`

## Kubernetes integration Go module path

The Kubernetes integration is its own Go module, whose path carries the
operator's major: `github.com/trianalab/pacto/integrations/kubernetes/v7`.
Import its packages, such as `.../v7/api/v1`, at the nested tag:

```bash
go get github.com/trianalab/pacto/integrations/kubernetes/v7@latest
```

The operator image, Helm chart and documentation keep their own versions.

## Library and operator majors

The Go library and the operator have their own majors; the
[changelog](https://pacto.run/latest/changelog/) lists each one's breaking
changes and migration:

- Pacto core 4.0.0 (`github.com/trianalab/pacto/v4`): camelCase JSON
  everywhere, the deprecated v3 API removed and some APIs reshaped. See the
  [`@pacto/core` changelog](https://pacto.run/latest/changelog/#pactocore).
- Operator 6.0.0: removed flags, chart values and unused condition reasons.
  See the
  [`@pacto/k8s-module` changelog](https://pacto.run/latest/changelog/#pactok8s-module).
- Operator 7.0.0: the CRDs graduate to `v1` and the module path moves to
  `/v7`. See [Operator 7: CRDs at v1](#operator-7-crds-at-v1).
- Pacto core 5.0.0 (`github.com/trianalab/pacto/v5`): the module path moves
  to `/v5`, and one building-block tool family replaces the per-kind write
  commands and MCP tools. See
  [Core 5: one building-block tool family](#core-5-one-building-block-tool-family).

## Core 5: one building-block tool family

- Core 5.0.0 moves the Go module path to `github.com/trianalab/pacto/v5`.
- One family writes every building block (a service, an offering, a golden
  path): `pacto block` on the CLI and `pacto_block_*` over MCP.
- A plan writes nothing and returns an intent digest. A publish publishes the
  plan a person reviewed; over MCP it leaves a draft a person signs.
- The removed commands and tools have no alias.

### Commands

| Core 4 | Core 5 |
| --- | --- |
| `pacto declare <workload>` | `pacto block plan service --start workload:<name>`, then `pacto block publish` |
| `pacto declare` for an external system | `pacto block plan service/<name> --start external:<identity> --owner <team>` |
| `pacto declare` for an inferred offering | `pacto block plan offering/<name> --start inferred:<ref>` |
| `pacto accept <service>` | `pacto block plan service/<ref-or-dir>` with `--proposed`, `--accept`, `--break` or `--from-draft`, then `pacto block publish` |
| `pacto tui` | the dashboard, or `pacto fleet` with `-o table` |

### MCP tools

| Core 4 | Core 5 |
| --- | --- |
| `pacto_create` | `pacto_block_plan` with kind `service` and start `scratch` |
| `pacto_declare` | `pacto_block_plan` with start `workload`, `external` or `inferred`, then `pacto_block_publish` |
| `pacto_accept` | `pacto_block_plan` with `accept`, then `pacto_block_publish` |

- The [MCP reference](https://pacto.run/latest/mcp-reference/) lists every
  tool, alias and removed tool.
- Every refusal carries one code from the `refusal-catalog/v1` catalog, new in
  core 5. Match on `code` and read `cli` and `mcp` for the next step. The
  [refusal reference](https://pacto.run/latest/refusal-reference/) lists each
  code.

### Go library

```bash
go get github.com/trianalab/pacto/v5@v5.0.0
git grep -lP 'github\.com/trianalab/pacto/v4(?!\d)' -- '*.go' go.mod \
  | xargs perl -pi -e 's#github\.com/trianalab/pacto/v4(?!\d)#github.com/trianalab/pacto/v5#g'
go mod tidy
go install github.com/trianalab/pacto/v5/cmd/pacto@latest
```

## Operator 7: CRDs at v1

Chart 7.0.0 graduates all six Pacto CRDs to `v1`: `pactos`,
`pactorevisions` and `noderuntimeobservations` in `pacto.trianalab.io`, and
`stages`, `operations` and `approvals` in `delivery.pacto.trianalab.io`. Each
CRD stores `v1`. `v1alpha1` stays served with the same schema, and a request
for it returns a warning:

```text
Warning: pacto.trianalab.io/v1alpha1 is deprecated; use v1 (removed in chart 8.0)
```

### What the operator does on startup

The operator rewrites every stored object of the `pacto.trianalab.io` group
as `v1`, and the delivery promoter does the same for the delivery group. A
rewrite changes no field. When every object of a CRD is rewritten, they set
the CRD's `status.storedVersions` to `["v1"]` and log one line:

```text
storage migration: pactos.pacto.trianalab.io rewrote 42 objects as v1; storedVersions [v1alpha1 v1] -> [v1]
```

When the new CRDs arrive after the pod starts, for example under
`crds.install=false` or a GitOps sync order, they retry with up to a 10-minute
backoff, without a restart, and skip a CRD that is not installed.

### Check the migration

```bash
kubectl logs deploy/pacto-operator | grep 'storage migration'
kubectl get crd pactos.pacto.trianalab.io -o jsonpath='{.status.storedVersions}'
```

A CRD is migrated when the second command prints `["v1"]`. The promoter's
log covers the delivery CRDs.

When objects cannot be rewritten, the log names up to 20 with the apiserver's
reason, and `storedVersions` stays unchanged:

```text
storage migration: pactos.pacto.trianalab.io could not rewrite 2 objects ([team-a/orders: Invalid team-b/fraud: Conflict]); see MIGRATION.md
```

A transient reason (`Conflict`, `TooManyRequests`, `Timeout`,
`ServerTimeout` or `InternalError`) needs no action. An `Invalid` object,
which today's schema rejects, needs an edit or deletion. An admission policy
usually refuses a `Forbidden` one. Fix each; the next retry rewrites it and
patches `storedVersions`.

### The chart refuses to drop a stored version

On `helm install` and `helm upgrade`, the chart refuses to render a CRD that
no longer lists a version the cluster still stores:

```text
pactos.pacto.trianalab.io still stores objects as v1alpha1, which this chart no longer serves. Upgrade to the latest chart of the previous major first and wait until kubectl get crd pactos.pacto.trianalab.io -o jsonpath='{.status.storedVersions}' prints ["v1"]. See MIGRATION.md.
```

`helm template` and template-based GitOps renders, such as Argo CD, skip this
check. For them the apiserver refuses the CRD update:

```text
The CustomResourceDefinition "pactos.pacto.trianalab.io" is invalid: status.storedVersions[0]: Invalid value: "v1alpha1": missing from spec.versions; v1alpha1 was previously a storage version, and must remain in spec.versions until a storage migration ensures no data remains persisted in v1alpha1 and removes v1alpha1 from status.storedVersions
```

Either way, run the `kubectl get crd` check first. No chart 7 CRD drops a
version, so this matters from chart 8.0.

### Go importers

The module path is `github.com/trianalab/pacto/integrations/kubernetes/v7`.
The types live in `api/v1` and `api/delivery/v1`. `api/v1alpha1` and
`api/delivery/v1alpha1` hold only the root kinds, whose specs and statuses
are the `v1` types. The `pkg/delivery` wire types that the delivery CRDs embed
follow semantic versioning.

### CLI and dashboard against an older chart

This release's CLI and dashboard default to `v1` and read the version a
cluster serves, so they still drive a chart 6 cluster.
Manifests that `pacto init --delivery` writes use `v1` and need chart 7.

### Scoped operators migrate by hand

An operator with `controller.watchNamespaces` set cannot list other
namespaces, so it skips the migration and logs one line. Run this script as a
cluster admin after the upgrade. If an object fails, fix it and rerun the
script before you patch `storedVersions`.

```bash
set -euo pipefail
for crd in pactos.pacto.trianalab.io pactorevisions.pacto.trianalab.io noderuntimeobservations.pacto.trianalab.io \
           stages.delivery.pacto.trianalab.io operations.delivery.pacto.trianalab.io approvals.delivery.pacto.trianalab.io; do
  kubectl get crd "$crd" >/dev/null 2>&1 || continue
  kubectl get "$crd" -A -o json | kubectl replace -f - \
    && kubectl patch crd "$crd" --subresource=status --type=merge -p '{"status":{"storedVersions":["v1"]}}'
  kubectl get crd "$crd" -o jsonpath='{.status.storedVersions}'; echo
done
```

Each iteration must print `["v1"]`. With several apiservers, wait until each
serves the upgraded CRDs, usually a minute, before you run the script.

### The managed-by label

The operator labels what it writes `app.kubernetes.io/managed-by: pacto`, no
longer `pacto-operator`. Until core 6 it reads both values and relabels its own
objects, with one `PactoRelabeled` Event per batch. Do not downgrade: earlier
operators do not recognize relabelled objects.

### Gate providers at in-cluster addresses

The promoter refuses a gate provider at a loopback, private, shared or
link-local address, or behind `HTTPS_PROXY`, so its checks are Unknown and the
Stage holds. Set `allowPrivate: true` on each provider inside the cluster
before the upgrade, or list a proxied public provider in `NO_PROXY`:

```yaml
delivery:
  gates:
    providers:
      - {name: mira, type: mira, url: "https://mira.observability:4318", allowPrivate: true}
```

### Dashboards without sign-in answer only on their own names

A dashboard served with `--allow-anonymous` (`dashboard.auth.allowAnonymous`)
answers only on loopback, IP addresses, single-label and cluster-internal
names (`.svc`, `.cluster.local`) and its configured names; any other `Host`
gets a `403`. The chart passes its Ingress and HTTPRoute hostnames. List any
other name, such as your proxy's, with `--allowed-hosts`
(`PACTO_DASHBOARD_ALLOWED_HOSTS`). A local dashboard answers only on loopback.

### Profile is one write level, and hardened is scope namespace

Chart 7 makes `profile` one level: `observe`, `govern` or `platform`.
`default` is `govern`; `hardened` is `scope: namespace`, which combines with
any level. Each old spelling, and a list of levels, is refused with the new one:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --reuse-values --set profile=govern --set scope=namespace
```

### Profile idp is now platform

Chart 7 refuses `profile: idp` and the top-level `idp` key, naming
`platform`. Rename both before you upgrade:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator -n <namespace> \
  --reuse-values --set profile=platform --set idp=null --set platform.flux.install=true
```

Set the `platform.*` keys you set under `idp.*`. Readers count `idp` in a
detection an older operator signed as `platform`.

## Raising pactoVersion with pacto migrate

Within 2.x, `pacto migrate` raises every `pacto.yaml` in a repository to the
newest `pactoVersion`; the [support policy](docs/support-policy.md#contract-versions)
says how long older versions are read.
Run it at the repository root or name directories. It raises the version,
removes a leftover `delivery` section and any `build` block detection
reproduces, keeps every other byte and prints one line per file and a summary:

```text
billing/pacto.yaml:  kept at 2.3: ENVIRONMENT_VALUES_MISSING at environments[0].file: ...
legacy/pacto.yaml:   pactoVersion "1.0" is not migrated automatically; see https://github.com/TrianaLab/pacto/blob/main/MIGRATION.md
orders/pacto.yaml:   already current (2.5)
payments/pacto.yaml: set pactoVersion to "2.5" (was "2.3")
archive:             skipped (from .pactoignore:1)
1 rewritten, 1 current, 1 kept, 1 manual, 1 skipped
```

- `--dry-run` prints the same lines and writes nothing.
- `--to` raises to an older supported version instead of the newest.
- A file whose raise would add a validation finding keeps its version, and its
  line names the finding.
- Folders a root `.pactoignore` names and folders deeper than 8 levels are
  listed as skipped.
- A read-only `pacto.yaml` is reported as `cannot write` and left alone. The
  command exits 1 only when a file cannot be read or written.
- A leftover `delivery` section is removed: the Stage's `spec.applyRef` names
  the applier.
- A `publish.artifacts[].build` block is removed when `pacto ci --publish`
  detects the same tool and image, and the section holds no other image
  artifact (detection builds one image per folder). Any other block stays,
  the version still rises, and the line says what detection would use.

Moving from 1.x to 2.0 stays manual: its shape changes, above all the
mandatory `required` field, need a person's review.

## pacto-actions to trianalab/pacto

The GitHub Action and the GitLab template moved from `TrianaLab/pacto-actions`
(archived) here: `trianalab/pacto` and `integrations/gitlab/pacto.yml`.
`pacto ci init` writes the new caller or include:

```bash
pacto ci init
```

| pacto-actions | `trianalab/pacto` |
| --- | --- |
| `uses: TrianaLab/pacto-actions/.github/workflows/ci.yml@<sha>` | the caller `pacto ci init` writes |
| reusable-workflow inputs `path`, `registry`, `pacto-version`, `pacto-artifact`, `publish`, `fail-on`, `transparency-log` | action inputs of the same name |
| `comment: true` | `comment: auto`, the default |
| secrets `registry-username`, `registry-password`, `sign-key`, `sign-key-password` | action inputs of the same name, set from secrets |
| composite `command: ci` or `publish` | `command: plan` or `publish` |
| composite `command: validate`, `diff`, `doc` or `impact` | `command: setup`, then `pacto validate`, `pacto diff`, `pacto doc` or `pacto impact` in a `run:` step |
| `version: latest` | a release version; `latest` is refused |

Bundles `pacto-actions` v2 signed keep verifying.
[GitHub Actions](https://pacto.run/latest/github-actions/) lists every input
and permission.
