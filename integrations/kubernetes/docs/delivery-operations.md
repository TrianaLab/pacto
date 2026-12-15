# Deliver a change

Move a cleared version through your Stages, answer the one question Pacto asks
when it holds a change, and roll back by digest when you need to.

Every change to what a [Stage](../../glossary.md#stage) runs takes the same
path: candidates, plan, propose and approve. Pacto ships what every consumer
accepts on its own, asks a person about the rest, and Flux, Argo CD or Kargo
keep applying what it chose. This page covers that path and the gates you can
add to the GitOps tools you already run.

Select a step for its command and what it checks:

```mermaid
flowchart LR
    %% caption: A version moves when its plan passes; a person answers what Pacto holds.
    accTitle: Deliver a change
    accDescr: Read where each Stage stands, list candidates, plan and propose a version, let a person answer a held change, and Flux or Argo CD apply it. A change can be cancelled or rolled back, and a team can leave Pacto delivery.
    status("Status and why"):::core --> cand("Candidates"):::service
    cand --> plan("Plan"):::core
    plan --> propose("Propose"):::core
    propose --> ask{{"A person decides"}}:::gate
    ask --> apply("Flux or Argo CD"):::external
    apply --> undo("Roll back"):::bad
    apply -.-> leave("Leave delivery"):::external
```

- `pacto delivery status --why` says where each Stage stands and the one thing that holds a version.
- `plan` predicts every gate's verdict and who would be asked, before anything moves.
- Agents propose and cancel their own changes; only people approve.
- `cancel` works until the Stage moves; after that, roll back by digest.
- Leaving delivery changes nothing that runs.

<div class="pd-details" markdown>
<section data-for="status" data-kicker="Read" markdown>

## Status and why

`pacto delivery status --service payments --why`, the MCP tool
`pacto_delivery_status` and the dashboard's service page return one row per
Stage you can see, in promotion order, read with your own identity. A
namespace you cannot list makes the answer `partial`.

| Progress | Meaning |
|---|---|
| `up-to-date` | The Stage runs its newest candidate and nothing is open on it |
| `can-promote` | Nothing holds the candidate back |
| `needs-person` | A held change or the plan waits for a person's decision |
| `blocked` | Something must change first: Ready False, no candidate, frozen, observe level, RBAC or a rejected plan |
| `unknown` | Pacto could not read what it needs to answer |

Each reason carries its fix, and a fix prints a command only when you may run
it. `paused` comes first: while the promoter is down (`PromoterNotSeen`) or
cannot read the registry (`DeliveryPaused`), every other field may be stale.

| Ready reason | Fix |
|---|---|
| `Unguarded` | Install the delivery admission policies (`delivery.enabled` on the pacto-operator chart) |
| `CandidateNotFound` | Create the OCIRepository `spec.candidates.ociRepositoryRef` names |
| `CandidateUnverified` | Set `spec.verify` on the candidate OCIRepository, then publish with `pacto publish` |
| `NoCandidateSource` | Set `spec.candidates.ociRepositoryRef`, `upstreamStage` or `upstreamRecords` |
| `ApplierUnreadable` | Create the object `spec.applyRef` names and let the promoter read it |
| `ApplierUnlabelled` | Label the applier `delivery.pacto.trianalab.io/apply-ref=<stage>` |
| `ApplierNotOCI` | Point the Application's `spec.source.repoURL` at an `oci://` repository |
| `NoApplier` | Install Flux or Argo CD; in profile platform, set `platform.flux.install=true` on the Pacto release |

</section>
<section data-for="cand" data-kicker="Step 1 of 4" markdown>

## Candidates

```bash
pacto delivery candidates -n prod --stage payments
pacto delivery plan -n prod --stage payments --to 3.0.0
pacto delivery propose -n prod --stage payments --to 3.0.0 --intent-digest sha256:...
pacto delivery approve -n prod <operation> --decision approve
```

`candidates` lists the versions a Stage may take, with their digests. `--to`
takes a version, a tag or a digest that names exactly one candidate, and the
operation records the digest.

</section>
<section data-for="plan" data-kicker="Step 2 of 4" markdown>

## What a plan says

`plan` predicts each gate's verdict and the one question a person would be
asked. Its `next` lines say which teams must sign and that an operation nobody
decides within 24 hours concludes Expired. When a promote breaks a consumer,
the plan names a version of that consumer to ship first, shown in the
dashboard as **Update these first**. Pacto never promotes the other service
itself.

### Gates on the way to production { #readiness-gate }

`pacto.impact` checks the version against the range each consumer in the
environment accepts. On a promote into a production Stage, `pacto.readiness`
then reads the version's declared
[readiness](../../contract-reference/index.md#readiness). A score below
`minScore` or an expired assessment ends in `READINESS_BELOW_MINIMUM`, which
names the missing claims and rejects the promote; nobody can accept it. No
readable readiness ends in `READINESS_UNKNOWN`, which holds the promote for a
person. A failed gate refuses the operation with
[`GateFailed`](../../refusal-reference.md#delivery).

</section>
<section data-for="propose" data-kicker="Step 3 of 4" markdown>

## Propose

`propose` with the plan's intent digest raises the operation, and refuses with
`PlanStale` when anything moved since the plan.

A restore (`pacto delivery propose --type restore --configuration <name>`)
brings back the backup of one configuration through an offering that lists
it under `x-pacto-restore`. It moves no version, admits only the namespace
the backup came from or a new one a person names (`RestoreNotAllowed`), and
waits for a person before it replaces anything. See
[Restore a backup](../../provision-infrastructure.md#restore-a-backup).

### Operations Pacto raises { #confirm-a-new-publisher }

The promoter raises its own operations and holds them for a person: a `trust`
operation when a Stage finds a CI signer nothing covers (see
[confirm a new signer](access-and-security.md#confirm-a-new-signer)), and a
`provision` operation when a running revision asks an offering for a change
(see [Create infrastructure](../../provision-infrastructure.md)). Neither moves
a version. An `adopt` or `release` operation switches a declared application
between Git and its signed bundle
([From GitOps to OCIOps](delivery-setup.md#from-gitops-to-ociops)).

</section>
<section data-for="ask" data-kicker="Step 4 of 4" markdown>

## Why you were asked

Pacto holds a change and asks the [owner team](../../glossary.md#owner-team)
of each affected service when:

- it would break a consumer, or miss a guarantee a consumer requires;
- its contract does not back the Stage's environment;
- a check said Unknown;
- the Stage asks for every promote (`approval.always`) or is on advise;
- the change is breaking and the Stage ships only non-breaking changes on its own;
- the version changes who owns the service, or its number is too small for the change;
- someone asked to raise the Stage's level, or to roll back past a version a consumer moved to.

## Look, then decide

```bash
kubectl get operations.delivery.pacto.trianalab.io -n prod   # PHASE shows Held
pacto delivery explain -n prod <change>                       # what is asked and why
pacto delivery approve -n prod <change> --decision approve    # or accept-unknown, or reject
```

| Answer | Use it when | What happens |
|---|---|---|
| `approve` | The question says "Approve" | Once every team asked has approved, the version goes ahead |
| `accept-unknown` | A check said Unknown and you accept the risk | The version goes ahead and the record says "accepted" |
| `reject` | You do not want this version here | The Stage keeps what it runs, or rolls back if it already shipped |

In the dashboard, **Delivery** opens the **Inbox**: each change leads with the
question and the cards **If you approve** and **If you reject**. A held change
nobody answers ends after 24 hours as `Expired`, and the person who asked can
withdraw it with `pacto delivery cancel`.

## What you need to be allowed

You decide when you may update the Stage's workload, such as with the
built-in `edit` role in its namespace. A service account or an agent group
never approves. When your admin sets `delivery.promoter.authFreshness`, you
sign in again in your browser before you decide.

| Identity | May | May not |
|---|---|---|
| Agent | propose, read and cancel its own operations | approve, freeze, unfreeze, edit the pointer |
| Person | propose, cancel, approve when asked, freeze, unfreeze | write status |
| Break-glass (`pacto:break-glass`) | override and edit `spec.ref.digest` | |

</section>
<section data-for="apply" data-kicker="Apply" markdown>

## Flux or Argo CD applies it

An approved change moves the digest your Flux or Argo CD source points at, and
that tool applies it. Follow one version through every Stage, or read the
signed record of one change:

```bash
pacto delivery lifecycle --service payments --version 3.0.0
pacto delivery record get -n prod --stage payments sha256:...
```

</section>
<section data-for="undo" data-kicker="Undo" markdown>

## Cancel and roll back

`cancel` works until the pointer moves; after that, propose
`--type rollback --undoes <operation>`. A consumer whose range does not accept
the version you return to approves the rollback first. `pacto mcp --delivery`
gives agents the same steps, with propose and cancel only when the cluster
says the caller is an agent.

## Roll back by hand

```bash
pacto delivery blame -n prod --stage payments   # the "change:" line is the change to undo
pacto delivery undo -n prod <change>            # prints the exact rollback command; changes nothing
```

After a manual rollback the Stage holds until a person unfreezes it or asks
for a new version. The dashboard's **History** view has an **Undo** button.

## When a Stage is frozen

A failed version or a forced one freezes the Stage. Fix the cause, then:

```bash
pacto delivery propose -n prod --stage payments --type unfreeze --reason "fixed the config"
```

An unfreeze takes effect at once and also clears `HOLD`. Without update rights
on the workload you are refused with `CannotUpdateWorkload`; with answers
narrowed to owner teams, a person of another team is refused with
`NotYourTeam`. The dashboard's **Stages** view has an **Unfreeze** button.

## Force a version (break-glass)

Someone in the [break-glass](../../glossary.md#break-glass) group can force a
version past every check. It shows in the history and freezes the Stage:

```bash
to=$(kubectl -n prod get operations.delivery.pacto.trianalab.io <change> -o jsonpath='{.spec.params.to}')
pacto delivery propose -n prod --stage payments --type override --to "$to" --reason "why"
```

</section>
<section data-for="leave" data-kicker="Exit" markdown>

## Leave Pacto delivery

Set `delivery.enabled=false`, move off `profile: platform` if you use it, and
run `helm upgrade`, or `helm uninstall` the chart. The delivery CRDs, your Stages and history, the workloads and the
signed records stay; created namespaces stay unless
`delivery.uninstall.deleteNamespaces=true`. From then on, set the Flux
`OCIRepository` `spec.ref` or the Argo CD `targetRevision` yourself, and keep
Flux checking signatures with `spec.verify`:

```yaml
spec:
  verify:
    provider: cosign
    matchOIDCIdentity:
      - issuer: "^https://token\\.actions\\.githubusercontent\\.com$"
        subject: "^https://github\\.com/acme/payments/\\.github/workflows/release\\.yml@refs/heads/main$"
```

With a private Sigstore root, point each `OCIRepository` at a Secret holding
`trusted_root.json` with `spec.verify.trustedRootSecretRef`. Set
`delivery.enabled=true` again to come back.

</section>
</div>

Without Pacto delivery, the same verdict can gate the GitOps tools you run.
Select a tool for its snippet:

```mermaid
flowchart LR
    %% caption: The contract verdict stops the next rollout step in each tool.
    accTitle: GitOps promotion gates
    accDescr: The Pacto verdict feeds a Flux health check and an Argo CD health check. A sync gate on the Argo CD repo server checks every render, and Kargo verifies each promotion.
    verdict("Pacto verdict"):::core --> flux("Flux"):::external
    verdict --> argo("Argo CD"):::external
    sync{{"Sync gate"}}:::gate --> argo
    verdict --> kargo("Kargo"):::external
```

- A `NonCompliant` Pacto turns a Flux Kustomization unready or an Argo CD Application Degraded.
- The health checks stop the next step; the sync gate stops the render before Argo CD applies anything.
- Kargo verifies Freight after it promotes, so a failed check keeps it from the next Stage.
- An unverified answer never passes by default.

<div class="pd-details" markdown>
<section data-for="verdict" data-kicker="Verdict" markdown>

## Timing

The gate is as fresh as the verdict behind it.

| Change | When it becomes `NonCompliant` |
| --- | --- |
| A mismatch: workload, persistence or configuration | The first reconcile after the workload is observed |
| An absence: a missing interface, dependency, Secret or ConfigMap | After the [stabilization window](troubleshooting.md#stabilization-delay) (default two minutes) plus one requeue |

A `Compliant` verdict says the workload matches its contract, and nothing
about request errors.

</section>
<section data-for="flux" data-kicker="Flux" markdown>

## Flux

Flux reads the verdict through `spec.healthCheckExprs` (kustomize-controller
v1.5.0 and later). The snippet fails closed: a verdict it does not recognise
holds the deploy until it times out. Keep `timeout` above the stabilization
window, and move `Warning` to `failed` if warnings should block:

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/flux-kustomization.yaml"
```

To hold the next reconcile on an impact verdict, see
[Pacto with Flux](delivery-setup.md#pacto-with-flux).

</section>
<section data-for="argo" data-kicker="Argo CD" markdown>

## Argo CD

A resource health customization in `argocd-cm` gives a Pacto its health.
Apply it as a merge patch and restart the controller, which reads it only at
startup:

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/argocd-cm-pacto-health.yaml"
```

```bash
kubectl -n argocd patch configmap argocd-cm --type merge \
  --patch-file argocd-cm-pacto-health.yaml
kubectl -n argocd rollout restart statefulset/argocd-application-controller
```

`argocd admin settings resource-overrides health` evaluates the customization
against a real Pacto with no sync. A `Compliant` Pacto prints
`STATUS: Healthy`; a key that did not take prints
`Health script is not configured` and still exits 0.

</section>
<section data-for="sync" data-kicker="Render" markdown>

## Gate every Argo CD sync

A Config Management Plugin sidecar on `argocd-repo-server` renders each
Application folder that holds a `pacto.yaml`, runs `pacto impact --running`
against what runs on your clusters and hands Argo CD the manifests only after
a pass. List each cluster's target snapshot in `PACTO_TARGET_SNAPSHOT`.
To gate declared Applications only, see
[Pacto with Argo CD](delivery-setup.md#pacto-with-argo-cd).

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/argocd-cmp-pacto.yaml"
```

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/argocd-repo-server-pacto-patch.yaml"
```

| `pacto impact` | The render |
| --- | --- |
| `0` clear | Passes |
| `1` blocked or could not run | Fails |
| `2` unverified | Fails unless `PACTO_ALLOW_UNVERIFIED` allows it |

An Application with an explicit source type runs the same check as a PreSync
Job instead:

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/argocd-presync-pacto-impact.yaml"
```

</section>
<section data-for="kargo" data-kicker="Kargo" markdown>

## Kargo

One shared `ClusterAnalysisTemplate` runs `pacto impact --running` on each
Freight's contract bundle (Kargo v1.12 or later, with Argo Rollouts). Each
Stage names its bundle in `vars.pactoBundle` and lists `pacto-impact` under
`verification.analysisTemplates`.

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/kargo-cluster-analysis-template.yaml"
```

With `targets: k8s`, Kargo reads its own cluster and needs this role:

```yaml
--8<-- "tests/acceptance/kind/fixtures/gitops/kargo-impact-rbac.yaml"
```

The reason a Freight failed is in the AnalysisRun's Job log.

</section>
</div>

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

## Try it

Check the first step in the tool you run:

=== "Pacto delivery"

    ```bash
    pacto delivery candidates -n prod --stage payments
    ```

=== "Argo CD"

    ```bash
    kubectl -n argocd get cm argocd-cm \
      -o jsonpath='{.data.resource\.customizations\.health\.pacto\.trianalab\.io_Pacto}'
    ```

=== "Kargo"

    ```bash
    kubectl get clusteranalysistemplates.argoproj.io pacto-impact
    ```

## Next

Ask for infrastructure the same way: [Create infrastructure](../../provision-infrastructure.md).
