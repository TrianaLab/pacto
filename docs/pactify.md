# What pacto init reads

`pacto init` reads the files a service folder already holds, or the workloads a
cluster runs, and writes a contract from them. This page lists what it reads
and where it records each value; [Write a contract and check a change](developers.md)
walks through using it.

Init keeps a `pacto.yaml` that is already there. On a folder whose
`pacto.yaml` declares `pactoVersion: "2.5"` or later, it completes the contract
and never changes it: what the folder adds goes into the
[inferred record](contract-reference/inferred-record.md), published with the
bundle, each value with its source.

## What becomes the contract

| Input | Contract fields |
|---|---|
| `Dockerfile` (or `Dockerfile.*`, `*.Dockerfile`) | `publish.build` in the inferred record: [`pacto ci --publish`](publish-from-ci.md) builds the image with it |
| Kubernetes YAML with a Deployment, StatefulSet, DaemonSet, Job or CronJob | `service.name` and `workload` from the workload; `publish.deploy` in the inferred record, and a `found` line naming the image tag as the version a first publish can declare |
| The `team` label on the workload | `service.owner.team` |
| The workload's environment, with the ConfigMaps in the folder that it reads | a configuration schema at `configuration/schema.json` with each key and its type, no values; sensitive keys are `writeOnly` |
| An environment value that names another in-cluster service | `dependencies`, each with `compatibility: unknown` and, from that service's contract in `--fleet`, a proposed range in a comment |
| A readiness, liveness or startup probe | a `health` capability |
| An OpenAPI document at any path in the folder | one `openapi` interface; AsyncAPI and gRPC files go to the inferred record |
| `kustomization.yaml` | `publish.deploy` in the inferred record: the deploy artifact keeps the folder layout |

