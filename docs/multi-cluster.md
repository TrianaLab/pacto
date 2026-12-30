# Several clusters

One Pacto reads every cluster you run, and each signed-in person sees only what each cluster's own RBAC lets them read.

Read clusters through your kubeconfig contexts, or let them join a hub through
the registry alone, with no network path between them. A consumer in any
cluster still counts when you check a change, and delivery reaches members
without the hub writing into them. Keys and cluster names are in
[Clusters and target keys](operational-graph-reference.md#operational-graph-clusters).

The first diagram shows how a hub reads its clusters:

```mermaid
flowchart LR
    %% caption: Members publish to the registry, a person approves them and each cluster reviews its own readers.
    accTitle: How a hub reads its clusters
    accDescr: Kubeconfig contexts and member clusters reach the hub. A member publishes a snapshot to the registry, a person approves it and the member reviews people over a live channel. Each person sees what each cluster allows, and clusters they cannot see are named as hidden.
    ctx("Kubeconfig contexts"):::external --> hub("Hub"):::core
    member("Member cluster"):::cluster -- "publishes" --> reg[("Registry")]:::registry
    reg --> hub
    approver(["Approver"]):::actor -- "approves" --> hub
    member -- "live channel" --> hub
    hub --> sees(["What you see"]):::actor
    ctx ~~~ member
    sees -.-> hidden("Hidden clusters"):::unknown
```

- `--context`, once per cluster, reads several clusters with each context's own credentials; Pacto writes nothing.
- A member joins through the registry and counts only after a person approves its key.
- Each cluster's API server decides what a signed-in person may see there.
- A cluster you cannot see is named in the answer and marks it partial.

<div class="pd-details" markdown>
<section data-for="ctx" data-kicker="Read" markdown>

## Read several clusters { #clusters }

Name each cluster by its kubeconfig context:

```sh
pacto dashboard --context eu-prod --context us-prod
pacto fleet attention --by-category --context eu-prod --context us-prod
pacto mcp --fleet --context eu-prod --context us-prod
```

`pacto fleet`, `pacto impact`, `pacto stats` and `pacto mcp` take `--context`
beside `--k8s`. These reads are read-only. Two contexts that reach the same
cluster are read once; one cluster identity on two servers is a
`CLUSTER_CONFLICT`, and a context with no readable identity beside others is
refused with `CLUSTER_UNKNOWN`.

A parent installation also reads the fleets of child installations it names
([fleet federation](operational-graph-reference.md#fleet-federation)).

</section>
<section data-for="member" data-kicker="Member" markdown>

## Join a cluster as a member {#member-clusters}

A [member](glossary.md#member) joins a [hub](glossary.md#hub) through the
registry alone. Install the operator there with `--set registry=ghcr.io/acme`
and nothing else; it publishes its signed snapshot to
`ghcr.io/acme/pacto-targets:cluster-<uid>`. A scope `namespace` cluster can be
a member but never a hub.

### Install members {#install-members}

Install the chart on every cluster your Argo CD or Flux already knows. First
grant the reads on the hub with `clusterInventory.enabled=true` and
`clusterInventory.secretNamespaces`, then generate the files:

```sh
pacto cluster install --from argocd --detected k8s:pacto-operator-system/pacto-operator-detected > pacto-members.yaml
```

`--from flux` writes an OCIRepository and HelmReleases instead, and `--push`
publishes the files as one OCI artifact pinned by digest. Label the hub's own
cluster Secret `pacto.trianalab.io/install=false` so no cluster gets a second
release. Give each member a push credential without delete as
`registryPullSecret`. Removal orphans: Pacto keeps running until you
`helm uninstall` it.

Flux verifies the default member chart's keyless signature, and
`--chart-digest sha256:<digest>` pins it so that moving its tag changes
nothing. A mirror passed with `--chart` gets no signature check, so pin it.
Argo CD checks no chart signature. Without `--chart-digest` it pulls the
chart by version, and the command warns about it. With `--chart-digest` the
ApplicationSet pulls the chart as a native OCI source at that digest, which
needs Argo CD 3.1 or later.

</section>
<section data-for="member-to-reg" data-kicker="Snapshot" markdown>

## A member publishes its snapshot

### The registry boundary {#the-registry-boundary}

Every member pushes to `pacto-targets`. Give members credentials without
delete and turn on tag immutability where the registry offers it. A record
names the key it approves, so a swapped tag never makes a member.

</section>
<section data-for="reg" data-kicker="Registry" markdown>

## The registry

For a private registry, add a pull-only Secret to the hub's
`dashboard.ociSecrets`. Never reuse `registryPullSecret`: it can push.

</section>
<section data-for="approver" data-kicker="Approve" markdown>

## A person approves each member

The new cluster shows as pending on Data sources, in
`pacto cluster list --registry ghcr.io/acme` and in `pacto_fleet_clusters`.
Compare the key id with the member's admin, then:

```sh
pacto cluster approve 9f1c4e2a --key sha256:<snapshotKeyID> --name eu-prod --registry ghcr.io/acme
```

Approvers need the `approve` verb on `clusterjoins.pacto.trianalab.io`, bound
to users. `pacto cluster remove 9f1c4e2a --registry ghcr.io/acme` records a
signed revocation.

</section>
<section data-for="approver-to-hub" data-kicker="Approval" markdown>

## The approval

The hub checks every approval each time it reads it, so a person who loses
the grant turns their approvals pending. A rebuilt cluster or a new key shows
pending again.

A cluster an [environment offering](integrations/kubernetes/delivery-setup.md#environment-compositions)
produced joins with no manual step. Its composition installs the Pacto
operator as a member, the provisioning adapter reports the cluster's UID and
key id in its signed evidence, and the promoter records a join signed by the
recorder key when the member's snapshot names the same UID and key. Its
approver reads `provision:<namespace>/<operation>`. Every reader counts that
join only when the hub recorder's public key verifies it, read from the
installation's publisher trust config (`delivery.recorder.signing.publicKey`
or keyless recorder signing). A snapshot with the right UID and another key
never joins, and a member whose key changes shows pending until a new join
names it. When the environment retires, the promoter records a removal; a
person's own approval or removal wins.

</section>
<section data-for="hub" data-kicker="Hub" markdown>

## The hub

A hub sets `delivery.enabled=true` and `delivery.identities.signers` on its
operator. Every fleet answer lists each cluster in `meta.clusters`, and
`pacto fleet attention --by-category` prints a `Clusters:` line. Filter one cluster with
`pacto fleet entities --kind target --cluster <uid>` or the dashboard's Cluster
filter. Delivery rows of another cluster are read-only: acting on one is
refused with [`RemoteClusterReadOnly`](refusal-reference.md#delivery); run
the action against that cluster instead.

</section>
<section data-for="member-to-hub" data-kicker="Live channel" markdown>

## Review people through a live channel {#review-people-through-a-live-channel}

Set `hub.url: https://pacto.acme.com` on an approved member. Its operator dials
the hub, signs in with its approved installation key, already signing its
upgrade request, and answers one question
with its own SubjectAccessReview: may this person list this resource here? It
opens no port. Until then signed-in people see the member hidden and counted.
Upgrade members with the hub: the hub refuses the link of a member from an
older release.

### Identity models {#identity-models}

With a shared issuer, the hub exchanges the person's token for one whose
audience is that member only. With different issuers, a person with `approve`
on clusterjoins approves a group mapping:

```sh
pacto cluster map-groups 9f1c4e2a --issuer https://login.other.example --map ops=ops-readers --registry ghcr.io/acme
```

</section>
<section data-for="sees" data-kicker="RBAC" markdown>

## What each person sees

Each cluster's API server reviews the signed-in person. A grant on `prod` in
`eu-prod` shows `prod` in `eu-prod` only. A ServiceAccount or node identity is
reviewed in the sign-in cluster only.

</section>
<section data-for="hidden" data-kicker="Unknown" markdown>

## Hidden clusters

Each hidden cluster adds a `CLUSTER_HIDDEN` limitation; the others stay whole.

| Word | Meaning |
|---|---|
| `no access` | You may read no namespace in that cluster. |
| `review failed` | The review failed or took longer than 5 seconds. |
| `not reviewable` | Pacto has no way to review you there. |

A cluster that stops answering shows its last good read as `stale`.

</section>
</div>

The second diagram follows a change across clusters:

```mermaid
flowchart LR
    %% caption: The hub asks, each member decides with its own gates, and consumers anywhere count.
    accTitle: Delivery across clusters
    accDescr: A person on the hub signs a request into the member's request stream. The member checks it and raises a promote on its own Stage. A follower Stage reads an upstream Stage's signed records. Consumers in other clusters feed the impact gate.
    person(["Person on the hub"]):::actor -- "signs a request" --> reqs[("Request stream")]:::registry
    reqs --> checks{{"Member checks"}}:::gate
    checks --> mstage[["Member Stage"]]:::stage
    upstream[["Upstream Stage"]]:::stage -- "signed records" --> follower[["Follower Stage"]]:::stage
    consumers("Consumers elsewhere"):::service --> impact{{"Impact gate"}}:::gate
    mstage ~~~ upstream
    follower ~~~ consumers
```

- The hub writes nothing into a member and needs no route to one.
- A member raises a promote only for a person its own RBAC allows.
- A follower Stage takes only what its upstream verified.

<div class="pd-details" markdown>
<section data-for="person" data-kicker="Deliver" markdown>

## Deliver through a member {#deliver-through-a-member}

Plan a promote by service and environment with the digest `pacto publish`
printed, then confirm with the command the plan prints:

```sh
pacto delivery plan --service billing --environment production \
  --to sha256:5e1f... --registry ghcr.io/acme
pacto delivery propose --service billing --environment production \
  --to sha256:5e1f... --registry ghcr.io/acme --confirm
```

An agent hands that command to a person: `pacto_delivery_operation_propose`
answers `MemberRequestNeedsPerson`.

</section>
<section data-for="person-to-reqs" data-kicker="Request" markdown>

## A signed request

The confirm step signs one request per placed member, keyless as you. When the
placement reads only in part, it answers `PlacementUnknown` and signs nothing.

</section>
<section data-for="reqs" data-kicker="Stream" markdown>

## The request stream

Each member reads its own stream in `<registry>/pacto-targets` every 30
seconds.

</section>
<section data-for="checks" data-kicker="Checks" markdown>

## What the member checks

A person signed it (`NotAPerson`), it names this cluster
(`NotForThisCluster`) and has not expired (`RequestExpired`), one Stage
matches (`NoStage`, `OutsideAllowlist`, `AmbiguousStage`), the Stage has not
moved (`PointerMoved`) and the person may create Operations there
(`NotAllowedHere`). `delivery.remote.allow` narrows what a member takes.

</section>
<section data-for="mstage" data-kicker="Outcome" markdown>

## The member's Stage

The member's own gates and approvals decide. Each outcome is a record the
hub reads: `waiting`, `refused`, `raised`, `held`, `applied`, `failed` or
`concluded`. Approve a `held` member from the hub with
`pacto delivery approve --intent <record> --registry ghcr.io/acme --decision approve`.

A member's recorder hands each change of a `control-plane` offering to the
hub on its own stream, `provisions/<hub uid>/<member uid>`. The hub's
provider adapter applies a handed change only when the recorder key of a
member the hub approved signed it, and only a change that renders on the hub.

</section>
<section data-for="upstream" data-kicker="Upstream" markdown>

## Follow a Stage in another cluster {#follow-a-stage-in-another-cluster}

A Stage can follow a Stage in another cluster through its signed records. Run
the recorder upstream, trust its key downstream and name the stream:

```yaml
apiVersion: delivery.pacto.trianalab.io/v1
kind: Stage
metadata: {name: payments, namespace: prod}
spec:
  service: {name: payments}
  environment: prod
  applyRef: {name: payments}
  candidates:
    upstreamRecords:
      repository: registry/delivery/streams
      stream: 8d1e…/staging/payments
```

</section>
<section data-for="upstream-to-follower" data-kicker="Records" markdown>

## Signed records

The follower takes a promote that `Succeeded`, `Verified` and passed the
published gate upstream, and never a version that failed there. Its own gates
still run.

</section>
<section data-for="follower" data-kicker="Follower" markdown>

## When the records cannot be trusted {#when-the-records-cannot-be-trusted}

Without `delivery.promoter.upstreamTrust` the Stage is not `Ready`
(`UpstreamUntrusted`). A gap, a fork or an unreadable registry reads
`UpstreamUnreadable`. Removed or rewritten records keep it not `Ready` until a
person clears the mark:

```bash
kubectl patch stage <stage> -n <namespace> --subresource=status --type=merge \
  -p '{"status":{"upstreamSeen":null}}'
```

</section>
<section data-for="consumers" data-kicker="Consumers" markdown>

## Consumers and delivery across clusters {#consumers-and-delivery-across-clusters}

A hub's impact gate reads its own cluster and every approved member's signed
snapshot. A consumer in another member that does not accept the change blocks
it and names its owners.

</section>
<section data-for="impact" data-kicker="Unknown" markdown>

## The impact gate

A breaking change waits for a person while consumers are unknown: a pending
cluster (`CLUSTERS_UNREAD`), a stale or unreachable member or a join list
Pacto could not read.

</section>
</div>

## Try it

Read two clusters at once and see each one's status on the `Clusters:` line:

```sh
pacto fleet attention --by-category --context eu-prod --context us-prod
```

## Next

[Control who sees and changes what](integrations/kubernetes/access-and-security.md).
