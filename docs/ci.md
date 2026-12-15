# Check a change in CI

Add Pacto to your pipeline as one step: it names the consumers each pull
request breaks and publishes each changed service on merge.

`pacto ci init` writes the step for GitHub Actions or GitLab CI. You need a contract, `pacto.yaml`,
from [Describe a service](developers.md).

Select a box for details:

```mermaid
flowchart LR
    %% caption: One CI step plans every pull request and publishes on merge.
    accTitle: Pacto in your pipeline
    accDescr: Commit the contract and declare your API, or move an existing pipeline, add the step with pacto ci init, plan every pull request, see who breaks, and publish on merge. A breaking change you need ships through a major version. Exit codes tell the pipeline what happened.
    subgraph start["Start"]
        commit("What to commit"):::service
        api("Declare your API"):::service
        old("Existing pipeline"):::service
    end
    start --> pipeline("pacto ci init"):::core
    pipeline -- "pull request" --> plan("Plan"):::core
    plan --> who{{"Who breaks"}}:::gate
    who --> publish[("Publish")]:::registry
    who -.-> breaking("Ship a breaking change"):::bad
    plan -.-> exit("Exit codes"):::service
    publish -.-> badge("Repositories and badges"):::service
```

- `pacto ci init` writes the CI file for you to review and commit; Pacto never commits or pushes.
- Each pull request gets a plan: what changed, the version it would publish and who it breaks.
- A breaking change that reaches a running consumer fails the check.
- On merge, `pacto ci --publish` builds, signs and publishes each changed service.
- A break you need ships through a new major version that each consumer owner accepts.

<div class="pd-details" markdown>
<section data-for="commit" data-kicker="Repository" markdown>

## What to commit

An empty contract plans, and it publishes once it declares `service.name`.

