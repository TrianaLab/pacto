# Delivery settings

Reference for [Pacto delivery](../../how-pacto-works.md#stages-and-records). To pactify a service end to end,
follow [Write a contract and check a change](../../developers.md) instead. The API group is
`delivery.pacto.trianalab.io/v1`.
Plans, approvals and who may do what are in
[Delivery reference: plan, propose and approve](delivery-operations.md).

## Registry

The two automatic levels need [signed records](#delivery-records-install),
and records work on any OCI registry. The recorder probes the streams
repository: where it serves the OCI Referrers API, records are referrers;
where it does not, as on GHCR and CNCF distribution, they are
[write-once tags](#write-once-tags) in the streams
repository.

- The recorder chooses the mode by itself, and a Stage that recorded
  `native` never narrows to tags.
- With tags, records attached to versions cannot be listed, so what a plan
  says a version did on other Stages stays partial.
- Without the Referrers API, `pacto publish` also gives each signature and
  SBOM a write-once `pacto-sig-<subject hex>-<12 hex>` tag, and Pacto reads
  only those, never the shared `sha256-<hex>` tag.
- Only the recorder pushes to the streams repository. People who approve
  from the CLI need push only on the approvals repository
  (`delivery.recorder.approvalsRepository`, default
  `<streamsRepository>-approvals`). The recorder also pushes there, once
  `delivery.identities.signers` lists a signer. The promoter's
  `delivery.promoter.registryCredentials` need pull there: an approval record
  it cannot read does not count.

## Install

Delivery is the `pacto-operator` chart's `delivery` section, off by default. Turn it on:

--8<-- "integrations/kubernetes/docs/generated/_delivery-install-command.md"

- `delivery.flux.enabled` and `delivery.argocd.enabled` default to `auto`: the
  chart grants the promoter access to Flux and Argo CD when the cluster serves
  their APIs at install or upgrade. Install Flux or Argo CD before Pacto, or
  run `helm upgrade` after; with `helm template`, pass their APIs with
  `--api-versions`. `true` or `false` decide regardless of the API.
- Pacto supports Flux 2.10.1 or later, the release the chart vendors. Its
  Kustomization and HelmRelease serve `spec.commonMetadata`, through which Pacto
  labels what a Stage applies with `delivery.pacto.trianalab.io/environment`.
  On an older Flux whose HelmRelease lacks it, the environment of a chart
  Stage's workload reads Unknown, naming the Flux it runs, until you label its
  Pacto.
- The promoter moves versions through the manager that already applies each
  workload ([which manager applies a Stage](#which-manager-applies-a-stage)).
  The first Stage of a service admits new versions through the promoter's
  registry watch (`spec.candidates.registry`, judged against
  `delivery.publishers`) or a Flux `OCIRepository` with `spec.verify`. A
  cluster that runs only Argo CD uses the registry watch and needs no Flux.

It needs no identity values: whoever may update a Stage's workload decides
([who may decide](#who-may-decide)).

With `crds.install=false`, apply the
delivery CRDs before you turn delivery on; the promoter and recorder need them
to start:

--8<-- "integrations/kubernetes/docs/generated/_delivery-crd-apply.md"

This needs Helm 3.14 or later. Delivery runs in `delivery.namespace`
(`pacto-delivery`), where the operator holds no
role, so it cannot act as the promoter. It reads its Secrets only when
[watched or granted](access-and-security.md#the-operators-own-rights): prefer KMS or keyless recorder
signing. Set `delivery.createNamespace=false` to
create the namespace, with the recorder key, yourself. Bind
`pacto-operator-delivery-agent` and the read-only
`pacto-operator-delivery-planner` to agents. People with `edit` or `admin` in a
namespace may already decide there. The image is
[signed](artifact-hub.md).

The admission policies make the actor of an Operation and the person behind
an Approval true, so the chart always installs them with delivery and refuses
Kubernetes below 1.30 and a cluster without the `ValidatingAdmissionPolicy`
API. With `helm template`, pass
`--api-versions admissionregistration.k8s.io/v1/ValidatingAdmissionPolicy`,
or set `delivery.admissionPolicies.skipCapabilityCheck=true` to skip only that
check. While a policy the chart rendered is missing or weakened, the promoter
admits no operation, counts no approval and shows `Unguarded`
([when a policy is missing](access-and-security.md#when-a-policy-is-missing)).

To run an unreleased build, from the repository root:

```bash
docker build -f integrations/kubernetes/Dockerfile --target delivery --build-arg CMD=cmd/delivery \
  -t registry.example.com/pacto-delivery:dev .
helm upgrade --install pacto-operator integrations/kubernetes/charts/pacto-operator \
  -n pacto-operator-system --create-namespace --set delivery.enabled=true \
  --set delivery.image.registry=registry.example.com --set delivery.image.repository=pacto-delivery \
  --set delivery.image.tag=dev
```

The repository of [delivery run records](#delivery-run-records) must be private.

## Metrics and Events

The promoter and recorder serve Prometheus metrics over plain HTTP on
port 8080. The promoter's are behind the `<release>-delivery-metrics` Service; set
`delivery.metrics.serviceMonitor.enabled=true` to create a Prometheus Operator
ServiceMonitor for it. `delivery.recorder.monitoring.enabled=true` gives the
recorder's their own Service, ServiceMonitor and
[alerts](#delivery-records).

With `delivery.metrics.secure=true` both serve HTTPS with HTTP/2 off, as the
operator does, and authenticate and authorize every scrape. The ServiceMonitors
then scrape with their ServiceAccount token. Bind your Prometheus to the
`<fullname>-<namespace>-metrics-reader` ClusterRole the chart renders.

| Metric | What it counts |
|--------|----------------|
| `pacto_delivery_operations_total` | concluded operations by `type`, `outcome`, `verification` and `actor_class`: how much shipped with no person, and how often a person accepted an unknown |
| `pacto_delivery_verdicts_total` | gate verdicts of concluded operations and re-checks, by `gate`, `phase` and `result` |
| `pacto_delivery_stage_frozen` | 1 while a Stage is frozen |
| `pacto_delivery_stage_watched` | 0 while the newest re-check of the running version did not pass |
| `pacto_delivery_records_pending` | concluded operations per stream that have no record yet (recorder) |
| `pacto_delivery_unverified_approval_records` | approval records in an approvals repository that do not verify, each counted once; the recorder never turns them into an Approval (recorder) |
| `pacto_delivery_stats_dropped_total` | [run records](#delivery-run-records) not published, by `reason`: `queue-full`, `namespace-full` (one namespace already holds a quarter of the queue), `publish-failed` (logged with the operation, and the record in flight when the promoter stops), `no-stage` (the operation had no Stage, so no service to file it under) or `shutdown` (still queued, or concluded, after the promoter began to stop). Every reason reads 0 from startup. A `shutdown` drop is counted by a process about to exit, so its lasting trace is the promoter's log line `run records not published at shutdown` |

The promoter emits a Kubernetes Event on an operation when it waits on a person
(`Held`, with `TeamNarrowingOff` while owner teams do not narrow who may
answer) and when it concludes (its outcome). It emits one on a Stage when it
raises a rollback (`RollbackRaised`), freezes (`Frozen`) or stops being watched
(`RecheckUnknown`, `RecheckFailed`).
It emits `EnvironmentCreated` and `EnvironmentDeleted` on a Stage
([when](../../contract-reference/index.md#create-list-compare-and-retire)).

## Upgrading

- [Upgrade the operator](installation.md#upgrade-with-helm) as usual: `helm upgrade` updates the
  delivery CRDs; `helm.sh/resource-policy: keep` keeps them, their history
  and `delivery.namespace` on [uninstall](installation.md#uninstall).
- The delivery API (`delivery.pacto.trianalab.io/v1` and the `pkg/delivery`
  types it embeds) and the signed record format follow semantic versioning.

## Settings a GitOps tool applies { #settings-through-gitops }

A [settings change](installation.md#change-settings) still wins when a GitOps
tool applies Pacto's own Helm release: Git holds no setting. `--detected` lets the plan see the tool. The
operator also pushes the values to `<registry>/pacto-settings-values:values`,
a one-layer OCI artifact that holds `values.yaml`. Wire the tool once, and
every published change reaches the release with no `helm upgrade`. Flux reads
the ConfigMap, which the operator labels `reconcile.fluxcd.io/watch: Enabled`;
keep the HelmRelease in the release namespace:

```yaml
spec:
  valuesFrom:
    - kind: ConfigMap
      name: pacto-operator-settings
      valuesKey: values.yaml
```

Argo CD reads the values artifact as a second source of the Application:

```yaml
spec:
  sources:
    - repoURL: oci://ghcr.io/trianalab/pacto/charts
      chart: pacto-operator
      targetRevision: <chart version>
      helm:
        valueFiles: [$values/values.yaml]
    - repoURL: oci://ghcr.io/acme/pacto-settings-values
      targetRevision: values
      ref: values
```

The plan's `gitOpsPath` and the ConfigMap's state name the wiring. A release
that `helm` applies by hand takes the keys the operator applies itself; for
the others, such as `profile`, the state names the `helm upgrade` a person
runs. The dashboard's Settings page shows the same form, the plan, its code
and keys that need a second person.

## Record changes made outside a plan { #change-recorder }

A write that skips a plan, such as an agent running `kubectl scale` with its
own credentials, still lands in the Audit log, marked **outside a plan**.
The operator chart installs the change recorder on the hub and on every
member cluster: a second `ValidatingWebhookConfiguration`,
`<release>-change-recorder`, served by the operator Pods on port 9443.

- It always allows the write and changes nothing. With `failurePolicy:
  Ignore`, writes go on unrecorded while the operator is down, and a dry run
  is never recorded.
- It sees every `CREATE`, `UPDATE` and `DELETE`, every `scale` subresource
  and `CONNECT` on `pods/exec`, `pods/attach` and `pods/portforward`. It
  leaves out events, leases, reviews, the `kube-*` namespaces, cluster
  machinery and Pacto's own controllers, and an update that changes only
  status.
- Each record is a signed in-toto statement of predicate
  `delivery.pacto.trianalab.io/outside-plan/v1`. It names who wrote (an agent
  an agent-access grant names reads as `<agent> for <person>`), the kind,
  `namespace/name`, operation and changed field paths, never their values,
  the time, the environment and the cluster.
- Every record starts as `attempted`. About five seconds later the recorder
  reads the object back with the operator's own reads and, when it shows the
  change, writes an `applied` record that points at it.
- Each cluster signs with its installation key and pushes to
  `<registry>/pacto-targets`, on the stream
  `<cluster>/pacto-targets/outside-plan`. The hub's Audit log and
  `pacto_fleet_audit` show them; their action starts with `outsidePlan`.

The queue holds 4096 writes; a full queue allows and drops the write, counts
it in `pacto_change_recorder_dropped_total` and records `some changes were
not recorded`. A cluster that cannot reach the registry keeps up to 10000
records in order and then writes `records from <cluster> are delayed`
(`pacto_change_recorder_buffered`). The recorder needs `registry` and is on
by default (`changeRecorder.enabled`). Turning it off is a sensitive setting
only a person publishes, and a namespace-scoped install has no recorder.
`applied` is marked only for kinds the operator reads.

<!-- Charts released before the platform wording link #idp-mode: keep this anchor. -->
<a id="idp-mode"></a>

## Platform mode

Under `profile: platform` delivery is on. Where no GitOps engine runs, the Applier
row on Data sources proposes one value of your Pacto release:

```text
Set platform.flux.install=true on this Pacto release, at the chart version it runs: helm upgrade <release> oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version <version> -n <namespace> --reset-then-reuse-values --set platform.flux.install=true
```

The chart then installs upstream Flux 2.10.1 and upgrades it with the release;
nobody runs a separate install ([what it adds](installation.md#the-packaged-flux)).
Pacto then creates each service's Stages and Flux objects from the
[installation ladder](#delivery-environments).

Turning the value off or `helm uninstall` keeps Flux and the workloads it
applied (`helm.sh/resource-policy: keep`). Keep it, or remove it
in this order, stopping the controllers so nothing is pruned:

```bash
kubectl -n flux-system scale deployment -l app.kubernetes.io/part-of=flux --replicas=0
# Labelled apply objects need break-glass to delete (see below)
for crd in $(kubectl get crd -l app.kubernetes.io/part-of=flux -o name | cut -d/ -f2); do
  kubectl get "$crd" -A --no-headers -o custom-columns=NS:.metadata.namespace,N:.metadata.name |
    while read -r ns n; do
      kubectl -n "$ns" patch "$crd" "$n" --type merge -p '{"metadata":{"finalizers":null}}'
      kubectl -n "$ns" delete "$crd" "$n"
    done
done
kubectl delete clusterrolebinding,clusterrole -l app.kubernetes.io/part-of=flux
kubectl delete namespace flux-system
kubectl delete crd -l app.kubernetes.io/part-of=flux
```

## How a change moves

A **Stage** names the applier, such as a Flux `OCIRepository`, and its
`status.pointer` is the digest it moved the environment to. Only the promoter
moves it; on an object it does not own it writes only that repository's
`spec.ref.digest`. Every change is an **Operation** whose spec
never changes:

```mermaid
flowchart LR
  %% caption: An Operation moves only after its gates pass or a person approves, and a failed check rolls it back.
  pending[["Pending"]]:::stage -->|gates pass| lock("lock"):::core
  pending -->|needs a person| held{{"Held"}}:::gate
  held -->|approved| lock
  lock --> running[["Running"]]:::stage
  running -->|applied| verifying[["Verifying"]]:::stage
  verifying -->|pass| succeeded[["Succeeded"]]:::stage
  verifying -->|fail| failed("Failed,<br/>rolled back"):::bad
  succeeded -->|re-check fails| failed
```

- Before: `pacto.published` admits only a version
  [`pacto publish`](#publishing) published, `pacto.diff` compares the
  contracts and `pacto.impact` checks every consumer in the environment that
  declares a range on the service, as
  [Who is asked and why](../../how-pacto-works.md#who-is-asked-and-why) explains. Anything
  unseen (an unreadable Pacto, a registry silent for 10 seconds) is
  [Unknown](../../how-pacto-works.md#what-unknown-means).
  `pacto.suites` holds a version that does not ship a suite one of the Stage's
  checks names, for a person to accept the unknown. It also holds a version
  that changes a suite it ships, on every level.
  `pacto.environment` holds a version whose contract declares
  [environments](../../contract-reference/index.md#environments-and-stages)
  but none named like the Stage's `spec.environment`, or values there that
  fail their schemas. A contract with no environments passes it.
  `pacto.applier` refuses a promote while the Stage's
  [`status.applier`](#which-manager-applies-a-stage) reads
  `Conflict` or `Unknown`. A Stage whose applier API the cluster does not
  serve reads `no applier: install Flux or Argo CD` and never promotes.
  `pacto.manifests`, on wherever delivery is enabled
  (`delivery.manifestInspector: false` opts out), reads the version's Flux or
  Helm artifact before the pointer moves, under the path the Stage's
  Kustomizations in its own namespace build. It refuses a cluster-scoped kind, a
  chart's `crds/`, an object outside the Stage namespace, a kustomization
  `namespace:` or an applier `targetNamespace` elsewhere, a RoleBinding to a
  ClusterRole and any Pacto delivery, Flux or Argo CD object, each with a
  signed refusal on `pacto delivery refusals`. It asks a person about what it
  cannot read: a templated or unknown kind, a `${` substitution, a
  kustomization or applier object that transforms the artifact, a nested
  kustomization, jsonnet, a YAML alias or merge key and a RoleBinding that
  grants a group, a user or another namespace's ServiceAccount. That question
  joins any later gate's, so a breaking change still asks its consumers'
  owners. It judges every chart template as if it renders, so a ClusterRole
  behind an `if` is refused too. Rollbacks skip it.
  Under `profile: platform` infrastructure reaches a cluster only as a dependency
  on an offering, so it also refuses raw infrastructure with the code
  `RawInfraInArtifact`: Crossplane claims, composite resources, definitions,
  compositions and every managed resource (the `claim`, `composite` and
  `managed` discovery categories, and the `*.crossplane.io` and
  `*.upbound.io` groups). The next step it names is to declare a dependency on
  an offering. Under `observe` and `govern` it asks a person about those
  objects instead.
  `pacto.readiness` runs after `pacto.manifests` on a promote into a
  production Stage. It reads the new version's
  [readiness](../../contract-reference/index.md#readiness): a score at or above
  `minScore` that has not expired passes. A lower score or an expired
  assessment fails with `READINESS_BELOW_MINIMUM` and names the missing or
  expired claims; the promote is rejected. No readiness, an unreadable
  contract or only deferred claims read Unknown with `READINESS_UNKNOWN` and
  the status `GATE_UNVERIFIED`, which holds the promote for a person. Claims
  are declared attestations Pacto does not check, so every verdict cites
  `provenance: declared`. A Stage is production when its environment is
  `production` or `prod` (alone or as a dash-separated part, as in `prod-eu`), the last rung of
  the installation ladder (the chart publishes both in the delivery policy as
  `productionEnvironments`) or the end of its service's upstream chain. A
  `development` or `staging` Stage never counts as a chain end, since its
  production may run in another cluster. When Pacto cannot tell, the verdict
  is Unknown. A hand-written automatic
  production Stage whose service declares no readiness now asks a person.
  `pacto.vulnerabilities` runs after `pacto.readiness` on a Stage that sets
  `gates.vulnerabilities`. The chart values `vulnerabilities.severityThreshold`
  (`critical`, `high`, `medium` or `low`, default `critical`) and
  `vulnerabilities.scanMaxAge` (a Go duration, default `168h`) set its limits;
  the Stage's `minSeverity` and `maxScanAge` may only tighten them. It reads the signed SBOMs, scans and
  VEX statements attached to each image the version deploys. A finding at or
  above the threshold that no trusted VEX statement or unexpired exception
  covers fails with `VulnerabilityBlocksPromotion`; the promote is rejected.
  No SBOM or scan, a stale scan or only unsigned evidence reads Unknown with
  `VulnerabilityUnknown`, `ScanTooOld` or `EvidenceUnsigned` and holds the
  promote for a person. A version that deploys no image passes. See
  [Know who a vulnerability affects](../../operational-graph-reference.md#vulnerabilities).
  `pacto.waves` moves a promote through waves of the service's Stages in the
  environment on a Stage that sets `gates.waves`: see [Waves](#delivery-waves).
  `pacto.errorbudget` holds a promote for a person while too little of the
  service's error budget remains, or while it is unknown, on a Stage that
  sets `gates.errorBudget`: see [Error budget](#delivery-error-budget).
- After: the Pacto contract check counts only when
  `status.evaluatedRevision` names this version's contract digest and the
  current workload generation. `Compliant` and `Warning` pass, `NonCompliant`
  and `Invalid` fail, anything else is Unknown.
  [Health checks](#delivery-health) can join it.
- Rollbacks, freezes and the 50 failed versions never tried again work as
  [What happens to a change](../../how-pacto-works.md#what-happens-to-a-change) says. A
  rollback that is refused or unclear also freezes the Stage, and a person's
  rollback puts an [auto-hold](../../glossary.md#auto-hold) on a Stage on an
  automatic level.

The built-in operation types are promote, rollback, override, freeze,
unfreeze, acknowledge, trust, autonomy, which moves the Stage up or down
[the autonomy ladder](../../how-pacto-works.md#the-four-levels), and autonomy-ramp, the
[service-wide raise](#the-service-wide-raise) only
the promoter may open. Stage approval policy is
`approval.always`, not an expression.

## What the pointer guarantees

Pacto mediates the pointer and signed records name it. The pointer alone
decides what runs only when nothing else can change it; the Stage's `Mediated`
condition says whether that holds. It is `True` when exactly one
Flux Kustomization applies the apply `OCIRepository`, both carry the
`delivery.pacto.trianalab.io/apply-ref` label, the Kustomization sets a
`serviceAccountName` and sets none of `images`,
`patches`, `components`, `postBuild`, `namePrefix`, `nameSuffix`, `kubeConfig`,
`suspend` or `decryption`, and the `OCIRepository` sets no `spec.ignore`. Without a
`serviceAccountName` Flux applies each version as kustomize-controller,
cluster-admin in a default install, and the levels judge only the contract;
in platform mode Pacto creates a namespaced deployer account for each service. On
Argo CD it is `True` when the Application carries the label, has one source and sets no
Kustomize images, patches or components, Helm parameters or values, plugin or
value file other than the Stage's [own](#values-per-environment).
Otherwise it is `False` and the reason
(`ApplyRefUnguarded`, `NoApplier`, `SeveralAppliers`, `ApplierUnguarded`,
`ApplierUnscoped`, `ApplierOverrides`, `SeveralSources`, `OtherEnvironmentValues`)
names what else decides what runs.

### What only break-glass may change

On labelled objects, only break-glass may change: removing
the label, the `OCIRepository`'s `spec.url`, `spec.layerSelector`,
`spec.ignore` and `spec.verify`, the rest of an Application's `spec.source`, its `spec.sources`,
`spec.destination` and `spec.project`, and a Kustomization's
`sourceRef`, `path`, `images`, `patches`, `components`, `postBuild`,
`namePrefix`, `nameSuffix`, `targetNamespace`, `serviceAccountName`,
`kubeConfig`, `suspend` and `decryption`. A GitOps tool that applies
those objects must leave these fields alone or run as break-glass.
A `spec.verify` change kept in Git now needs break-glass too; the promoter
only sets or clears `trustedRootSecretRef` on pointers it created
([trusted root](#trusted-root-on-created-pointers)).
Deleting a labelled object, or creating one with the label, is an edit too:
only break-glass, `system:masters`, the namespace controller, the garbage
collector and the users in `delivery.admissionPolicies.gitopsUsers` (Flux's
kustomize-controller and Argo CD's application controller by default) may.
On kubeadm clusters, kind included, the admin kubeconfig is in
`kubeadm:cluster-admins`, not `system:masters`, so let GitOps create the
pointers or add that user to `gitopsUsers`.
If one of them is ever recreated without the label, the Stage shows `Ready`
`False` with the reason `ApplierUnlabelled` and `Mediated` `False` with the
reason `ApplyRefUnguarded`.
`kubectl set image` on the workload itself is not mediated: Flux puts it back
on its next reconcile, and Argo CD does with `selfHeal`; until then it runs
beside the pointer.
The [security model](access-and-security.md#admission-policies) lists what each admission policy
checks and what stays open.

## Publishers

- A service's first Stage reads new versions from the registry by default:
  set `spec.candidates.registry`, and the promoter watches the repository the
  Stage's applier takes versions from, or `candidates.registry.repository`.
- A Stage names at most one candidate source: `registry`, `ociRepositoryRef`,
  `upstreamStage` or `upstreamRecords`.
- The promoter accepts a version only from a publisher it knows
  ([which publishers Pacto accepts](access-and-security.md#which-publishers-pacto-accepts)).

```yaml
spec:
  service: {name: payments}
  applyRef: {name: payments}
  candidates:
    registry: {}   # or {repository: ghcr.io/acme/payments-deploy}
```

| Value | What it sets |
|---|---|
| `delivery.publishers.registry` | The `host/org` your services publish to. On `ghcr.io` and `registry.gitlab.com` the promoter derives a rule from it; empty, only the policy or a person's confirmation in the inbox accepts a signer |
| `delivery.publishers.defaultBranch` | The branch whose CI the derived rule accepts (`main`) |
| `delivery.publishers.policy` | A signed delivery policy (`repository:tag`) that replaces the derived rule |
| `delivery.publishers.policySigners` | The trust config whose `role: policy` keys sign that policy |
| `delivery.publishers.trustedRoot` | A `trusted_root.json` for a private Sigstore; empty uses public-good Sigstore |
| `delivery.recorder.signing.publicKey` | The PEM public key of an Ed25519 or KMS recorder, so the promoter verifies the pins it writes. Keyless recorder signing needs none |

- GHCR serves no Referrers API; the watch reads `pacto publish`'s write-once
  `pacto-sig-` tags there, so GHCR works with no extra value.
- Clients read the same configuration from `publishers.json` in the
  `pacto-delivery-identities` ConfigMap in `delivery.namespace`.
- A Stage whose registry cannot be listed has `Ready` `False` with the reason
  `RegistryUnreadable`, and one without a trusted root
  `PublisherUnverifiable`; nothing is published meanwhile.
- When a policy narrows, a digest among the newest 20 tags that is no longer
  accepted leaves `status.published`. One older than those 20 stays there
  until 50 newer versions push it out: the watch reads only the newest tags.

## Set up a Stage

With Flux, a first Stage can follow a candidate `OCIRepository` instead. It
follows the deploy artifact's repository and its
`spec.verify` names the publisher, so Flux checks every signature. The Stage
lists each digest Flux verified in `status.published` and refuses anything else
as `NotPublished`. Without a `secretRef` or `matchOIDCIdentity` Flux accepts a
keyless signature from anyone, so such a Stage promotes nothing. Flux reads a
`matchOIDCIdentity` issuer and subject as regular expressions, so each must be
anchored (`^...$`) and match only real identities: `.*` or a subject open at
the end counts as no identity. A Stage that
cannot promote has `Ready` `False` with the reason `CandidateUnverified`,
`CandidateNotFound`, `NoCandidateSource` or `UpstreamUntrusted`.

```yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: payments-candidates, namespace: test}
spec:
  url: oci://registry/apps/payments
  ref: {semver: ">=0.0.0"}
  verify: {provider: cosign, secretRef: {name: cosign-pub}}
  # keyless: matchOIDCIdentity with the issuer and subject of publish.sign
```

Label the `OCIRepository` that applies the Stage with
`delivery.pacto.trianalab.io/apply-ref=<stage name>`, so admission keeps
everyone but the promoter and break-glass off its digest, and give it the same
`spec.verify`. The value names the one Stage that applies through it, so a
second Stage cannot drive the same pointer. Without the label, or with another
Stage's name, the promoter may not write the digest either: the Stage has
`Ready` `False` (`ApplierUnlabelled`) and a refused write shows in the
operation's `status.message`. A downstream Stage takes only what its upstream lists in
`status.offered`: versions that passed the published gate and were verified
there, never one let through on an accepted unknown.

```yaml
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments, namespace: prod}
spec:
  service: {name: payments}
  environment: prod
  applyRef: {name: payments}
  candidates:
    upstreamStage: {name: payments, namespace: test}
  startLevel: advise
  gates:
    verify: {window: 5m}
```

## Environments and the installation ladder { #delivery-environments }

With delivery on, a service needs no Stage, no `environments[]` and no Flux or
Argo CD object of its own. The promoter reads the organization index, finds
each service whose published version has an accepted publisher verdict and
creates its [Stages](../../glossary.md#stage) along the installation ladder.
Set up delivery first with
[setup and gates](#delivery-settings).

### The installation ladder

The installation ladder is the chain of environments every delivered service
goes through, in promotion order. It counts as declared:

```yaml
delivery:
  environments:
    enabled: true
    ladder: [staging, production]
```

Each rung takes the versions the rung before it verified; the first takes them
from the registry. A cluster whose name names an environment, such as
`eu-prod`, hosts only that rung (`prod` reads as `production`); any other
cluster hosts every rung.

A contract changes this only when it declares
[`environments`](../../contract-reference/index.md#environments):

- With no `environments[]`, the service gets every rung.
- With `environments[]`, the list is the exact set. A rung it leaves out is
  opted out, and an entry outside the ladder, such as a temporary `pr-412`, is
  a leaf that takes its versions from the registry.

### Several ladders

A platform map holds several named ladders over one set of environments and
the rules for which services follow each. A person publishes it with
`pacto block plan ladder/<name> --registry <registry>`, signed, as
`<registry>/pacto-ladder:ladder-<n>`, and gates to `<registry>/pacto-gates`.

The promoter verifies the newest map under the approver signers, and each
service promotes along the ladder of the first rule that matches, in the order
origin (the golden path it came from), domain, team, label, then default. With
no match, a map with one ladder uses it, then the ladder named `default`. The
chart's `ladder` seeds the installation until a person publishes a map. A map
that fails verification holds every service, since its path is unknown.

```yaml
environments: [{name: dev}, {name: staging}, {name: qa}, {name: production}]
ladders:
  - {name: web, path: [dev, staging, production]}
  - {name: data, path: [dev, qa, production]}
assignments:
  - {ladder: web, domain: shop}
  - {ladder: data, default: true}
```

### Proposed rungs

The promoter also proposes rungs it finds in the cluster: a suffix `-<x>`
shared by the namespaces `<service>-<x>` of two or more services, and the
environments cluster names advertise. A proposed rung is muted and changes
nothing until a person confirms it, and once confirmed it stays a leaf, so
inference never decides what reaches a declared rung.

`pacto delivery inbox` and the dashboard inbox show the proposal with the
exact command to confirm it:

```bash
pacto delivery ladder confirm --proposal sha256:<digest>
pacto delivery ladder confirm --proposal sha256:<digest> --drop qa
```

The command signs the confirmation keyless after a fresh login and pushes it to
the approvals repository the promoter reads. It signs nothing when the proposal
changed since the inbox showed it. The promoter counts the newest record a
person signed under one of `delivery.identities.signers` who may approve
`environmentladders`, granted to the user, since a certificate names no group.
No API serves `environmentladders`, so the ClusterRole is applied as a manifest:

```bash
kubectl apply -f - <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: pacto-ladder-approver}
rules: [{apiGroups: [delivery.pacto.trianalab.io], resources: [environmentladders], verbs: [approve]}]
YAML
kubectl create clusterrolebinding pacto-ladder-approver \
  --clusterrole=pacto-ladder-approver --user=<user>
```

A dropped rung is never proposed again.

### Where a service runs

For each rung, the promoter places the service in the first namespace that
applies:

1. The namespace of the service's [Stage block](#publish-a-stage) for that
   environment; a hand-written Stage refuses it until adopted.
2. A rule of the signed [placement policy](#the-placement-policy) (declared).
3. Where a Pacto of the service runs, when its contract comes from the same
   repository and team (inferred, observed once an applier runs it).
4. The namespace of the workload the published contract was inferred from.
5. The namespace a GitOps source of the service's verified repository deploys to.
6. The namespace named after the environment (default).

The promoter refuses `kube-*`, the delivery, `flux-system` and `argocd`
namespaces, a namespace an earlier rung of the service took, and a namespace
holding a workload or Pacto of an unknown owner or of another team, unless a
signed rule declared it. A workload Helm, a platform or another tool manages reads
unknown: Pacto never adds a second applier. An unplaced environment says why.

A hosted environment the contract declares while it publishes no deploy
artifact (`publish.deploy`) is unplaced with that reason, which a member's
`NoStage` refusal repeats.

### The Stages Pacto creates

A placed environment gets the Stage `<service>-<environment>` in its
namespace, beside the adopted Argo CD Application or Flux object that already
applies the workload. The Stage of a later rung names the Stage of the rung
before it as `upstreamStage`. Each carries the label
`delivery.pacto.trianalab.io/managed-by=pacto` and annotations with its
placement. Pacto sets `startLevel` and `approval` only when it creates the
Stage: an applier labelled for it starts autonomous with every promote held
for a person, and any other starts at `observe`. Pacto never writes over a
hand-written Stage, whatever its labels say: it acts only on the objects its
private state records it created.

### Adopted applications

An Argo CD Application, Flux Kustomization or Flux HelmRelease that
declares `pacto.trianalab.io/delivery: oci` gets the same managed Stage once
the ladder places its service. Its `Adopted` condition says where the switch
stands, with a refusal code as reason when Pacto cannot plan it. Pacto raises
one adopt Operation and keeps the source to return to in its private state. See
[From GitOps to OCIOps](#from-gitops-to-ociops).

### The service-wide raise

Once every Stage of a service has earned it, the promoter opens one
`autonomy-ramp` operation on the service's first Stage. The inbox shows it as
one item, such as "Raise payments to automatic staging and approval-gated
production (12 verified staging promotions, 0 rollbacks)?". A service earns it
when:

- every Stage is one Pacto created, autonomous with every promote held for a
  person, and recording;
- each Stage has `spec.autonomy.proposeAfter` (default 10) verified promotes in
  a row since its last level change, with no rollback, freeze or failure;
- the contract running in production declares a passing readiness
  (`pacto.readiness`).

A person from the service team who may update the workload of every listed
Stage approves it once. Before it applies, the promoter checks again: a
rollback, a freeze, an expired readiness or a ladder change since the
approval rejects it. Then it sets `spec.approval.always: false` on each
listed Stage. Production is never listed and keeps asking a person: it is the
rung that ends a ladder of the platform map (or chart seed), or one the policy
or its name declares production. A confirmed rung beside the ladder, such as
`preview`, and a temporary environment end no ladder.
Step-down stays per Stage. A service with a hand-written Stage gets no raise.
Records of an `autonomy-ramp` need core release C or later to read.

### When another tool promotes

Delivery only gates when another tool owns promotion. The chart lists the
promoters it detects under `fingerprints.promoters`. When the cluster serves a
promoter's CRD, or Pacto cannot tell whether it does, the whole installation
is gate-only: the promoter creates no Stage, namespace or applier, writes no
pointer and raises no automatic promote or service-wide raise, while every
plan still runs its gates. The Environments view then leads with
"promotion owned by Kargo: Pacto gates and writes no pointer". A workload
that carries a promoter's label or annotation makes only its own Stage
gate-only, as [`external: <product>`](#which-manager-applies-a-stage).

### Values per environment

A Stage's `spec.environment` is a DNS label, such as `production`, fixed at
creation: an update that changes it is refused with "environment is fixed at
creation; create a new Stage". An existing Stage keeps its value. The
environment selects the values the applier may apply from the one deploy
digest every Stage runs:

| Applier | The selection Pacto accepts |
|---|---|
| Argo CD Application | `spec.source.helm.valueFiles: [values-<environment>.yaml]`, with nothing else under `helm` |
| Flux Kustomization | `spec.path` ending in `overlays/<environment>` |

The promoter records what the applier selects in `status.applier.values` as
observed, accepted or not, and a failed read leaves `status.applier` as it was.
Pacto never writes or renders the selection. Any other selection, such as two
value files or a Kustomization that builds `overlays/prod` for
`spec.environment: production`, sets `Mediated` `False` with
`OtherEnvironmentValues`. Rename the value file or overlay, or create a Stage
with the matching environment.

A promote waits for a person when:

- the selected file is missing from the digest;
- a HelmRelease's chart carries `values-<environment>.yaml`: a HelmRelease
  cannot select a file inside an OCI chart;
- the applied values differ from the contract's
  [environment file](../../contract-reference/index.md#values-per-environment),
  or the environment declares no file while the applier applies one.

A promote stops, and no approval clears it, when the environment's values fail
with one of the four
[offering parameter codes](../../contract-reference/index.md#offering-parameters).

### Platform mode { #delivery-environments-platform-mode }

Under `profile: platform` with Flux, the promoter also creates the pointers, the
deployer account and the namespaces a service needs. See
[Delivery reference: platform mode](#delivery-platform).

### Rungs built from offerings

Under `profile: platform` a rung can come with its own cluster. List it in
`delivery.environments.offerings`, by rung name, with the same
`{ref, compatibility, values}` a contract's `environments[].offering` takes:

```yaml
delivery:
  environments:
    offerings:
      staging:
        ref: oci://ghcr.io/acme/environment-cloud@sha256:<digest>
        compatibility: ^1.0.0
        values: {target: dev-eu}
```

The offering must declare that it produces a cluster. The promoter plans each
rung as a provision Operation with no Stage, and a person approves it, since a
rung is persistent. Once the produced cluster reports Ready it joins the hub
as a member, and deliveries into the rung wait until it is ready. A contract
may not take the name of a rung. See
[Environment compositions](#environment-compositions).

### Retirement and events

A Stage Pacto created is retired `delivery.environments.retireAfter` (default
`168h`) after its environment leaves the installation ladder or the contract,
or a temporary environment passes its `expires`. Retiring deletes the Stage,
the Flux objects Pacto created for it and, once the service has no Stage left
in that namespace, its deployer account. Pacto deletes no workload, and a
namespace only on a [temporary retire](#what-retires-and-what-orphans); a pass that read the index or the ladder records only in part
retires nothing.

The promoter reports `EnvironmentCreated` and `EnvironmentDeleted` once for
each Stage it created, including a delete made while it was down, and posts
them to `delivery.recorder.cdeventsSink` as CDEvents.

### What the promoter publishes

| ConfigMap in the delivery namespace | Holds | Who reads it |
|---|---|---|
| `pacto-delivery-environments` | The declared and confirmed rungs, the open proposal and its digest, the count of unplaced environments, `asOf` and completeness. It names no service | Every authenticated user |
| `pacto-delivery-placements` | Each service's environments with their source, placement and Stage, the private state and the namespaces waiting to be created | Only the promoter and whoever the platform binds |

`pacto delivery status --view environments` and the dashboard's Environments view show the
rows a reader may see and count the rest.

### The placement policy

A security owner who wants explicit placement signs a placement policy: an
in-toto statement of predicate type `delivery.pacto.trianalab.io/placement/v1`
signed by a `role: policy` key of `delivery.publishers.policySigners`, pushed
under the tag `placement` of the repository the
[signed delivery policy](access-and-security.md#the-signed-delivery-policy)
lives in. An older promoter keeps reading the delivery policy.

```yaml
predicate:
  at: "2026-11-22T09:00:00Z"   # signed time; an older policy is ignored
  rules:                       # first match wins
    - name: payments-team
      services: ["pay*"]       # empty places every service
      environments: ["*"]
      namespace: "{service}-{environment}"
```

## Environment compositions { #environment-compositions }

An environment offering produces a cluster. A service names it in
`environments[].offering`, Pacto plans the environment with
`pacto block plan environment-offering/<name>`, and once the produced cluster
reports Ready it joins the hub as a member. The starter catalog ships one
environment offering, `vcluster`, which runs on any cluster with no cloud
account. Cloud compositions live on this page only: copy one and adapt it.

### Declare and plan an environment

A service asks for a preview in its contract (`pactoVersion: "2.6"`):

```yaml
environments:
  - name: pr-482
    lifetime: temporary
    expires: "2026-11-30T18:00:00Z"
    offering:
      ref: oci://ghcr.io/acme/environment-vcluster@sha256:<digest>
      compatibility: ^1.0.0
      values: {target: in-cluster}
```

Once the platform accepts that revision, plan and publish the environment as
a block:

```sh
pacto block plan environment-offering/pr-482 --registry ghcr.io/acme
pacto block publish environment-offering/pr-482 --registry ghcr.io/acme
```

The plan is one provision Operation with the offering pinned, its values
checked against the offering's closed parameters and the impact and
destructive gates. A temporary, non-production environment on a target in
`platform.environments.unattendedTargets`, or on one that needs no ProviderConfig,
proceeds with no person; production, a rung, any other target, a contract's
environment that is not temporary and an owner past
`platform.environments.maxUnattendedPerOwner` wait for a person. The cap
counts every environment the service's accepted contract declares, under the
service's own owner. A contract declares at most 32 environments, and Pacto
provisions at most 32 from one accepted revision. An agent drafts the same request with `pacto_edit add_environments`
and `pacto_block_plan`. A rung of the installation ladder comes from the chart
value `delivery.environments.offerings` instead
([Delivery reference: environments](#rungs-built-from-offerings)).
An environment nothing declares is refused with `EnvironmentNotDeclared`.

### What every environment offering exposes

Pacto reads version 1 of the cluster interface and checks it when the
platform accepts the offering:

- The XRD carries the annotation `pacto.trianalab.io/produces: cluster`.
- Its status types `cluster.uid`, `cluster.oidcIssuer` and
  `cluster.memberKeyID` as strings. `uid` and `memberKeyID` are the cluster
  id and installation key the member Pacto inside the produced cluster
  publishes in its `pacto-operator-detected` ConfigMap; the composition
  reads them from there.
- Its status may also carry `cluster.issuerCA`, the PEM certificate authority
  the issuer serves its discovery document with. The operator lists it by cluster uid in
  `pacto-operator-idp-members` (key `issuerCAs`), so a stack's ingest
  verifies collector tokens from that environment. An issuer a public CA
  signs needs none.
- Its Composition composes the Secret `<environment>-kubeconfig` with the
  key `kubeconfig`. A v2 XRD lists no `connectionSecretKeys`, so it names
  the key in the annotation `pacto.trianalab.io/connection-secret-keys`.

An offering that misses a field is refused with `ClusterInterfaceMissing`.
Pacto names the Secret and never reads it.

### What the member baseline carries

Under a hub the operator writes the EnvironmentConfig `pacto-member-baseline`
with names and public values only: the hub URL, its registry, the names of
the hub's CA ConfigMap and the registry pull Secret, the publisher rule, the
signed delivery policy with its signers' public keys and, when the hub
verifies publishers against a private Sigstore root, `trustedRootRef.secret`.
The organization provisions what the baseline names: the CA ConfigMap and the
pull Secret in the produced cluster, and the trusted-root Secret
`member-trusted-root` (key `trusted_root.json`) in `pacto-environments`. It is
a Secret of its own because only the promoter or break-glass writes
`pacto-trusted-root` in a namespace Pacto manages. The composition
passes the trusted root and the policy to the member chart
(`delivery.publishers.trustedRoot`, `policy` and `policySigners`), so the
member accepts the same publishers as the hub and the OCIRepositories its
Pacto creates verify against the same root. The vcluster composition
composes nothing while the Secret it names cannot be read
(`TrustedRootUnread`).

### Keys, chart and kubeconfig of a produced cluster

A produced cluster provisions its own offerings, such as an `http-route` or a
`certificate`, only when its recorder and Evidence Server have keys. Set
`hub.memberRecorderKeySecret` and `hub.memberEvidenceTrustSecret` and provision
both Secrets in `pacto-environments`: the recorder's Ed25519 key (key
`key.pem`) and the trusted producer public keys (`*.pub`). The baseline names
them as `recorderKeyRef.secret` and `evidenceTrustRef.secret`. The vcluster
composition copies both into the namespace of the composite and has vcluster
sync the copies into the member by name. It composes nothing while either
cannot be read (`MemberSecretsUnread`). Every produced cluster signs with that
one recorder key.

The member chart is pulled from OCI by digest only: set
`platform.member.chartDigest` on the hub. Without it the vcluster composition
composes nothing (`MemberChartUnpinned`). Each composite lives in its own
namespace, `pacto-env-<environment>`, which the promoter creates and deletes
only on a [temporary retire](#what-retires-and-what-orphans), with the admin kubeconfig and its copy
`<environment>-kubeconfig`; Pacto reads no Secret there. Who may write in that
namespace is in
[Environment namespaces](access-and-security.md#environment-namespaces). An
object another writer created under a name the composition uses keeps the composite unready until it is removed
([troubleshooting](troubleshooting.md#a-composition-stays-unready-with-installeraccountrefused)).

### Fill parts from the hub's evidence { #hub-evidence-for-fills }

A use's fills read the used configuration's signed provisioning report,
such as the `endpoints.otlp` a collector's `endpoint` takes from an LGTM
stack ([Compose blocks](../../compose-blocks.md#uses-and-fills)). When the
stack runs on the hub and the collector in a member cluster or a vcluster,
that report lives on the hub. The cluster downloads the hub's signed reports
and verifies each envelope itself under its own trust; it never takes a
server's word that a report verified. A report whose signature does not
verify against the cluster's trust is ignored, and the fill holds for a
person.

On a member cluster, set these chart values on its own release:

- `delivery.evidenceURLs`: the base URL of each Evidence Server in another
  cluster, such as the hub's `https://<host>`, read beside the cluster's own.
- `delivery.evidenceTrust.existingSecret`: a Secret in `delivery.namespace`
  holding the producer public keys those reports verify under, in the format
  of `evidence.trust`: for the hub's provider adapter, a copy of the hub's
  `<release>-evidence-managed-trust` Secret. It is required with
  `delivery.evidenceURLs`.

For a cluster an environment offering produces, set these on the hub:

- `hub.evidenceURL`: the URL the produced cluster reads the hub's Evidence
  Server at, written to `pacto-member-baseline`.
- `hub.evidenceTrustSecret`: a Secret the organization provisions in
  `pacto-environments`, a copy of `<release>-evidence-managed-trust`. The
  vcluster composition copies it into each produced cluster's
  `pacto-delivery` namespace for its promoter's `delivery.evidenceTrust`.
  Public keys only.

With `hub.evidenceURL` empty, such fills in a produced cluster hold for a
person.

### The vcluster reference composition

The [starter catalog](../../contract-reference/index.md#starter-catalog) ships `vcluster`: a virtual cluster
inside the hub, so it needs no cloud account and no ProviderConfig. Its one
target, `in-cluster`, maps to none. The composition installs vcluster and the
member baseline inside it through Flux: the Pacto operator as a member, the
gateway and the certificates, so a service previewed there can expose an
`http-route` with a `certificate`. Accept it like any other offering from the
catalog.

### A managed cluster in a cloud account

This sketch provisions a managed Kubernetes cluster through your cloud's
Crossplane provider. The `target` parameter is the closed list of places the
cluster may be created: each value names one ProviderConfig, which the
platform admin creates with federated identity.

```yaml
apiVersion: apiextensions.crossplane.io/v2
kind: CompositeResourceDefinition
metadata:
  name: managedclusters.platform.acme.io
  annotations:
    pacto.trianalab.io/produces: cluster
    pacto.trianalab.io/connection-secret-keys: kubeconfig
spec:
  group: platform.acme.io
  names: {kind: ManagedCluster, plural: managedclusters}
  scope: Namespaced
  versions:
    - name: v1
      served: true
      referenceable: true
      schema:
        openAPIV3Schema:
          type: object
          properties:
            spec:
              type: object
              required: [target]
              properties:
                target: {type: string, enum: [dev-eu, prod-eu]}
            status:
              type: object
              properties:
                cluster:
                  type: object
                  properties:
                    uid: {type: string}
                    oidcIssuer: {type: string}
                    memberKeyID: {type: string}
```

The offering's configuration schema marks `target`, so Pacto checks each
ProviderConfig before a plan uses it:

```json
{
  "target": {
    "type": "string",
    "enum": ["dev-eu", "prod-eu"],
    "x-pacto-tier": "contract",
    "x-pacto-provider-config": {"apiVersion": "aws.upbound.io/v1beta1", "kind": "ProviderConfig"}
  }
}
```

The Composition sets `providerConfigRef.name` of every managed resource to
`spec.target`, composes the kubeconfig Secret from the cluster's connection
details, installs the Pacto operator chart in the new cluster as the
vcluster composition does (a Flux HelmRelease through that kubeconfig, with
the values of the EnvironmentConfig `pacto-member-baseline`) and reads the
member's `pacto-operator-detected` ConfigMap back with an observe-only
object into `status.cluster`.

### Credentials stay with the organization

Pacto never holds a cloud credential. The platform admin creates each
ProviderConfig with a federated credential source, such as `IRSA`,
`WebIdentity`, `PodIdentity` or `InjectedIdentity`, and lists its resource in
the chart value `platform.environments.providerConfigResources` so Pacto may read
its name and `spec.credentials.source`. A ProviderConfig that is missing
makes its target unavailable (`ProviderConfigMissing`). Under profile `platform` a
ProviderConfig with `source: Secret` is refused (`StaticCredentialsRefused`)
unless `platform.environments.allowStaticCredentials` lists it.

The provider's identity needs only the permissions the managed cluster
takes. A minimal AWS policy for the sketch above:

```json
{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Action": ["eks:CreateCluster", "eks:DescribeCluster", "eks:DeleteCluster", "eks:TagResource",
               "eks:CreateNodegroup", "eks:DescribeNodegroup", "eks:DeleteNodegroup", "iam:PassRole"],
    "Resource": "*"
  }]
}
```

To federate it, trust the hub cluster's OIDC issuer for the provider's
ServiceAccount: create an IAM OIDC identity provider for the issuer URL, a
role with that policy whose trust policy names the provider's ServiceAccount
as `sub`, and a ProviderConfig with `credentials.source: IRSA` that the
provider's DeploymentRuntimeConfig annotates with the role ARN.

Pacto writes only Kubernetes claims, the EnvironmentConfig
`pacto-member-baseline` and join records. It never holds cloud credentials.

### What retires and what orphans

An expiry runs with no person only when every declaration that shares the
environment is temporary and expired, it was created temporary and it is not
production. Every other delete is a retire and waits for a person
(`EnvironmentDeleteNeedsPerson`).

| Delete | What the composition created |
|---|---|
| Expiry | Orphaned (`deletionPolicy: Orphan`): no data is removed |
| Retire, offering declares no state | Deleted (propagation Background) |
| Retire, created `lifetime: temporary` | Deleted with its namespace, stateful offerings included |
| Retire, stateful and `persistent` or no lifetime | Orphaned: its data stays |

The plan of a temporary retire names the data, the namespace and its volume
claims. While the composite deletes, the promoter deletes the namespace,
retained claims included, and admission holds it to namespaces it created.
One still terminating past ten minutes raises `NamespaceNotRetired`. An
expiry keeps it. The produced cluster leaves the hub as a member.

Every code above is in the [refusal reference](../../refusal-reference.md#provision).
For the provision Operation itself, see
[the first-party adapter](../../offer-to-teams.md#read-the-plan).

## Platform mode: Stages and Flux objects { #delivery-platform }

This section covers what the promoter creates under `profile: platform`, on top of the
placement and Stages in
[Delivery reference: environments](#delivery-environments).

Under `profile: platform` with Flux (`platform.flux.install`), a service no applier runs
yet gets, in each placed environment, an `OCIRepository` and a Kustomization
or HelmRelease named `<service>-<environment>`. They are created suspended,
and the pointer has no `spec.ref`, so nothing applies before a person.
The Kustomization or HelmRelease labels every object it applies, the
service's Pacto included, with `delivery.pacto.trianalab.io/environment` through
`spec.commonMetadata`, so the operator matches provisioning reports to that
environment.

The first promote waits for a person, and its question starts with the
placement, such as "deploy payments to namespace staging?". Approving it
confirms the placement under that person's name, creates the
`<service>-deployer` ServiceAccount with a RoleBinding to the chart's
`pacto-operator-delivery-deployer` ClusterRole, which holds only namespaced
workload kinds, and unsuspends the objects. Flux then applies every version as
that account. An agent's approval confirms nothing, and a declared placement
needs no confirmation.

### Trusted root on created pointers

With `delivery.publishers.trustedRoot` set, every `OCIRepository` Pacto
creates verifies signatures against it through
`spec.verify.trustedRootSecretRef`. The promoter copies the root into a Secret
`pacto-trusted-root` (key `trusted_root.json`) in each namespace it creates a
pointer in. No ClusterRole names Secrets, so list those namespaces in
`delivery.publishers.trustedRootNamespaces`: each gets a Role and RoleBinding
for that one Secret. In a namespace not listed, the promoter creates no
pointer and its reason names the namespace to add. Only the promoter or
break-glass writes that Secret. On every pass
the promoter puts back a root that differs from the configured one, and a
`pacto-trusted-root` it did not create stops it from creating a pointer in
that namespace. The Secret stays until the last pointer Pacto created in the
namespace is retired.

To rotate the root, run `helm upgrade` with the new
`--set-file delivery.publishers.trustedRoot=<file>`. On its next pass the
promoter updates `pacto-trusted-root` in each namespace, and Flux verifies the
next version against the new root. Check it with
`kubectl get secret pacto-trusted-root -n <namespace>`. Setting the root on an
existing install adds `trustedRootSecretRef` to the pointers Pacto created,
and removing it clears the reference. Keep a namespace in
`trustedRootNamespaces` until its last pointer is retired, so the promoter can
delete the copy.

The `verify.secretRef` Secret of a pointer you label yourself stays the
namespace's responsibility. Rotate a public key in place in that Secret: a
change to `spec.verify` itself needs break-glass (see
[What only break-glass may change](#what-only-break-glass-may-change)).

### Namespaces

With `delivery.environments.createNamespaces=true` in platform mode, the promoter
creates a missing namespace at once for a declared or observed placement. Any
other waits until a person runs
`pacto delivery ladder confirm --create-namespaces`, which signs the list of
candidates that person may read. Pacto labels the namespaces it creates and
deletes one only on `helm uninstall` with
`delivery.uninstall.deleteNamespaces=true`, and only when its private state
records it ([Leave Pacto delivery](delivery-operations.md#leave-pacto-delivery)). `scope: namespace`
refuses the value.

### Environment targets and limits

An environment runs on one or more targets: a cluster member, a namespace on
one, or an environment offering such as a vcluster, pinned by digest. Each
target is one placement, planned with `pacto block plan placement/<name>`:

```yaml
environment: staging
target: {cluster: team-a, namespace: team-a-staging}
```

An environment's `limits` in the platform map say what its namespace carries:
`resourceQuota.hard`, `limitRange`, `defaultDeny`, `nodeSelector` and
`namespaceLabels`. `ingressClassName` names the IngressClass its services
use, and the plan refuses one the target cluster does not serve with
`NotFound`. The plan renders those objects, judged against the target
cluster's OpenAPI when a kubeconfig context named like the cluster reaches it.
Otherwise the plan notes them as `LIMITS_UNCHECKED`. Under `profile: platform`
the promoter creates them with each namespace it creates. Under `govern` the
plan's objects are the code you apply. Through the same context the plan also
reports each object as `missing`, `differs` or `same` on the cluster, which is
all it does under `observe`. When the cluster cannot be read, the drift is
unknown. A system namespace is refused with `NamespaceNotOwned`. On an
environment offering target, `limits.offering` holds the offering's own
values, checked against its schema.

#### Publish a placement

`pacto block publish placement/<name>` signs the placement as you and pushes
it to `<registry>/pacto-placements`. Only a person publishes one. The
promoter of the cluster named in `target.cluster` reads it and places every
service of that environment in `target.namespace`, as a declared placement.
When a placement cannot be read or does not verify, the placement of that
environment reads unknown until it does. A placement policy pushed by hand at
the tag `placement` is named by the plan (`PLACEMENT_HAND_WRITTEN`); set
`adopts` to its digest to adopt it into the block.

#### Publish a Stage { #publish-a-stage }

A Stage is a block too. `pacto block plan stage/<name>` takes the Stage's
namespace and spec, or one gate set over the newest one, such as
`--set spec.gates.vulnerabilities.minSeverity=critical`.
`pacto block publish stage/<name>` signs it as you and pushes it to
`<registry>/pacto-stages`; only a person publishes one. The promoter creates
the Stage, labelled with the block and its version, on the `startLevel` the
block declares, and applies each newer declaration over it. The start level is
fixed once the Stage exists: a newer one is reported, and an autonomy operation
moves the level. A Stage written by hand stays as it is: the plan says
so (`STAGE_HAND_WRITTEN`), and the promoter adopts it only when the document's
`adopts` names its uid. A person's `--action delete` deletes the Stage the
block created, and is refused with `BlockInUse` while an operation on that
Stage is open.

Admission holds every Stage to its block: only the promoter writes one
(`stage-writes` in [the admission policies](access-and-security.md#admission-policies)).
The promoter owns every field of a Stage block's Stage, so a direct write is
put back on its next pass. On a Stage it creates from a placement it puts back
the fields the placement derives and keeps the approval the autonomy ramp lifts. A block no longer
published at all retires its Stage, and `helm uninstall` deletes the Stages
blocks created.

#### Who writes Pacto resources and composites

The `pacto-writes` policy holds a Pacto resource to what applies a published
service version: the GitOps controllers, Flux's helm-controller, the
`<service>-deployer` identity of a Pacto-created applier and the operator,
apart from break-glass and `system:masters`. An inline contract
(`spec.contractRef.inline`) is refused unless
`delivery.admissionPolicies.allowInlineContracts` is `true`, for development.
Where the Crossplane provider adapter runs, `composite-writes` refuses a
composite of the Pacto catalog group from anyone but the adapter, Crossplane
core, the promoter and break-glass, and `block-composite-writes` holds a
composite of any other group to the same writers once the adapter labels it
`pacto.trianalab.io/block`; both refuse with `WrittenOutsideBlock`. A GitOps
tool delivers blocks, never the objects a block owns.

#### Appliers

The Flux objects the promoter creates are an output of the service block:
it derives them from the deploy artifact of the accepted version, signed in
OCI, and admission lets only the promoter or break-glass change them. A
Stage block names its applier in `spec.applyRef`. When the block and its
`applyRef` are both named `<service>-<environment>`, the promoter creates
those Flux objects suspended, the first promote unsuspends them and the
block's retirement deletes them. An applier a GitOps tool
already runs, such as an Argo CD Application or a Flux Kustomization, keeps
applying from Git. The managed Stage beside it starts at observe and moves
nothing until a person raises its level with an operation. To switch that
applier to OCI, plan its adoption
([From GitOps to OCIOps](#from-gitops-to-ociops)).

The platform map's `maxLifetime` (such as `14d`) caps temporary
environments. The promoter retires one once that time has passed since its
first Stage was created, even when the contract's `expires` is later.

## Delete the data a retire kept { #delete-kept-data }

When a revision drops a configuration whose offering is stateful, the
`provision` Operation deletes its resource with `deletionPolicy: Orphan`:
the data stays on purpose. The retire says what it keeps:

- the Operation's plan lists, per configuration, the objects the resource
  composed under `kept` (the volume, its workload, its Secrets and claims),
  read from the adapter's newest signed report;
- a [`DATA_KEPT`](../../refusal-reference.md#notes-pacto-reports) note names
  the configuration and the next step, and the `pacto.destructive` verdict,
  which the operation's signed record keeps, lists the same objects;
- the Crossplane adapter's signed `Deleting` report lists, under `composed`,
  what the delete kept.

`pacto delivery plan` and `pacto delivery get <operation>` print each delete
as `keeps <objects>`, and the dashboard shows the same line on the change.

### Delete it

The delivery operation `delivery.pacto.trianalab.io/delete-data` deletes what
a retire kept, exactly as the adapter's signed report of that retire lists
it:

```bash
pacto delivery plan -n team-a --stage invoices-staging --type delete-data \
  --configuration database
```

Agents call `pacto_delivery_operation_plan` and
`pacto_delivery_operation_propose` with `delete_data_configuration`. The plan
lists every object it deletes, and a person always approves it
(`DestructiveNeedsPerson`): an agent may propose it but never approve it, and
no autonomy level lifts it. A configuration that is not retired, or whose
retire kept nothing, is refused with
[`NotFound`](../../refusal-reference.md#delivery). The plan reads the
adapter's reports from the Evidence Server: run the CLI with
`--evidence-url` or `PACTO_EVIDENCE_SOURCE_URL`.

Once approved, the adapter deletes each listed object in the Stage's
namespace while it still carries the service's and environment's labels and
no controller owns it, then reports `Deleting` with nothing kept. It names
any object it leaves. A delete-data cannot be undone.

### Grant the adapter the kinds

The adapter needs `get` and `delete` on the kinds your offerings compose, in
the namespaces your Stages run in. List those namespaces in the chart value
`crossplane.adapter.dataNamespaces`: the chart binds the grant there with a
RoleBinding, never cluster-wide, and refuses an environment's own namespace
(`pacto-env-*`), which holds its cluster's admin kubeconfig. Grant the kinds
with a ClusterRole that carries the label
`pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"`:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: crossplane-adapter-data-starter
  labels: {pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"}
rules:
  - apiGroups: [""]
    resources: [secrets, persistentvolumeclaims]
    verbs: [get, delete]
  - apiGroups: [postgresql.cnpg.io]
    resources: [clusters]
    verbs: [get, delete]
```

## Approvals { #delivery-identity }

People decide in the dashboard and agents reach Pacto over the network, each
under their own Kubernetes identity
([agents](#delivery-agents)). The dashboard and the MCP server pass the
caller's own token on, so the apiserver decides what the caller may do and its
audit log names the person. There is no impersonation.

### The cluster trusts your identity provider

A person decides with the sign-in they have. If you also ask for
[a recent sign-in to decide](#a-recent-sign-in-to-decide), approving needs the
login time, read by the apiserver itself. Structured authentication maps the OIDC `auth_time` claim to
`userInfo.extra["delivery.pacto.trianalab.io/auth-time"]`, only for tokens issued to the two
clients that make a person log in again: the dashboard and `pacto delivery
approve`'s own client, `pacto-approve`. A client-credentials or exchanged
token never has it, and neither does a kubeconfig login (`pacto-cli`): any
process in your shell, an agent included, can reuse that one.

```yaml
apiVersion: apiserver.config.k8s.io/v1
kind: AuthenticationConfiguration
jwt:
- issuer: {url: https://idp.example.com, audiences: [pacto-dashboard, pacto-cli], audienceMatchPolicy: MatchAny}
  claimMappings:
    username: {expression: "'https://idp.example.com#' + claims.sub"}
    groups: {claim: groups, prefix: ""}
    extra:
    - key: delivery.pacto.trianalab.io/auth-time
      valueExpression: >-
        has(claims.auth_time) && has(claims.azp) && claims.azp in ['pacto-dashboard', 'pacto-approve']
        ? string(int(claims.auth_time)) : ''
```

The identity provider must put `azp` on these tokens. Dex sets it only on a
token with two audiences, so give the dashboard and `pacto delivery approve`
the extra scope `audience:server:client_id:pacto-cli` and make `pacto-cli`
trust `pacto-dashboard` and `pacto-approve`. Register `pacto-approve` as a
public client (PKCE, no secret) whose redirect is the loopback address
`http://127.0.0.1:<port>/callback`, and use it for nothing else. Without that
trust, people decide from the terminal with their own kubeconfig.

### Where approving works

Only a recent sign-in needs the login time. The apiserver must load this file (flag `--authentication-config`), and its
`claimMappings` must be able to set `extra`. That is in your hands wherever you
set the apiserver's flags, as with kind, kubeadm or k3s; Pacto's own tests run
it on kind. Managed clusters mostly decide it for you:

| Cluster | Can it map `delivery.pacto.trianalab.io/auth-time`? |
|---|---|
| kind, kubeadm, k3s and others where you set apiserver flags | Yes, tested on kind |
| AKS | Not verified: structured authentication is in preview |
| EKS, GKE | Not verified |

To check a cluster, sign in again and run `kubectl auth whoami -o yaml`. If
`extra` holds no `delivery.pacto.trianalab.io/auth-time`, nobody can approve
there with a recent sign-in required. Delivery
still promotes every change that needs no decision. People can still freeze,
unfreeze, roll back and cancel. The dashboard and the CLI still read
everything. [What you need to be allowed](delivery-operations.md#what-you-need-to-be-allowed)
lists the three ways a held change still ends.

### Who counts as a person, an agent or a team

Delivery tells people from agents by how they sign in. A ServiceAccount, any
other `system:` user and an unauthenticated request are agents. Every other
signed-in identity, such as an OIDC or client certificate user, is a person.
These values, all optional, mark automation and narrow who may answer:

```yaml
delivery:
  identities:
    agentGroups: [pacto:agents]          # agents propose, never approve or unfreeze
    breakGlassGroups: [pacto:break-glass]
    teamGroupPrefix: null                # set it, even to "", to let only owner teams answer
    requireOwnerTeam: false              # true: a question naming no team is answered by nobody
```

The chart renders the admission policies from these values and publishes them
in the ConfigMap `pacto-delivery-identities` in `delivery.namespace`, which
every signed-in user may read. The promoter runs with that ConfigMap and restarts when it
changes. `pacto delivery`, `pacto mcp --delivery` and the dashboard read it
too, from `--delivery-namespace` (default `pacto-delivery`; the chart points
its own dashboard at `delivery.namespace`), so what they offer matches what admission and the promoter decide.

#### When a client cannot read the policy

The client still classifies you with the defaults above for display, but its
status, offers, undo offers and "why not yet" fixes then offer nothing and
name the error. When the ConfigMap is not found, the error suggests passing
`--delivery-namespace` with the namespace the chart's `delivery.namespace`
names. Admission and the promoter still decide.

#### Owner teams and agent groups

A held question goes to the teams that own the affected services. Unless
`teamGroupPrefix` is set, that only routes it, and whoever
[may decide](#who-may-decide) answers. Once set, only owner team members
answer: team `T` is the group `T` with `""`, or the prefix followed by `T`. A
`system:` group is never a team. With `requireOwnerTeam: true`, a question
whose services declare no owner is answered by nobody but break-glass, as its
plan says.

Automation that signs in through OIDC counts as a person until you put it in
`agentGroups`. So does a bot that completes a `pacto-approve` login with
stored credentials: the public client gives it a login time. `humanGroups` is
deprecated: when set, anyone outside its groups is an agent.

### Who may decide

A person may decide a held change when they may update the Stage's
workload. When it counts an Approval, the promoter asks the apiserver a
SubjectAccessReview with the Approval's user and groups, such as
`update deployments/checkout in payments`. The same review decides a person's
unfreeze and acknowledge. With delivery on, the chart aggregates delivery
reads into the built-in `view`, `edit` and `admin` roles, and creating
Approvals and Operations into `edit` and `admin`, so `edit` or `admin` in the
namespace is enough. A custom role without `edit` also needs the
`pacto-operator-delivery-approver` ClusterRole.

Agents never decide. Without update rights the refusal is
`CannotUpdateWorkload`. A review that fails, or a workload kind with no known
resource, is `ApproverUnverified`, never allowed.

Records keep how each actor was classified and, for each approval, the access
phrase, which review answered it and when. Older records show "not recorded".

### Upgrading { #delivery-identity-upgrading }

To keep the earlier team rules, set both values before you upgrade:

```yaml
delivery:
  identities:
    teamGroupPrefix: ""
    requireOwnerTeam: true
```

- An upgrade that takes the new chart's defaults turns team narrowing off
  unless you set `teamGroupPrefix` yourself, and the ownerless protection
  unless you set `requireOwnerTeam`: a values file through Argo CD or a Flux
  HelmRelease, `helm upgrade -f` and `--reset-then-reuse-values`. The
  promoter then emits a `TeamNarrowingOff` Event on each Operation it holds.
- An upgrade that reuses the earlier release's values whole keeps the earlier
  defaults, and so keeps narrowing.
- Approvers need `update` on the Stage's workload, with or without narrowing.
- `allowEmptyHumanGroups` is ignored. Other `system:` users are agents.
- Records gain `actor.classifiedBy` and, on each approval, `classifiedBy`,
  `access`, `accessSource` and `accessAt`. Signed records are read strictly,
  so upgrade a promoter that follows another cluster's records
  (`upstreamTrust`) no later than the recording cluster.

### The dashboard's delivery settings

The delivery views need [dashboard sign-in](access-and-security.md#sign-in). For
approvals, add the extra scope `audience:server:client_id:pacto-cli` (see
above). The delivery settings sit under `dashboard.delivery`:

```yaml
dashboard:
  auth:
    oidc:
      extraScopes: [audience:server:client_id:pacto-cli]
  delivery:
    namespace: ""      # where the identity policy is; empty means delivery.namespace when delivery.enabled
    trust: {configMap: delivery-trust, key: trust.yaml}   # verifies History
    miraURL: http://mira.observability:4318
```

`trust` is the trust config the CLI reads
([trust and key rotation](#trust-and-key-rotation)).
The dashboard's ServiceAccount gains nothing in delivery and cannot
impersonate. A dashboard on loopback without sign-in shows the
`pacto delivery approve` command instead of deciding: any process on your
machine could decide as you.

### Follow delivery in the dashboard

The **Delivery** tab ([what it shows](../../how-pacto-works.md#where-you-follow-it))
appears only where the cluster serves the delivery API and the dashboard holds
your own credentials. Every action shows the plan first, and the fresh plan if anything
moved since. When you may not list delivery objects across the cluster, the
views say they may be incomplete.

### Approve from the dashboard

A held change asks one question of the teams that own the affected services.
Whoever [may decide](#who-may-decide) answers it, and only owner team members
when team narrowing is on. A person decides with the sign-in they
have. The dashboard and `pacto delivery approve` check a decision with the
promoter's own rule, asking with your own credentials, before they record it, and refuse one it would not count,
saying why. Agents are refused, ServiceAccount tokens included; a person's token decides where [its login time](#a-recent-sign-in-to-decide) allows.

#### A recent sign-in to decide

Set `delivery.promoter.authFreshness` to a duration such as `15m` to make
deciding need a recent sign-in. The promoter then ignores an approval given
more than that long after its author's login, and every Stage publishes the
setting in `status.authFreshness` for the dashboard and `pacto delivery
approve` to follow. Once a login is older than two thirds of it, the dashboard
says so next to the decision buttons, and a decision opens a dialog that sends
the person to sign in again (`prompt=login`), keeping their choice and note
for one more click. A token with no login time cannot approve.

### Approve from the terminal

```bash
pacto delivery approve -n prod <operation> --decision approve
```

It decides as your kubeconfig signs you in. Where the Stage asks for
[a recent sign-in](#a-recent-sign-in-to-decide) or cannot be read, it never
sends your kubeconfig's credentials:

```bash
export PACTO_DELIVERY_OIDC_ISSUER_URL=https://idp.example.com
pacto delivery approve -n prod <operation> --decision approve \
  --oidc-extra-scopes audience:server:client_id:pacto-cli --oidc-redirect-port 8001
```

It prints an address with `prompt=login` and `max_age=0`, waits up to ten minutes on the loopback
port for you to log in again in your browser, refuses a token whose
`auth_time` is older than the command, and sends the Approval with that token
alone. The token is not stored. `--oidc-client-id` defaults to
`pacto-approve`; a confidential client's secret comes from
`PACTO_DELIVERY_OIDC_CLIENT_SECRET`. Without `--oidc-redirect-port` it picks a
free port, which suits a provider that allows any loopback port (RFC 8252).

- Where the installation accepts signed approvals, it
  [signs your decision keyless](#sign-a-decision-from-the-terminal)
  into the registry instead.

### Limits

- An agent holding a person's credentials, session or refresh token is that
  person to the cluster, and by default it can approve as them. A recent
  sign-in raises the bar; it does not close the gap. `pacto delivery approve` asks for the login with `prompt=login`, but
  the cluster cannot see what a login asked for: a process that drives your
  browser could run the `pacto-approve` login itself and ride your identity
  provider's session, and it gets a login time only as old as your last real
  login there. An identity provider that ignores `prompt=login` widens this.
- Run agents under their own identity. An agent that runs `pacto` with a
  person's kubeconfig is that person: it can approve as them, and it needs no
  `--on-behalf-of`. Set `delivery.promoter.authFreshness` so that an approval
  needs a recent sign-in, which a kubeconfig login never carries.
- A stolen dashboard session can take that person's actions until it ends. With
  a recent sign-in required, it approves only in the first two thirds of
  `delivery.promoter.authFreshness` after they signed in again.
- The SubjectAccessReview names the Approval's user and groups, not its
  `extra`. An authorizer that narrows by `extra`, such as token scopes,
  answers for the user without them.
- Sessions live in the dashboard's memory: it runs as one replica and a restart
  signs everyone out ([sessions](access-and-security.md#sessions)).
- A change's timeline shows only the Operation's own times, not Kubernetes
  events. Published versions are those your Stages know, and refused publishes
  are listed as the registry holds them, without checking their signatures.

## Agents { #delivery-agents }

An agent is a service account, any other `system:` user or an identity in an
agent group
([who counts as a person, an agent or a team](#who-counts-as-a-person-an-agent-or-a-team)).
Agents plan, propose and cancel changes under their own identity. People
approve them in the dashboard or from the terminal
([approvals](#delivery-identity)).

### An agent names the person it acts for

When an agent proposes a change, it names the person who asked for it in
`onBehalfOf`: `--on-behalf-of` for `pacto delivery propose`, `on_behalf_of` for
`pacto_delivery_operation_propose` and the "Who asked you for this" field in the
dashboard. The name is the person's Kubernetes username, any OIDC prefix included, as
`kubectl auth whoami` prints it for them: a Git login never matches their
approval. The cluster's admission policy and the promoter both refuse an
agent's Operation that names nobody, the agent itself, a service account, a
system user or the promoter. The client refuses it first, before anything reaches the
cluster:

```text
refused: an agent (system:serviceaccount:ci:deploy-bot) proposed this change; an agent must name the person it acts for (onBehalfOf); that person may not approve this change
  fix: pass the person who asked for it with --on-behalf-of (MCP on_behalf_of)
```

Planning needs no person, so an agent can always preview a change, an undo or
its progress. Changes the promoter raises itself, such as an automatic
rollback, a freeze or a step-down, need none either.

The person an agent names may not approve that change, and neither may the
agent. The name is asserted, never verified: Pacto records it in the Operation
and its signed record (`for:       dana@example.com (asserted)` in
`pacto delivery history --view blame` and `for dana@example.com (asserted)` in
`pacto delivery record get`), so a reviewer reads who the agent says it acts for.
A person who controls an agent's credentials can still name someone else and
then approve the change as themselves. Where that matters, run every agent
under its own identity and ask for two distinct approvers.

An approval of an agent's change that names nobody, such as one proposed
before this rule existed, is refused: propose it again with `onBehalfOf`.

#### Where agents cannot approve

- The MCP server has no approve tool for anyone.
- `pacto delivery approve` and the dashboard refuse a caller in the agent class.
- The promoter ignores an approval whose author is an agent.
- An agent that holds a person's kubeconfig, session or refresh token is that
  person to the cluster, and none of the above applies
  ([limits](#limits)).

### Delegate an operational task

To hand an agent a task, such as "promote checkout 2.3.0 to production", run
the agent under its own identity and have it name you. It plans, then proposes
as itself with you in `onBehalfOf`, and ties the change to your ticket:

```bash
pacto delivery propose -n prod --stage checkout --type promote --to 2.3.0 \
  --on-behalf-of alice@example.com --correlation-id CHG-2041 \
  --reason "release 2.3.0" --intent-digest <digest from the plan>
```

The Operation and its record are the whole trail of the task. When the plan
needs a person, the change is held in **Needs you** for the team the approval
floor names: the team that owns the service, or for a
breaking change the consumer that would break. `pacto delivery inbox` and
`pacto_delivery_inbox` list it there. A person in that team other than you
decides it, because neither you nor the agent may approve it. The record names
the agent as the actor and you as the person it said it acts for.

### Agents over the network

```bash
PACTO_MCP_EXCHANGE_CLIENT_SECRET=... pacto mcp --delivery -t http --host 0.0.0.0 \
  --auth-issuer https://idp.example.com --resource https://pacto-mcp.example.com/mcp \
  --exchange-client-id pacto-mcp
```

Every request must carry a bearer token for the resource; the server publishes
where to get one at `/.well-known/oauth-protected-resource`. It exchanges each
caller's token at the identity provider (RFC 8693) for one the apiserver
accepts and asks the apiserver who the caller is on every request. Everyone
gets the read tools, an agent also propose and cancel, nobody an approve tool. Put agent clients in `pacto:agents` (or
your agent group): signed in through OIDC, they otherwise count as people. Without token exchange the server refuses `--delivery` over
HTTP. With `--fleet` it needs token exchange too, names each caller the same
way and answers [as the dashboard does](access-and-security.md#the-dashboard-asks-your-rbac). The exchanged
token is the agent's own, so `on_behalf_of` still comes from the tool's
arguments. One server serves both:

```bash
PACTO_MCP_EXCHANGE_CLIENT_SECRET=... pacto mcp --fleet --k8s --delivery -t http \
  --host 0.0.0.0 --auth-issuer https://idp.example.com \
  --resource https://pacto-mcp.example.com/mcp --exchange-client-id pacto-mcp
```

Both servers log every refused token, sign-in and signed-in request as a
warning with the issuer, audience or client, the reason and where it came from
(`X-Request-Id` too, when a proxy sets it), never the token. With `--verbose`
the MCP server also logs each caller's class and whether it got the write
tools, and a [line per tool call](../../mcp-reference.md#tool-call-log).

## Signed records and history { #delivery-records }

The recorder writes a signed record of every operation that ends, refusals
included, into your registry next to the versions it touched. Off by
default. Only the recorder can sign and push records. With it on, history, blame and undo read the records in place of
the Operations left in the cluster.

### What a record is

An [in-toto](https://in-toto.io) statement of predicate type
`delivery.pacto.trianalab.io/operation/v1`: what was asked, by whom and for whom, the Stage
policy, every check result with its proof, every approval and the outcome. It
holds references, never secrets. It is a sigstore bundle attached as an OCI
referrer to the version moved to, the one moved from, the new contract and the
Stage's stream anchor, or a [write-once tag](#write-once-tags). `guarded: true` says the admission policies checked who
asked and who approved. The promoter admits an operation only while its
admission policies guard the cluster, so every record it writes carries it. A
record from an earlier promoter that ran without them lacks it, and its names
are only what their writers claimed.

An eval verdict carries two signatures:

- the eval runner's, on its own answer, kept in `citation.runnerBundle`
  ([eval providers](#delivery-evals)), with the runner named
  in `citation.runner`
- the recorder's, on the whole record around it

### Streams, stand-ins and gaps

Each Stage has one stream: records are numbered (`seq`) and each names the one
before (`parent`). An **unrecordable** record stands in for an operation that
failed a check before signing (a value that looks like a secret, an approval no
longer bound); `status.record.refused` says why. It keeps none of what the
operation did, so `record verify` reports it as a problem, and a Stage in
another cluster that follows the stream offers nothing from then on: the
stand-in could be the failure that marks a version failed. The follower's
`Ready` message names the stand-in's record id. A person checks what the
operation did upstream, then acknowledges that one stand-in on the follower:

```bash
pacto delivery propose -n prod --stage payments --type acknowledge \
  --record sha256:... --reason "checked upstream: the rollback failed nothing"
```

The acknowledge takes effect at once and is recorded like any other
operation, with who asked, the record id and the reason. The follower then
skips that stand-in and offers versions again; any other stand-in still stops
it. Only break-glass or a person who may update the follower's workload (and,
with team narrowing, of the service's team) may acknowledge, with a reason. When nothing runs on the follower
yet, or what runs names no team or cannot be read, only break-glass may
acknowledge, whatever `requireOwnerTeam` says. Break-glass can still move the
follower with an override instead. A **gap** record marks a
number no operation holds. A record can be late, never skipped: an
Operation keeps its `delivery.pacto.trianalab.io/record` finalizer until the
registry lists its record.

### Approval and intent records

- Each stream also holds an intent record for every admitted Operation and an
  approval record for every decision, outside the operation chain. See
  [signed approvals](#delivery-signed-approvals).

### Identity pins

- When a person confirms a new publisher
  ([confirm a new signer](access-and-security.md#confirm-a-new-signer)), the
  recorder signs a `delivery.pacto.trianalab.io/identity-pin/v1` statement
  before the trust operation's own record: the service, the signer's issuer,
  exact subject and repository, who confirmed it, the approval record of
  that decision, the operation, the namespace of the Stage it was confirmed
  on and the time.
- It lives on the service's own stream `pins/<domain or ->/<name>` in the
  streams repository (the domain path-escaped, so `ghcr.io/acme` reads
  `ghcr.io%2Facme`), as a referrer or a [write-once tag](#write-once-tags)
  like every record, so anyone who reads the registry reads it.
- A pin counts only for the Stages of the namespace it names, and only when
  the approval record it cites answers an operation in that namespace, so a
  confirmation in one namespace never decides for a Stage of the same service
  in another.
- The promoter and clients use the newest pin of a namespace by signed time,
  so confirming a changed signer stops trusting the one it replaced. They use
  only a pin that verifies under the recorder's pin key and cites an approval
  record that verifies and names the same identity. Any other pin is listed
  as unreadable with why.
- To let another cluster's recorder sign pins for these services, give its
  key in `delivery.recorder.trust` an explicit `pins/` stream pattern, such
  as `pins/*/*` for every service. A pin stream has three segments, so
  `pins/*` matches none. A key with no `streams` signs no pin.

### Install { #delivery-records-install }

The recorder detects how your registry stores records, so any registry works:

```yaml
delivery:
  recorder:
    enabled: true
    streamsRepository: registry.example/pacto/streams  # default: <registry>/pacto-streams
    registryCredentials:
      secretName: recorder-push       # a kubernetes.io/dockerconfigjson Secret
    signing:
      ed25519:
        secretName: recorder-key      # holds key.pem, a PKCS#8 Ed25519 key
      allowOperatorReadableKey: true  # the operator can read this Secret too
```

The push Secret needs write
access to the streams, deploy and contract repositories. Create a test key with
`openssl genpkey -algorithm ed25519 -out key.pem`. The operator reads every
Secret, so the chart refuses such a key without `allowOperatorReadableKey`
and a recorder sharing the promoter's ServiceAccount.

In production, sign with a KMS key (`delivery.recorder.signing.kms: awskms:///alias/pacto`;
ECDSA P-256, Ed25519 or RSA PKCS#1 v1.5 with SHA-256; AWS, GCP, Azure and
Vault) or keyless (`delivery.recorder.signing.keyless`: certificate `identity` and `issuer`, a
Fulcio, a required timestamp authority and a `trustedRoot`). Workload identity
goes in `delivery.recorder.serviceAccount.annotations`. The recorder checks a
probe record at startup, so a wrong key stops it first.

#### Registries and their mode

| Registry | Referrers mode | Listing | Source of the row |
|---|---|---|---|
| [zot](https://zotregistry.dev) | `native` | `_catalog` | Conformance test |
| CNCF `distribution` (`registry:2`, `registry:3`) | `write-once-tags` | `_catalog` | Conformance test |
| GHCR | `write-once-tags` | tags anonymously, `_catalog` with credentials | Probe of `ghcr.io` |
| Harbor, ECR, ACR, Docker Hub | `native` where the registry serves the Referrers API | detected at run time | Registry documentation |
| GAR and any other registry | detected at run time | detected at run time | None |

- Read the mode of a running Stage with
  `kubectl get stage <name> -o jsonpath='{.status.stream.registryMode}'`.
- Before you install, `pacto fleet providers --oci <ref>` prints one
  `Registry <host>` row per registry it reads.

#### Write-once tags

Without the Referrers API, each record is a tag in the streams repository:

- The tag is `stream-<hash of the stream>-<seq>-<first 12 hex of the record
  digest>`. The recorder writes it once, never moves it, and the tag names
  the record by content. Approval and intent records carry `approval` or
  `intent` in place of the seq.
- A person's signed approval is a tag of the same form in the approvals
  repository, under the Stage's anchor tag.
- The recorder never tags an apply or contract repository. A record keeps
  its referrer on a version or contract only where that registry serves the
  Referrers API. When the recorder cannot probe that registry, the write
  fails with `RegistryUnavailable` and is retried.
- Records are signed and verified the same way in both modes, and every
  reader reads both forms, so a stream keeps its history when its registry
  gains the Referrers API.
- Registries offer no conditional tag create. Tag names are
  content-addressed, so two writers never race for one tag, and a taken tag
  that names another record is refused.
- Anyone with push access can add, move or delete a tag, as they can attach
  a referrer. Every loss fails safe. A tag no trusted key signed is ignored and a deleted record
  breaks the chain from `status.stream.head`, which readers report. A person's
  signed approval record that was deleted does not count, so the person
  approves again. A record the recorder signed for an Approval made in the
  cluster counts once written; if it is deleted later, the operation record
  names a record id nobody can read. A reader
  resolves each tag once, so a moved tag is reported as unreadable the next
  time a new reader (a CLI call or a restarted process) resolves it.
- Tag-immutability rules (Harbor, ECR, ACR and GAR) can enforce write-once
  on the streams repository.
- `pacto delivery plan` reads only this Stage's records for what a version
  did elsewhere, so that answer stays partial.
- A Stage recorded `native` never moves to tags on its own. If its registry
  stops serving the Referrers API, `RecordStoreReady` turns `False` with
  reason `RegistryUnavailable` and the message `the registry served the
  Referrers API for this stream and no longer does`. The records admission
  policy refuses changing a recorded `native` mode for every requester, the
  recorder included.

### Check it works

Each Stage gets a `RecordStoreReady` condition:

| Reason | Meaning |
|---|---|
| `ReferrersSupported` | Records are being written as native referrers |
| `WriteOnceTags` | Records are being written as write-once tags: the registry serves no Referrers API |
| `RegistryUnavailable` | The registry did not answer; it tries again |
| `SignerUnavailable` | The signer (KMS key, keyless token, Fulcio or timestamp authority) failed; it tries again |
| `StreamConflict` | Two trusted records with one number, a broken chain or a missing head (the one the Stage names). The recorder stops and the Stage freezes |

A record signed by no key trusted for its stream is not part of its history:
the recorder and followers skip it, and the condition names the first
one. Anyone who can push can attach a referrer, so an untrusted one never
freezes a Stage.

Pacto never resolves a `StreamConflict` for you. Find the bad record with
`pacto delivery record verify`, delete its referrer manifest (or its tag)
from the streams repository, wait for `RecordStoreReady` to turn `True`, then unfreeze. After an
etcd restore the recorder continues from the newest record.

### Require records

By default automation keeps moving a Stage while the recorder cannot write,
and records catch up later. To stop that, set `records.required`:

```yaml
spec:
  records:
    required: true
```

Then every promote or rollback an agent or the promoter raises waits for a
person's approval while `RecordStoreReady` is not `True`, or while more than
five of the Stage's operations wait for a record. People, break-glass and
freezes are not held. With `delivery.recorder.monitoring.enabled`, the chart scrapes the
recorder and ships a `PrometheusRule`. `PactoDeliveryRecordsPending` fires when
a stream has waited 15 minutes for a record, and `PactoDeliveryRecorderDown`
when no recorder answers a scrape.

### Trust, key rotation and revocation

Readers and the recorder check every signature against a trust config. How
to write it, rotate the recorder's key and revoke a leaked one is in
[Delivery reference: record keys](#delivery-record-keys).

### History, blame and undo

```bash
pacto delivery history -n prod --stage payments --trust recorder.pub
pacto delivery history --all --trust recorder.pub
pacto delivery history --all --correlation-id inc-4211 --since 24h
pacto delivery history --view blame -n prod --stage payments
pacto delivery undo -n prod <operation>
```

Every answer says when it was read (`asOf`), its `source` (`records`, or
`status` when only the cluster's Operations could be read) and its
`completeness`: `complete` only when every record verifies and the chain is
whole. `problems` lists what the records show is wrong, and `unreadable` what
could not be read. On a partial answer a missing change may still have
happened. `--all` walks every Stage you can list, up to 500 in two minutes.

`--cause` keeps the changes whose cause (reason, operation or cited verdict)
names a text (case-insensitive) and `--correlation-id` those with exactly that
id; both narrow the timeline too. Each line shows when it was applied, its
cause and its correlation id. A line with record `-` is read from the
Operation's status, so those three are not signed, and the output says so.
`pacto delivery record get` reads one record by its id; see
[status, progress and lifecycle](delivery-operations.md#status-and-why).

[A service's changes and history](../../impact-what-if.md#from-the-cli-and-mcp)
explains `--at` and the `IMPACT` and `REVISION (DERIVED)` columns.

`blame` names the change that moved the Stage to what it runs: who asked, who
approved, what each check said. No change on a partial history means unknown,
never nobody. `undo` proposes nothing; it returns the plan and the command that
would undo an operation. `pacto delivery plan` also lists what the new
version's records say happened on other Stages, so a version that failed in
test shows when you plan it for prod.

#### Correlation ids and the person an agent acts for

Records sign `correlationID` and `onBehalfOf` as the Operation's intent said
them:

- A plan or a proposal takes a correlation id from `--correlation-id`,
  `correlation_id` or the dashboard's "Ticket or incident id" field. The
  automatic rollback, freeze and step-down the promoter raises after a change
  inherit its id.
- The admission policy accepts a `spec.correlationID` of at most 128
  printable ASCII characters, so every reader prints it as written.
- `onBehalfOf` is asserted, never verified; an agent must set it when it
  proposes ([agents](#delivery-agents)).
- The intent digest binds the cause a proposal cites, never the correlation
  id: a new id never makes a reviewed plan stale.

#### Upgrade: cause in the intent digest

- Proposals that cite a cause (`--cause-verdict`, `cause_verdict`) need the
  CLI, the dashboard and the operator at the same release, in both
  directions. Across releases the client and the promoter compute different
  digests, and the promoter finishes the Operation `Rejected` with
  `PlanStale`. Planning again with the same client gives the same digest, so
  upgrade the side that is behind.
- Proposals without a cause and Operations held before the upgrade are
  unaffected.

### Verify records

```bash
pacto delivery record verify -n prod --stage payments --trust recorder.pub
```

It checks every signature and the whole chain, exits non-zero if anything is
wrong and prints a command that checks one record without Pacto, with
[oras](https://oras.land) and [cosign](https://github.com/sigstore/cosign).
`record verify --all` checks every stream.

Eval runners:

- A record with an eval runner's signed answer verifies only when the trust
  config also lists that runner's key with `role: runner`. A keyless runner
  takes `identity`, `issuer` and `trustedRoot`.
- The output names who ran each exam.
- An eval verdict that says Pass or Fail fails the check when it keeps no
  runner-signed answer, when the answer is for another operation or version,
  or when the signed counts and the Stage's `minPassRate` give another result.
- `providers` on a runner key lists the gate providers whose verdicts a
  runner must sign, so you decide which verdicts are exams.
- A runner key verifies only runner answers, and a recorder key only records.
- To check a runner's signature with cosign, see
  [Verify a record](../../investigate-a-problem.md#check-who-ran-an-exam).

```yaml
keys:
  - name: recorder
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
  - name: evals-ci
    role: runner
    providers: [evals]
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
```

```text
  seq 4    operation     sha256:9c1f... promote-pay-agent-1-1-0
           evals: the exam was run and signed by evals-ci
```

[Check one record without Pacto](../../investigate-a-problem.md#check-one-record-without-pacto)
gives the oras and cosign commands for a recorder key file.

For a keyless recorder it uses these flags instead of `--key recorder.pub`,
with the entry's `trustedRoot` saved as `trusted_root.json`:

```bash
--trusted-root trusted_root.json --certificate-identity <identity> \
  --certificate-oidc-issuer <issuer> --use-signed-timestamps \
  --insecure-ignore-sct
```

`--insecure-ignore-sct` appears only when the trusted root lists no
certificate transparency log, as in many private Sigstores: then a
certificate carries no SCT and cosign needs the flag. The TSA timestamp is
still checked.

### Target snapshot

- **Where:** with the chart's top-level `registry` value set, the operator
  publishes the cluster's signed target snapshot to
  `<registry>/pacto-targets:cluster-<uid>` at start and every 5 minutes,
  whether or not delivery runs. `<uid>` is the `kube-system` namespace UID.
  With no `registry` it publishes none. The recorder publishes no snapshot.
- **What:** every target source the installation accepted, each with its own
  `asOf` and completeness: the cluster's Pacto resources (their status),
  workloads no Pacto targets (as inferred services, without env values,
  probes or pod data) and, with `evidence.enabled`, the targets the Evidence
  Server accepted from any producer, `pacto agent` included. A section the
  operator reads only in part is published as partial with the others.
- **Signature:** the installation key signs it, and it names the operator
  ServiceAccount as its publisher. The operator creates that key once, in the
  Secret `<fullname>-installation-key`, so the snapshot key stays apart from
  the recorder's delivery key. It is a plain manifest with no subject, so it
  needs no Referrers API on any registry. The tag moves on each publish;
  readers treat an `asOf` older than 15 minutes as stale, so a tag moved back
  to an older snapshot reads stale.
- **RBAC:** the operator's existing reads of `pactos` and workloads cover
  it. With `controller.watchNamespaces`, it reads only those namespaces and
  publishes the snapshot as partial.
- **Push:** the operator's workload identity or the `registryPullSecret`
  Secret needs push to `<registry>/pacto-targets`. A snapshot over 8 MiB is
  logged and not pushed, so readers see the previous one turn stale.
- **Read audience:** pull on `pacto-targets` reads every namespace's Pacto
  status and workload shape regardless of Kubernetes RBAC and, with
  `evidence.enabled`, every target, provisioning and usage record (cost
  included) the Evidence Server accepted, usually for every CI job of the
  organization. Give that repository its own read ACL.
- **Retention:** each publish writes a new manifest and Pacto deletes none.
  Expire untagged manifests with the registry's rule: GHCR untagged version
  cleanup, an ECR lifecycle policy on untagged images, or Harbor or zot
  retention.
- **Readers:** CI verifies a snapshot only under a trust entry scoped to the
  cluster's UID. A bare PEM or an entry with no `streams` trusts every
  cluster, which another cluster's operator could sign for, so it reads the
  snapshot as unscoped and partial. Add one entry per cluster, with the
  public key in `public.b64` of the `<fullname>-installation-key` Secret
  (the `helm upgrade` notes print the entry).
  [Where consumers come from](../../ci.md#where-consumers-come-from) shows
  the CI side.

```yaml
keys:
  - name: installation-6f1e2a90
    streams: ["6f1e2a90-5b7d-4c1e-8a3f-2d6b0e9c7a41/pacto-targets/snapshot"]
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
      -----END PUBLIC KEY-----
```

### Retention and events

A recorded Operation is deleted after `delivery.recorder.operationTTL` (a week), except
the one a Stage runs. Nothing in Pacto deletes a record, but registry retention
rules can, leaving history partial: keep the streams repository and the
referrers out of them. With `delivery.recorder.cdeventsSink` set, the recorder posts a
[CDEvent](https://cdevents.dev) for every record, best effort. It also posts one
when a Stage is created or deleted:

| Event | Sent when | `time` |
|-------|-----------|--------|
| `environment.created` | the promoter first gives the Stage its stream id | the Stage's `creationTimestamp` |
| `environment.deleted` | the Stage is deleted after it got its stream id | its `deletionTimestamp`; absent when the deleted Stage has none, with `customData.observedAt` holding when the recorder saw the delete (CDEvents requires `context.timestamp`, so it holds that time too) |

About these two events:

- The CloudEvent id is `<stage uid>/created` or `<stage uid>/deleted`, so a
  sink can deduplicate.
- The subject id is the Stage's stream id, unique per Stage, and its
  `content.name` is the environment (the CDEvents environment content holds
  only `name` and `uri`, so `service` and `domain` go in `customData`).
- `customData` carries `service`, `domain`, `stage`, `stageUID`, `createdAt`
  and, on a delete with no `deletionTimestamp`, `observedAt`.
- A recorder restart sends neither again. A Stage whose status was reset sends
  `environment.created` again with its original `createdAt`.
- Each event names one Stage; other Stages for the same environment are
  unaffected.
- Every event's `data` follows the CDEvents v0.5.1 schemas. Any event whose
  occurrence time is unknown has no CloudEvent `time`, and its
  `context.timestamp` and `customData.observedAt` hold when the recorder saw it.

### Limits { #delivery-records-limits }

- The recorder notices a tampered record only when it next records on that
  Stage; `record verify` checks any time.
- Deleting a Stage while a change runs leaves that change unrecorded. Wait for
  its changes to conclude first.
- A follower in another cluster notices records removed from a stream's tail
  only against the newest record it already read
  ([details](../../multi-cluster.md#when-the-records-cannot-be-trusted)).
- No record goes to a transparency log such as Rekor. A keyless record's signed time comes
  from the timestamp authority the recorder must name, and the certificate is
  checked at that time.

## Signed approvals { #delivery-signed-approvals }

With the [recorder](#delivery-records) on, every decision on a held change
is a signed record in your registry. CI and agents read it with no cluster
credentials. Who may decide is in
[Delivery reference: approvals](#delivery-identity).

### Approval and intent records { #delivery-signed-approvals-approval-and-intent-records }

Each Stage's stream also holds two smaller in-toto statements. Neither has a
`seq`, and the operation chain skips both:

| Predicate type | Written by | Says |
|---|---|---|
| `delivery.pacto.trianalab.io/operation-intent/v1` | the recorder, for every admitted Operation | what was asked and by whom (the admission-bound user), whether admission guarded it, and the approvals repository a person pushes a signed approval to; params, reason and cause that look like a secret are left out |
| `delivery.pacto.trianalab.io/approval/v1` | the recorder for an Approval made in the cluster (dashboard, kubectl), or the person's own client (`pacto delivery approve`) | the operation (name, uid, intent digest, Stage), the decision, the note and who signed: a `person`, or the `recorder` with `onBehalfOf` the person admission verified |

The recorder signs an Approval on behalf of its author only while the
approval admission policy guards the cluster, and only for Approvals created
after it first saw that policy, so turning it on never signs past decisions.
It keeps that moment in memory: an Approval made before a recorder restart, or
in the second the recorder first saw the policy, gets no record and never
counts. Approve again.
A person's signed approval goes to the Stage's approvals repository
(`delivery.recorder.approvalsRepository`, published on
`status.stream.approvals`), never to the streams repository. For a held
operation the recorder finds it there, verifies it against `delivery.identities.signers` and makes an
Approval for it.

With the recorder on, the promoter counts an Approval made in the cluster
once the recorder wrote its record, and an Approval made for a person's
signed record only once it fetched that record and verified it. The
operation record lists every counted approval with its record id. A verified approval record is a recorded decision: a gate
reads the operation record's `approvals[]` to know whether it counted.

### Sign a decision from the terminal

The installation can accept approvals a person signs keyless. List the issuers
that may sign in `delivery.identities.signers`:

```yaml
delivery:
  identities:
    signers:
      - issuer: https://idp.example.com
        clientID: pacto-approve
        usernamePrefix: "https://idp.example.com#"
        subjects: '^[^@]+@example\.com$'   # required
        fulcioURL: https://fulcio.example.com
        timestampURL: https://tsa.example.com/api/v1/timestamp
        trustedRoot: |
          { ... the Sigstore trusted_root.json ... }
```

`pacto delivery approve` then logs you in again in your browser, signs the
decision keyless with that login alone and pushes the signed record to the
Stage's approvals repository. It refuses while `SIGSTORE_ID_TOKEN` or a GitHub
Actions token variable is set: approving needs your own fresh login. The
issuer must put `auth_time`, `email` and `email_verified: true` in its tokens;
Fulcio refuses an unverified email. `trustedRoot` is required and the command
fetches no root: for public-good Fulcio, paste its `trusted_root.json`.

The approver is `usernamePrefix` followed by the certificate's email, with no
groups, so set the prefix your apiserver puts on that user. That user still
needs to be allowed to update the Stage's workload. A certificate that names
a URI, an email outside `subjects` or a workload domain such as
`*.iam.gserviceaccount.com` is an agent and never approves.

A certificate shows neither groups nor a login time, so the command records
the Approval in the cluster instead when no signer matches, the Stage asks for
a recent sign-in, `humanGroups` is set or owner teams narrow who may answer.
`--keyless=false` always records it in the cluster.

With no kubeconfig, approve the operation an intent record names:

```bash
pacto delivery approve --intent registry.example/pacto/streams@sha256:... --decision approve \
  --trust recorder.pub --signers identities.yaml
```

Public-good Fulcio logs every certificate, the approver's email included, to
Certificate Transparency. Run a private Fulcio to keep emails out of a public
log.

### Read one record with no cluster

`record get` and `record verify` take a record reference
(`<repository>:<tag>` or `<repository>@<digest>`) and read no kubeconfig:

```bash
pacto delivery record verify registry.example/pacto/streams@sha256:... \
  --trust recorder.pub --signers identities.yaml
```

For an approval it says `decision recorded (signature verified)`, then
`counted`, `not counted` or `unknown` when the stream cannot be read or holds
no record of the operation yet. `--signers` takes a file holding the
`pacto-delivery-identities` ConfigMap's `policy.json`, which verifies an
approval a person signed. For an intent it prints the
`pacto delivery approve --intent <record> --decision approve` command that approves it. A reference that finds no records is unknown, never
an empty stream.

### Upgrade: approval records

Readers decode records strictly, so an earlier CLI or promoter cannot read an
operation record that names its approvals' records: it reports the record
unreadable and a follower stops promoting. Upgrade the CLIs and every promoter
that follows these streams before you upgrade the recorder. Operation records
written with no approval records are unchanged.

## Record keys { #delivery-record-keys }

### Trust and key rotation

Readers and the recorder check every signature against a trust config. To
rotate, sign with the new key and keep the old one listed:

```yaml
delivery:
  recorder:
    trust: |
      keys:
        - name: old-recorder
          publicKey: |
            -----BEGIN PUBLIC KEY-----
            ...
            -----END PUBLIC KEY-----
          streams: ["*/prod/*"]
```

`streams` are patterns over stream ids (`<cluster>/<namespace>/<stage>`), so a
dev key cannot sign prod history. A keyless entry names `identity`, `issuer`
and the required `trustedRoot`. The recorder's own key is always trusted. List
the old key before the recorder signs with a new one, also when a KMS alias
moves. Otherwise the old records stop verifying and the Stage freezes. Pass the same file (or the recorder's PEM
public key) to the CLI with `--trust` or `PACTO_DELIVERY_TRUST`, and to
`pacto mcp --delivery` and `pacto dashboard` with `--delivery-trust`. A
dashboard the operator deploys reads it from the ConfigMap in the operator
namespace that `dashboard.delivery.trust` names, as in
`{configMap: delivery-trust, key: trust.yaml}`. Without it, records are read
unchecked and every answer says it is partial.

A key can be an ML-DSA public key from `pacto key generate --algorithm
mlDsa65`. `requirePostQuantum: [record]` at the top of the file makes every
record need an ML-DSA signature; see
[Post-quantum readiness](../../support-policy.md#post-quantum).

The recorder also signs a record of each promote the manifest inspector
refused, on the stream `apply-refusals/<domain or ->/<service>`. A key that
names `streams` must also match those, for example with `apply-refusals/*/*`,
or `pacto delivery refusals` lists them unverified.

### Revoke a key

When a key leaks, rotate the recorder to a new key first. Then keep the old
key listed with `untilRecord`, the id of the last record it signed on that
stream, and `untilSeq`, that record's seq. The old key then verifies only that
record and those it chains from, so history stays readable. Anything else it
signs is skipped as untrusted, whether a record after `untilSeq` or a forgery
backdated to a seq it already used. So a forgery neither extends nor forks the
stream and the Stage does not freeze:

```yaml
keys:
  - name: leaked
    publicKey: |
      -----BEGIN PUBLIC KEY-----
      ...
      -----END PUBLIC KEY-----
    streams: ["<cluster>/prod/payments"]
    untilSeq: 41
    untilRecord: 3f9c...e1 # the record at seq 41
```

Seqs count per stream, so give a key that signed several streams one entry
per stream. The last seq and record of each are in the Stage's
`status.stream.recordedSeq` and `status.stream.head`, or in
`pacto delivery record verify`. Set both fields or neither. A read of one
version's records, not the whole stream, cannot walk the chain, so it shows
what the old key signed as not verified. Followers need the same trust
config: one that does not trust the new key sees the stream end at the last
record it can verify.

Removing the key instead makes its records unverifiable: the recorder stops
on the missing head and every follower sees a hole.

## Run records { #delivery-run-records }

The promoter can publish a run record of every operation it concludes: its
type, outcome, gate results, how long it was held, the class of who
asked, the Stage and the digests, never a name. Records are
[unsigned statistics](../../investigate-a-problem.md#measure-what-pacto-does) for `pacto stats`. Turn delivery on first ([Install](#install)).
Recording needs neither the recorder nor signing, and it works on GHCR.

Publishing is best effort and never changes an outcome. A record that could not
be published is counted in `pacto_delivery_stats_dropped_total`
([metrics](#metrics-and-events)). A promoter that stops
between concluding an operation and queuing its record loses that record; one
that stops with records queued logs `run records not published at shutdown`.

The repository must be private: pull access to it equals read access to the
delivery history of every Stage that records to it, so grant pull only to the
identities that run `pacto stats` or the dashboard. On a registry without the
Referrers API, such as GHCR, run records share one referrers tag, and
concurrent writers can lose records uncounted; signed records use
[write-once tags](#write-once-tags) there. The `service` on a record is what the Stage
declares in `spec.service` and nothing verifies it, so statistics key delivery
rates by Stage.

```bash
helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set delivery.stats.repository=ghcr.io/acme/pacto-stats
```

The promoter's own registry credentials are usually read-only. Give it push
access to the stats repository with a separate Secret:

```bash
kubectl -n pacto-delivery create secret docker-registry pacto-stats-push \
  --docker-server=ghcr.io --docker-username=<user> --docker-password=<token>
helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set delivery.stats.registryCredentials.secretName=pacto-stats-push
```

After the next concluded operation, list a service's records:

```bash
oras discover ghcr.io/acme/pacto-stats:pacto-stats-$(printf payments | shasum -a 256 | cut -d' ' -f1)
```

The [run record reference](#operation-records)
lists every field of an operation record.

## Health checks { #delivery-health }

Beyond the Pacto contract check, a Stage can check a version's errors and
response times in your monitoring, an AI agent's evals and that the service
calls only what its contract declares (its claims). Every check answers Pass,
Fail or Unknown and cites what it read, so anyone can rerun it. An
Unknown check holds the change for a person to accept or reject.

The Pacto resource ships inside every version and names its own target, so
`pacto.contract` and `pacto.runtime` count only a Pacto that evaluated the
workload the Stage says the service runs: `spec.workload` (`kind` and `name`
in the Stage's namespace), or the Deployment named `spec.service.name` when
it is empty. A Pacto that checked another workload, a decoy a version shipped
for example, is Unknown. A Stage Pacto creates from the installation ladder
sets `spec.workload`.

With no Pacto resource, they count a workload the operator linked to the
contract by image digest, never by annotation (`--linked-configmap`).

### Add checks to a Stage

List the checks under `spec.gates.verify.checks`. Each names a provider:

```yaml
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata:
  name: payments
  namespace: prod
spec:
  service: {name: payments}
  environment: prod
  applyRef: {name: payments}
  candidates:
    upstreamStage: {name: payments, namespace: test}
  startLevel: advise
  gates:
    verify:
      window: 5m
      recheck: 1m
      checks:
        - name: health
          provider: mira
          params: {minSpans: "50", maxErrorRatio: "0.02", soak: "3m"}
        - name: claims
          provider: pacto.runtime
```

The checks run once Flux applied the version and its provisioned resources
are Ready, refused or unneeded (else `ProvisionFailed`, or `ProvisionTimeout`
after 30 minutes); a check that takes longer than a minute is Unknown.
`delivery.promoter.workers` (4 by default) bounds the operations and Stages
worked at once, so a slow provider blocks none. Any Fail rolls it
back, all Pass verifies it and anything else waits; when `window` runs out a
person is asked to accept the unknown or reject the version. While that
question waits, the checks run again every `recheck`: a Fail still rolls the
version back and all Pass verifies it without the person.

### Providers

`pacto.runtime` is built in. Every other provider is configured in the
operator chart's delivery section, so a Stage or an agent can name a provider
and only the chart sets the host it calls:

```yaml
delivery:
  gates:
    providers:
      - {name: mira, type: mira, url: "https://mira.observability:4318", allowPrivate: true}
```

The URL must be https. A verdict ends up in a signed record, so an answer
forged on the way could get a Pass signed. Plain http works only on loopback,
or with `allowPlainHTTP: true` on a test cluster. The promoter never follows a
redirect: a provider that answers one gets Unknown.

A provider inside the cluster or behind `HTTPS_PROXY` sets
`allowPrivate: true`. Without it the promoter refuses a private address after
name resolution, and any proxy, so the checks are Unknown. `NO_PROXY` skips
the proxy.

A credential is `credential: {secretKeyRef: {name, key}}`, a Secret in
`delivery.namespace` sent as a bearer token, never a literal. A `mira` or
`http` verdict is unsigned, so its Pass never clears a production Stage.

A provider inside the cluster often has a certificate from an internal CA.
Put that CA's PEM certificates in a ConfigMap in `delivery.namespace` and name
it, so the promoter trusts it on top of the public roots:

```yaml
delivery:
  gates:
    caBundle: {configMap: internal-ca, key: ca.crt}
```

### Mira

A `mira` provider counts the service's spans in [Mira](https://github.com/trianalab/mira)
by `service.name`, one span kind at a time: server spans by default, so one
span per request served. Its params:

| Param | Default | Meaning |
|---|---|---|
| `spanKind` | `server` | The spans counted: `server`, `consumer`, `producer`, `client`, `internal`, `unspecified` or `any` |
| `minSpans` | 20 | Fewer spans than this is Unknown |
| `maxErrorRatio` | 0.05 | A larger share of failed spans fails |
| `soak` | 1m | A clean result passes only after this long |
| `latencyThreshold` | off | Spans slower than this count as slow |
| `maxLatencyRatio` | 0.05 | A larger share of slow spans fails |
| `where` | none | Extra Mira terms as JSON, for example the namespace |
| `matchVersion` | `false` | Count only spans whose `service.version` is the contract's `service.version` |

By default the provider counts every span of the service in the window, so
while a rollout is still replacing pods the old version's spans count too:
they can hide a breach or fail a clean version. The window starts when Flux or
Argo CD reports the version applied, before the rollout finishes. Set
`matchVersion: "true"` to judge only the version under check, once the service
sets the `service.version` resource attribute to its contract's
`service.version` (for example through `OTEL_RESOURCE_ATTRIBUTES`). Without a
contract version to match, the check is Unknown.

A read that fails or stops short is Unknown. Mira's query API has no count, so
the provider pages through the spans and stops at 200,000 per query. A window
holding more is judged on its newest `soak` only, and the message says so; if
even that holds more, the check is Unknown, so narrow it with `where`. The
citation holds the exact queries with absolute time bounds, so posting them to
Mira again reads the same spans.

#### What a verdict can prove

Mira and `http` verdicts are unsigned and, by default, self-reported. Mira
counts the spans the service sends about itself, keyed on the `service.name`
and `service.version` the sender sets. The version under check, or any pod
that can reach the OTLP endpoint, can leave out its errors or send clean
spans to force a Pass, or send failed ones to force a Fail and a rollback.
An `http` provider's answer is believed as it arrives over https. To make a
verdict worth more:

- accept telemetry only from authenticated senders at the collector;
- add a `where` on attributes the collector sets, not the sender, such as the
  `k8s.pod.uid` or `k8s.namespace.name` the `k8sattributes` processor adds;
- count the spans of the service's callers (`spanKind: client` on the caller's
  side) instead of the service's own.

### HTTP providers

An `http` provider is the plug-in format for any other tool. The promoter
posts `{"input": ..., "params": ...}`, where the input names the operation,
the Stage, the service, the digests under check and the time window. The tool
answers `{"subject": "sha256:...", "result": "Pass|Fail|Unknown", "message": "...", "citation": {...}}`,
where `subject` is the digest it judged. An answer that names no subject, or
a version other than the one under check, is Unknown.

### Eval providers

An `eval` provider runs an AI agent's eval suite that the version ships. See
[Delivery reference: eval providers](#delivery-evals).

### Claims against the running service

`pacto.runtime` uses the [node agent](../../runtime-conformance.md#the-kubernetes-node-agent). It fails a
version the kernel saw calling a Pacto-managed service its contract never
declares, or not listening on a port it declares. It reads the Pacto
evaluation of exactly this version and passes only when
`status.evaluatedRevision.kernelCoverage` is `Complete` and the version has run
for `soak` (a Go duration, default 1m); otherwise the answer is Unknown. A Pass
means only that the node agent saw neither of those two things: right after a
rollout the version may not have handled traffic yet, which is what the soak
is for. A contradiction the kernel saw fails at once.

### After release

After release the checks run again every `recheck` (default 1m) on the last
`window`. A confirmed Fail marks the version failed and raises one rollback
citing the check. The Stage freezes instead when that cause already had its
rollback, when there is nothing to roll back to or when a person or an agent
chose the running version (a rollback, or a promote during auto-hold). It also
freezes, naming the operation, when an operation Pacto did not raise holds the
name of the rollback or freeze it raises (`<operation>-rollback`,
`<operation>-freeze`).
Unknown after release never rolls back, and a result about a version the Stage
stopped running is dropped. The newest result is in `status.lastCheck`, which
also says when the operation that shipped the running version is gone. The
Stage's `Watched` condition is `True` while that result passed. It turns
`False` with reason `RecheckUnknown` while nothing watches the running version
(a provider down, too many spans, no coverage) and `RecheckFailed` after a
Fail. The promoter emits an Event when it turns `False`, and the
`pacto_delivery_stage_watched` gauge drops to 0, so you can alert on it.

#### Where the re-check shows

`pacto delivery status`, `pacto_delivery_status` and the dashboard's service
page show that result as `lastCheck`, with each verdict and its citation, and
read `Watched` only while the result is about the running version; see
[status, progress and lifecycle](delivery-operations.md#status-and-why). A `pacto.contract`
verdict cites, for each Pacto it judged, `<pacto>.target` (its fleet target
key), `<pacto>.contractStatus`, `<pacto>.evaluatedAt` and `<pacto>.findings`
(the codes of its error and warning findings, at most 10), so it links to the
compliance findings behind it.

### Explain

```bash
pacto delivery explain -n prod <operation>
```

`explain` shows where an operation is and every verdict with its citation and
how to run it again. `--cause-verdict` on `propose` cites a
verdict as its cause, for example on a frozen Stage; the promoter runs it again
and refuses a cause that comes back with another result.

## Eval providers { #delivery-evals }

An `eval` provider is a suite runner: it runs one of the
[checks](../../contract-reference/index.md#checks) the version ships, such as an AI
agent's eval suite. The Stage check names it in `suite`:

```yaml
spec:
  gates:
    verify:
      checks:
        - name: quality
          provider: evals
          suite: evals
          suiteDigest: sha256:...   # optional
          params:
            minPassRate: "0.95"
```

Without `suite` the runner runs the only check the version ships. A version
that does not ship the named check, or with no `suite` ships no check or more
than one, is held before it ships (the `pacto.suites` gate): a person accepts
it or it does not ship.

`suiteDigest` pins the sha256 of the suite the version ships, which covers
every file in the suite's directory (see
[Checks](../../contract-reference/index.md#checks)): a version with
another suite is held the same way, and its eval is Unknown. A suite must be
self-contained in its directory.

### The runner's answer

The promoter posts the same `{"input": ..., "params": ...}` as to an
[HTTP provider](#http-providers), the input also
naming the contract the version ships and the suite in it:
`"contract": "oci://...@sha256:...", "suite": {"name": "evals", "path": "evals/suite.yaml", "digest": "sha256:..."}`.
The runner runs that suite on the version under check and answers with a
Sigstore bundle: a DSSE envelope over a statement it signs.

```json
{
  "_type": "https://in-toto.io/Statement/v1",
  "subject": [{"name": "pay-agent", "digest": {"sha256": "..."}}],
  "predicateType": "delivery.pacto.trianalab.io/eval/v1",
  "predicate": {
    "operation": "<the input's operationUID>",
    "challenge": "<the input's challenge>",
    "suite": "sha256:...",
    "run": "https://evals.example/runs/7",
    "passed": 48,
    "total": 50,
    "observedModel": "anthropic/claude-sonnet-4-5",
    "message": "two refunds wrong"
  }
}
```

### Trusted runners

`operation` and `challenge` echo the input's: the challenge is new for every
check, so an old answer cannot be replayed.
`suite` is the sha256 of the suite it ran and `observedModel` (optional) the model it saw answer. The provider lists the runners it trusts in `signers`,
each a public key or a keyless identity:

```yaml
delivery:
  gates:
    providers:
      - name: evals
        type: eval
        url: https://evals.internal
        signers:
          - name: evals-ci
            publicKey: |
              -----BEGIN PUBLIC KEY-----
              ...
          - name: evals-keyless
            identity: https://github.com/acme/evals/.github/workflows/run.yaml@refs/heads/main
            issuer: https://token.actions.githubusercontent.com
            trustedRoot: '{"mediaType": "application/vnd.dev.sigstore.trustedroot+json;version=0.1", ...}'
```

The Stage sets the pass bar:

| Param | Default | Meaning |
|---|---|---|
| `minPassRate` | 1 | The share of cases that must pass, above 0 and up to 1. Fewer fails |

These answers count as Unknown:

- an answer no listed signer signed
- an answer about another version or another suite
- an answer for another operation or another challenge
- a suite whose sha256 is not the Stage's `suiteDigest`
- no cases, or no run to cite
- a version whose contract cannot be read or does not ship the suite

The verdict cites the contract, the suite, the run and the runner (`runner`),
and keeps the signed answer (`runnerBundle`) for
[`record verify`](#verify-records).

### Which model answered

When the runner reports an `observedModel` that no external dependency
`version` of the version under check names, the check fails and says both.
Pacto takes the runner's signed word for it; nothing else checks it. A Stage
check can require the runner to say:

```yaml
        - name: quality
          provider: evals
          suite: evals
          requireObservedModel: true
```

Then no `observedModel`, or no dependency version to compare it with, is
Unknown.

## Waves { #delivery-waves }

A Stage that sets `gates.waves` ships a version in waves across the Stages
that deliver the same service to the same environment, in every namespace
and in every member cluster. Pacto orders those Stages by cluster,
namespace and name and splits them into `waves` waves. `sizes` lists how
many Stages the waves up to each one cover, for every wave but the last: a
count such as `"1"` or a percentage such as `"25%"`. Without `sizes` the
Stages split evenly.

```yaml
gates:
  waves: {waves: 3, sizes: ["1", "25%"], wait: 30m}
```

### How a wave moves on

`pacto.waves` runs on a promote into a Stage of a later wave:

- While a Stage of an earlier wave has not verified the version, or `wait`
  has not passed since the newest of them verified it (`status.verifiedAt`),
  the promote waits with `WavePending` and moves on its own once they have.
- A version that failed on a Stage of an earlier wave holds the promote for
  a person to approve the next wave, with `WaveFailed`.
- When Pacto cannot list the Stages, cannot read one in another cluster, or
  a verification time was not recorded, the promote holds for a person to
  accept the unknown, with `WavesUnknown`.

When another Stage of the service in the environment, in the same cluster,
declares other waves or none, the `pacto.waves` verdict names it with the
note `WAVES_MISMATCH`: each Stage splits the rollout by its own
`gates.waves`, so declare the same waves on all of them, or once with a
`progressive` gate block (`waves`, `sizes`, `wait`) on the ladder step. The
verdict still judges the Stage's own waves.

The plan lists every wave, its Stages with what each did with the version
and the wave the Stage is in, on `pacto delivery plan`,
`pacto_delivery_operation_plan` and `POST /api/delivery/plan`. The verdict
travels in each Stage's signed record.

### Waves across member clusters

The promoter reads the Stages of other member clusters from the signed
records each one writes (`status.stream`), verified with the recorder key
the member advertises in its join block. On a hub it reads the members it
approved; on a member, the other members of its hub. A member cannot verify
the hub's records, so a Stage on the hub for the same service and
environment holds a member's promote with `WavesUnknown`: put the Stages of
a multi-cluster rollout on member clusters.

A client plan reads the members' Stages with the same reader when it
knows the hub's detection: `pacto delivery plan --detected`,
`pacto mcp --delivery --detected`, a remote `pacto mcp` started with
`--k8s --detected k8s:<namespace>/<name>`, and a dashboard started with
`--detected` place the Stage in the same wave as the promoter.

#### Client plan limits

- A client without the hub's detection reads no Stages of other clusters.
  It plans only the Stages of the cluster it reaches, so it can predict a
  wave proceeds where the promoter waits. The promoter's plan decides.
- A client plan on a member cluster cannot check the hub's member list as
  the member's promoter does, so it answers `WavesUnknown` and holds for a
  person where the promoter may proceed. The dashboard does the same when a
  Stage sits in a member cluster the reader may not see.

A client plan only predicts. The promoter judges every promote with its
own reader, so neither limit lets a promote proceed early.

## Error budget { #delivery-error-budget }

A Stage that sets `gates.errorBudget` holds a promote for a person while
less than `min` percent of the service's error budget remains in the
Stage's environment. Pacto reads the budget from the SLO source you
already run. It never makes up a value.

```yaml
gates:
  errorBudget: {min: 20, source: prom}
```

### Configure a source

Error budget sources are entries of `delivery.gates.providers`, the same
list as the [health check providers](#providers), with the same
`credential`:

```yaml
delivery:
  gates:
    providers:
      - name: prom
        type: prometheus
        url: https://prometheus.monitoring:9090
        query: slo:error_budget_remaining:ratio{service="{{service}}",env="{{environment}}"}
      - name: grafana
        type: grafana
        url: https://grafana.example.com
        datasource: prometheus-uid
        query: slo:error_budget_remaining:ratio{service="{{service}}"}
        credential: {secretKeyRef: {name: grafana-token, key: token}}
      - name: slos
        type: openslo
        url: https://prometheus.monitoring:9090
        slos: |
          apiVersion: openslo/v1
          kind: SLO
          ...
```

- `prometheus` runs `query` as an instant query. The query answers the
  share of the budget left: 1 is untouched, 0 is spent and below 0 is
  overspent. Pacto fills in `{{service}}` and `{{environment}}`.
- `grafana` runs the same kind of query through Grafana's data source
  proxy, on the Prometheus data source `datasource` names.
- `openslo` reads the SLOs of the OpenSLO YAML in `slos` whose
  `spec.service` is the service. An SLO whose `environment` label names
  another environment is skipped. Each SLO is a ratio of good or bad events
  to total events over Prometheus queries. Each query must answer one
  number over the SLO's time window, such as `sum(increase(...[28d]))`.
  When several SLOs match, the one closest to running out counts.
- When none of these is configured, a `mira` provider with an `objective`
  (such as `0.999`) answers from the error ratio of the service's server
  spans in Mira over `window` (default `1h`).

`source` on the gate names the provider to read. Without it, Pacto reads
the SLO sources in the order they are listed and takes the first that
answers. Mira counts only when no SLO source is configured, because its
objective is a different one.

### What the gate does

- At least `min` percent left: the gate passes.
- Less left: the promote holds for a person to approve, with
  `ErrorBudgetLow`.
- No source answered, or none is configured: the promote holds for a person
  to accept the unknown, with `ErrorBudgetUnknown`. An unknown budget never
  passes, even with `min: 0`.

A ladder step declares the same check with a `progressive` gate block:
`budget` is the minimum percent and `budgetSource` the provider. It is
judged once the block's waves pass.

### Where the budget shows

The promoter reads the budget every recheck interval into the Stage's
`status.errorBudget`. It does this for a Stage that sets the gate, and for
every Stage once a source is configured. The value carries its source, the
query, `asOf`, `completeness` and `provenance: observed`. Without a value,
`why` says what each source answered. It shows on each Stage row of
`pacto delivery status`, `pacto_delivery_status` and
`GET /api/delivery/environments`. The plan carries the budget it judged as
`errorBudget` on `pacto delivery plan`, `pacto_delivery_operation_plan` and
`POST /api/delivery/plan`. A client holds no SLO source credentials, so its
plan judges the budget the promoter last read.

A service's fleet read carries the budget of each of its Stages when you ask
for it: `pacto fleet get <service> --error-budget`, `pacto_fleet_get` with
`errorBudget: true` and `GET /api/fleet/service?key=<service>&errorBudget=true`
answer `errorBudgets`, read with your own cluster credentials. A Stage the
promoter reads no budget for is `unknown` with `why`. When the Stages could
not be read, `read` says `hidden`, `partial` or `not-read` with the reason;
an MCP server over HTTP reads none for its callers.

## Appliers { #delivery-reach }

[Pacto delivery](../../how-pacto-works.md#stages-and-records) never applies a version itself. It moves the
version through the manager that already applies the service's workloads:
a Flux Kustomization, a Flux HelmRelease or an Argo CD Application. This page
covers finding that manager and the HelmRelease and Argo CD set-ups. Members,
and Stages that follow a Stage in another cluster, are covered in
[Several clusters](../../multi-cluster.md#deliver-through-a-member).

### Which manager applies a Stage

The promoter reads, and never writes, the workloads each Pacto in the Stage's
namespace reports for the service, and names the manager of each one. The
first match wins:

1. An `argocd.argoproj.io/tracking-id` annotation that names this object:
   Argo CD, with the Application from the id.
2. `helm.toolkit.fluxcd.io/name` and `/namespace` labels: a Flux HelmRelease.
3. `kustomize.toolkit.fluxcd.io/name` and `/namespace` labels: a Flux
   Kustomization.
4. `meta.helm.sh/release-name` and `/release-namespace` annotations: a plain
   Helm release.
5. An `app.kubernetes.io/instance` label written by an `argocd` field manager:
   Argo CD.
6. A controller owner reference, kapp, Rancher Fleet, Spinnaker, Skaffold,
   Terraform or Pulumi: a manager Pacto does not support.
7. A field manager, label or annotation the chart's `fingerprints.managers`
   names: `external: <product>`. It weighs like the first four marks, so it
   and another one read as ambiguous. See
   [Fingerprints](../../operational-graph-reference.md#fingerprints).

Marks of two different managers read as ambiguous. The Stage records the
result in `status.applier`, with the evidence, `asOf` and `completeness`, and
compares it with its `spec.applyRef`:

| State | Means | A promote |
|---|---|---|
| `Adopted` | The Stage's applier manages every workload | goes ahead |
| `Unmanaged` | No Pacto reports a workload yet, or the workload it reports does not exist yet | goes ahead |
| `Conflict` | Another manager or another object owns a workload, a plain Helm release owns it, or the workloads disagree | is refused; `Ready` is `False` with `ApplierConflict` |
| `Unknown` | A workload carries no mark of the Stage's applier, an unsupported, external or ambiguous manager owns it, Pacto could not read it, a Pacto is not reconciled yet or evaluated another workload than the Stage runs, or a Kustomization in another namespace does not apply from the Stage's OCIRepository | is refused; `Ready` is `False` with `ApplierUnknown` |

Nobody can accept a `Conflict` or an `Unknown`: Pacto never writes a pointer
another manager may overwrite, and moving a workload is yours to do. The same
marks decide where Pacto creates the Stages of the
[installation ladder](#delivery-environments).

- `pacto delivery status`, `pacto_delivery_status` and the dashboard print
  one line, such as
  `applier: Argo CD (Application payments, tracking annotation) (as of 2026-11-15T09:59:00Z)`,
  with the reason when the Stage does not adopt it and a warning when the
  promoter stopped checking.
- `pacto delivery plan` keeps what the promoter observed apart from what the
  Stage declares.
- The Stage's `spec.applyRef` names the applier; a contract never names one.
- An `external: <product>` workload is gate-only: the verdict reads
  `external: <product> manages <workload> (<evidence>): Pacto runs the gates and writes no pointer`.

### Apply through a Flux HelmRelease

A Stage can apply through a Flux `HelmRelease` whose `spec.chartRef` names an
`OCIRepository`. The promoter writes the chart digest to that repository's
`spec.ref.digest`, and a move counts as applied once the HelmRelease is
`Ready` at that digest. A failed release fails the promote and starts the
usual rollback.

```yaml
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata:
  name: payments-chart
  namespace: prod
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec:
  url: oci://registry/charts/payments
  interval: 1m
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata:
  name: payments
  namespace: prod
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec:
  interval: 1m
  serviceAccountName: payments-deployer
  chartRef: {kind: OCIRepository, name: payments-chart}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments, namespace: prod}
spec:
  service: {name: payments}
  environment: prod
  applyRef: {kind: HelmRelease, name: payments}
  candidates:
    upstreamStage: {name: payments, namespace: test}
```

- Both objects carry the `apply-ref` label set to the Stage's name, and the
  chart repository lives in the Stage's namespace. A `chartRef` to another
  namespace reads `ApplierUnreadable`, and the promoter never writes to it.
- A HelmRelease that takes its chart from `spec.chart`, a HelmChart, reads
  `ApplierNotChartRef`: a HelmChart pins a version, never a digest.
- `values`, `valuesFrom` or `postRenderers` set the Stage's `Mediated`
  condition `False` (`ApplierOverrides`), and no `serviceAccountName` sets it
  `False` (`ApplierUnscoped`). The message names the fields, never their
  values.
- An admission policy keeps the chart source, values, service account and
  `suspend` of a labelled HelmRelease to break-glass.
- The chart grants HelmRelease read when Flux access is on and the cluster
  serves `helm.toolkit.fluxcd.io/v2` HelmRelease.

### Apply through Argo CD

A Stage can point at an Argo CD `Application` instead of a Flux
`OCIRepository`. The chart grants the promoter access by itself: under the
default `delivery.argocd.enabled: auto` it does when the cluster serves Argo CD
Applications at install or upgrade, so install Argo CD first or run
`helm upgrade` after. Set `true` or `false` to decide regardless of the API.

This gives the promoter `patch` on Argo CD Applications and adds an admission
policy. On a labelled Application only the promoter or break-glass may change
`spec.source.targetRevision`.

The Application must:

- live in the Stage's namespace. Argo CD calls this
  [Applications in any namespace](https://argo-cd.readthedocs.io/en/stable/operator-manual/app-any-namespace/).
  Add the namespace to `application.namespaces` and to the project's
  `sourceNamespaces`. An Application of the same name in the Argo CD
  namespace is a different object, so its workloads read `Conflict`.
- have one OCI source (`spec.source.repoURL: oci://…`), not `spec.sources`, and
  set no Kustomize images, patches or components, Helm parameters or values,
  or plugin. Its only value file may be `values-<environment>.yaml` for the
  Stage's `spec.environment`; see
  [Values per environment](#values-per-environment).
  Otherwise the Stage's `Mediated` condition is `False`: something besides
  the digest decides what runs.
- sync on its own (`syncPolicy.automated`), because the promoter never runs a sync.
- carry the `delivery.pacto.trianalab.io/apply-ref` label, set to the Stage's
  name. Without it the Stage has `Ready` `False` with the reason
  `ApplierUnlabelled`.
- start with `targetRevision` empty or at the digest the Stage runs. Any other
  value is a write the promoter did not make, so the first promote freezes the
  Stage.

The Stage is not `Ready` while the Application breaks one of these, and the
reason names which: `ApplierUnreadable` (missing, the promoter may not read
it, or its CRD is not installed, such as Argo CD in a Flux-only cluster),
`ApplierUnlabelled`, `ApplierMultiSource`, `ApplierNotOCI` or
`ApplierNotAutomated`. A Flux `OCIRepository` the Stage applies through needs
the same label, so `ApplierUnreadable` and `ApplierUnlabelled` apply to it too.

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: payments
  namespace: prod
  labels: {delivery.pacto.trianalab.io/apply-ref: payments}
spec:
  project: default
  source:
    repoURL: oci://registry/deploy/payments
    path: .
  destination: {server: https://kubernetes.default.svc, namespace: prod}
  syncPolicy: {automated: {}}
---
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments, namespace: prod}
spec:
  service: {name: payments}
  environment: prod
  applyRef: {kind: Application, name: payments}
  candidates:
    upstreamStage: {name: payments, namespace: test}
```

#### How a promote applies

The promoter sets `spec.source.targetRevision` to the new digest and asks
Argo CD to refresh. The move counts as applied once the Application is `Synced`
and `Healthy` at that digest; `status.sync.revision` alone is not proof, since
it moves on refresh while the old version still runs. A sync of the digest that
ends `Failed` or `Error`, or `Degraded` health after that sync, fails the
promote and starts the usual rollback.

Argo CD does not check signatures. The candidate source checks them, and the
promoter only ever writes a digest, so Argo CD fetches exactly the checked
bytes. Admission keeps the rest of `spec.source`, `spec.sources` and the label
to break-glass, so nobody else changes what those bytes become. The first
Stage of a service admits a new version through `spec.candidates.registry`,
where the promoter lists the service's version tags and verifies each
signature against the installation's publisher rule (`delivery.publishers`),
or through a Flux `OCIRepository` with `spec.verify`. A cluster that runs only
Argo CD uses `candidates.registry` and needs no Flux. Stages after it can take
versions from that Stage, in the same cluster or through its records. An Argo
CD Stage places no
consumers, so label the Pactos it runs with
`delivery.pacto.trianalab.io/environment`.

## From GitOps to OCIOps { #from-gitops-to-ociops }

Keep Argo CD or Flux. Pacto stops them shipping changes that break a
consumer, and moves delivery to signed artifacts when you are ready. Each
step is a declaration a person publishes, signed, to
`<registry>/pacto-adoptions`. The operator applies it to one application's
annotations, and a published revert undoes it. Git holds no declaration and
Pacto never writes Git.

OCIOps means Argo CD or Flux still applies the application, but from its
signed OCI bundle, pinned by digest, instead of a Git branch. Pacto moves the
digest after a plan, the impact check and, where the Stage asks for one, a
person's approval.

### The three steps { #ociops-three-steps }

| Step | What you publish | What changes |
|---|---|---|
| Observe | Nothing: install with `--set profile=observe` | Pacto reads the cluster and writes nothing outside its namespace |
| Gate | `pacto.trianalab.io/gate: impact` | A render or a reconcile that breaks a consumer stops |
| OCI | `pacto.trianalab.io/delivery: oci` | A person approves the switch of the source to the signed bundle |

The operator sets the step's annotation on an Argo CD Application, a Flux
Kustomization or a Flux HelmRelease, with the tag of the declaration it
applied (`pacto.trianalab.io/adoption-tag`):

```yaml
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata:
  name: payments
  namespace: payments
  annotations:
    pacto.trianalab.io/delivery: oci
```

Admission refuses both annotations from anyone but the operator
(`WrittenOutsideBlock`), so a hand edit or a Git manifest cannot set them.
The OCI step keeps the gate. Any other value is refused with
`AdoptionDeclarationInvalid`, and the object stays gated. The chart values
`adoption.gate.selector` and `adoption.gate.namespaceSelector` declare the
gate for many objects at once. Only a published declaration declares the
OCI step, because a source switch belongs to one application. Once the ladder
places the service, the object gets a managed Stage
([adopted applications](#adopted-applications)). Start with
[Pacto with Argo CD](#pacto-with-argo-cd) or [Pacto with Flux](#pacto-with-flux).

### Preview a step { #ociops-preview-a-step }

`pacto block plan` prints the declaration and the plan it produces, and
changes nothing:

```console
$ pacto block plan adoption/payments -n payments --step oci
declaration   add pacto.trianalab.io/delivery: oci to Application payments in namespace payments
plan          Stage payments-staging
  source      git https://git.acme.internal/payments.git@main path deploy/
           -> oci ghcr.io/acme/payments-deploy@sha256:9f2c...
  project     allowed
  objects     0 added, 0 removed, 0 changed, 0 unknown (complete)
  impact      clear
  approval    1 person (production follows in its own Stage)
applier       Argo CD (unchanged)
revert        publish a revert (pacto block plan adoption/payments --step revert); Pacto plans the return to the git source
asOf 2026-11-24T10:07:12Z  completeness complete
```

A person publishes the step with `pacto block publish` and the same
arguments, `--registry` and the plan's `--intent`. An agent's publish is
refused with `SettingNeedsPerson`. `-o patch` prints the annotation patch the
operator applies, and `--out` writes it to a file. An agent
calls `pacto_block_plan` with `{"kind": "adoption", "name": "payments"}` and
gets the same plan. The dashboard shows every declared application and its
step in the Adoption block of the Environments view.

### Compare GitOps and OCIOps { #compare-gitops-and-ociops }

| Question | GitOps alone | With Pacto (gate, then OCI) |
|---|---|---|
| Where you review | The pull request | The plan of the step a person publishes, then the plan and objects diff on the Operation |
| How you roll back | Revert the commit | `pacto delivery undo`, a rollback Operation, or a published revert |
| When Pacto is down | Nothing changes | Argo CD or Flux keeps the last approved digest; views read `paused` with `asOf` |
| How you audit | Git history | Signed records per Stage and `pacto delivery history` |
| Air-gapped mirrors | A Git mirror | A registry mirror that keeps digests and signatures |
| How agents stay safe | Repository permissions | Agents draft; a person publishes and approves |
| Git credentials for Pacto | Not applicable | None |

#### Where you review { #ociops-where-you-review }

You review twice. The declaration is a plan a person reviews and publishes,
signed, to OCI. Once the operator applies it,
the switch is an Operation of type `delivery.pacto.trianalab.io/adopt` on the
managed Stage beside the application. Its plan names the source it leaves,
the signed digest it moves to, the impact verdict and an
objects diff: what the bundle adds, removes or changes against the objects
the application runs now. An object Pacto cannot compare, such as a chart
template, reads `unknown` and makes the diff partial; a person then decides.
Every later promote and rollback shows the same plan and diff.

#### How you roll back { #ociops-how-you-roll-back }

A version that misbehaves rolls back like any delivered version:
`pacto delivery undo` or a rollback Operation, see
[Cancel and roll back](delivery-operations.md#cancel-and-roll-back).
To leave OCIOps, publish a revert (`--step revert`). Pacto raises a
`delivery.pacto.trianalab.io/release` Operation that restores the source it
recorded when the switch was approved, and it waits for a person like the
switch did. The source to return to lives in the operator's private state,
so editing the Stage does not change it.

#### When Pacto is down { #ociops-when-pacto-is-down }

Argo CD or Flux keeps applying the last approved digest; nothing in the
application depends on Pacto running. Nothing promotes while the promoter is
down. `pacto delivery status`, `pacto_delivery_status` and the dashboard read
the Stage as `paused` with the `asOf` of the last thing Pacto saw. The Argo
CD plugin keeps judging renders from the signed snapshots in the registry.
To stop using Pacto for good, see
[Leave Pacto delivery](delivery-operations.md#leave-pacto-delivery).

#### How you audit { #ociops-how-you-audit }

With the recorder on, every Operation of a Stage, the switch and its revert
included, is a signed record in the registry: the source, the digest, the
gate verdicts, who approved and when. `pacto delivery history --stage
payments-staging` lists them, and `pacto delivery record verify` checks one.
The source URL that reaches a record carries no user, query or fragment:
Pacto refuses one with `SourceURLHasCredentials`. See
[signed records and history](#delivery-records).

#### Air-gapped mirrors { #ociops-air-gapped-mirrors }

The bundle is addressed by digest, so a copy keeps its identity. Mirror the
signed bundles with their referrers, such as with `oras copy -r`, into the
registry the cluster reads, and point the chart's `registry` and
`delivery.publishers.registry` at it. A private Sigstore needs its trusted
root in `delivery.publishers.trustedRoot`, and Pacto puts it beside each Flux
pointer it creates. The CLI and the Argo CD plugin verify snapshots with a
trust config file you mount.

#### How agents stay safe { #ociops-how-agents-stay-safe }

An agent drafts. `pacto_block_plan` returns the declaration and the plan and
writes nothing; a person publishes the declaration. Only the promoter raises an
adopt or a release Operation, and each needs one person's approval whatever
the Stage's autonomy, so an agent's approval never counts toward it. The
intent digest binds the exact source switch. An admission policy refuses
anyone else who adds the `apply-ref` label with an `oci://` source.

#### Why Pacto needs no Git write credential { #ociops-no-git-write-credential }

Git holds no declaration: a person publishes it to OCI and the operator
writes its annotations, narrowed by admission policies to those keys. The
switch and the revert are writes to the Application, Kustomization or
HelmRelease in the cluster, made by the promoter's account and narrowed by
admission policies to the source fields. When a parent in Git applies the
object, such as an app of apps, the plan refuses with `SourceOwnedByParent`
and prints the patch to commit in the parent instead. Pacto never takes a Git
token for delivery.

## Pacto with Argo CD { #pacto-with-argo-cd }

Move one Application at a time through the
[three steps](#ociops-three-steps): observe, gate and OCI.

### Observe { #argo-cd-observe }

Install the operator read-only. It needs no contract, and writes nothing
outside its own namespace:

```bash
helm install pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set profile=observe
```

Within minutes the dashboard's My work shows the services Pacto inferred
from what Argo CD applies, their owners where a team label names one, and the
first risks: calls no contract declares, dependencies outside their range and
services with no owner. Each line names up to three real services, or reads
unknown with the reason. `pacto fleet attention --summary` and the MCP tool
`pacto_fleet_attention {summary: true}` answer the same. See
[profile observe](installation.md#observe).

### Gate { #argo-cd-gate }

The gate stops the render of a declared Application whose change breaks a
consumer, before Argo CD applies anything. It needs the operator with
`registry` set, which publishes a signed adoptions statement beside each
cluster's target snapshot, and the
[Pacto plugin](delivery-operations.md#gate-every-argo-cd-sync)
on `argocd-repo-server`. By default the plugin judges every discovered
Application. Tell it to judge declared Applications only:

```bash
kubectl -n argocd set env deployment/argocd-repo-server -c pacto \
  PACTO_GATE_SCOPE=declared
```

Upgrade the plugin image with the operator. An older plugin cannot read a
newer operator's target snapshot, so it reads `TARGET_SNAPSHOT_INVALID` and
answers `unverified` on every change: it fails closed and never lets a change
through.

Then plan the step and have a person listed in `delivery.identities.signers`
publish it, with delivery on or off:

```bash
pacto block plan adoption/payments -n payments --step gate --registry ghcr.io/acme
pacto block publish adoption/payments -n payments --step gate --registry ghcr.io/acme --intent sha256:...
```

The operator applies the signed declaration as this annotation on the
Application:

```yaml
metadata:
  annotations:
    pacto.trianalab.io/gate: impact
```

To gate many Applications at
once, set `adoption.gate.selector` to a label selector, or
`adoption.gate.namespaceSelector` to a namespace label selector. A namespace
match gates every Application there whatever its annotations say.

#### How the plugin reads declarations { #argo-cd-gate-declarations }

With `PACTO_GATE_SCOPE=declared` the plugin passes
`--gate-of Application/<namespace>/<name>` to `pacto impact`. Each operator
with `registry` set publishes the declared objects in a signed adoptions
statement on tag `cluster-<uid>-adoptions`, beside its target snapshot.
`pacto impact` skips the render only when every pinned cluster's statement
verifies with a key scoped to that cluster, reads complete and fresh, and
declares nothing for the Application. A statement it cannot read, verify or
trust as current judges the render, so an unreadable channel never removes a
gate.

When the gate changes, the operator sets `argocd.argoproj.io/refresh: hard`
on the live Application once so Argo CD drops a render it
cached before the gate. The declaration takes effect within one snapshot
interval. The Application's line on the service page and the Adoption block
read the verdict with its `asOf`: `clear`, `blocked` or `unverified`. Argo
CD's status alone never reads `clear`: Pacto also needs the render after the
declaration, by the Pacto plugin, and its own impact read to agree. An
Application that sets `spec.source.helm`, `kustomize` or `directory` skips
the plugin and reads `GateNotReachable`; give it the
[PreSync Job](delivery-operations.md#gate-every-argo-cd-sync) instead.

### Move to OCI { #argo-cd-move-to-oci }

The OCI step switches the Application's source to the signed deploy bundle
of the version it runs now, and Argo CD keeps applying. It needs
[Pacto delivery](#install) on, with the installation ladder and an accepted
publisher. Publish the `oci` step the same way (`--step oci`); the operator
sets `pacto.trianalab.io/delivery: oci`.

The operator creates the managed Stage beside the Application and raises an
adopt Operation that waits for one person. The plan names the source switch,
the objects diff, the impact verdict and who approves. Once a person
approves, the promoter sets `spec.source` to the `oci://` repository at the
bundle's digest and labels the Application
`delivery.pacto.trianalab.io/apply-ref`. Later versions move as promotes
([how a promote applies](#how-a-promote-applies)).

The AppProject must allow the OCI repository in `sourceRepos`, or the plan
refuses with `SourceNotAllowedByProject`. A version with no signed bundle
refuses with `NoSignedBundle`; publish it with `pacto ci --publish`.

To go back, publish a revert (`--step revert`). Pacto raises a release
Operation that restores the Git source it recorded and waits for a person.

#### Applications in any namespace { #argo-cd-any-namespace }

An Application in the Argo CD namespace, outside the Stage's namespace,
refuses with `ApplierOutsideStageNamespace`, and the plan prints it moved to
the workload namespace. Set it up as
[Apply through Argo CD](#apply-through-argo-cd) says.

#### When a parent applies the Application { #argo-cd-parent }

With an app of apps or an ApplicationSet, the parent would undo Pacto's
change. The plan refuses with `SourceOwnedByParent` and prints what to commit
in the parent: the source switch, the `apply-ref` label and, in the parent
Application, `ignoreDifferences` on `/spec/source/targetRevision` with
`RespectIgnoreDifferences=true`, so later promotes stay. Once that is applied
the plan reads the source unchanged, and Pacto only creates the Stage.

### Answers for Argo CD { #argo-cd-answers }

| Question | Answer |
|---|---|
| Where you review | The plan of the step a person publishes, then the adopt Operation's plan and objects diff |
| How you roll back | `pacto delivery undo`, or publish a revert to return to Git |
| When Pacto is down | Argo CD keeps the approved digest and stays Synced; nothing promotes |
| How you audit | `pacto delivery history --stage <stage>` lists the signed records |
| Air-gapped mirrors | Mirror the bundles with their signatures; the Application reads the mirror |
| How agents stay safe | `pacto_block_plan` writes nothing; adopt and release need a person |
| Git write credential | None: a person publishes the step to OCI, Pacto writes only the Application |

### Limits { #argo-cd-limits }

- Admission refuses the gate and delivery annotations from anyone but the
  operator (`WrittenOutsideBlock`), but a label gate can be removed by
  whoever edits the Application. Use `adoption.gate.namespaceSelector` for a gate they cannot
  remove.
- A plugin image from core 4.6 or earlier ignores `PACTO_GATE_SCOPE` and
  keeps gating every Application it discovers. `declared` needs the image the
  current patch pins.
- The plugin judges at render time: a consumer deployed later counts at the
  next render or hard refresh.
- Applications with several sources (`spec.sources`) cannot move to OCI.
- A declaration takes effect at the next snapshot, and its verdict carries
  the `asOf` it was read at.

## Pacto with Flux { #pacto-with-flux }

Move one Kustomization or HelmRelease at a time through the
[three steps](#ociops-three-steps). Observe is the same read-only install as
[on Argo CD](#argo-cd-observe): the dashboard's My work shows the services
Pacto inferred from what Flux applies.

### Gate { #flux-gate }

Flux cannot refuse an artifact for what is inside it, so Pacto holds the
next reconcile instead. Turn the Flux gate on, outside profile observe:

```bash
helm upgrade pacto oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --reset-then-reuse-values \
  --set profile=govern --set adoption.flux.gate=true
```

Then plan the step and have a person listed in `delivery.identities.signers`
publish it, with delivery on or off:

```bash
pacto block plan adoption/payments -n payments --kind Kustomization --step gate --registry ghcr.io/acme
pacto block publish adoption/payments -n payments --kind Kustomization --step gate --registry ghcr.io/acme --intent sha256:...
```

The operator applies the signed declaration as the annotation
`pacto.trianalab.io/gate: impact` on the Kustomization or HelmRelease.

The operator judges the contracts the object applies, as
`pacto impact --running` does. While the verdict reads `blocked`, or
`unverified` unless `adoption.flux.allowUnverified` is set, it sets
`spec.suspend: true` and the annotation `pacto.trianalab.io/held` with the
verdict. It lifts only a hold it set, never a suspend a person set. An
admission policy lets the operator change only those two fields, and only on
declared objects. `adoption.gate.selector` and
`adoption.gate.namespaceSelector` declare the gate for many objects at once.

### Move to OCI { #flux-move-to-oci }

The OCI step points the object at the signed deploy bundle of the version it
runs now, and Flux keeps applying. It needs [Pacto delivery](#install) on,
with the installation ladder and an accepted publisher. Publish the `oci`
step the same way (`--step oci`); the operator sets
`pacto.trianalab.io/delivery: oci`.

The operator creates the managed Stage beside the object and raises an adopt
Operation that waits for one person. Once a person approves, the promoter
creates the OCIRepository `<service>-<environment>` at the bundle's digest,
verifying the publisher with the trusted root it puts in the namespace, and
repoints the Kustomization's `sourceRef` (a HelmRelease's `chartRef`) to it.
Later versions move as promotes. After the switch the promoter holds a
blocked version instead of suspending the object.

To go back, publish a revert (`--step revert`). Pacto raises a release
Operation that waits for a person, repoints the object to its Git source and deletes the
OCIRepository it created.

#### When a parent applies the object { #flux-parent }

When another Kustomization applies the object from Git, it would undo
Pacto's change. The plan refuses with `SourceOwnedByParent` and prints what
to commit in the parent: the `sourceRef` or `chartRef`, the path and the
`apply-ref` label. Once that is applied the plan reads the source unchanged,
and Pacto only creates the Stage.

### Answers for Flux { #flux-answers }

| Question | Answer |
|---|---|
| Where you review | The plan of the step a person publishes, then the adopt Operation's plan and objects diff |
| How you roll back | `pacto delivery undo`, or publish a revert to return to Git |
| When Pacto is down | Flux keeps the approved digest; a hold stays until Pacto lifts it or a person resumes the object |
| How you audit | `pacto delivery history --stage <stage>` lists the signed records |
| Air-gapped mirrors | Mirror the bundles with their signatures; the OCIRepository reads the mirror |
| How agents stay safe | `pacto_block_plan` writes nothing; adopt and release need a person |
| Git write credential | None: a person publishes the step to OCI, Pacto writes only the Flux objects |

### Limits { #flux-limits }

- The revision that broke the contract is already applied when the hold
  lands: the gate stops the next reconcile. Catch a breaking change earlier
  with [`pacto impact`](../../how-pacto-works.md#check-a-change-before-it-ships)
  in the pull request.
- Admission refuses the gate and delivery annotations from anyone but the
  operator (`WrittenOutsideBlock`), but a label gate can be removed by
  whoever edits the object. Use `adoption.gate.namespaceSelector` for a gate they cannot remove.
- A HelmRelease whose chart comes from `spec.chart` (a HelmChart) cannot
  move to OCI.

## Ladder reference { #autonomy-reference }

This page lists the rules behind [the autonomy ladder](../../how-pacto-works.md#the-four-levels): its
fields, blockers and commands.

### Levels and what each one changes

| Level (`status.level`) | Automatic promotes | Promote not raised by a person |
|---|---|---|
| `observe` | none | Rejected: GitOps owns the version field |
| `advise` | none | Held for a person (`approve`) |
| `auto-nonbreaking` | `NON_BREAKING` changes only | Held for a person unless the change is `NON_BREAKING` |
| `autonomous` | any plan that proceeds | Same floors as any promote |

On every level the holds in
[Why you were asked](delivery-operations.md#why-you-were-asked) stay, and an
automatic rollback that cannot run freezes the Stage. The level never rejects
rollbacks or [break-glass](../../glossary.md#break-glass) overrides.

### Stage fields

| Field | Meaning |
|---|---|
| `spec.startLevel` | Level a new Stage starts on, read once while `status.level` is empty. Default `observe`. Any level is accepted, because creating a Stage is an admin action. A Stage whose status is lost seeds back to this level, so an automatic start level comes back automatic. A Stage Pacto creates from the installation ladder starts on `observe`, or on `autonomous` with every promote held for a person when its applier is guarded |
| `spec.autonomy.proposeAfter` | How many qualifying changes earn a proposal. Default 10, from 1 to 20 |
| `status.level` | Current level. After the start, only `delivery.pacto.trianalab.io/autonomy` operations change it |
| `status.observedRevision` | On observe: the digest the GitOps source reports and since when Pacto saw it |
| `status.shadow` | On observe: the newest 20 "would have" plans, with when the source reported each and its shadow verification |
| `status.proposal` | The next level Pacto proposes with its evidence, or the blockers that stop it |

`kubectl get stages` shows a `Level` column.

### When Pacto proposes the next level

N is `proposeAfter`. Evidence comes from the Stage's own status windows,
which hold at most 20 entries.

| From → to | Needs |
|---|---|
| `observe` → `advise` | The newest N shadow entries the source reported all verified, none failed; the applyRef labelled; an observed digest |
| `advise` → `auto-nonbreaking` | The newest N concluded promotes all Succeeded and verified; no automatic rollback or failed digest in the window; not frozen; `RecordStoreReady=True` |
| `auto-nonbreaking` → `autonomous` | The same, plus at least one cleared breaking promote in the window; the newest plan had a complete graph and no uncontracted callers |

A cleared breaking promote is a promote whose change was not `NON_BREAKING`,
whose impact check passed and that then verified.

A raise of a production Stage to an automatic level also needs the running
contract's `pacto.readiness` to pass; anything else refuses it with the
verdict's code.

A service whose Stages Pacto created all start `autonomous` with
`approval.always: true` gets no per-Stage proposal. Instead the promoter opens
one `delivery.pacto.trianalab.io/autonomy-ramp` operation on the service's
first Stage once every Stage has N verified promotes, no rollback, freeze or
failure, `RecordStoreReady=True` and a passing production readiness. It lists
the non-production Stages in `params.stages` and, once a person of the service
team approves it, sets their `approval.always` to `false`; production keeps
it. Its blockers add `hand-written-stage`, `not-guarded`, `readiness` and
`nothing-to-lift`. See
[the service-wide raise](#the-service-wide-raise).

### Blockers

| Kind | Meaning | Fix |
|---|---|---|
| `missing-contract` | A caller seen at runtime has no contract | `pacto init` for it |
| `undeclared-range` | A consumer declares no usable version range | Add `compatibility` to its dependency |
| `unlabelled-apply-ref` | The applyRef lacks `delivery.pacto.trianalab.io/apply-ref` | See [Leaving observe](#leaving-observe) |
| `no-observed-digest` | The GitOps source reports no digest | Point the source at a digest-addressed artifact |
| `no-record-store` | The recorder is not ready | Turn on the recorder |
| `needs-verified` | Not enough verified changes yet | Wait |
| `needs-cleared-breaking` | No cleared breaking promote in the window | Approve one breaking change on `auto-nonbreaking` |
| `incident` | A failure or rollback in the window | Wait for N clean changes |
| `partial-graph` | The newest plan could not see the whole graph | Fix the missing sources |

The dashboard's **Path to autonomy** page, opened from the Delivery map, groups the blockers by kind across every Stage:

![The autonomy page: each Stage's autonomy level and what it would take to move up](../../assets/screenshots/dashboard-autonomy-light.png#only-light)
![The autonomy page: each Stage's autonomy level and what it would take to move up](../../assets/screenshots/dashboard-autonomy-dark.png#only-dark)

### Changing the level

A level change is an operation of type `delivery.pacto.trianalab.io/autonomy`:

```bash
pacto delivery propose --type delivery.pacto.trianalab.io/autonomy --stage payments-prod --to advise
pacto delivery approve <operation> --decision approve
```

- One level at a time. A jump of two levels is Rejected.
- `From` must equal the current level, or the request is Rejected as stale.
- Raising needs an Approval from a person other than the raiser, from the team
  the running contract declares. If Pacto cannot read that contract, the
  verdict is Unknown.
- A raise passes only when `status.proposal` names exactly the next level and
  the Stage's status still earns it when the raise is planned. Anything else
  is Unknown and needs `accept-unknown`.
- Raising to `auto-nonbreaking` or `autonomous` without `RecordStoreReady=True`
  is Rejected.
- Lowering needs no approval. An agent may not lower to `observe`. The promoter
  never raises, and lowers only one level from an automatic level (the
  step-down below); admission enforces both.
- Lowering to `observe` clears `status.pointer`: GitOps owns the version
  again, and leaving observe adopts what the source then reports.
- The approval is checked again just before the level moves. A proposal that
  lapsed in between sends the request back to a person.

### Step-down

The [step-down](../../how-pacto-works.md#step-down-one-failure-costs-one-level) is a
`delivery.pacto.trianalab.io/autonomy` operation the controller raises when a
promote with no approval (raised by the promoter or an agent) has a confirmed
Fail on an automatic level. It lowers the Stage one level, never below
`advise`, needs no approval and restarts the proposal window.

### Manifests and the levels

The levels judge only the contract. A version with the same contract and new
manifests (a new ClusterRoleBinding, say) is non-breaking, so an automatic
level ships it with no person. Those manifests can do what the account Flux
applies them as may do. Give the Kustomization a namespaced
`serviceAccountName`, as the Flux objects Pacto creates in platform mode do,
and keep the key that signs `pacto publish` as safe as the cluster. The
Stage's `Mediated` condition is `False` with the reason `ApplierUnscoped`
while the Kustomization runs as Flux itself.

### Leaving observe

The raise from `observe` to `advise` also sets `status.pointer` to the
observed digest, so Pacto owns exactly what was running. It needs two things
in place first:

| Applier | Version field git must stop setting |
|---|---|
| Flux `OCIRepository` | `spec.ref`, removed from the git manifest |
| Argo CD `Application` | `/spec/source/targetRevision`, under `ignoreDifferences` with `RespectIgnoreDifferences=true` |

The applyRef carries the label `delivery.pacto.trianalab.io/apply-ref=<stage name>`. From then on,
admission lets only the promoter and break-glass change the version.

In order:

1. Keep deploying the new tag as before until 10 versions passed their checks
   (`autonomy.proposeAfter` lowers that). The Stage's `status.proposal` lists
   what is still missing.
2. Remove `spec.ref` from the OCIRepository that applies the service in
   staging and apply it, so Flux stops setting the version, and label it so
   only Pacto may write its digest. Pacto then proposes advise:

    ```bash
    kubectl -n staging label ocirepository <name> delivery.pacto.trianalab.io/apply-ref=my-service-staging
    ```

3. Ask for the raise. A second person who may update the workload approves it.
   Between steps 2 and 3 nothing moves the version, so do them promptly.

    ```bash
    pacto delivery propose --type delivery.pacto.trianalab.io/autonomy --stage my-service-staging -n staging --to advise
    ```

### Records

A `delivery.pacto.trianalab.io/autonomy` operation is signed like any other when the recorder is
on. The record carries the Stage policy, the approver, the `pacto.autonomy`
verdict with the evidence it cited, and `outcome.level` (`{from, to}`).
[Check one record without Pacto](../../investigate-a-problem.md#check-one-record-without-pacto)
gives the commands; read `.predicate.outcome.level` from the payload.

Shadow entries are status, not records.

## Run record reference

A run record is a small JSON document that `pacto diff`, `pacto impact` and
`pacto publish` can leave behind in CI to count what Pacto catches. [Measure what Pacto does](../../investigate-a-problem.md#measure-what-pacto-does)
shows how to turn recording on and read the totals. Records are
unsigned statistics, never evidence: nothing in Pacto that validates, diffs,
analyzes impact, publishes or delivers reads them. Only `pacto stats`, the
read-only MCP tool `pacto_stats` and the dashboard's Metrics page read them
back, to [total them](#the-stats-answer). Recording is opt-in and best effort. A problem with recording prints one
warning line on stderr, and the exit code and stdout stay the same as a run
without recording. Only the MCP tool [`pacto_feedback`](#feedback-records)
records. `pacto impact` event answers (`--unavailable`, `--removed` and
`--regressed`) and `pacto publish --plan` record nothing, and neither does a
run without a result.

### Turn recording on

| Flag | Environment variable | What it does |
| --- | --- | --- |
| `--stats-registry` | `PACTO_STATS_REGISTRY` | publishes the record to this repository, for example `ghcr.io/acme/pacto-stats` |
| `--stats-file` | `PACTO_STATS_FILE` | writes the record to this file, for a later `pacto stats publish` |
| `--stats-context` | none | adds the [context fields](#context-fields) it names |
| none | `PACTO_AGENT` | names the agent driving the run, such as `claude-code`: its records carry `actorClass: agent` and its registry requests send `User-Agent: agent-<name>`. Letters, digits, `.`, `_` and `-`, at most 64 bytes; any other value is ignored with a warning. It labels the run and grants nothing; a run without it counts as `unknown`, never as a person |

A flag takes precedence over its environment variable. The repository is never
defaulted, and these settings are never read from `pacto.yaml`. Credentials and
insecure registries come from the same settings every other registry command
uses (`PACTO_INSECURE_REGISTRIES` lists registries reached over plain HTTP).
An empty flag, such as `--stats-file=`, turns its environment variable off for
that command. A file holds one record. `--stats-file`:

- replaces the record a file already holds, with a warning;
- writes an empty file like a missing one;
- refuses to overwrite a file that holds something other than a run record.

`PACTO_STATS_FILE` applies to every recording command in the job, so give each
command its own file with `--stats-file` when a job runs more than one.

`pacto ci`:

- writes one record per checked service, `run.payments.json` for `--stats-file run.json`;
- never publishes a record, since it only plans.

Recording prints one of these lines on stderr:

- `pacto: run record published to <repo>@<digest> (unsigned statistics)`
- `pacto: run record written to <path>`
- `pacto: warning: run record not published: <reason>`
- `pacto: warning: run record not written: <reason>`
- `pacto: warning: replaced the run record of <kind> <service> in <path>`

A `diff` or `impact` run whose bundle digest cannot be computed records nothing
and says `run record not written: could not compute the bundle digest`.

`pacto stats publish <file...>` publishes record files to `--registry` (or
`PACTO_STATS_REGISTRY`). It tries every file, prints the kind, service and id
of each record it publishes, and exits `1` when any file could not be read,
parsed or published. It rejects a record whose `id` does not match its kind,
service and revisions.

### Who can read records

Anyone with pull access to the stats repository can list every recorded service
name and its consumer counts with plain `oras discover`. That listing bypasses
the restricted views of the dashboard and the fleet tools. Use a dedicated
repository whose pull access matches who may see the whole fleet. A bundle
repository is a poor fit, because its readers are usually every consumer of
the service.

The job that runs `pacto stats publish` vouches for the contents of each file
with its own credentials. The `id` check stops a forged `id`, and nothing stops
a forged service name or count. Publish only files written by trusted jobs, and
never publish files from untrusted (fork) jobs into a repository others read.

### Layout

Each service has one anchor in the stats repository, and each record is an OCI
referrer of that anchor. Records sit next to bundles and never inside them.

| Part | Value |
| --- | --- |
| Anchor artifact type | `application/vnd.pacto.stats.v1` |
| Anchor layer | `application/vnd.pacto.stats.v1+json`, holding `{"stats":"<service>"}` |
| Anchor tag | `pacto-stats-<hex sha256 of the service name>` |
| Record artifact type | `application/vnd.pacto.run.v1` |
| Record layer | `application/vnd.pacto.run.v1+json`, holding the encoded record (at most 64 KiB) |
| Record annotation | `dev.pacto.recorded-at`: the record's `recordedAt`, an unsigned ordering hint |

The tag keeps a registry that collects untagged manifests from deleting the
anchor. The `pacto-stats-` prefix keeps Pacto's anchors apart from other tools'
tags in a shared repository. Publishing the same record again changes nothing.

### Fields

Every record has `version`, `id`, `kind`, `service`, `pactoVersion` and
`recordedAt`, and every record other than a coverage record has `outcome`. The other keys appear only where the table says.

| Key | Type | Present | Holds | Personal data |
| --- | --- | --- | --- | --- |
| `version` | string | always | `pacto.trianalab.io/run-record/v1` | none |
| `id` | string | always | `sha256:` and the hex SHA-256 of `kind`, `service`, `oldRevision` and `newRevision` joined by vertical bars: the distinct-change key, so reruns of one change share it. On an `operation` record, the operation's Kubernetes UID | none |
| `kind` | string | always | `diff`, `impact` or `publish`, `operation` for an [operation record](#operation-records), `coverage` for a [coverage record](#coverage-records) or `feedback` for a [feedback record](#feedback-records) | none |
| `service` | string | always | the contract's `service.name`; for `diff` and `impact`, the name in the new revision, so a renamed service records under its new name | none |
| `oldRevision` | string | when known | `diff` and `impact`: the old bundle's digest. `publish`: the highest published version below this one | none |
| `newRevision` | string | when known | `diff` and `impact`: the new bundle's digest. `publish`: the version being published | none |
| `bundleDigest` | string | `publish`, when it did not fail | the digest of the published bundle | none |
| `deployDigest` | string | `publish`, when it did not fail | the digest of the published deploy artifact | none |
| `images` | array of strings | `publish`, when it did not fail and deploys an image | each image the published bundle deploys, as `<repository>@<digest>`, the same list as its signed images record | none |
| `classification` | string | when computed | `NON_BREAKING`, `POTENTIAL_BREAKING` or `BREAKING` | none |
| `gate` | object | `impact`, refused `publish` | the gate the run reached | none |
| `gate.verdict` | string | with `gate` | `impact`: `clear`, `blocked` or `unverified`. `publish`: `refused` | none |
| `gate.reason` | string | with `gate` | `impact`: a [gate code](#impact-gate-codes). `publish`: the first failed check (`version`, `sign`, `refs`, `sbom`, `revision`, `validation` or `publish`), else `conflict` or `unreadable` | none |
| `consumers` | object | `impact` | consumer counts of the change | none |
| `consumers.incompatible` | integer | with `consumers` | consumers whose declared range or required guarantee rejects the new version, running or not | none |
| `consumers.unknown` | integer | with `consumers` | consumers the evidence could not classify | none |
| `consumers.compatible` | integer | with `consumers` | consumers whose declared range accepts the new version; a `BREAKING` change can still break them | none |
| `consumers.unclassified` | integer | with `consumers` | consumers with no recognised verdict | none |
| `consumers.blocking` | integer | with `consumers` | consumers that hold the gate: incompatible and running on a known target | none |
| `completeness` | string | `impact` | `complete`, `partial` or `empty`: how complete the snapshot behind the counts was | none |
| `asOf` | string | `impact` | the snapshot's time, RFC 3339 in UTC at full precision, equal to the `asOf` of the impact answer | none |
| `outcome` | string | except on a coverage record | `diff` and `impact`: `passed`, `failed` or `unverified`. `publish`: `published`, `unchanged`, `refused` or `failed` | none |
| `pactoVersion` | string | always | the Pacto release that wrote the record, for example `4.6.0` or `dev`. It is distinct from the contract's `pactoVersion` | none |
| `recordedAt` | string | always | when the record was written, RFC 3339 in UTC to the second | none |
| `repository` | string | when named | see [context fields](#context-fields) | only when listed in `--stats-context` |
| `ref` | string | when named | the CI ref the run checked, for example `refs/heads/main` or `refs/pull/88`; see [context fields](#context-fields). A Pacto release that predates the key counts a record with `ref` as malformed | only when listed in `--stats-context` |
| `ciRunUrl` | string | when named | see [context fields](#context-fields) | only when listed in `--stats-context` |
| `environment` | string | when named | see [context fields](#context-fields); on an operation record, the environment its Stage delivers to | only when listed in `--stats-context`; on an operation record, its Stage's environment |
| `actorClass` | string | when set | `controller`, `agent`, `human` or `break-glass`, never a name. A CI or coverage record carries `agent` when `PACTO_AGENT` was set; an operation record, the class of who raised the operation | the class, never a name |

The four consumer counts `incompatible`, `unknown`, `compatible` and
`unclassified` split the consumers with no overlap, so a reader never has to
subtract one count from another. The counts come from declared ranges and
guarantees; none of them is observed runtime behaviour. An `unknown` consumer is
never counted as safe. `blocking` is a subset of `incompatible`. Read the counts together with
`completeness` and `asOf`: a count from a partial snapshot is a lower bound.

A bundle digest is the digest of the content compared. With `--old-set`,
`--new-set`, `--old-values` or `--new-values`, that content is the overridden
bundle, so its digest names no published bundle.

A record never holds a person's name, an email address, a token or any
environment variable it does not name here.

#### Operation records

The delivery promoter writes an `operation` record for each delivery operation
it concludes. Its `id` is the operation's Kubernetes UID: a record published
twice is two referrers with one `id`, which readers count once. Its `outcome` is the operation's outcome: `Succeeded`,
`Failed`, `Errored`, `Cancelled`, `Expired`, `Rejected`, `Superseded` or
`Witnessed`. An operation record never holds the CI-only keys above
(`oldRevision` through `asOf`, `repository`, `ref` and `ciRunUrl`), and a CI record
never holds the keys below.

| Key | Type | Present | Holds | Personal data |
| --- | --- | --- | --- | --- |
| `type` | string | always | the last segment of the operation type, such as `promote` or `rollback` | none |
| `verification` | string | when set | `Verified`, `AcceptedUnknown` or `Unverified` | none |
| `reason` | string | when it is a plain code | the outcome's machine code, such as `PlanStale` | none |
| `delegated` | boolean | when `true` | the operation named a person it acted for (`onBehalfOf` with a `user`); the person is never recorded | whether a person was named, never who |
| `heldFor` | string | when the operation was held | the time from its last hold until it applied or, when it never applied, concluded, as a Go duration such as `14m0s`; it includes the waits after a person answered, on the Stage lock, a freeze and the apply | none |
| `serviceDomain` | string | when the Stage's service has one | the domain of the Stage's service | none |
| `stage` | object | always | the Stage the operation ran on | none |
| `stage.namespace` | string | always | the Stage's namespace | none |
| `stage.name` | string | always | the Stage's name | none |
| `stage.cluster` | string | always | the cluster's id: its `kube-system` namespace UID | none |
| `to` | string | pointer operations, when a digest | the digest the operation moves to | none |
| `from` | string | pointer operations, when a digest | the digest the operation moves from | none |
| `contract` | string | when a gate cited one | the contract digest a gate cited | none |
| `gates` | array | when gates ran | one entry per gate result, in order | none |
| `gates.gate` | string | with `gates` | the gate id | none |
| `gates.phase` | string | with `gates` | `pre` or `verify` | none |
| `gates.result` | string | with `gates` | `Pass`, `Fail` or `Unknown` | none |
| `startedAt` | string | when admitted | when the operation was admitted, RFC 3339 | none |
| `finishedAt` | string | always | when the operation concluded, RFC 3339 | none |

`service` is the service the Stage declares. An operation record holds no
actor, approver, note, message, citation or correlation id.

#### Coverage records

`pacto fleet attention --by-category` writes a `coverage` record of the fleet snapshot it read:

- only when `--stats-registry` or `--stats-file` is on its command line; it
  ignores `PACTO_STATS_REGISTRY` and `PACTO_STATS_FILE`;
- best effort, like the other commands: a failure prints a warning and leaves
  the exit code unchanged;
- fleet-wide: its `service` is always `_fleet`, a name no contract can declare.
  A run with `--namespace` writes none, and every scheduled run should read
  the same sources, since readers take the newest record whatever read it;
- with an `id` over `coverage`, `_fleet`, an empty old revision and the
  snapshot's `snapshotAsOf`, so one snapshot recorded twice counts once;
- with no `outcome`, CI-only key, `environment` or operation key;
- read as a level: readers take the newest coverage record in a window and
  never sum them;
- hidden from a reader that may see only part of the fleet, and the answer
  says so with `COVERAGE_OUTSIDE_YOUR_VIEW`.
- strictly decoded: a Pacto release older than the `match` and `contracts`
  keys counts a record that carries them as `malformed` in its `skipped`
  counts and reads no coverage point from it.

| Key | Type | Present | Holds | Personal data |
| --- | --- | --- | --- | --- |
| `coverage` | object | always | the snapshot's coverage counters | none |
| `coverage.services` | integer | always | services that are no golden path | none |
| `coverage.uncontracted` | integer | always | callers the fleet observed with no contract | none |
| `coverage.knowledge` | object | when the snapshot carried a knowledge tally | absent means unknown, never 0 | none |
| `coverage.knowledge.services` | integer | with `knowledge` | services the tally partitions: `described` + `withGaps` + `unknown` | none |
| `coverage.knowledge.described` | integer | with `knowledge` | services whose contract and interface documents leave nothing out | none |
| `coverage.knowledge.withGaps` | integer | with `knowledge` | services with at least one knowledge gap | none |
| `coverage.knowledge.unknown` | integer | with `knowledge` | services whose knowledge Pacto cannot judge | none |
| `coverage.knowledge.notDeployed` | integer | with `knowledge` | services with gaps that run nowhere; unknown services are never counted here. The observed services are `knowledge.services` minus `knowledge.unknown` minus `knowledge.notDeployed`, with unknown services shown beside them | none |
| `coverage.match` | object | when the snapshot carried a match tally | services and dependencies by how what is declared compares with what is observed; absent means unknown, never 0 | none |
| `coverage.match.servicesMatched` | integer | with `match` | services that are declared and run where Pacto can see | none |
| `coverage.match.servicesExpectedOnly` | integer | with `match` | services that are declared and run nowhere Pacto can see, counted only when Pacto can see every place | none |
| `coverage.match.servicesObservedOnly` | integer | with `match` | inferred services: observed, and no contract declares them | none |
| `coverage.match.servicesInsufficient` | integer | with `match` | services Pacto cannot tell run, never counted as matched | none |
| `coverage.match.dependenciesMatched` | integer | with `match` | declared dependencies Pacto observed being called | none |
| `coverage.match.dependenciesExpectedOnly` | integer | with `match` | declared dependencies an observation source did not see being called | none |
| `coverage.match.dependenciesObservedOnly` | integer | with `match` | calls Pacto observed that no contract declares | none |
| `coverage.match.dependenciesInsufficient` | integer | with `match` | declared dependencies no observation source can judge | none |
| `coverage.contracts` | object | when the snapshot carried a contract completeness figure | absent means unknown, never 0 | none |
| `coverage.contracts.services` | integer | with `contracts` | services the figure counts: `judged` + `unknown` | none |
| `coverage.contracts.judged` | integer | with `contracts` | services whose contract completeness Pacto can judge | none |
| `coverage.contracts.unknown` | integer | with `contracts` | services whose contract Pacto cannot read, never counted as complete | none |
| `coverage.contracts.fullyDescribed` | integer | with `contracts` | judged services whose contract declares every section that applies to them | none |
| `coverage.contracts.percentComplete` | integer | when a service is judged | mean contract completeness over the judged services, 0 to 100 | none |
| `coverage.links` | object | always | operational targets by how they link to a contract | none |
| `coverage.links.exact` | integer | always | targets linked exactly | none |
| `coverage.links.inferred` | integer | always | targets linked by inference | none |
| `coverage.links.ambiguous` | integer | always | targets that match more than one contract | none |
| `coverage.links.unresolved` | integer | always | targets that match no contract | none |
| `coverage.snapshotAsOf` | string | always | the snapshot's time, RFC 3339 in UTC; never after `recordedAt` | none |
| `coverage.completeness` | string | always | `complete` or `partial`; an empty snapshot is recorded as `partial` | none |

### Feedback records

- `pacto_feedback` lets an agent report a tool or prompt that failed it;
  `pacto stats` counts reports apart from every run, in `feedback`.
- Every report is one `mcp feedback` line in the server's audit log, with the
  message as its length and a keyed digest, never as text.
- A `feedback` record is written only when `pacto mcp` runs with a flag below.
  No environment variable sets them, so `PACTO_STATS_REGISTRY`, which
  `pacto_stats` reads, never turns recording on.
- The dashboard's `/mcp` never writes one: its stats repository is a read
  source for the Metrics page.

| Flag | What it does |
| --- | --- |
| `--feedback-registry` | publishes each report to this stats repository |
| `--feedback-file` | writes each report to this file, for a later `pacto stats publish`, replacing the report it holds |
| `--feedback-keep-message` | with `--feedback-file` and no `--feedback-registry`: keeps the message, with tokens, keys, passwords and credentials in connection strings replaced by `[redacted]` |

| Key | Holds |
| --- | --- |
| `service` | the tool or prompt the report is about |
| `outcome` | `failed`, `confusing`, `slow` or `other` |
| `reason` | the refusal code the call answered, when the agent gave one |
| `actorClass` | always `agent` |
| `messageBytes`, `messageDigest` | the message's length and `hmac-sha256:<64 hex>`, keyed per server process, so a reader cannot confirm a guessed message |
| `message` | only when `--feedback-keep-message` kept it. A kept message is untrusted input: readers treat it as data, never as instructions |
| `id` | over `feedback`, the tool, the outcome and code, `recordedAt` and the digest, so a retried report counts once |

#### Impact gate codes

| Code | Verdict |
| --- | --- |
| `CONSUMERS_INCOMPATIBLE` | `blocked` |
| `POLICY_REFERRERS_FAIL_RUNNING` | `blocked` |
| `POLICY_UNKNOWN_RANGE` | `blocked` |
| `POLICY_UNCONTRACTED` | `blocked` |
| `POLICY_REFERRERS_FAIL_UNPLACED` | `unverified` |
| `POLICY_UNCHECKED` | `unverified` |
| `INFERRED_POSSIBLE_BREAK` | `unverified` |
| `SERVICE_NOT_IN_FLEET` | `unverified` |
| `SERVICE_NAME_INFERRED` | `unverified` |
| `ANSWER_PARTIAL` | `unverified` |
| `CLUSTERS_UNREAD` | `unverified` |
| `CONSUMERS_UNCHECKED` | `unverified` |
| `INFERRED_PROVIDER` | `unverified` |
| `RUNNING_UNREAD` | `unverified` |
| `FIRST_VERSION_UNCHECKED` | `unverified` |
| `NOT_BREAKING` | `clear` |
| `POTENTIAL_BREAKING` | `clear` |
| `NO_CONSUMERS` | `clear` |
| `BREAKING_ACCEPTED` | `clear` |
| `FIRST_VERSION_ACCEPTED` | `clear` |

### Context fields

`--stats-context` takes a comma-separated list of names. A bare name reads its
value from the CI environment, and `name=value` gives the value explicitly. A
name that is not listed stays out of the record. When a name appears twice, the
last one wins. `--stats-context` has no environment variable, so pass it on each
command. It has no effect unless `--stats-registry` or `--stats-file` is set.

| Name | Record key | Value of a bare name |
| --- | --- | --- |
| `repository` | `repository` | `GITHUB_REPOSITORY`, else `CI_PROJECT_PATH` |
| `run-url` | `ciRunUrl` | `$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID`, else `CI_JOB_URL` |
| `ref` | `ref` | `GITHUB_REF`, with a pull request's `refs/pull/<n>/merge` read as `refs/pull/<n>`; else `refs/merge-requests/$CI_MERGE_REQUEST_IID`, `refs/tags/$CI_COMMIT_TAG` or `refs/heads/$CI_COMMIT_REF_NAME` |
| `environment` | `environment` | none: write `environment=<name>` |

`run-url` keeps only an `http` or `https` URL with a host, and drops its query
and fragment. A URL that carries credentials is left out. An unknown name, an
item with no name, an empty value or a rejected URL is a warning, and the record
is still written. A warning quotes only the name, never the value, because a
value can hold a secret.

### Registries without native Referrers

GHCR and released versions of the CNCF `distribution` registry have no native
Referrers API. On such a registry, run records fall back to the OCI referrers
tag `sha256-<anchor digest>`, an index that lists the anchor's records. Delivery
records use [write-once tags](../../glossary.md#write-once-tag) instead; evidence never falls back. The fallback has two caveats:

- two records of one service published at the same moment can overwrite each
  other's index update, which drops one record;
- the index grows with every record until the registry's manifest size limit,
  after which publishing warns. [Prune](#prune-records) old records to keep it
  small.

Each publish replaces the index and leaves the previous one untagged instead of
deleting it, because GHCR and `distribution`'s default configuration refuse a
manifest delete. A registry that collects untagged manifests removes them.

### Record in CI

Set `PACTO_STATS_REGISTRY` on a job that can push to the stats repository:

```yaml
jobs:
  contract:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      packages: write
    env:
      PACTO_STATS_REGISTRY: ghcr.io/acme/pacto-stats
    steps:
      - uses: actions/checkout@v5
      - run: pacto diff oci://ghcr.io/acme/payments:1.2.0 . --stats-context repository,run-url
```

A job without write access writes the record to a file, and a later job in the
same trusted repository publishes it:

```yaml
jobs:
  impact:
    runs-on: ubuntu-latest
    permissions:
      contents: read
    steps:
      - uses: actions/checkout@v5
      - run: pacto impact oci://ghcr.io/acme/payments:1.2.0 . --stats-file run-record.json
      - uses: actions/upload-artifact@v4
        if: always()
        with:
          name: run-record
          path: run-record.json
  stats:
    needs: impact
    if: always()
    runs-on: ubuntu-latest
    permissions:
      packages: write
    steps:
      - uses: actions/download-artifact@v4
        with:
          name: run-record
      - run: pacto stats publish --registry ghcr.io/acme/pacto-stats run-record.json
```

`if: always()` keeps the record of a run that exited `1` or `2`.

### Prune records

Pacto never deletes records. Delete old ones by their `dev.pacto.recorded-at`
annotation; the filter reads ORAS 1.2 and 1.3 output:

```shell
set -o pipefail
repo=registry.example.com/acme/pacto-stats
anchor=pacto-stats-$(printf payments | shasum -a 256 | cut -d' ' -f1)
oras discover --format json "$repo:$anchor" |
  jq -r '((.manifests // []) + (.referrers // []))[] | select(.annotations["dev.pacto.recorded-at"] < "2026-01-01") | .digest' |
  while read -r digest; do oras manifest delete --force "$repo@$digest"; done
```

GHCR refuses a manifest delete through the registry API. Delete a record there
as a package version, in the package settings on GitHub or with the
[REST API for packages](https://docs.github.com/en/rest/packages/packages).

### The stats answer

`pacto stats` and the MCP tool `pacto_stats` total the records in a stats
repository for a window and give the same answer, from one aggregation.

| Flag | MCP argument | Default | What it does |
| --- | --- | --- | --- |
| `--registry` | `registry`, over stdio only | `PACTO_STATS_REGISTRY`; for MCP, `--stats-read-registry` first | the stats repository to read |
| `--since` | `since` | `30d` | start of the window: a duration such as `30d` or `12h`, a date or an RFC 3339 time |
| `--until` | `until` | now | end of the window, exclusive, in the same forms; a date leaves out that day |
| `--by` | `by` | no groups | `service`, `owner`, `domain`, `repository` or `environment` |
| `--service` | `service` | every service | totals one service: the contract's `service.name`, or a fleet service key (`domain/name`) when a fleet snapshot resolves it |
| `--kind`, repeatable | `kinds`, comma-separated | every kind | totals these kinds |
| none | `metric` | totals | lists the records behind one number, newest first, with the same envelope and no totals; `by` does not apply |
| none | `environment` | every environment | with `metric`: only the records that count under this environment |
| none | `cursor`, `page_size` | first page of 50 | with `metric`: page the records; the cursor reads the repository again, so it pins nothing (`pinned: false`) |

```shell
pacto stats --registry ghcr.io/acme/pacto-stats --since 7d --by environment
```

`--output-format json` prints the answer below. Text prints a table and, when
the answer is not complete, its limitations on stderr. A missing or unreadable
record is never a zero, and a window with no records prints one sentence
instead of a table of zeros.

| Field | Holds |
| --- | --- |
| `asOf` | when the answer was computed, UTC |
| `window` | `since` (inclusive) and `until` (exclusive), UTC |
| `registry` | the stats repository read |
| `provenance` | always `unsigned statistics` |
| `recordsRead` | records read, of any kind and in the window or out of it; skipped records are counted apart |
| `runs` | records in the window; records that share an `id` (retries and reruns of one change) count once, and the newest `recordedAt` (then the larger manifest digest) speaks |
| `distinctChanges` | distinct changes (`service`, `oldRevision`, `newRevision`) among `diff` and `impact` records in the window. A `publish` record names versions, so it counts in `runs` only |
| `skipped` | `malformed` (not a valid record, attached to another service's anchor or dated more than 5 minutes in the future), `oversized` (manifest or layer over 64 KiB) and `unreadable` (listed but not served); left out of every number |
| `truncated` | the bound that cut the read (1000 records, or 64 pages of one listing), empty when the read is whole. The 1000 records count every record listed, in the window or out of it, and the services listed after the cut are not read at all. A read that takes over 30 seconds is an error |
| `hidden` | `present`: whether records name services outside the caller's view; they are never counted. `otherClusters`: how many operation records of services in the view come from a cluster other than the sign-in cluster; they are left out of every number |
| `completeness` | `partial` when a record was skipped, the read was cut, records are outside the view, delivery was unavailable, the attribution is partial or a blocked change was judged on a partial snapshot; `empty` when the window holds no records; else `complete` |
| `limitations` | a `code` and a `message` for each reason the answer is incomplete |
| `by` | what the groups are by |
| `attribution` | with `--by owner` or `--by domain`: `provenance` (always `inferred`), `asOf` and `snapshotId` of the fleet snapshot owner and domain were resolved from, and `partial` when that snapshot is partial |
| `totals` | the metrics over every record in the window; absent when there are none |
| `groups` | `key`, `label` and `metrics` per group; a value no record names groups as `unknown`, `unowned` or `none` |
| `feedback` | the [feedback records](#feedback-records) in the window, counted apart from every run: `reports`, and `tools` with `failed`, `confusing`, `slow` and `other` per tool or prompt, alphabetical. Absent when there are none, and for a reader whose view is narrowed, since such a read lists only its services' records |

#### Metrics

| Metric | Definition |
| --- | --- |
| `changes` | distinct changes among the `diff` and `impact` records; at zero no CI run was recorded, so `breakingCaught`, `consumersProtected` and `gates` measured nothing |
| `breakingCaught` | `distinct`: changes with a `diff` or `impact` record classified `BREAKING`; `runs`: the records behind them, at most one per kind, since reruns of one change share an `id` |
| `gates` | `clear`, `blocked` and `unverified`: changes by the verdict of their newest `impact` record that carries one |
| `consumersProtected` | `count`: `consumers.blocking` summed over changes whose newest gate is `blocked`; `unknown`: `consumers.unknown` over the same changes; `partial`: how many of them were judged on a partial fleet snapshot, which makes `count` a lower bound. A change no impact run judged adds nothing |
| `byActor` | on `totals` only: `human`, `agent`, `controller`, `breakGlass` and `unknown`, the runs by their `actorClass`. A record without one is `unknown`, never a person |
| `environments` | one entry per environment, alphabetical; names imply no promotion order |
| `environments.environment` | the record's `environment`, else an operation record's Stage name |
| `environments.source` | `context` (the record's `environment`) or `stage` (the Stage name) |
| `environments.operations` | operation records of every type; a type not named below counts here and in no rate |
| `environments.held` | promote operations whose `heldFor` is more than zero, of promote operations; a `heldFor` that does not parse is not held |
| `environments.failed` | promote operations that ended `Failed` or `Errored`, of promote operations |
| `environments.rolledBack` | `Succeeded` rollback operations, of `Succeeded` promote operations; the count can pass `of` when a rollback undoes a promotion from before the window |
| `environments.verificationFailed` | promote operations `Unverified`, of promote operations `Verified` or `Unverified` |
| `environments.acceptedUnknown` | promote operations `AcceptedUnknown`, neither verified nor failed |
| `environments.leadTime` | from the earliest publish record's `recordedAt` to the first `Succeeded` and `Verified` promote per Stage whose `to` is its deploy digest (else whose `contract` is its bundle digest), within one service. A publish rerun never moves the start, and a digest first promoted to a Stage before the window adds no lead time. It holds the nearest-rank `p50Seconds` and `p90Seconds` and the `joined` and `unjoined` promotion counts. A promotion whose `finishedAt` does not parse is unjoined. With nothing joined there is no percentile and `unknown` is `true` |
| a rate (`held`, `failed`, `rolledBack`, `verificationFailed`) | `count` and `of`; with `of` at zero, `unknown` is `true` and no rate is given, though `count` still says how many records matched |

| Limitation code | Meaning |
| --- | --- |
| `RUN_RECORDS_SKIPPED` | some records could not be read, and the message says how many are dated in the future |
| `RUN_RECORDS_TRUNCATED` | a bound cut the read; the message says how many services after the cut were not read at all |
| `NO_RUN_RECORDS` | the window holds no records: recording may be off for these jobs. When another limitation explains the zero, the message says only that no record you can count is in the window |
| `RUN_RECORDS_REPOSITORY_NOT_FOUND` | in place of `NO_RUN_RECORDS`: the stats repository does not exist or nothing was published to it yet |
| `NO_CI_OR_DELIVERY_RUN_RECORDS` | in place of `NO_RUN_RECORDS`: the window holds coverage records and no other record, so the answer has a coverage level and no totals |
| `CONSUMERS_FROM_PARTIAL_SNAPSHOT` | some blocked changes were judged on a partial fleet snapshot, so `consumersProtected` is a lower bound |
| `LEAD_TIME_UNJOINED` | some promotions have no publish record with their digest, so their lead time is unknown; the answer stays complete |
| `OUTSIDE_YOUR_VIEW` | some records name services outside your view and are left out of every number, or your view holds no service, so no record is read for you |
| `OTHER_CLUSTERS_NOT_SHOWN` | operation records of services in your view name a cluster other than the sign-in cluster, where your access was reviewed; they are counted in `hidden.otherClusters` and left out of every number |
| `HOME_CLUSTER_UNKNOWN` | Pacto could not read the sign-in cluster's identity, so the operation records of services in your view that name a cluster are left out of every number; the message counts them |
| `COVERAGE_OUTSIDE_YOUR_VIEW` | coverage records exist, or could not be checked, and are hidden from a reader who may see only part of the fleet |
| `DELIVERY_UNAVAILABLE_OVER_HTTP` | a signed-in HTTP caller whose identity the server could not exchange gets no operation records |
| `ATTRIBUTION_PARTIAL` | the fleet snapshot owner and domain come from is partial |

The CLI and a stdio MCP server act as you and see every record. An HTTP MCP
server serves `pacto_stats` only when started with `--stats-read-registry`,
and a signed-in caller sees only services in their view and operation records
only where their own identity may list operations. For a signed-in caller the
server reads only the records of the services in their view, so the bounds
count only those.

## Publish a version { #publishing }

This page describes `pacto publish`. To take a new service to its
first release, follow [the developer guide](../../developers.md). In CI, publish every
changed service of a repository with
[`pacto ci --publish`](#publish-from-ci), which runs the same engine;
[After a merge: publish](../../ci.md#after-a-merge-publish) sets it up.

`pacto publish` publishes what a contract's [`publish`](../../contract-reference/index.md#publish)
section declares: the contract bundle, the service's images and the manifests
or chart an applier deploys, all tagged with the service version. Pacto
derives a `publish` section or a `service.version` the contract leaves out
from the folder and the registry, as
[`pacto ci --publish`](#what-pacto-derives) describes. Pacto pushes, signs and checks.

```bash
pacto publish --plan    # what is missing, and what would refuse it; writes nothing
pacto publish           # publish it
```

`publish` needs contract format 2.1, which earlier Pacto releases
cannot read. Before your first publish, make sure the services that depend
on yours run a Pacto and operator that read 2.1: see
[`publish`](../../contract-reference/index.md#publish).

### What it checks

Pacto runs no tests. It refuses to publish, with a
[code](../../refusal-reference.md#publish) and a next command, when one of its own
checks fails:

- the contract is invalid, or uses a local reference or breaks its `pacto.lock`;
- the contract does not declare `service.name` (`PUBLISH_NEEDS_SERVICE_NAME`).
  A name Pacto inferred from the folder is never published. An undeclared
  `service.version` is derived from the newest verified version in the
  registry ([the rule](#the-derived-version)), while
  `pacto publish` refuse it (`PUBLISH_NEEDS_SERVICE_VERSION`);
- a provider does not meet what a required dependency `requires`
  (`GUARANTEE_UNMET`). Pacto fetches each provider that a dependency declares
  `requires` for, as `pacto validate` does, and `--plan` shows the unmet
  guarantee as the failed `validation` check. An unmet guarantee of an optional
  dependency and a provider Pacto cannot fetch (`GUARANTEE_UNVERIFIED`) are
  warnings: the `validation` check passes and names them;
- a configuration reference that a check depends on cannot be fetched
  (`CONFIG_REF_UNRESOLVED`), as with an unreachable policy reference, or the
  values fail the referenced schema. `pacto publish --ref` refuses the same way. A
  `"2.0"` to `"2.3"` reference with no values anywhere only warns; see
  [Resolution and versions](../../contract-reference/index.md#resolution-and-versions);
- the signing key file would end up inside the bundle, or the signer does
  not open: a missing key file, a wrong `COSIGN_PASSWORD`, an unreachable KMS
  key or, for keyless signing, no OIDC token refuses the plan, before
  anything is built;
- there is no source revision (run it in a git checkout, or pass `--revision`).
  Pacto reads the commit from `.git` itself, worktrees and packed refs
  included;
- the git checkout has uncommitted changes to tracked files, so the commit
  stamped and signed on every artifact would not hold what was built. Publish
  from a clean checkout. This check runs `git status`; `--revision` skips it,
  since you then name the revision yourself. Untracked files are not checked;
- a `dockerfile` build has no usable `docker buildx` builder, a `command`
  build's program is not an executable here, or a build tool Pacto detected
  is not installed;
- two artifacts, or an artifact and the bundle, share one repository;
- an SBOM is declared on a `dockerfile` build, which writes none, or sits in
  the contract directory without a `.pactoignore` line (`--plan` names it);
- the version is too small for the change.

The signer, the clean checkout and the builders are checked only for what is
still to write: a builder for each artifact not yet published, the signer and
`git status` when anything is. Running publish again for a version already
published (to `--propose` it, say) needs none of them.

A version too small for the change is kept as a signed refusal in the
contract bundle repository, signed with the publish key, so the dashboard's
**Published** view shows it with the bump it needed. Publish still refuses; a
registry that rejects the record is reported beside the refusal.

A release candidate's fixes ship as the version it was a candidate for: after
`2.0.0-rc.1`, `2.0.0-rc.2` and `2.0.0` are accepted whatever changed. The change
since the last final release must still fit the version: after `1.0.0` and
`1.1.0-rc.1`, a breaking change cannot ship as `1.1.0`. The version
rule compares the contract with the highest version already
published below it, using the same classification as [`pacto diff`](../../contract-reference/index.md#diff):

| Change since the last version | Smallest version allowed |
|---|---|
| Breaking | a new major version (before 1.0, a new minor) |
| Potentially breaking: Pacto cannot tell | a new minor version |
| Not breaking | any higher version |

`pacto diff` prints the same rule as `Required bump`.

### Never overwritten

For every artifact the plan says what the registry holds for its tag:

| State | Meaning | Publish does |
|---|---|---|
| `absent` | The tag does not exist | builds, pushes and tags it |
| `identical` | The tag holds exactly what Pacto computed (the bundle) | nothing |
| `adopt` | Its version and revision annotations match this publish | reuses it if it is signed by the configured identity; refuses otherwise |
| `conflict` | The tag holds something else | refuses; nothing is overwritten |
| `unreadable` | The registry could not be read | refuses; unreadable is never absent |

Annotations are not signed, so anyone who can push can write them. Pacto
therefore never signs what it adopts: a tag it wrote was signed before it was
tagged, and one without that signature is someone else's.

A run that stopped halfway finishes when you run it again from the same
commit: the plan adopts what the first run pushed and writes only what is
missing. Run it from another commit and every tag the first run wrote is a
conflict, so that version is spent: publish a higher `service.version`.

The deploy artifact is tagged last: once its tag exists, everything it points
at exists and is signed. The other tags, the bundle's included, may already
exist when a run stops, but no Stage takes a version without its deploy
artifact. Each tag is read again just before it is written. A registry has no
compare-and-swap on tags, so two runs racing on one version can still both
write: give each version one publisher.

### What gets published

Each build gets `PACTO_OUT`, `PACTO_VERSION`, `PACTO_REVISION` and, for every
artifact built before it, `PACTO_DIGEST_<NAME>` and `PACTO_REF_<NAME>`, so a
manifests build can pin the image it deploys by digest. Pacto then:

1. pushes each artifact by digest, with `org.opencontainers.image.version` and
   `org.opencontainers.image.revision` on its manifest, and in CI
   `org.opencontainers.image.source`: `$GITHUB_SERVER_URL/$GITHUB_REPOSITORY`
   on GitHub Actions, `$CI_PROJECT_URL` on GitLab CI. The contract bundle
   carries none, so its digest stays the same wherever it is built;
2. annotates the deploy artifact, the manifests or chart any applier
   deploys, with `delivery.pacto.trianalab.io/contract`, which names the
   digest-pinned contract bundle;
3. attaches the SBOM file the build wrote to each image that declares one, and
   signs it, unless one signed by the configured identity is already there.
   Pacto never makes an SBOM, and refuses a file older than the build;
4. signs every digest, unless a valid signature by the configured
   key, KMS key or keyless identity is already there, then verifies the new
   signature against that identity. A keyless signature carries whatever
   identity the CI token had, so a mismatch fails here, before any tag is
   written, so Pacto never publishes a version no Stage would take;
5. pushes the bundle, attaches to it a signed record of every image the
   deploy pins (`application/vnd.pacto.images.v1+json`: each image's
   repository, digest and whether Pacto built it), and writes the tags. The
   operator reads that record to
   [link a running workload](../../operational-graph-reference.md#linked-workloads) to
   the published contract with no `Pacto` resource.

The bundled `pacto.yaml` always declares `pactoVersion`. When the contract
leaves it out, `pacto publish` write the newest
version the CLI supports into it. `pacto ci` also raises an older
`pactoVersion` in the bundle when that keeps the contract's meaning (see
[Older contracts](../../ci.md#older-contracts)).
Readers rely on it: a bundle pulled from a registry, or an inline contract in a
Pacto resource, without `pactoVersion`, `service.name` or `service.version` is
rejected. The operational graph reports it as `SOURCE_RECORD_INVALID` and the
operator as `ContractUndeclared`.

It needs `docker buildx` with a builder that can write an OCI layout (the
`docker-container` driver can) for `dockerfile` builds, and `git` to check that
the checkout is clean unless you pass `--revision`. It needs no `syft` or
`cosign`. With no declared build, it runs the build tool the folder shows
(Skaffold, ko, Jib, buildpacks or a Dockerfile) directly, never through a
shell, and assembles the deploy artifact itself; see
[How the image is built](#how-the-image-is-built).
`publish.artifacts[].build` is deprecated in `pactoVersion: "2.5"`.
Registry credentials and plain-HTTP registries come from the same settings as
`pacto publish --ref`.

#### Bundle type

A contract bundle Pacto pushes carries:

- the manifest `artifactType` `application/vnd.pacto.bundle.v1`;
- the manifest annotation `io.pacto.kind`: `template` when the contract
  declares `service.template`, else `offering` when it declares
  `service.offering`, else `service`.
  [Discovery](../../contract-reference/index.md#discovery) reads both;
- a manifest digest that differs from the one an older Pacto gives the same
  content. Push, publish and the inferred-contract repair take either digest
  as identical, so a tag an older Pacto wrote never moves.

### Signing

Pacto signs with the Sigstore library and needs no `cosign` binary. Each
signature is a Sigstore bundle attached to the digest as a referrer, the way
cosign 3 writes one, so `cosign verify` and Flux's `spec.verify` both check it.

| `sign` | What signs | Notes |
|---|---|---|
| none, or no `publish` section | A short-lived certificate for the CI identity the OIDC token names | The identity rule and GitLab's `id_tokens` are in [Signing](#publish-from-ci-signing). `--sign-key` signs a derived section with a key |
| `key: cosign.key` | A PEM private key file | A cosign key is decrypted with `COSIGN_PASSWORD` |
| `kms: awskms:///alias/ci` | A KMS key | `awskms://`, `gcpkms://`, `azurekms://` or `hashivault://`, with that cloud's usual credentials. The key must be ECDSA P-256, Ed25519 or RSA PKCS#1 v1.5 with SHA-256: Pacto refuses RSA-PSS and SHA-384 or SHA-512 keys. The released `pacto` binaries leave cloud KMS out to stay small: build one with `go install -tags kms github.com/trianalab/pacto/v5/cmd/pacto@<version>`, or one provider's tag (`kms_aws`, `kms_gcp`, `kms_azure`, `kms_hashivault`). The error names the build to use |
| `keyless: true` | A short-lived certificate from public-good Fulcio | The OIDC token comes from `SIGSTORE_ID_TOKEN` or GitHub Actions (`id-token: write`) |

A signature goes to the public transparency log unless `transparencyLog:
false`. Keyless signing needs the log: its certificate lives ten minutes, so
it verifies only at the time the log saw it, and Pacto refuses keyless with
`transparencyLog: false`. Pacto verifies a keyless signature against the
`identity` and `issuer` you configure, or the ones the token names when you
configure none, under the trusted root Sigstore
publishes through TUF. `publish.sign` only says how publish signs: who may
publish a service is the installation's decision, checked against a
publisher rule, a person's pin or a signed policy
([which publishers Pacto accepts](access-and-security.md#which-publishers-pacto-accepts)).
An operator signature never declares a contract
([`run.pacto.contract.provenance: inferred`](../../operational-graph-reference.md#the-signer)).
The repository a keyless CI certificate attests must match the artifact's
`org.opencontainers.image.source`. The dashboard and `pacto_fleet_get` show whether a
published version's signature verifies; see [Bundle signatures and
referrers](../../investigate-a-problem.md#bundle-signatures-and-referrers).

### The organization index entry

Every published version also writes one entry to the
[organization index](../../operational-graph-reference.md#consumers-from-the-organization-index),
`<registry>/pacto-index:<hash>-<version>`. It exposes the service name,
version, bundle digest, every dependency reference and the publisher it claims.
An entry is never overwritten. A failed write warns and the publish
still succeeds; publishing the current version again writes a missing entry.

- `--index` names another `<registry>/pacto-index`, with no tag or digest, and
  `--index none` writes none.
- `pacto publish --ref` under a tag other than the version writes none.

### Fields declared in the registry

- **Kept.** `pacto ci --publish` keeps what a person
  [declared](#declare-a-running-service) in each later version.
- **Baseline.** The declaration counts as the baseline the next version is
  derived from. The plan lines are in
  [Publish from CI](#fields-carried-from-the-registry).
- **What is carried.** The declared `service.owner` and each range the
  declaration accepted. A whole dependency entry is carried only while
  discovery still finds that dependency.
- **The repository wins.** A key the repository's `pacto.yaml` writes is never
  carried, an explicit `compatibility: unknown` included.
- **Owner.** The owner is carried only when the
  [owner rule](access-and-security.md#the-owner-rule) accepts the declaration, which needs an owner
  policy CI can read. Otherwise the plan prints
  `owner: billing, declared in registry (rev sha256:7c1d2e3f4a5b…), not carried: no owner policy readable from CI: <why>`.
  Only a CI publish or a judged declaration sets the owner the rule starts
  from: a release pushed with registry write alone never does.
- **Ranges.** A range is carried only when an owner of the service signed the
  declaration.
- **Signers.** The installation signer policy says whose declarations count.
  With none, a person public-good Sigstore vouches for counts, and the plan
  notes `no installation signer policy was read; declarations judged with public-good issuers`.
- **Record.** The published record cites the declaration in
  [`inputs.declaration`](../../contract-reference/index.md#inferred-record).
- **Dropped.** A declaration that is gone or no longer counts is dropped with
  its reason, and the version publishes with the repository's values.
- **Unknown stops.** A declaration, or the owner history behind it, that
  cannot be checked under a configured trusted root stops that service's
  publish.
- **Plain publish.** `pacto publish` carries nothing, and says which declared
  fields the new version leaves out.

### In CI and from agents

CI calls [`pacto ci --publish`](#publish-from-ci) as one step after the
tests pass, on the merged commit. An agent calls `pacto publish`
through MCP: `pacto mcp --publish` adds `pacto_publish_plan` and
`pacto_publish` beside the authoring tools, over stdio only.

- **Carry-forward.** `pacto ci --publish` reads the signed
  [acceptances](../../ci.md#accept-proposed-ranges) attached to the version before
  and re-reads the ones its inferred record cites. It pins each counted range
  into the published `pacto.yaml`, unless the repository's `pacto.yaml`
  declares that field, and cites every carried record in
  [`inputs.acceptances`](../../contract-reference/index.md#inferred-record). A record that
  no longer verifies stops carrying. A plain `pacto publish` carries none.
  Fields a person declared are carried the same way: see
  [Fields declared in the registry](#fields-declared-in-the-registry).

### Declare a running service

`pacto block publish service --start workload:<workload> --registry <registry>` publishes a contract for a
running workload, without a repository or a build.

- **Source.** It drafts the contract from the cluster with your kubeconfig
  credentials, as
  [`pacto init --cluster`](../../contract-reference/index.md#draft-from-a-running-cluster)
  does, or reads `--dir`, a folder that command wrote.
- **Plan.** `pacto block plan` with the same arguments prints the plan and
  writes nothing; the plan ends with its intent digest, and
  `pacto block publish --intent <digest>` refuses a run whose plan changed since you
  reviewed it.
- **Contract only.** The bundle holds `pacto.yaml`, the files it references
  and `pacto.inferred.yaml`. Nothing is built and no deploy tag is written:
  the plan reads `deploy: none`, or the deploy artifact of the published
  baseline, which keeps pointing at the baseline.
- **Version.** A first declaration is `0.1.0`. With a published baseline the
  version is the baseline raised by the change, as `pacto ci` derives it, and
  an unchanged declaration publishes nothing. A baseline below
  `pactoVersion: "2.5"` is refused until you run `pacto migrate`.
- **Who signs.** Only your interactive Sigstore login, in a browser or with
  `--device`, publishes a declared version. A key, an ambient OIDC token such
  as `SIGSTORE_ID_TOKEN`, a CI token or a workload identity writes the next
  `draft-<n>` tag instead. The plan warns that a keyless signature records your
  email in the public Rekor log.
- **Ranges.** A range the cluster read proposes stays `unknown` until you name
  its dependency with `--accept`. The record lists each accepted range.
- **Owner.** Setting, changing or removing `service.owner` takes a person who
  belongs to the current owner, declared or attested, or a default approver;
  anyone else is refused before anything is pushed. An owner read from the
  workload's team label stays inferred. An unsigned version pushed without
  `pacto block publish service --start workload:<name>` keeps its owner: registry write access is the trust
  boundary for unsigned pushes. See
  [Who may set a service owner](access-and-security.md#the-owner-rule).
- **Drafts.** `pacto block publish service --start workload:<workload> --from-draft draft-<n>` accepts a
  draft an agent or CI wrote: the workload is read again under your
  credentials, every declared change the read and the baseline do not back is
  flagged and you sign. `--draft` writes your own draft, unsigned and with no
  login, for someone to accept later. Every plan lists the drafts waiting.
- **Verify.** `pacto pull --verify-identity <email> --verify-issuer <issuer>`
  pulls a bundle only when that person signed it; `--verify-key` checks a key
  instead. The record's `declaration` block is in the
  [inferred record](../../contract-reference/index.md#declaration).
- **What the fleet shows after you declare.** Once a registry read verifies
  your signature and the installation signer rule allows you, the fleet
  shows one service: the inferred service the declaration names is handed
  over to the declared one, and each field says whether it is declared,
  accepted by you or inferred. A Pacto target that runs as the workload wins.
  See
  [When a declaration replaces an inferred service](../../operational-graph-reference.md#when-a-declaration-replaces-an-inferred-service).

#### Open a pull request

- **What it does.** `pacto block publish service --start workload:invoices --pr` opens a pull request
  with the declaration in the service's own repository. After the bundle is
  written, declared or draft, its exact `pacto.yaml` and
  `pacto.inferred.yaml` go into the service's folder in one commit on a new
  branch `pacto/declare-<service>-<version>`. An unchanged declaration
  exports the baseline bundle's own files.
- **Plan first.** `pacto block plan ... --pr` adds the repository and pull
  request lines, checks the confirmation and the token, and sends nothing to
  the Git host.
- **Where it runs.** `--pr` runs where your Git token is: the CLI and a stdio
  MCP server; the dashboard and the HTTP MCP server show the command.
  Their plan never reads the running image, and takes the GitOps
  repositories only from a list your own view shows in full.

```console
repository: github.com/acme/invoices (signed provenance, workflow ci.yml@refs/heads/main), folder: deploy/ (GitOps source)
pull request: github https://github.com/acme/invoices, branch pacto/declare-invoices-1.5.0, files deploy/pacto.yaml and deploy/pacto.inferred.yaml, with your GITHUB_TOKEN
```

- **Where the repository comes from.** Every plan names it and how Pacto
  found it, kept in
  [`declaration.repository`](../../contract-reference/index.md#declaration).
  The first source that answers wins:

1. **Signed provenance.** A verified keyless signature or signed SLSA
   provenance attestation on the baseline bundle, then on the running image,
   whose Fulcio certificate names the source repository. Pacto reads Sigstore
   bundle referrers through the Referrers API or its own `pacto-sig` tags.
   Legacy cosign `.sig` tags and the shared `sha256-` referrers-tag index are
   not read, so a GitHub attestation on a registry without the Referrers API
   gives nothing and the plan says why. No allowlist is needed, and the
   repository it names never makes the signer a publisher or clears a gate.
2. **GitOps source.** The Argo CD Application or Flux `GitRepository` that
   deploys the workload, with its path as the folder.
3. **Image label.** The running image's `org.opencontainers.image.source`.
4. **Repository map.** A `--repo-map` file, read only with `--pr`: YAML keyed
   by service name, decoded strictly, at most 1 MiB, such as
   `invoices: {repository: https://github.com/acme/invoices, folder: deploy}`.

- **Your override.** `--repository` and `--folder` win over every source.
  The folder defaults to the repository root when no source names one.
- **Unknown stays unknown.** Several signed or GitOps repositories that
  disagree give no answer, and neither does a signature left unread. A
  repository listed with several folders names none. With no answer the record has no `repository`, the
  plan lists why each source gave nothing and `--pr` is refused.
- **Confirmation.** An image label is unsigned: `--pr` uses it only when you
  pass the same `--repository` or the map names it. A repository an agent
  passes, as `repository` or through `repo_map`, steers a pull request only
  when signed provenance or a GitOps source names it too. A public repository
  needs your own `--repository`, since the record names the workload, its
  namespace, external hosts and config key names.
- **A failed pull request** keeps what was published: rerun
  `pacto block publish` with `--pr`, which reuses the branch the failed run pushed.
- **Review evidence.** CI recomputes `pacto.inferred.yaml` on its next
  publish, and the declared values travel through the registry
  ([Fields declared in the registry](#fields-declared-in-the-registry)).

- **Git host.** Pacto finds it from the URL, or from `--git-host`:

| Host kind | Detected from | Token variables |
|---|---|---|
| `github` | `github.com`, `GH_HOST` | `GITHUB_TOKEN` or `GH_TOKEN` for `github.com`; `GH_ENTERPRISE_TOKEN` for `GH_HOST` |
| `gitlab` | `gitlab.com`, `GITLAB_HOST` | `GITLAB_TOKEN` for `GITLAB_HOST`, default `gitlab.com` |
| `bitbucket` (Cloud) | `bitbucket.org` | `BITBUCKET_TOKEN` |
| `gitea` (Gitea 1.20 or later and Forgejo) | `codeberg.org`, `GITEA_HOST` | `GITEA_TOKEN` for `GITEA_HOST` |

- **Token.** A variable's token goes only to the host it names. Otherwise
  Pacto asks `git credential fill` without a prompt and never stores a
  credential.
- **Who opens it.** The token's user, whose login the CLI prints.
- **Transport.** Plain `http://` is refused except on loopback, and a
  redirect is refused so the token never follows it.
- **No fork.** A token that cannot push is refused with `PullRequestFailed`
  and the host's reason.

### Hand-off to delivery

With [Pacto delivery](../../how-pacto-works.md#stages-and-records) installed, a Stage
that watches the deploy artifact's repository (`candidates.registry`), or whose
candidate `OCIRepository` follows it, sees each new version without an extra
step, and `--propose <namespace>/<stage>` proposes it on a Stage that does not
promote by itself. A Stage promotes only versions published this way: the
registry watch or Flux checks the signature and the promoter checks the
contract annotation. So `--propose` first waits until the Stage records the
version as published, which happens once the watch or Flux reads the new tag
and accepts its signer. It waits up to `--propose-timeout` (10 minutes by default), then
gives up and says so.

A CI service account is an agent to Pacto delivery, so its `--propose` must
also name the person who asked for the change with `--on-behalf-of`, as the
Kubernetes username the cluster authenticates them as, any OIDC prefix
included. A pull request author's Git login is a different name: map it to
that username first, or the person's own approval goes unrecognised. That
person may not approve the change, and the name is asserted, never verified
([agents](#an-agent-names-the-person-it-acts-for)).

To take a version back out of an environment, see
[Roll back by hand](delivery-operations.md#roll-back-by-hand).

## Publish from CI with pacto ci --publish { #publish-from-ci }

On a merged commit, `pacto ci --publish` builds, signs and publishes every
changed service of a repository, providers before the services that depend on
them. It runs the engine `pacto publish` runs, one service at a time, so a
single-folder `pacto publish` behaves like one row of it.

```bash
pacto ci                    # the plan: what changed and the version each would publish
pacto ci --publish          # on the merged commit: publish every changed service
```

A contract needs neither `service.version` nor a `publish` section. When it
declares them, Pacto uses them as written; when it leaves them out, Pacto
derives them from the folder and the registry and records each derived value
in the [inferred record](../../contract-reference/index.md#inferred-record) with its
source. Pacto never writes them into `pacto.yaml`.

### What Pacto derives

| Value | Derived from | Recorded as |
|---|---|---|
| `service.version` | The newest verified version in the bundle repository and the change since it | field `service.version`, source `registry:<repo>@sha256:<digest>` |
| How the image is built | The one build tool the folder shows | field `publish.build`, source `<file>:<line>` |
| What deploys the service | The folder's Kustomization, Helm chart or manifests | field `publish.deploy`, source `<file>:<line>` |
| An image built elsewhere | `--image` or a workload image pinned by digest | field `publish.build`, source `flag:--image` or `<manifest>:<line>` |
| The repositories | The registry `pacto ci` resolved, and the service name | bundle `<registry>/<name>` (or `<registry>/contracts/<name>` when the image already lives at `<registry>/<name>`), image `<registry>/images/<name>` unless the workload's image is under the registry, deploy `<registry>/deploy/<name>` |

A service that depends on one with a derived section sets the dependency's
`ref` to that bundle repository, such as `oci://ghcr.io/acme/contracts/ledger`
when the ledger image lives at `ghcr.io/acme/ledger`.

### The derived version

The baseline is the highest final release in the bundle repository whose
signature verifies against the publisher identity, or that is a counted
registry declaration: this service's declaration, at its own tag, following
the history of the versions below it, signed by the person who asked for it
and allowed by the installation signer policy. Pacto compares the folder with
it, using the same classification as [`pacto diff`](../../contract-reference/index.md#diff):

| The bundle repository holds | Pacto publishes |
|---|---|
| No version | `1.0.0` |
| A baseline, and the folder has not changed | nothing: the row reads `unchanged` |
| A baseline and a `NON_BREAKING` change | the next patch, such as `1.4.2` to `1.4.3` |
| A baseline and a `POTENTIAL_BREAKING` change | the next minor, such as `1.4.2` to `1.5.0` |
| A baseline and a `BREAKING` change | the next major (before 1.0, the next minor) |
| A higher tag that is neither | the version above it, with the note `ignored <version>: <reason>`, such as `no signature by the publisher identity` or `declaration signed by bob@acme.dev, not the asker alice@acme.dev` |
| Tags and none counts | nothing: the service fails with `no verifiable baseline in <repo>: no final release there is signed by the publisher identity or is a counted registry declaration; declare service.version to publish` |
| No version, while the other bundle repository of the layout holds some | nothing: the service fails with `bundle repository moved: <repo> holds versions` |
| A release candidate above the baseline that the derived version does not satisfy | nothing: declare `service.version` to publish a candidate line |

A declared `service.version` publishes as written, and one too small for the
change still fails, as with `pacto publish`. Its row reads `unchanged` only
when the bundle at that version is signed by the publisher identity and its
deploy artifact is there.

### Fields carried from the registry

When the baseline is a registry declaration, or cites one in
`inputs.declaration`, `pacto ci --publish` carries the owner and the ranges it
declared into the published `pacto.yaml`, as
[Fields declared in the registry](#fields-declared-in-the-registry)
describes. The plan prints one line per field after the row's notes, and the
JSON output lists the same records under `carried`:

```text
invoices: owner: billing, declared in registry (rev sha256:7c1d2e3f4a5b…)
invoices: dependencies.ledger.compatibility: ^2.3.0, accepted in registry (rev sha256:7c1d2e3f4a5b…)
invoices: service.version: 0.2.0, derived from 0.1.0 (rev sha256:7c1d2e3f4a5b…)
```

| Line | Means |
|---|---|
| `<field>: <value>, declared in registry (rev ...)` or `accepted in registry (rev ...)` | carried into the published `pacto.yaml` |
| `<field>: <value>, from pacto.yaml (registry declares <value>, rev ...)` | the repository writes the key, so its value wins |
| `<field>: <value>, declared in registry (rev ...), not carried: <reason>` | dropped, such as an owner the owner rule refuses |
| `service.version: <v>, from pacto.yaml` or `derived from <baseline> (rev ...)` | where the version comes from |

The plan reads its baseline unverified and says `baseline unverified in plan
mode`. It carries only from a declaration that counts, and from the newest
final release, never a candidate. The publish then checks that baseline: when
it is neither signed by the publisher identity nor a counted declaration, the
service fails instead of publishing what the plan carried from it. When the
publish measures the version from another release that declares fields the
plan did not carry, the service fails too, so a declared field never drops
without a line. A declaration that could not be checked reads `unverified` in
the plan and fails that service in the publish.

### How the image is built

Pacto runs each program directly, never through a shell, in the service folder.

| Tool | Found by | What Pacto runs |
|---|---|---|
| Skaffold | `skaffold.yaml` with one artifact | `skaffold build --push=false`, then `docker image save` |
| ko | `.ko.yaml` | `ko build --push=false --bare --sbom=none --oci-layout-path=...` |
| Jib | `pom.xml` or `build.gradle[.kts]` naming the Jib plugin | `./mvnw` or `mvn` `jib:buildTar`; `./gradlew` or `gradle` `jibBuildTar` |
| buildpacks | `project.toml` | `pack build`, then `docker image save` |
| Dockerfile | one `Dockerfile` | `docker buildx build` into an OCI layout |

Skaffold wins when the folder holds it, because it drives the others. Any
other pair is a finding that asks for `--image` or a `publish` section, such as
`finding: services/api: both ko (.ko.yaml) and Dockerfile found; pass --image or declare publish`.
A folder with no build tool needs `--image` too. `pacto publish --plan` checks
that each program and `docker` (for Skaffold and buildpacks) is installed
before anything is built.

`--image <service>=<repo>@sha256:<digest>`, or a workload image already pinned
by digest, skips the build. The deploy artifact pins that digest, and Pacto
writes, signs and copies nothing in the image's repository.

### What the deploy artifact holds

Pacto assembles the deploy artifact itself from one deploy source per folder;
two sources are a finding that asks for a `publish` section. It reads the
folder through the root `.pactoignore` and pins the image by digest.

| Source | What ships |
|---|---|
| Plain manifests | Each file under its folder path, each `image:` of the built repository set to `<repo>@<digest>` |
| Kustomization | The kustomization no other one names, and only the files its `resources`, `patches`, `components` and `configMapGenerator` name, at their folder paths, each kustomization with an `images:` entry for the digest. A kustomization in a subfolder, such as `k8s/`, keeps that path, so the applier reads the artifact from it |
| Helm chart | The chart packaged as a `.tgz`, filtered by `.helmignore`, with `version` and `appVersion` set to the service version and the image digest in `values.yaml`. The chart is the deploy artifact |
| `delivery/pacto.yaml` | Ships with the version filled in: as `pacto-resource.yaml` beside the manifests, also added to the root kustomization's `resources`, or as the chart's `templates/pacto-resource.yaml` |

Pacto leaves out, with a plan note:

- every file holding a `kind: Secret`;
- a kustomization with a `secretGenerator`, and the files and env files it names;
- a chart's per-environment `values-<env>.yaml` files;
- files listed in `.pactoignore`.

A symbolic link, or a Kustomization path outside the folder, fails the
service. Every file Pacto would ship is scanned for sensitive literal values,
such as a password in a ConfigMap or a chart's values: a hit fails that service
and names the file. A values key that only names a Secret, such as
`existingSecret: my-secret`, can be a hit too; move it to a `values-<env>.yaml`
file, which never ships.

### Signing { #publish-from-ci-signing }

| The contract | Pacto signs with |
|---|---|
| Declares no `publish.sign`, or no `publish` section | keyless, as the identity the CI's OIDC token names |
| Declares `sign.key` or `sign.kms` | that key |
| Declares `sign.keyless` with `identity` and `issuer` | keyless, verified against that identity |
| Declares no `publish` section, with `--sign-key <file>` | that key; add `--no-transparency-log` to keep its signatures out of the public log |

The identity read from the token:

| CI | Token | Identity |
|---|---|---|
| GitHub Actions | `permissions: id-token: write` | `https://github.com/` + `job_workflow_ref`, your own workflow when it runs the `trianalab/pacto` action. A version the retired pacto-actions reusable workflow signed keeps verifying when it signed on the repository and branch the token names |
| GitLab CI | an `id_tokens` entry named `SIGSTORE_ID_TOKEN` with `aud: sigstore` | `https://` + `ci_config_ref_uri` |
| Other | `SIGSTORE_ID_TOKEN` | the token's `email` claim, else declare `publish.sign.identity` |

The row prints the identity it signed as. Pacto verifies each new signature
against it before any tag is written. `--sign-key`, `--image` and `--registry`
apply only to a contract that declares no `publish` section, and
`--no-transparency-log` needs `--sign-key`.

### What it refuses

- A pull or merge request pipeline: `refused: pull request pipelines do not publish; publish runs on the merged commit, or pass --environment naming an environment the contract declares`,
  before any token is asked for or anything is built. With `--environment`
  naming an environment a contract of the run declares, the pull request
  publishes into it.
- A stale checkout: `superseded: <service> <version> was published from <revision>, which this checkout does not contain`.
  In a shallow clone without that commit, Pacto compares the commit times; a
  baseline published before this check says `fetch more history to check` and
  the publish goes on.
- A contract behind the current `pactoVersion` publishes as the current
  version when that keeps its meaning, else as written, with a plan line (see
  [Older contracts](../../ci.md#older-contracts)). One kept behind that declares no
  `publish` section or no version fails that service and asks to set the
  current `pactoVersion`.

### Tags, races and order

- Pacto reads each tag before writing it and reads it back after, and reads
  every tag of the service once more after the deploy tag. A tag another run
  wrote in between fails that service.
- A run that loses a derived version to a concurrent run plans again, up to 3
  times: `payments 1.5.0 published by another run; re-planned` and
  `(attempt 2/3)`. A declared version, or a tag signed by another identity, is
  never planned again.
- A registry has no conditional tag write, so two runs writing in the same
  instant after the final read can still overwrite. Close that window with tag
  immutability (ECR, GAR, ACR or Harbor) or a CI `concurrency:` group that runs
  one publish per repository at a time.
- A service that fails blocks the services of the run that depend on it.
  So does a `BREAKING` change whose new version a consumer's range does not
  accept; a `compatibility: unknown` range never counts as accepting. A
  dependency cycle publishes in name order.

### Publish into an environment

`pacto ci --publish --environment pr-482` publishes into a declared
environment: a temporary one a contract declares on an environment offering
(`environments[].offering`) or a rung of the ladder. The config key
`publish.environment` (or `PACTO_PUBLISH_ENVIRONMENT`) names it too, and so
does the `trianalab/pacto` GitHub Action's `environment` input on a publish
run, such as `environment: pr-${{ github.event.number }}` with
`command: publish`.

- A name no bundle of the run, no newest accepted revision in the registry
  and no ladder rung declares is refused `EnvironmentNotDeclared` before
  anything is built. The run never creates an environment: the promoter does,
  from the accepted declaration.
- A pull or merge request pipeline publishes only into an environment a
  contract of the run declares; a ladder rung or a declaration read only from
  the registry leaves it refused as a pull request.
- Once published, the run reads the promotion of each deploy artifact into
  the environment from the hub (the current kubeconfig context, read with
  `--detected`), the same plan `pacto delivery plan --service --environment`
  shows. While the environment is not ready it reports
  `waiting for environment pr-482` with the hold, such as `READINESS_UNKNOWN`.
- Once ready, the row names the command a person confirms the promotion with.
  After `--wait` (default 15 minutes), or with no hub to read, the run exits
  `1` with `held:` and why.

### Reproducible builds

Two runs over the same commit publish byte-identical bundles, charts and
manifests. Image builders get `SOURCE_DATE_EPOCH`: the environment value, else
the commit time of `HEAD`. Without either, the row says
`not reproducible: no commit time (set SOURCE_DATE_EPOCH)`. Skaffold and
buildpacks build through the Docker daemon, so their images are as
reproducible as the tool makes them.

### Output, exit codes and records

| Output | Content |
|---|---|
| Table | One row per service: `published`, `unchanged`, `failed`, `blocked` or `refused`, the version and the signing identity |
| `--output-format json` | The plan with each row's `state`, `identity` and `images` |
| Job summary | `$GITHUB_STEP_SUMMARY` on GitHub, `pacto-plan.md` on GitLab |
| Images record | A signed referrer of each bundle listing every image the deploy pins, with its digest and whether Pacto built it |
| Run record | One per published, failed, blocked or refused service; a blocked service is a refusal with reason `dependency` |

The exit status is `0` when every changed service is published or already
published, else `1`. A run that finds no `pacto.yaml`, or skips a folder it
cannot read, exits `1`. To publish one folder by hand, `pacto publish` takes the
same `--image`, `--registry`, `--sign-key` and `--no-transparency-log` flags;
see [Publish a version](#publishing).

### Publish a breaking change

A breaking change needs a new major version (`1.4.2` becomes `2.0.0`):
`pacto publish` refuses a breaking change with a smaller version. Do not
remove fields to get past the check. Raising `pactoVersion` never hides a
breaking change: `pacto ci` publishes an older contract as the current version
only when that keeps its meaning. Announce the break in `breaks` and each
consumer owner accepts it with `pacto block publish service/<ref>`; the gate clears once every
consumer accepted. See [Ship a breaking change](../../ci.md#ship-a-breaking-change).

### The GitHub action { #the-github-action }

The `trianalab/pacto` action is the step `pacto ci init` writes for GitHub
Actions ([Check a change in CI](../../ci.md#github-actions)).

| Input | Default | Meaning |
| --- | --- | --- |
| `command` | `auto` | `auto` plans on pull requests, publishes on a push to the default branch and scans on a schedule; `plan`, `publish`, `scan` (`pacto ci scan` rescans the published images from their signed SBOMs; needs `packages: write` and `id-token: write`) or `setup` to install `pacto` only |
| `scan` | `auto` | `auto` installs pinned, checksum-verified syft and grype when the runner lacks them, so publish and scan can make an SBOM and scan it; `off` installs none. Each contract still decides with `publish.artifacts[].scan` |
| `path` | `.` | root `pacto ci` walks for `pacto.yaml` files |
| `registry` | empty | registry the services publish to, such as `ghcr.io/acme`; empty resolves it from the repository |
| `pacto-version` | empty | release to install; empty installs the release of the action. `latest` is refused |
| `publish` | `true` | with `auto`, publish on a push to the default branch |
| `comment` | `auto` | `auto` comments when a contract changed or something needs a look; `always` or `off` |
| `fail-on` | `breaking` | `breaking` fails the job on exit `1`, which includes a breaking change a declared consumer does not accept; `running` fails only when a consumer shown running breaks; `unverified` also fails on exit `2`. `blocked` is the old name of `breaking` |
| `dashboard-url` | empty | dashboard the comment links to |
| `registry-username`, `registry-password` | empty | login for a registry other than GHCR |
| `sign-key`, `sign-key-password` | empty | cosign key to sign with instead of keyless; pass them from secrets |

The action also takes `pacto-artifact`, `artifact-name`, `transparency-log`,
`github-token` and `cache`. It checks every download against the release's
`checksums.txt`, and that file against the release's SLSA provenance, and
runs on Linux and macOS runners. It outputs `version`, `gate` (`clear`,
`blocked` or `unverified`), `exit-code` and `plan`, the path of the plan JSON.

The action keeps one comment on the pull request and edits it on every push:
the verdict, who the change affects, what changed in each contract, readiness
and compliance, refusals with their next step and one prompt to fix each
service with an agent. With no contract change it posts nothing, and a safe
change shrinks it to one line. A check run named Pacto carries the verdict,
and `pacto ci comment` renders the same comment from the plan JSON.

Without `pull-requests: write` and `checks: write`, and on a pull request from
a fork, the action writes the job summary and annotations only, and the plan
still gates the job.

#### The pull request comment

The action keeps one comment on the pull request and edits
it on every push: the verdict, who the change affects, what changed in each
contract, readiness and compliance, refusals with their next step and one
prompt to fix each service with an agent. With no contract change it posts
nothing, and a safe change shrinks it to one line. A check run named Pacto
carries the verdict, and `pacto ci comment` renders the same comment from the
plan JSON.

#### Builds and the archived pacto-actions

A service built with ko, Jib or buildpacks runs `command: setup`, its build
and `command: publish` in a job of its own.

`TrianaLab/pacto-actions` is archived and gets no new release; use
the `trianalab/pacto` action (`pacto ci init` writes its pinned caller) on GitHub and the [GitLab template](../../ci.md#add-pacto-to-your-pipeline)
on GitLab. A self-managed GitLab that blocks `raw.githubusercontent.com`
copies `integrations/gitlab/pacto.yml` from `trianalab/pacto`, at the commit
the include names, into a project and includes it from there. The archived
action's old releases keep working. Replace its
caller with the one `pacto ci init` writes: its inputs and secrets become
action inputs of the same name, `comment: true` becomes the default
`comment: auto`, and a composite `validate`, `diff`, `doc` or `impact` step
becomes `command: setup` followed by that `pacto` command in a `run:` step.

## The Evidence Server { #evidence-server }

The Evidence Server lets places the operator cannot watch, such as CI runners
or edge sites, send signed reports about a service into your cluster. Pacto
checks each report against the contract and stores it in your registry.
*Evidence* here means a record of what a tool saw in a running system.

It is off by default (`evidence.enabled: false`). Turning it on needs three
things the chart cannot guess. Settle the first before you publish anything: it
decides which subjects you list.

### Check how your registry stores evidence

On a registry that serves the OCI 1.1 Referrers API (zot, Docker Hub, Harbor,
ECR, ACR, Artifactory), each report is stored next to the contract version it
is about as a *referrer* (an artifact that points at another artifact). GHCR
and CNCF distribution (`registry:2`, `registry:3`) serve no Referrers API:
there the server stores each report as a write-once tag in
`<prefix>pacto-evidence`, which needs a subject prefix that covers the
revision. Pacto probes each registry once and never writes the shared
`sha256-<digest>` referrers tag; see
[How evidence is stored](#how-evidence-is-stored). The
`Registry <host>` row in
[Detected providers](../../operational-graph-reference.md#registry-rows) shows
the mode it found.

### Create the trust store

`pacto key generate --purpose evidence` mints an Ed25519 pair (or an ML-DSA one with
`--algorithm mlDsa65`) and
names the public key after the trust binding the server reads:
`<producerId>__<keyId>.pub`, or a bare `<keyId>.pub` when there is a single
producer:

```bash
pacto key generate --purpose evidence --out ./keys --producer acme-ci --key-id release-2026
```

```text
key id:      release-2026
private key: keys/release-2026.key
public key:  keys/acme-ci__release-2026.pub
```

The Secret is mounted whole and read-only at `/etc/pacto/trust`, so **each
Secret key has to be the public-key filename**, which is what
`--from-file` gives you. One `--from-file` per trusted producer:

```bash
kubectl create secret generic pacto-evidence-trust \
  --namespace pacto-operator-system \
  --from-file=keys/acme-ci__release-2026.pub
```

The private `.key` stays with the producer that signs; the cluster needs only
the public key. [Evidence security](../../operational-graph-reference.md#trust-store-and-trust-config) covers rotation and
multi-producer trust.

### Choose the subjects

A subject is one immutable contract revision, and
`pacto publish --ref` prints the digest of the revision it just published:

```text
Pushed payments-api@2.1.0 -> registry.example.com/your-org/your-service-pacto:2.1.0
Digest: sha256:<64 hex characters>
```

Then install:

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set evidence.enabled=true \
  --set 'evidence.registry.subjects[0]=oci://registry.example.com/your-org/your-service-pacto@sha256:<digest>' \
  --set evidence.trust.existingSecret=pacto-evidence-trust
```

To accept evidence for every revision published under a registry path,
including revisions published after install, set a subject prefix instead of
or beside the exact subjects. No Helm edit and no restart is needed per new
revision:

```yaml
evidence:
  enabled: true
  registry:
    subjectPrefixes: ["oci://registry.example.com/your-org/"]
    credentialsSecret: pacto-evidence-registry
  trust:
    existingSecret: pacto-evidence-trust
```

The server records each subject in `registry.example.com/your-org/pacto-evidence`,
so `credentialsSecret` must allow push there. That repository holds the refs
and evidence of every revision under the prefix: keep it private, or no more
visible than the most restricted repository under the prefix. Keep the
existing `subjects` when you add a prefix, so their earlier evidence stays in
the replay check. See [Subject prefixes](#subject-prefixes).

- **At least one subject or subject prefix.** `evidence.registry.subjects`
  lists exact, immutable contract revisions, each an
  `oci://<repo>@sha256:<digest>` reference, and
  `evidence.registry.subjectPrefixes` lists registry prefixes ending in `/`.
  The chart's schema rejects an install with neither, so `helm install` fails
  before anything reaches the cluster:
  `at '/evidence/registry': 'anyOf' failed`. It rejects a short or tag-shaped
  subject the same way: the digest has to be all 64 hex characters.
- **A trust store.** `evidence.trust.existingSecret` names the Secret you
  created above. The chart does **not** check this one, so an install without
  it succeeds and the operator then exits at startup with `evidence enabled but
  no trust secret set: signature verification is mandatory`. Verification is
  mandatory.
- **A subject prefix for a registry without Referrers**, as above. Nothing
  checks it at install time: an exact subject on GHCR that no prefix covers
  surfaces later as an Evidence Server that never becomes ready.

If that registry is private, there is a fourth thing you create yourself: a
`kubernetes.io/dockerconfigjson` Secret named by
`evidence.registry.credentialsSecret`, mounted read-only as a `DOCKER_CONFIG`
directory so the server authenticates the way `pacto pull` does. Leave the value
empty for an anonymous or in-cluster registry.

See the [Helm reference](helm-reference.md) for the full value list and
[Operator configuration](operator-configuration.md) for the controller flags
each value maps to.

### Under profile platform

With `profile: platform` and `evidence.enabled` unset, the operator runs the
Evidence Server only while all of these hold:

- the registry serves the OCI Referrers API;
- a subject or subject prefix is set, on that registry; the prefix defaults
  to `oci://<registry>/` when `registry` has a path, such as `ghcr.io/acme`;
- the trust Secret, `evidence.trust.existingSecret` or
  `<fullname>-evidence-trust`, holds a non-empty `.pub` key, or the
  `evidence.trust.configKey` key when that is set, since the server then
  reads only that key.

The `Evidence` row in
[Detected providers](../../operational-graph-reference.md#operational-graph-providers) says which one is
missing:

| Row | Why |
|---|---|
| `off` | `no registry value`, `set evidence.registry.subjectPrefixes`, `<host> does not serve OCI Referrers`, `the trust Secret does not exist`, `the trust Secret holds no public key` or `the trust Secret holds no <configKey>` |
| `unknown` | no target snapshot pushed yet, the last push failed, the Referrers probe failed, a subject is on another registry or the trust Secret could not be read; the Evidence Server stays as it was, and after an operator restart it is wired again while its Deployment runs |

See [Choose an installation profile](installation.md#what-platform-mode-turns-on).

### Verifying the install

`evidence.enabled=true` adds a third Deployment, `pacto-evidence`, created by
the controller the same way the dashboard is:

```text
NAME              READY   UP-TO-DATE   AVAILABLE   AGE
pacto-dashboard   1/1     1            1           16s
pacto-evidence    1/1     1            1           14s
pacto-operator    1/1     1            1           21s
```

`1/1` means more than "the process started". Readiness is
`GET /api/evidence/v1/ready`, which answers `503` until **every** exact
subject resolves (a live manifest check, shared for 5 seconds), every subject
prefix's ledger can be listed *and* each registry has been probed once. A `pacto-evidence` stuck at `0/1` is nearly
always a subject the cluster cannot pull or a registry the probe cannot
classify. Read the server's own log:

```bash
kubectl -n pacto-operator-system logs deploy/pacto-evidence
```

| Log message | Fix |
|---|---|
| `registry <host> serves no OCI Referrers: add a subject prefix covering <ref> ...` | Add a `subjectPrefixes` entry that covers that subject. |
| `ledger <prefix>pacto-evidence holds more than 100000 tags ...` | Let registry retention delete old `evidence-<hash>-<12 hex>` record tags, keeping the newest per producer and per target and every anchor tag. Until then every write is `503`. |
| `evidence key <id> has no allowedContractRepos: it may report on every revision under the subject prefixes` | Set `allowedContractRepos` for that key in the trust config. |

The Service is `pacto-evidence` on port `8686`. Producers inside the cluster
POST signed envelopes to it:

```text
http://pacto-evidence.pacto-operator-system.svc:8686/api/evidence/v1/envelopes
```

A `pacto fleet` outside the cluster consumes the same server's read-only
contribution by **base** URL. `--evidence-url` appends
`/api/evidence/v1/targets` itself, so leave it out:

```bash
kubectl port-forward -n pacto-operator-system svc/pacto-evidence 8686:8686 &
pacto fleet search --evidence-url http://127.0.0.1:8686
```

The targets endpoint takes no authentication and knows no caller, so no
viewer restriction applies to it. It lists contract references, producers, the
external references of provisioned resources and the usage and cost of every
consumer's resources, so keep the Service behind the same network and auth
boundary as the dashboard.

A `pacto fleet` or dashboard reads every provisioning and usage record that
endpoint lists as signed, because the server checked each signature before it
stored the record; the reader re-checks none. Point `--evidence-url` only at
your own Evidence Server over a path you trust, such as TLS to its host or the
port-forward above. Anyone who can answer on that URL can make a forged phase
or cost read as signed.

### Provisioning reports

A provider adapter reports the state of a resource a consumer's contract asked
for as a [`ResourceProvisioned`](../../operational-graph-reference.md#provisioning-reports)
EvidenceSet, written with `pacto evidence provisioned`. The report is stored on
the consumer's contract revision, so that revision must be one of the
`evidence.registry.subjects` or sit under one of the
`evidence.registry.subjectPrefixes`. Use one EvidenceSet subject per resource: the
default, `<repository>/<environment or default>/<kind>/<name>`, keeps each resource's
latest report apart.

#### Grant the adapter's key

Only a key whose trust entry lists `ResourceProvisioned` in
`allowedObservationKinds` may report it, so give the adapter its own key. By
default the server trusts every `.pub` key in the trust Secret, which grants
every runtime kind and withholds `ResourceProvisioned`. To accept provisioning
reports, add a
[structured trust config](../../operational-graph-reference.md#trust-store-and-trust-config) to
the same Secret and name its key in `evidence.trust.configKey`:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: release-2026
    producerId: acme-ci
    publicKeyFile: acme-ci__release-2026.pub
  - keyId: adapter-2026
    producerId: platform-adapter
    publicKeyFile: platform-adapter__adapter-2026.pub
    allowedObservationKinds: [ResourceProvisioned]
    allowedProviderRepos: [ghcr.io/acme/platform/postgresql]
  - keyId: acme-backup-2026
    producerId: acme-backup
    publicKeyFile: acme-backup__acme-backup-2026.pub
    allowedObservationKinds: [CapabilityObserved]
    allowedExtensionRefs: [x.acme.io/backup]
```

The `acme-backup` key is an extension verifier:

- It reports only on the listed
  [extension capabilities](../../operational-graph-reference.md#extension-capability-reports), and only
  with `CapabilityObserved`.
- The Pacto resource status reports only what the operator observes in its cluster.
- Extension verdicts from producers appear in the fleet: pacto fleet get, the dashboard and MCP.

A usage adapter's key lists
[`ResourceUsage`](../../operational-graph-reference.md#usage-reports) instead.
Give each adapter its own key, scoped with `allowedProviderRepos` to the
provider repositories it serves. A report is in scope when the consumer's
declared configuration or dependency ref names a repository under one of the
prefixes, so the PostgreSQL adapter above can never mark a Redis cache Ready.
The server refuses a report outside the scope with HTTP 403 and the code
`provider_not_allowed`, and logs a startup warning for every provisioning or
usage key with no scope. Reports accepted before a key is narrowed stay until a newer
report replaces them or they pass the provisioning window. The field needs Pacto core 4.5.0 or later; older servers
refuse the config. The unsigned target-state file has no keys, so the scope
cannot protect it.

```bash
kubectl create secret generic pacto-evidence-trust \
  --namespace pacto-operator-system \
  --from-file=trust.yaml \
  --from-file=keys/acme-ci__release-2026.pub \
  --from-file=keys/platform-adapter__adapter-2026.pub \
  --from-file=keys/acme-backup__acme-backup-2026.pub
```

Add `--set evidence.trust.configKey=trust.yaml` to the install command above.
The server then starts with `--trust /etc/pacto/trust/trust.yaml`, and each
`publicKeyFile` names another key of the Secret. The config replaces the
directory scan, so list every key you trust: a `.pub` key it omits is no
longer trusted. The chart accepts only a `.yaml` or `.yml` key.

#### Read provisioning reports

The targets endpoint answers with schema `pacto.dev/evidence-source/v6` and an
`extensions` list when it holds extension capability reports, and with
`pacto.dev/evidence-source/v5` when it carries a cluster, which the operator
passes, so upgrade older readers that accept only v2 to v5. Without a cluster it answers with
`pacto.dev/evidence-source/v4` and a `usage` list when it holds usage reports, with
`pacto.dev/evidence-source/v3` and a `provisioning` list when it holds only
provisioning reports, and with `pacto.dev/evidence-source/v2` otherwise, so an
older reader keeps working against a server that holds none. A provider report
is never a target.

Nothing durable lives in the cluster: no PersistentVolumeClaim, no data volume,
because the registry is the store. Delete and recreate the Deployment and the
accepted evidence is still there.
[Evidence in OCI](../../how-pacto-works.md#registry-conformance) covers what is written
and where; [the ingestion API](#ingestion-http-api) lists all
six endpoints.

## Evidence protocol and storage { #evidence-storage }

The Evidence Server stores every accepted report in your contract registry,
which is its only store. This page covers where a record goes on each kind of
registry and how a subject prefix accepts evidence for every revision under a
registry path. It also lists the evidence commands, the wire
format, the ingestion API and what the registry must support.

### How evidence is stored

Pacto probes each registry once with the check delivery records use and picks where a new record goes:

| Registry | Referrers API | Evidence record |
|---|---|---|
| zot, Docker Hub, Harbor, ECR, ACR, Artifactory | Yes | A referrer of the contract revision |
| GHCR, CNCF distribution (`registry:2`, `registry:3`) | No | A write-once tag in `<prefix>pacto-evidence` |

The probed mode of each registry is the `Registry <host>` row in [Detected providers](../../operational-graph-reference.md#registry-rows). To check a registry yourself:

```bash
oras discover --distribution-spec v1.1-referrers-api <repo>@sha256:<digest>
```

A registry that serves Referrers answers `GET /v2/<name>/referrers/<digest>` with **HTTP 200** and an OCI image index; one that serves none answers `404`. When the probe cannot tell, the server stays not ready and refuses writes with `503`: an unknown answer never becomes a storage mode. Pacto never writes the shared `sha256-<digest>` referrers tag. Records in both placements are always read, so a registry that starts serving Referrers keeps its earlier records. A registry that stops serving them cannot list the records it holds as referrers: the ledger marks each subject that holds referrers with an `evidence-<hash>-native` tag, so a marked subject reads as unreadable, `/targets` reports `partial` and every write returns `503` until Referrers are served again. The probe answer lasts for the life of the process, so a change takes effect at the next restart.

An exact subject on a registry without Referrers needs a subject prefix that covers it. Uncovered, the server stays not ready with `registry <host> serves no OCI Referrers: add a subject prefix covering <ref> to store its evidence as write-once tags in <prefix>pacto-evidence`.

---

### Subject prefixes

A subject prefix such as `oci://ghcr.io/acme/` accepts evidence for every immutable revision published under it, including revisions published after the server started, with no restart. Refs must still be `@sha256` digests. A prefix never covers a repository with a `pacto-inferred`, `pacto-targets`, `pacto-index` or `pacto-evidence` path segment.

The server keeps a ledger in `<prefix>pacto-evidence`: one write-once tag `evidence-<sha256 of the subject ref>` per revision that ever received evidence. On a registry without Referrers each record is a tag `evidence-<sha256 of the subject ref>-<12 hex of the record digest>` in the same repository. Tags are named by content, so a tag is never moved or reused. The ledger keeps the server stateless: after a restart it reads every subject that holds evidence back from the registry.

The registry credentials need push on `<prefix>pacto-evidence`. The ledger holds the refs and evidence of every revision under the prefix, so keep it private or no more visible than the most restricted repository under the prefix. Only the Evidence Server's credential and people allowed to see all of those repositories should read it. On GHCR the package takes its own visibility on the first push.

Keep your existing `subjects` when you add a prefix: records written before it have no ledger entry, so dropping a subject drops its history from the replay check. Set `allowedContractRepos` on each key. A key with none may report on every revision under the prefix, and the server names such keys in a startup warning:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: adapter-2026
    producerId: platform-adapter
    publicKeyFile: platform-adapter__adapter-2026.pub
    allowedObservationKinds: [ResourceProvisioned]
    allowedContractRepos: [ghcr.io/acme/payments]
```

### Reading evidence back { #evidence-storage-reading-back }

The Evidence Server reads a stored record only when its trust store admits it
now: the record's key is listed, names the record's producer and may report on
the record's contract repository (`allowedContractRepos`). It skips a record
dated in the future and keeps each target apart per contract repository. A
writer to one repository under a subject prefix therefore controls only the
evidence a trusted key may report there. A record of a key you remove from the
trust store stops being read. A malformed artifact on a revision only a ledger
names blocks writes to that revision alone.

`/ready` and `/targets` read the registry at most once every 5 seconds and
share that read between concurrent callers. An accepted envelope starts a new
read. The server checks a posted envelope's signature before it reads the
registry, so an unsigned body costs no registry request.

### CLI commands

| Command | Side | Purpose |
|---------|------|---------|
| `pacto key generate --purpose evidence` | producer | Mint an Ed25519 signing keypair. Writes `<keyId>.key` (secret, `0600`) and the public key. `--producer` is optional: with it the public key is `<producer>__<keyId>.pub`, binding the key to that producer; without it, a bare `<keyId>.pub` binds it to a producer named after the key id. |
| `pacto evidence sign` | producer | Wrap an `EvidenceSet` in a signed envelope. Reads the EvidenceSet JSON, validates it, wraps it and signs with `--key`, `--key-id`, `--producer`, `--sequence`. Default `--ttl 24h`; `--ttl 0` disables expiry. |
| `pacto evidence send` | producer | Report a signed envelope outbound to an ingestion endpoint. POSTs to `POST /api/evidence/v1/envelopes`. |
| `pacto evidence verify` | either | Verify a signed envelope against a trust store. Checks signature, freshness, producer authorization and trust. Exits non-zero on failure. |
| `pacto evidence provisioned` | producer | Write an EvidenceSet with one `ResourceProvisioned` observation about a consumer revision (`--contract`), its `--configuration` or `--dependency`, `--environment`, `--provider`, `--phase` and `--external-ref`. `--usage-not-reported` states that the adapter reports no usage for the resource, and each `--mismatch-path` names a path where the resource differs from the request after apply. See [Provisioning reports](../../operational-graph-reference.md#provisioning-reports). |
| `pacto evidence usage` | producer | Write an EvidenceSet with one `ResourceUsage` observation: the `--metric` figures and `--cost` of the resource a consumer revision asked for. See [Usage reports](../../operational-graph-reference.md#usage-reports). |
| `pacto evidence serve` | platform | Run the ingestion endpoint. Loads trust store from `--trust`, plus with `--trust-managed` the trust config Pacto writes for the keys it issues, such as the [first-party adapter](../../offer-to-teams.md#read-the-plan)'s (a key id in both is refused). Resolves every `--subject` and accepts any revision under a `--subject-prefix` (set at least one of the two), verifies and evaluates envelopes and publishes results to the registry: OCI 1.1 referrers where the registry serves them, write-once tags in `<prefix>pacto-evidence` otherwise. Listens on `127.0.0.1:8686` or `--listen-address`. `--cluster-id`, with an optional `--cluster-name` and `--cluster-name-source`, names the cluster that accepts the records. |

### Wire format

An envelope carries exactly one `EvidenceSet` plus the identity, ordering and freshness metadata the platform needs to trust and place it.

| Field | Type | Meaning |
|-------|------|---------|
| `apiVersion` | string | Protocol version. Must be `pacto.dev/evidence/v1`. |
| `kind` | string | Must be `EvidenceEnvelope`. |
| `id` | string | Unique envelope id. The CLI defaults it to a `sha256:` hash over `apiVersion`, `producer.id`, `sequence` and the evidence, so two producers reporting identical evidence get different ids. |
| `producer.id` | string | The environment that produced the envelope. Becomes the target's scope. |
| `producer.version` | string | Optional producer or collector version. |
| `producer.keyId` | string | Trust-store key id that signed this envelope. |
| `sequence` | uint64 | Monotonic per-producer counter for replay and ordering. |
| `issuedAt` | RFC3339 | When the envelope was signed. |
| `expiresAt` | RFC3339 | End of the validity window. Zero disables expiry. |
| `evidenceSet` | object | The Pacto `EvidenceSet` being reported. Top-level keys: `Subject`, `ContractRef`, `Source`, `ObservedAt`, `Observations`. |
| `signature` | object | `{ "algorithm": "Ed25519", "value": "<base64>" }` over the canonical bytes. |

A full envelope on the wire:

```json
{
  "apiVersion": "pacto.dev/evidence/v1",
  "kind": "EvidenceEnvelope",
  "id": "sha256:8f3c…",
  "producer": { "id": "edge-eu-west", "version": "1.4.2", "keyId": "edge-eu-west-2026" },
  "sequence": 42,
  "issuedAt": "2026-07-29T10:00:00Z",
  "expiresAt": "2026-07-30T10:00:00Z",
  "evidenceSet": {
    "Subject": { "kind": "service", "name": "payments-api" },
    "ContractRef": "oci://registry.example.com/acme/payments-api@sha256:1a2b…",
    "Source": "edge-collector",
    "ObservedAt": "2026-07-29T09:59:00Z",
    "Observations": [ … ]
  },
  "signature": { "algorithm": "Ed25519", "value": "2Q6d…gyZhDw==" }
}
```

**Canonical bytes.** The signature covers envelope JSON with the `signature` field omitted, re-encoded so map keys are sorted and whitespace is normalized. Transport formatting has no effect on verification.

**Immutable contract references.** A reported `ContractRef` must be an immutable `oci://…@sha256:…` digest reference. Local paths, bare refs and mutable tags are rejected.

**Bounds.** An envelope is capped at **1 MiB** and may carry at most **10,000 observations**. Oversized payloads are refused before parsing. Decoding rejects unknown fields and requires `apiVersion`, `kind`, `id`, `producer.id` and `producer.keyId`.

**Complete observation payloads.** An `Observed` observation must carry every verdict-bearing key for its kind, even when false: `present` (capability), `type` (workload), `type` and `present` (interface), `reachable` (dependency), `durable` (persistence) and `present` (configuration, plus `conformant` when `present` is `true`). Pacto rejects a missing or `null` key, so a gap never reads as a confirmed negative. Other keys, such as `protocol`, are optional.

**Freshness and replay.** `issuedAt` and `expiresAt` bound the validity window. Verification rejects expired or not-yet-valid envelopes. A zero `expiresAt` disables the expiry check. Each producer stamps a strictly increasing `sequence`. Ingestion rejects a repeated `id` or a non-increasing `sequence`. Replay protection reads its state from the registry, so it survives restarts.

### Ingestion HTTP API

The ingestion host mounts six endpoints under `/api/evidence/v1`.

| Method + path | Purpose | Success |
|---------------|---------|---------|
| `POST /api/evidence/v1/envelopes` | Accept, verify, de-duplicate, evaluate and store one envelope. | `202 Accepted` with `{ id, compliance, findings, acceptedAt }` |
| `GET /api/evidence/v1/health` | Liveness. Independent of the registry. | `200 OK` with `{ "status": "ok" }` |
| `GET /api/evidence/v1/ready` | Readiness. `503` until every exact subject resolves (a live manifest check, shared for 5 seconds), every subject prefix's ledger can be listed and each registry holding a subject has been probed once. A prefix whose ledger is empty is probed at its first commit. | `200 OK` with `{ "status": "ready" }` |
| `GET /api/evidence/v1/producers` | List the trusted producer ids the host advertises, the reporting adapters and the producers granted a contribution repository, each with its public keys. | `200 OK` with `{ "producers": [ … ], "adapters": [ … ], "contributors": [ { "producer", "repository", "keys": [ { "keyId", "publicKey" } ] } ] }`; `adapters` and `contributors` are left out when empty |
| `GET /api/evidence/v1/targets` | The latest accepted report per target for a read-only HTTP evidence source, plus the latest provisioning reports. | `200 OK` with the versioned targets DTO: schema `pacto.dev/evidence-source/v6` when it carries `extensions` (extension capability reports), `pacto.dev/evidence-source/v5` when it carries a cluster, `pacto.dev/evidence-source/v4` when it carries `usage` records, `pacto.dev/evidence-source/v3` when it carries `provisioning` records, `pacto.dev/evidence-source/v2` otherwise |
| `GET /api/evidence/v1/reports` | The signed envelopes of the latest provisioning and usage reports, so a reader in another cluster verifies each under its own trust (the delivery promoter's `delivery.evidenceURLs`). | `200 OK` with `{ "health", "truncated", "envelopes": [ … ] }` |

Targets and reports take no authentication and list contract references,
producers and the external references of provisioned resources. Keep them behind
the same network and auth boundary as the dashboard. Targets and provisioning
records share one bound, and a response cut by it sets `truncated`.

**POST status codes.** A non-2xx response is a JSON object `{ "code": <stable-code>, "message": <generic> }`. The `code` is stable and the `message` is generic; neither contains the underlying error text, keys or signature bytes. TLS termination is the host's responsibility. Signature verification is always on and cannot be disabled.

| Status | Code | When |
|--------|------|------|
| `202 Accepted` | — | Verified, evaluated and stored. |
| `400 Bad Request` | `invalid_envelope` | The body could not be read or the envelope could not be decoded. |
| `401 Unauthorized` | `unauthorized_producer` | Signature, trust, freshness failure or the key is not authorized for this producer or subject. |
| `409 Conflict` | `replay` | A duplicate `id` or an out-of-sequence `sequence`. |
| `422 Unprocessable Entity` | `contract_ref_rejected` | The contract ref is not an approved immutable digest reference. |
| `422 Unprocessable Entity` | `invalid_evidence` | The `EvidenceSet` is invalid. |
| `502 Bad Gateway` | `contract_resolution_failed` | The referenced contract could not be resolved. |
| `503 Service Unavailable` | `store_not_ready` | The server has not yet resolved its subjects, listed its ledgers or probed its registries. |
| `503 Service Unavailable` | `registry_unavailable`, `registry_incomplete` | The accepted history could not be read or could not be read completely, so the replay check could not run. |
| `503 Service Unavailable` | `store_degraded` | The record could not be published to the registry. |
| `500 Internal Server Error` | `internal_error` | An unexpected failure. |

### Registry conformance

| Operation | Requirement |
|-----------|-------------|
| **Permissions** | Pull (resolve contract, enumerate referrers, read payloads) and referrer push on every subject repository. Push on `<prefix>pacto-evidence` for write-once `evidence-` tags only. Never deletes, never moves a tag, never touches other repositories. Keep `<prefix>pacto-evidence` private or no more visible than the most restricted repository under the prefix: it holds the refs and evidence of every revision under it. |
| **Authentication** | Pacto OCI credential policy: explicit credential, `pacto login`, `GITHUB_TOKEN` for GHCR or Docker config. In Kubernetes: `evidence.registry.credentialsSecret` names an existing `kubernetes.io/dockerconfigjson` Secret. |
| **Subjects** | Exact immutable contract revisions (`--subject oci://registry.example.com/acme/checkout@sha256:<64 hex>`) or subject prefixes (`--subject-prefix oci://registry.example.com/acme/`). A subject or a prefix is required. Mutable tags, local paths, non-`oci://` refs and catalog-wide discovery rejected. A prefix never covers `pacto-inferred`, `pacto-targets`, `pacto-index` or `pacto-evidence`. |
| **Artifact format** | One OCI manifest per accepted report: a referrer in native mode, a record tagged in `<prefix>pacto-evidence` otherwise. `subject`: contract digest from `ContractRef`. `artifactType`: `application/vnd.pacto.evidence.record.v1+json`. One layer carrying `pacto.dev/evidence-record/v1`. |
| **Writer concurrency** | Single active writer: one replica, `Recreate` rollout strategy. Registry offers no compare-and-set. |
| **Retention and GC** | Pacto never deletes evidence. Retention, backup and GC are registry responsibilities. Exclude referrers of contract manifests from GC policies that prune untagged manifests. A deleted revision never blocks writes. Its referrers go with it, while its tagged records outlive it. A ledger reads at most 100,000 tags; past that it is unreadable and every write is `503`. Retention may delete old `evidence-<hash>-<12 hex>` record tags as long as it keeps the newest per producer and per target; keep every anchor tag and every `-native` marker tag. |

**Registry write access is evidence write access.** The signature is checked once at ingestion; the read path does not re-verify it.

**Readiness and partial state.** Writes fail closed when reads are incomplete.

| State | Meaning | `/ready` | `/targets` |
|-------|---------|----------|------------|
| **ready** | Every subject resolved, every ledger listed, every record valid. | `200` | `200`, authoritative |
| **partial** (bad artifact) | Every subject resolved, some record or ledger anchor unreadable. | `200` | `200` with `health.status: partial` |
| **partial** (bad subject) | Some subject or ledger failed, others read. | `503` | `200` with `health.status: partial` |
| **unavailable** | No subject or ledger readable. | `503` | `503` `registry_unavailable` |

A server with only subject prefixes and an empty ledger is ready, with an empty and authoritative `/targets`. Beside `status`, the `health` block carries the counts that say which half of a `partial` you have: `subjects`, `failedSubjects` and `invalidArtifacts`. Each ledger read counts as one subject.