These fill in the contract. For a new contract, init lists what the folder
shows beyond the `pacto.yaml` it writes; `pacto pack` publishes that record only
once `pacto.yaml` declares `pactoVersion: "2.5"` or later, and init says so under
**Next** when it writes an older version. Init also reads Helm charts, Kustomize, Compose,
CODEOWNERS, `catalog-info.yaml` and environment files into the inferred record
([the full list](#what-pacto-reads-from-your-folder)). State stays
for you to write. Every dependency range is a proposal: init writes
`compatibility: unknown` with the proposal in a comment, and the dependency is
named under `unknown`.

Init skips the files and folders that the service's
[`.pactoignore`](pactoignore.md) lists. When it looks for manifests, it also
skips every folder that holds a `Chart.yaml`, and documents in the `backstage.io` and `skaffold` API groups,
such as `catalog-info.yaml` and `skaffold.yaml`.

For an image `registry.example/acme/my-service:1.0.0` and the files
`k8s/deployment.yaml` and `k8s/service.yaml`, `pacto init --owner payments`
writes:

```yaml
pactoVersion: "2.6"        # 2.5 and later hold compatibility: unknown
service:
  name: my-service         # no version: pacto ci --publish derives it
  owner:
    team: payments
workload: service           # from the Kubernetes workload kind
capabilities:               # from a readiness, liveness or startup probe
  - type: health
dependencies:               # one per service a URL in the environment names
  - name: billing
    ref: oci://registry.example/acme/contracts/billing   # where its contract would be published
    required: true                              # yours cannot run without it
    compatibility: unknown   # no range proposed: no contract or running version of billing was read
configurations:             # the environment, ConfigMaps included: keys and types, no values
  - name: env
    schema: configuration/schema.json
    required: true
```

This contract, like the blank template, has no `publish` section and no
`service.version`:
[`pacto ci --publish`](publish-from-ci.md) derives both, building the image
with the tool the folder shows and assembling the deploy artifact from your
Kubernetes files. The image tag, `1.0.0` here, is named under **Found** as the
version to declare for a first publish.

## The plan as JSON

```bash
pacto init --plan --output-format json services/* > plan.json
jq -r '.results[] | .service as $s | .unknown[] | "\($s): \(.)"' plan.json
```

Each entry in `results` has a `mode`: `pactify` when init read the contract
from the folder, `blank` for a folder with no service in it, `complete` for a
`pacto.yaml` it completed and `template` for a golden path. Its `found`,
`dependencies`, `unknown` and `next` lists say what init read, which services
the workload calls, what it could not tell and what a person still has to do.

## Flags that shape the contract

- `--owner` names the team that owns the service: the name of its group in
  your company login, whose members Pacto asks about this service. Pass it
  once for a run when one team owns every folder.
- `--registry` names where `pacto ci --publish` publishes. Init reads the
  registry from the image name in your Deployment; pass it when it cannot, or
  when the image is a bare name such as `checkout`: a Docker Hub official image
  only Docker can push to.
- `--delivery` also writes `delivery/pacto.yaml`, the Pacto resource that tells
  the operator to check the service. It ships inside every version, so you
  never apply it. Init declares no
  [`environments`](contract-reference/environments.md) and writes no Stage:
  Pacto creates each environment's Stage once delivery is on, and `--env` is
  deprecated and ignored.
- `--registry-secret registry-creds` makes the Pacto resource log in to a
  private registry; add `imagePullSecrets: [{name: registry-creds}]` under
  `spec.template.spec` in your Deployment too. A read-only token is enough; see
  [Private registries](integrations/kubernetes/troubleshooting.md#delivery-and-private-registries).
- `--insecure-registry` is for a local registry that speaks plain HTTP.
- `--no-transparency-log` applies with `--from` only: it writes
  `transparencyLog: false` under the golden path's `publish.sign`.
- `--describe-only` changes only the next steps, which say how to validate the
  contract instead of how to publish it.
- `--plan` shows exactly what init would write and changes nothing.

## Configuration keys and sensitive values

Init reads the environment values to find types and dependencies and writes
only keys and types. A key is sensitive when its name holds password, passwd,
secret, token, key, credential, private or dsn in any case, when the workload reads it
from a Secret or when its value is a URL with a password. A sensitive key is a
`string` with `writeOnly: true` and a description. Schema summaries and schema
diffs show its default and any other schema value as `(sensitive)`. A value
you declare under `configurations[].values` or in an environment file is shown
as written, so keep secrets out of it. Init never reads the values of a Secret.

When a manifest or ConfigMap in the folder sets a sensitive key to a literal
value, init names the file and the key under next steps. The bundle publishes
that file to anyone who can pull it, so read the key from a Secret instead.
Init keeps a `configuration/schema.json` that is already there: remove any
default that holds a secret and publish a new version.

## Folders init cannot read whole

Prepare these folders before you run init.

**Helm charts.** Init reads charts statically and never renders them. It
skips each chart's templates, subcharts and CRDs as manifests, and reads its
`Chart.yaml`, values files and templates into the inferred record
([what init reads](#what-pacto-reads-from-your-folder)). A chart-only folder plans as `blank`. To have init write the workload
from the chart, render the chart into the folder, then init reads the result:

```bash
mkdir -p services/ledger/k8s
helm template --include-crds ledger services/ledger/chart \
  > services/ledger/k8s/rendered.yaml
```

Once init has written the contract, delete the rendered file:
[`pacto ci --publish`](publish-from-ci.md) publishes the chart itself as the
deploy artifact, and a folder with both a chart and manifests is a finding
that asks for a `publish` section.

**Compose files.** A Compose-only folder gets the blank template, and what
init reads from `compose.yaml` goes into the inferred record.

!!! warning "Check the build command before you publish"
    Init treats any other YAML file with an `apiVersion` and a `kind` as a
    Kubernetes manifest, such as a kind cluster configuration, and lists it in
    the manifests artifact's `build.command`. List such a file in the folder's
    `.pactoignore` before you run init. In a `pacto.yaml` that init already
    wrote, read the `cp` list and remove any file that is not a manifest your
    cluster applies.

## What Pacto reads from your folder

`pacto init`, `pacto explain` and `pacto pack` read these files at any depth of
the service folder. Each value goes into the
[inferred record](contract-reference/inferred-record.md) with its `path:line`,
never into `pacto.yaml`.

| Format | Files | What it records | What it never reads | When it cannot read it |
|---|---|---|---|---|
| Dockerfile | `Dockerfile`, `Dockerfile.*`, `*.Dockerfile` | ports from `EXPOSE`, `service.summary` from the `org.opencontainers.image.description` label, a health check from a localhost URL in `HEALTHCHECK` | the `HEALTHCHECK` command and the URL query | `DISCOVERY_UNRESOLVED` for a port set through a variable or a range |
| OpenAPI, AsyncAPI and gRPC | any `.yaml`, `.yml`, `.json` or `.proto` file that parses as one | one interface per kind: `api`, `events` or `grpc` | GraphQL (`*.graphql`, `*.graphqls`, `*.gql`), which has no Pacto interface type, and package tool files such as `package-lock.json` | `DISCOVERY_AMBIGUOUS` when two files hold one kind, and no interface for that kind |
| Helm chart | `Chart.yaml`, `Chart.lock`, `values.yaml`, `values-<env>.yaml` and `templates/*.yaml`, up to two folders deep | image, ports, configuration keys, environments and each locked dependency under `inputs.chartDependencies` | a configuration value beyond the host it names; it never renders a template, downloads a dependency, opens a vendored `charts/*.tgz` or reads a subchart unpacked under `charts/` | `DISCOVERY_CHART_DEPENDENCY_UNLOCKED` for a dependency with no `Chart.lock` digest; `DISCOVERY_UNRESOLVED` once per template with an expression it does not resolve |
| Kubernetes manifests | Deployment, StatefulSet, DaemonSet, Job and CronJob outside a chart's `templates/`, `charts/` and `crds/` folders | image, container ports and environment key names | an environment value beyond the host it names | `DISCOVERY_UNREADABLE` for YAML that does not parse |
| Kustomize | `kustomization.yaml` and its local `resources` | image from `images`, an environment per `overlays/<env>/` | remote resources and `helmCharts` | `DISCOVERY_UNSUPPORTED_FILE`, naming a remote resource without its credentials |
| Compose | `compose.yaml` or `docker-compose.yaml` at the folder root | image, container ports and environment keys of the service named like yours (the `service.name` in `pacto.yaml`, else the folder's name), else of the only one | `include`, `extends` from another file and `env_file`; an environment value only for the host it names | `DISCOVERY_AMBIGUOUS` when it lists several services and none is named like yours |
| Owner files | `catalog-info.yaml` in the folder; `.github/CODEOWNERS`, `CODEOWNERS` or `docs/CODEOWNERS` at the repository root, the last rule that matches `pacto.yaml` | `service.owner` with the marker `class: ownerFile`, shown as "attested" by `pacto init`; from `catalog-info.yaml` also `service.domain` (`spec.system`) and dependencies (`spec.dependsOn`) | `spec.lifecycle`. The owner is unverified until a signed commit is checked, so it never routes a decision or clears a gate | `DISCOVERY_UNRESOLVED` for a CODEOWNERS rule with email owners only |
| Environments | `environments/<env>.yaml`, Helm values files, overlays and Argo CD `Application` and Flux `Kustomization` and `HelmRelease` objects in the folder | `environments[<env>].file`; a GitOps object confirms it | an Argo CD `ApplicationSet`, and the paths of a Flux object whose source is an OCI artifact, a bucket or a Helm repository, such as the `delivery/` files `pacto init` writes | `DISCOVERY_UNRESOLVED` for an invalid environment name, or for a path outside the folder or one the folder does not hold (an Argo CD `Application` that deploys from another repository) |
| Other formats | `helmfile.yaml`, `helmfile.yml`, `Tiltfile`, `*.jsonnet`, `*.libsonnet`, `*.cue` | nothing | the whole file, a program or a template for another tool | `DISCOVERY_UNSUPPORTED_FILE` |

- When two files give one value, the more direct one wins and the record
  lists the others under `outranks`: for a port `EXPOSE`, then a manifest or
  template, then Compose; for the owner `catalog-info.yaml`, then CODEOWNERS,
  then the workload's team label.
- A file over 1 MiB is never read, and a link, a FIFO or a device is never
  opened.
- A finding names the file and line, never a value. It changes no validation
  result and no gate, and the record keeps at most 100.

| Finding | Meaning |
|---|---|
| `DISCOVERY_UNSUPPORTED_FILE` | Pacto recognizes the file, or a part of it, and does not read it |
| `DISCOVERY_AMBIGUOUS` | several files or services fit, so none is recorded |
| `DISCOVERY_CHART_DEPENDENCY_UNLOCKED` | a chart dependency has no `Chart.lock` digest, so it is not read |
| `DISCOVERY_UNREADABLE` | the file is over 1 MiB, is not valid YAML, is not a regular file or has a `:` in its name |
| `DISCOVERY_UNRESOLVED` | a template expression, an invalid environment name, a path outside the folder or missing from it, or a CODEOWNERS rule with email owners only |
| `DISCOVERY_TRUNCATED` | discovery stopped after 5000 files, so results are partial; always listed first |

## External dependencies

`pacto init`, `pacto explain` and `pacto pack` record the systems a folder
names outside the cluster, and a `--cluster` draft lists them the same way:

- Each vendor API, managed cloud service or legacy host becomes a
  `dependencies[<name>]` field of the
  [inferred record](contract-reference/inferred-record.md#external-dependencies),
  with every file and line that names it.
- Pacto never writes one into `pacto.yaml`, and an inferred external never
  clears a gate. To declare one, copy its `declare` YAML into `pacto.yaml` and
  set the version you call.

| Source | What is read | Confidence |
|---|---|---|
| Workload environment, ConfigMaps included | Each value that names a host, and each key name | `likely` for a host, `possible` for a key name alone |
| `secretKeyRef` and `envFrom` `secretRef` | The Secret name and key names, never a value | `possible` |
| Helm `values.yaml` and `values-<env>.yaml` | Every string value, read as data, and its key | `likely` for a host, `possible` for a key name alone |
| Compose `environment` | Each value, as a map or a `KEY=VALUE` list | `likely` for a host, `possible` for a key name alone |
| Kustomize `configMapGenerator` | `literals` and the `envs` files | `likely` for a host, `possible` for a key name alone |
| SDK manifests and lockfiles | `go.mod` (direct requires), `package.json` (`dependencies` and `optionalDependencies`) with `package-lock.json`, `requirements*.txt`, `poetry.lock` (no dev packages), `pom.xml` (no `test` or `provided` scope) and `gradle.lockfile` (no test-only lines): each package name and its major version | `possible` |
| Terraform `*.tf` | Each `resource` whose type the catalog lists: its id attribute and `region` when they are literals, and the region and account of its `provider` block | `possible` |
| Crossplane objects | Each object whose `<group>/<Kind>` the catalog lists: its `crossplane.io/external-name` or name, `spec.forProvider.region` and connection Secret name | `likely` when the workload reads that Secret, else `possible` |

- A library in a manifest or a resource in the folder shows no call, so those
  sources stay `possible`.
- The SDK major is the client version the service uses. Without a lockfile or
  an exact range, Pacto leaves it out and never guesses it.
- A managed resource gets the identity
  `<provider>/<service>/<account>/<region>/<id>` only when all four parts are
  literals in the folder. Otherwise it keeps the catalog identity, such as
  `aws/sqs`, and the record lists the parts it misses. A Terraform resource
  whose id attribute is not a literal is named by its label, and the record
  lists the id as missing.

### What Pacto never reads

- A URL keeps its host and port. The user name, password, path and query are
  stripped before anything stores it.
- A value under a key named like a password, secret, token, key, credential,
  private key or DSN is never parsed, and a Secret's values are never read.
- Compose `env_file`, `.tfstate` and `.tfstate.backup` files, a
  `package-lock.json` `resolved` URL, `pom.xml` repositories and every
  Terraform attribute other than the id, region and account are never read.
- A catalog can never make Pacto read a secret attribute: a sensitive
  Terraform id attribute is refused when the catalog loads and again before
  the scan reads it.
- A symlinked or ignored `envs` file is never followed.

### The plan line

`init` prints one line, then where each external comes from:

```text
External dependencies: 2 (sqs:newsletter-signups, stripe), inferred
  dependencies[newsletter-signups]  external, from infra/main.tf:1 (aws_sqs_queue newsletter-signups, possible)
  dependencies[stripe]              external, from chart/values.yaml:9 (STRIPE_API_BASE) and requirements.txt:1 (stripe, possible)
  catalog default sha256:385565ae...
```

- A `possible` external is also named under **Unknown**, such as
  `infra/main.tf:1 suggests aws/sqs: nothing else in the folder confirms it`.
- Each file Pacto recognizes and does not read is a finding and is counted, so
  an unread input never reads as "calls nothing":
  `External dependencies: none found in what was read, 2 sources not read, inferred`.
  That covers `yarn.lock`, `pnpm-lock.yaml`, a Gradle build without
  `gradle.lockfile`, `setup.py`, `Pipfile`, `Pipfile.lock`, a `pyproject.toml`
  without `poetry.lock`, a Terraform `module`, `*.tf.json`, Terraform state, a
  symlinked `envs` file and an organization catalog Pacto cannot pull. A
  folder too large to read whole, or with more findings than a record keeps,
  is counted too.
- A host outside the cluster that no catalog entry identifies is a
  `DISCOVERY_UNRESOLVED` finding; declare it in `pacto.yaml` if the service
  calls it.

### Choose the catalog

- The [external catalog](external-catalog-reference.md#matching) decides what
  each host, package, resource type or kind belongs to.
- `init` classifies with the default catalog, plus an organization catalog
  pinned by digest with `--external-catalog oci://REPOSITORY@sha256:DIGEST` or
  `PACTO_EXTERNAL_CATALOG`. A tag is refused.
- `pacto pack`, `pacto push` and `pacto explain` read `PACTO_EXTERNAL_CATALOG`
  too, so they classify alike.
- The record lists each catalog digest under `inputs.catalog`, so a new
  catalog changes the record and nothing else.
- When the organization catalog cannot be read, the default classifies alone
  and **Unknown** says so.
- MCP `pacto_create` uses the catalog the server was started with.

## Draft from a running cluster

`pacto init --cluster --namespace <ns> --out <dir>` drafts a contract for each
workload in the namespace that no Pacto resource describes, in
`<dir>/<ns>/<name>`, from your current kubeconfig context. Without
`--namespace` it reads every namespace, `kube-system` included. It lists
Services, EndpointSlices, Pactos and node runtime observations in every
namespace even with `--namespace`. It never lists or reads a Secret or a
ConfigMap.

- The read lists each kind of object in pages and stops at `--max-items` items
  per kind (10000 by default).
- `--call-window` sets how far back a call counts as a dependency (24h by
  default).
- A run `--max-items` stopped while listing workloads prints a `Continue:`
  line with the same command and `--continue <token>`. Another kind of object
  cut short stays `partial`, and a resumed run lists it again. Run it to resume the read where it
  stopped. A token made for other namespaces is refused.
- A kind of object your identity may not list reads as `failed` with
  `forbidden`, and the run goes on. The run fails only when it reads no
  workload at all.
- The `Coverage:` line names each kind of object the read did not see whole,
  with its state, `partial` or `failed`, and a reason. A draft built from a
  partial read can miss dependencies and callers, so treat what it lacks as
  unknown.

Each draft holds a `manifests.yaml` with the workload and its Services as the
cluster returns them, without namespace, uid or status. It also holds a
`pacto.yaml` and a `.pactoignore`. `--plan` writes nothing. A workload that a
Pacto targets is skipped. When the Pactos were not all read, the draft of a
workload says under `Unknown` that a Pacto may already describe it. A container environment variable that sets a
sensitive key to a literal value is read in the draft from the Secret
`<name>-env`; create it before you apply the draft with
`kubectl -n <ns> create secret generic <name>-env --from-env-file=<file>`, from
a file of `KEY=value` lines. When such a value is a URL, the draft no longer
lists the service it names as a dependency, and next steps ask you to add it.
A literal secret in a container's `command` or `args`, such as
`--db-password=hunter2`, moves to the same Secret: the draft reads it through
`$(DB_PASSWORD)` from an environment variable of that container.

### The inferred record of a draft

Each draft also holds a `pacto.inferred.yaml`, completed by the engine
`pacto ci` uses, with one entry per field Pacto could tell
([Inferred record](contract-reference/inferred-record.md#cluster-facts)).

- Each entry names its source: `manifest` or `label` for what the draft's
  `manifests.yaml` shows, `runtime` for what the pods ran and called, and
  `fleet` for the versions the Pactos of a called Service report.
- Each cluster entry carries `asOf`, when it was read. A `runtime` or `fleet`
  entry also carries its completeness: `partial` when not every node the
  workload ran on was observed or a source was cut short.
- `coverage` gives the state of each kind of object read, and `hidden` counts
  the callers and Services a read on behalf of a viewer may not show.
- The running image digest of each container is recorded as
  `image.digest[<container>]`. It is never declared and never becomes a
  deploy artifact.
- A proposed range sits in a `proposed` value beside
  `compatibility: unknown`, never declared.
- When the draft folder already holds a `pacto.inferred.yaml`, it is kept and
  next steps say to delete it to record what the cluster shows now.
- `pacto validate`, `pacto explain` and `pacto publish` recompute the record
  from the folder, so the cluster facts stay in the draft. A published bundle
  whose record carries cluster facts fails validation with
  `INFERRED_RECORD_INVALID`, unless the record holds a declaration.
- `pacto declare <workload> --registry <registry>` publishes the draft as a
  contract-only version you sign, with its cluster facts; a key or an ambient
  token writes a `draft-<n>` tag a person accepts
  ([Declare a running service](publishing.md#declare-a-running-service)).

### Dependencies of a draft

With the [node agent](runtime-conformance.md#watch-a-host-with-pacto-agent), the Services a workload's pods were
seen calling become dependencies with `compatibility: unknown`. Each gets a
proposed range from the lowest version the reconciled Pactos describing the
called Service report, and none when those Pactos disagree on the contract.
Without the agent, dependencies come only from
environment values, as in a folder. The draft holds no ConfigMaps, so each one
the workload reads is named under `unknown` and its keys stay out of the
configuration schema. A value such as `host:6443` matches whether or not `host`
is a Service, so a control-plane endpoint can become a dependency. Check each
one.

## From an agent

<!-- TODO(494-rebase): name the pacto_block_* tools here once the block kernel lands; pacto_create and pacto_declare are folded into it. -->

The MCP tool `pacto_create` with `pactify: true` and `paths` plans the same
contracts for an agent. It plans only, unless the agent sets `dry_run` to
false ([AI assistants](mcp-integration.md)).

- With `cluster`, it takes `max_items`, `call_window` and `continue`, the
  `--max-items`, `--call-window` and `--continue` flags. A read stopped by
  `max_items` returns `continue`, and the next call passes it back to resume
  the read.
- `pacto_declare` plans a declaration of a running workload. An agent's write
  is a `draft-<n>` tag, and the person it acts for accepts it with
  `pacto declare <workload> --from-draft draft-<n>`
  ([the agent write contract](mcp-reference.md#declare-a-running-service)).

## Declare a running workload

`pacto declare <workload>` publishes a contract-only version of a running
workload without a repository, signed by you
([declare a running service](publishing.md#declare-a-running-service)).

- `pacto declare <workload> --draft` writes an unsigned `draft-<n>` tag with
  no login, for someone to accept later with `--from-draft draft-<n>`. Every
  plan lists the drafts waiting.
- The dashboard does the same from an inferred service's page:
  [Declare this service](investigate-a-problem.md#declare-an-inferred-service)
  signs with a fresh login of yours or saves a draft, and accepts the drafts
  that `--draft`, an agent or the panel wrote.
- An external system has no workload: name its owner with
  [`pacto claim <identity> --owner <team>`](inferred-contracts.md#claim-an-external-system),
  which publishes through the same declaration.

## What's next

- [Write a contract and check a change](developers.md): the developer guide
  that uses these sources
- [Inferred record](contract-reference/inferred-record.md): every field init
  records beside the contract