Commit what `pacto init` wrote, the files the contract points to, such as an
OpenAPI document, and the CI file `pacto ci init` writes. No signing key goes
in the repository: keyless signing needs none, and a key lives in a CI secret.
With dependencies, also commit the `pacto.lock` that `pacto lock .` writes, so
every build checks against the same builds ([Lockfile](contract-reference/index.md#lockfile)).

</section>
<section data-for="api" data-kicker="Repository" markdown>

## Declare your API first

`pacto ci` sees API changes only in the interfaces the contract declares.
If `pacto init` did not find your OpenAPI document, add it to `pacto.yaml`
yourself, with the path from the repository root:

```yaml
interfaces:
  - name: rest-api
    type: openapi
    ref: api/openapi.yaml
    visibility: public          # other teams may call it
```

Other interface types and fields are in [Contract sections](contract-reference/index.md#interfaces).

</section>
<section data-for="old" data-kicker="Move" markdown>

## Move an existing pipeline { #ci-from-pipeline }

Delete the jobs that installed Pacto, validated, diffed, ran impact and
published, and commit the file `pacto ci init` writes. Each old step maps to
the one step:

| Old step | With `pacto ci` |
| --- | --- |
| `curl -fsSL .../get-pacto.sh \| bash` | The `trianalab/pacto` action and the GitLab template install a pinned Pacto release and check its sha256 |
| `pacto validate .` | Every `pacto.yaml` under the root is validated as part of the plan |
| `pacto diff oci://ghcr.io/acme/contracts/my-service .` | Each service is compared with its last published version; `CLASSIFICATION` shows the result. With the action's defaults a `BREAKING` change with consumers reads `unverified` and passes with a warning, where `pacto diff` failed; `fail-on: unverified` keeps the check red |
| `continue-on-error: true` on the diff before the first publish | A service with no published version plans as a first publish |
| `pacto impact ... --root ./services/checkout` | The organization index names the consumers; `--root` is needed only for one that is not published yet. Without the delivery trust config a change with consumers reads `unverified`, a warning under the default `fail-on: blocked` |
| `docker buildx create` plus `pacto publish` | `pacto ci --publish` builds with the tool the folder shows, Docker Buildx included, and publishes every changed service |
| `COSIGN_KEY` written to `cosign.key` | Keyless signing by default; the action's `sign-key` input keeps signing with your key |
| Raising `service.version` by hand | The version is derived from the change since the last published one |

Keep your key while you move: a first keyless publish over versions signed
with a key stops with `no verifiable baseline in <repo>`. Keep the `sign-key`
input until a keyless version exists, or declare `publish.sign`.

A monorepo needs no per-service job: `pacto ci` walks every folder under the
root, and the root `.pactoignore` names the folders to skip
([how](contract-reference/index.md#at-the-repository-root)).

</section>
<section data-for="pipeline" data-kicker="One step" markdown>

## Add Pacto to your pipeline

From the root of your repository:

```bash
pacto ci init
```

It reads which CI the repository uses, writes the caller into the working
tree and prints it. Review the file and commit it yourself: Pacto never
commits, pushes or needs write access to your Git host. `--dry-run` prints
the file and writes nothing; `--platform github` or `--platform gitlab`
picks one when the repository has both or neither.

=== "GitHub Actions"

    `pacto ci init` writes `.github/workflows/pacto.yml`:

    ```yaml
    --8<-- "examples/ci/github/pacto.yml"
    ```

    Its two jobs run the `trianalab/pacto` action, pinned by commit, which
    Dependabot can keep current: `plan` on pull requests and `publish` on the
    default branch, each with only its own permissions. See
    [the GitHub workflow](#github-actions).

=== "GitLab CI/CD"

    `pacto ci init` adds one entry to the `include` list of `.gitlab-ci.yml`
    and leaves every other line as it was:

    ```yaml
    --8<-- "examples/ci/gitlab/.gitlab-ci.yml"
    ```

    The template, `integrations/gitlab/pacto.yml` in the `trianalab/pacto`
    repository, adds a `pacto-plan` job to the `test` stage and a
    `pacto-publish` job to the `deploy` stage, which builds with
    Docker-in-Docker and needs a runner that allows privileged jobs. It
    installs its release of Pacto; run `pacto ci init` again to move the pin.
    A self-managed instance that blocks `raw.githubusercontent.com` copies
    the template, at the commit the include names, into a project and
    includes it from there.

=== "Other CI systems"

    Buildkite, CircleCI, Azure Pipelines and Jenkins run the same command with
    Pacto installed ([installer script](quickstart.md#via-installer-script)):

    ```sh
    --8<-- "examples/ci/any-ci.sh"
    ```

### The GitHub workflow { #github-actions }

The `trianalab/pacto` action ships with each Pacto release and installs the
CLI of that release.

| Job | Runs when | Runs | Permissions |
| --- | --- | --- | --- |
| `plan` | a pull request | `pacto ci`, then the comment, the check run, the job summary and the plan artifact | `contents: read`, `packages: read`, `pull-requests: write`, `checks: write` |
| `publish` | a push to the default branch | `pacto ci --publish` | `contents: read`, `packages: write`, `id-token: write` |
| `scan` | a `schedule` you add | `pacto ci scan` | `contents: read`, `packages: write`, `id-token: write` |

The workflow grants nothing (`permissions: {}`), so a pull-request run never
holds `packages: write` or `id-token: write`. Add a scheduled caller with
`command: scan` to rescan published versions from their signed SBOMs, so the scans a Stage's
[vulnerability gate](operational-graph-reference.md#vulnerabilities) reads stay fresh.
Inputs, outputs and moving from the archived `TrianaLab/pacto-actions` are in
[the GitHub action reference](integrations/kubernetes/delivery-setup.md#the-github-action).

</section>
<section data-for="pipeline-to-plan" data-kicker="Arrow" markdown>

## On every pull request

With the default settings a breaking change with consumers reads `unverified`
and passes with a warning; `fail-on: unverified` or the delivery trust config
turns it red ([Who breaks](#on-every-pull-request-who-breaks)).

</section>
<section data-for="plan" data-kicker="Pull request" markdown>

## What the plan shows

`pacto ci` compares each `pacto.yaml` under the root with its last published
version. The plan writes nothing, so it needs only read credentials: the
workflow's token on GitHub, else `PACTO_REGISTRY_USERNAME` and
`PACTO_REGISTRY_PASSWORD`.

The plan prints each value it detected with its source:

- `CI`: GitHub Actions or GitLab CI, from `GITHUB_ACTIONS` or `GITLAB_CI`
- `Registry`: `--registry`, else `ghcr.io/<owner>` on GitHub Actions or
  `CI_REGISTRY_IMAGE` on GitLab CI
- `Base`: the target branch or merge-request base, shown for context only;
  Pacto reads no Git history and works on a shallow checkout
- `Consumer source`: each source of consumers you named and what it answered,
  or `not read` when no changed service has a published baseline
- `Index`: the [organization index](#consumers-from-the-organization-index)
  read and how complete the read was; the index alone is no consumer source
- `Ranges`: how many dependency edges of the services it walked declare a
  range or carry an [accepted](#accept-proposed-ranges) one, then each
  `unknown` range with the range Pacto proposes

Then one row per service:

| Column | Shows |
| --- | --- |
| `SERVICE` | the service name |
| `CHANGED` | whether its content differs from the published version |
| `VERSION` | published version `->` the version it would publish |
| `CLASSIFICATION` | `NON_BREAKING`, `POTENTIAL_BREAKING` or `BREAKING` |
| `IMPACT` | `clear`, `blocked (...)` or `unverified (...)` |
| `INFERRED` | how many fields Pacto read from the folder |

--8<-- "examples/demo/generated/ci-plan.md"

A folder Pacto cannot read makes the run unverified. It reads the
[target snapshot](#where-consumers-come-from) as `pacto impact` does; a changed
service with none reads `unverified (no consumer source)` until you name its
consumers with the flags `pacto impact` takes, such as `--root`.

`pacto ci --explain payments` shows why one row reads as it does and exits
with that row's code. `pacto ci` reads the organization catalog only from
`--external-catalog` or `PACTO_EXTERNAL_CATALOG`, never from a config file a
pull request can change.

- On GitHub Actions the plan is also added to the job summary, and each
  service that does not read as unchanged gets an annotation on its
  `pacto.yaml`.
- On GitLab CI it is written to `pacto-plan.md`, which the component keeps
  as the `pacto plan` merge request artifact. Without the component, keep it
  with `artifacts: paths: [pacto-plan.md]`.

### Older contracts

`pacto ci` raises an older `pactoVersion` in the bundle only, when that
adds no validation finding. Its row says:

- `ledger: pacto.yaml is 2.4, publishes as 2.6 (migrated in memory)`
- `kept at 2.4 (<finding>)`: published as written when it declares a `publish`
  section; with none, the row fails until you fix the finding and raise `pactoVersion`
- `published as 2.4 (raises to 2.6 when it next changes)`: a raise alone never
  republishes

No note changes the exit code. The bundle records the raise in
`pacto.inferred.yaml` ([Migrations](contract-reference/index.md#migrations)),
shown as inferred in the dashboard. `pacto migrate` rewrites the file itself.

### Accept proposed ranges

`pacto ci` proposes, in `pacto.inferred.yaml` and with a source:

- A [dependency by name](contract-reference/index.md#depend-on-a-service-by-name)
  gets its `ref` from the organization index entry of the service of that
  name in your domain (`index:<repo>:<tag>`).
- A dependency whose range is absent or `unknown` gets `^MAJOR.MINOR.0` of
  the provider version this service runs with in the target snapshot
  (`snapshot:<repo>@sha256:<hex>`).
- A proposal publishes as `compatibility: unknown`: it reads unverified and
  never clears the gate.
- A changed spec file that is only inferred may print
  `possible break (inferred)` with the YAML that declares the interface. The
  row stays unverified until you declare it; see
  [a possible break on an inferred interface](operational-graph-reference.md#a-possible-break-on-an-inferred-interface).

The service owner accepts them:

```bash
pacto block plan service/oci://ghcr.io/acme/reports --proposed    # the plan and its intent digest
pacto block publish service/oci://ghcr.io/acme/reports --proposed --intent sha256:...
```

- `--proposed` accepts every proposed range of the newest published version.
  A proposed `ref` is accepted only by naming it,
  `--field 'dependencies[ledger].ref'`, and
  `--field 'dependencies[ledger].compatibility=^2.0.0'` accepts another range.
- Only your interactive Sigstore login (a browser, or `--device`) signs. The
  record is attached to that version in its own bundle repository with your
  registry credentials: a referrer, or on a registry without the Referrers
  API, such as GHCR, a write-once `pacto-accept-<hex>-<hex>` tag.
- Only a record signed by the service's declared owner (its DRI or an email
  contact) counts. One by anybody else reads `waiting for the owner of
  reports` with who may accept. A key, an ambient OIDC token in CI or an
  agent through `pacto_block_publish` writes a `pacto-accept-draft-<n>` that a
  person accepts with `--draft`.
- A counted range reads `accepted` in the `Ranges:` line. The next
  `pacto ci --publish` pins it into the published `pacto.yaml`, where it reads
  declared, and cites the record in `inputs.acceptances`. A range your
  `pacto.yaml` declares wins; `compatibility: unknown` declares none. A
  declared `service.version` that is already published pins nothing until you
  bump it.
- One command accepts ranges or a break, never both.
- The dashboard's service page offers **Accept all proposed ranges** inside
  **Inferred by Pacto** to a signed-in or local viewer: it shows the plan and
  the `pacto block publish service/<ref>` command, and, for a person who may update the service's
  workload, signs with a fresh login or saves an acceptance draft, as
  [Declare this service](investigate-a-problem.md#declare-an-inferred-service)
  does.

- `--policy` on `pacto ci` and `pacto impact` sets how a `BREAKING` change
  treats what no range covers. The default `warn` adds a `POLICY_WARNING`
  note. `unknown-range=fail` blocks while a direct consumer's range is unknown
  and not accepted (`POLICY_UNKNOWN_RANGE`). `uncontracted=fail:7d` blocks
  while a caller no contract describes was seen in the last 7 days
  (`POLICY_UNCONTRACTED`).

</section>
<section data-for="who" data-kicker="Pull request" markdown>

## Who breaks { #on-every-pull-request-who-breaks }

`pacto ci` checks each changed service against its consumers and whether they
run. It finds them through the organization index that every publish keeps at
`ghcr.io/acme/pacto-index`, so it needs no `--root`, and checks them against
the signed target snapshot each cluster's operator publishes. A snapshot
counts only when the job has the delivery trust config (`PACTO_DELIVERY_TRUST`),
never cluster credentials. The `trianalab/pacto` action and the GitLab component pass
none, so there a `BREAKING` change with consumers reads `unverified`. To clear
it, run `pacto ci` or, for one contract, `pacto impact` in a job you write:

```yaml
- name: Check who the change breaks
  run: |
    pacto impact oci://ghcr.io/acme/contracts/my-service . \
      --output-format json > impact.json || [ $? -eq 2 ]
    jq -r '.consumers[] | select(.compatibilityVerdict == "incompatible") | "\(.service) (owner \(.owner // "unknown")) accepts \(.compatibility)"' impact.json
    jq -e '.classification != "BREAKING" or all(.consumers[]; .compatibilityVerdict != "incompatible")' impact.json
    jq -e '.classification != "BREAKING" or .completeness == "complete"' impact.json
  env:
    PACTO_DELIVERY_TRUST: pacto-trust.yaml   # committed: public keys only
```

The checks list each consumer whose range rejects the new version and fail
the step on an `incompatible` consumer or a partial answer. `|| [ $? -eq 2 ]` lets
the step reach the checks; a `1` still fails it.

### Consumers from the organization index

Every published version writes one entry, and impact reads each service's
newest ([how](operational-graph-reference.md#consumers-from-the-organization-index)):

```text
Consumers: 41 from ghcr.io/acme/pacto-index (listed by tag, complete)
```

It says `complete` only when a target snapshot was read; with `--k8s` or
`--target-state` alone a row reads `unverified` (`CONSUMER_INDEX_UNCHECKED`).
`--root` replaces the index, and `--index none` stops a publish writing
entries.

On GitHub, grant each publishing repository **write** and each impact
repository **read** in the `pacto-index` package's **Manage Actions access**.
Internal visibility shows service names and dependencies to every member.

### Where consumers come from

Pacto tries `pacto-targets` under each repository prefix, deepest first,
and reads every `cluster-<uid>` snapshot in the first that exists (JSON
fields `registry` and `targetSnapshots`):

```text
Registry: ghcr.io/acme (found ghcr.io/acme/pacto-targets, 1 cluster read)
Targets: ghcr.io/acme/pacto-targets@sha256:4f1c... (cluster 6f1e2a90, asOf 3m, complete, signed by installation-6f1e2a90 (publisher system:serviceaccount:pacto-system:pacto-operator))
```

Snapshots are pinned by digest; only a verified one clears a `BREAKING`
change:

- `unverified`: the job has no trust config. The answer is partial and a
  `BREAKING` change with consumers exits `2`.
- `not scoped to this cluster`: the key that signed has no `streams` entry for
  the cluster's UID, so another cluster's operator could hold it. Partial.
- `stale`: older than 15 minutes, because its operator stopped publishing
  or its tag was moved back. Partial.
- A bad signature, a cluster other than its tag, a registry error or a timeout:
  the snapshot is unused and the answer is partial.
- No `pacto-targets` repository or no cluster tag: the Registry line says so
  (`not found`, `denied (check registry read credentials)` or `no cluster
  tag`) and consumers come only from the sources you name.

The trust config holds one key per cluster, scoped to its `kube-system` UID
(a bare PEM key is unscoped).
[Target snapshot](integrations/kubernetes/delivery-setup.md#target-snapshot)
shows where each cluster advertises its key:

```yaml
keys:
  - name: installation-6f1e2a90
    streams: ["6f1e2a90-5b7d-4c1e-8a3f-2d6b0e9c7a41/pacto-targets/snapshot"]
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
      -----END PUBLIC KEY-----
```

- `--delivery-trust` or `$PACTO_DELIVERY_TRUST` names the file.
- `auto`, the default, reads only the clusters whose snapshot exists at that
  moment, so a cluster that stopped publishing drops its consumers. Pin the
  clusters you expect, once per cluster:
  `--target-snapshot oci://ghcr.io/acme/pacto-targets:cluster-<uid>`. A pinned
  tag that is missing makes the answer partial.
- `--target-snapshot` with a repository reads it when the derivation cannot
  find it, and `--target-snapshot off` reads none.
- Pull on `pacto-targets` reads every cluster's Pacto status and workload
  shape regardless of Kubernetes RBAC and, where the Evidence Server is on,
  every target, provisioning and usage record (cost included) it accepted.
  Give that repository its own read ACL.

### Consumers that run nowhere yet

A consumer deployed nowhere is in no snapshot. The index finds it once it is
published; name an unpublished one with `--root ./services/checkout`. A
`BREAKING` change that reaches only these exits `2`.

</section>
<section data-for="publish" data-kicker="Merge" markdown>

## After a merge: publish

On a push to the default branch the publish job runs `pacto ci --publish`. It
derives each changed service's version, builds its image with the tool the
folder shows and signs it; see [Publish from CI](integrations/kubernetes/delivery-setup.md#publish-from-ci).

- Signing is keyless by default. Only the publish and scan jobs have
  `id-token: write`. The CI mints a short-lived token for it, which the Pacto
  CLI in that job exchanges with Sigstore for a certificate; the token never
  leaves the job, and the Pacto installation never holds it.
- Keyless signing records the repository, workflow and commit in the public
  Rekor log. A private repository that must not appear there passes the
  action a `sign-key`, or declares `publish.sign` with a private log; see
  [Publish a version](integrations/kubernetes/delivery-setup.md#publishing).
- One publish runs per repository at a time; a version lost to a concurrent
  run is planned again.
- The publisher identity is your repository on its default branch: the
  action signs as your own workflow, and versions the archived pacto-actions
  reusable workflow signed keep verifying.
- Publishing never turns delivery on: a cluster rolls out a published version
  only once you set up [delivery](how-pacto-works.md#stages-and-records).
- Each published bundle carries a signed record of its image digests, so the
  operator [links the running workload](operational-graph-reference.md#linked-workloads)
  to its contract however you deploy it, and `pacto impact` counts that
  workload as a consumer.

</section>
<section data-for="breaking" data-kicker="Breaking" markdown>

## A breaking change you need to ship { #ship-a-breaking-change }

Announce a deliberate break, with a new major version (`2.4.0` becomes
`3.0.0`), in [`breaks`](contract-reference/index.md#breaks):

```yaml
breaks:
  - consumers: [reports]
    reason: Amounts move from cents to euros; read amount_eur.
```

- `pacto ci` shows each announced consumer `announced for reports, not
  accepted` and the gate holds the change.
- Each consumer owner accepts with
  `pacto block publish service/oci://ghcr.io/acme/reports --break ledger@3.0.0`, signed as
  for [proposed ranges](#accept-proposed-ranges). Before ledger 3.0.0 is
  published, `--from ../ledger` (its checkout or a pushed `oci://` ref) reads
  the announcement.
- A consumer also reads `accepted` when its own published ranges admit the
  new version, a source shows where it runs and no revision that refuses it
  runs there.
- The gate clears (`BREAKING_ACCEPTED`) once every consumer accepted. Nobody
  overrides a failed check.
- An announcement without `expires` expires 30 days after the commit time,
  recorded in `pacto.inferred.yaml`. An expired break blocks again.
- A plain `pacto publish` carries no acceptance forward, so one stays found
  only while the accepted version is the consumer's newest or runs on a
  target. `pacto ci --publish` carries it.
- Gate on `pacto ci` or `pacto impact`: `pacto diff` still fails on the
  change, because it is still breaking.

</section>
<section data-for="exit" data-kicker="Pipeline" markdown>

## Exit codes

| Run | `0` | `1` | `2` |
| --- | --- | --- | --- |
| `pacto ci` (plan) | clear | blocked | unverified |
| `pacto ci --publish` | every changed service published | anything else | |

On GitHub, the action's `fail-on` input decides what fails the
plan job: `blocked` (the default) passes on `2` with a warning annotation for
each unverified service; `unverified` fails on it. On GitLab, `pacto-plan`
passes with a warning on `2` (`allow_failure: exit_codes: [2]`). An unverified
plan never reads as a plain pass.

</section>
<section data-for="badge" data-kicker="Adoption" markdown>

## Find repositories and add a badge { #add-a-badge }

`pacto fleet repositories --no-ci` lists each
[adoption gap](glossary.md#adoption-gap); run `pacto ci init` there. Publish
run records to show each plan:

```bash
pacto ci --stats-file pacto-run.json --stats-context repository,run-url,ref
pacto stats publish pacto-run.*.json
```

Opt in with `dashboard.badges` in the installation's settings block, which a person publishes ([change settings](integrations/kubernetes/installation.md#change-settings)); a local `pacto dashboard --badges` takes the same list. Then copy the snippet. The `ci-plan`, `completeness` and `match` badges read `checked`, `blocked` or `unknown`, and `completeness` a percentage below 100%. What Pacto cannot observe reads `unknown`, never `checked`.

</section>
</div>

## Try it

From the root of your repository, print the CI file Pacto would write, without writing it:

```bash
pacto ci init --dry-run
```

## Next

Ship what CI publishes through Stages: [Delivery](how-pacto-works.md#stages-and-records).
