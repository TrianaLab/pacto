# Multi-cluster

One Pacto reads the Pacto resources of several clusters, and each signed-in
person sees only what each cluster's own RBAC lets them read.

Name clusters by kubeconfig context or let them join through the registry, and
every answer says which clusters it read. A consumer in any cluster still
counts when you check a change. Keys and cluster names are in
[Clusters and target keys](operational-graph-clusters.md).

Select a box for how Pacto reads clusters and what each person sees:

```mermaid
flowchart LR
    %% caption: Many clusters, one view, and each person sees only what each cluster lets them read.
    accTitle: Several clusters
    accDescr: Pacto reads several clusters, named by context or joined through the registry. People sign in, see what each cluster's RBAC allows and never see hidden clusters. Status and a filter show each cluster. Consumers and delivery span clusters, with operation records.
    join[("Join by registry")]:::registry --> read("Read clusters"):::core
    signin(["Sign-in cluster"]):::actor --> sees(["What you see"]):::actor
    read --> sees
    sees -.-> hidden("Hidden clusters"):::unknown
    subgraph per["Per cluster"]
        direction TB
        status{{"Status and filter"}}:::gate
        across("Across clusters"):::cluster
        records[("Operation records")]:::registry
    end
    read --> status
    read --> across
    across --> records
```

- `--context`, once per cluster, reads several clusters with each context's own credentials; Pacto writes nothing.
- Each cluster's API server decides what a signed-in person may see there.
- A cluster you cannot see is named in the answer and marks it partial; it is never left out.
- A consumer in another cluster that does not accept a change blocks it.

<div class="pd-details" markdown>
<section data-for="join" data-kicker="Registry" markdown>

## Join a cluster through the registry

A cluster can also join a hub as a [member](glossary.md#member) through the
registry alone, with no kubeconfig of it, and link out to the hub so that
each member reviews signed-in people with its own RBAC. See
[Member clusters](member-clusters.md).
[Install members](install-members.md) installs the chart on every cluster
your Argo CD or Flux already knows.

</section>
<section data-for="read" data-kicker="Read" markdown>

## Read several clusters (ad hoc, read-only)

Name each cluster by its kubeconfig context with `--context`, once per
cluster:

```sh
pacto dashboard --context eu-prod --context us-prod
pacto fleet status --context eu-prod --context us-prod
pacto mcp --fleet --context eu-prod --context us-prod
```

`pacto fleet`, `pacto impact`, `pacto stats` and `pacto mcp`
take `--context` beside `--k8s`. `--k8s` keeps reading the current context,
and `--k8s --context us-prod` reads both. On `pacto dashboard`, outside a pod,
the named contexts replace the current context: the dashboard neither reads
it nor signs people in against it. Each context is read with its own
credentials, even when Pacto runs in a pod with a kubeconfig it mounts itself.

These reads are read-only: Pacto reads Pacto resources only, never delivery
objects, and writes nothing in any cluster.

### Each cluster is read once

Pacto identifies a cluster by the UID of its `kube-system` namespace. Two
contexts that reach the same UID on the same server and certificate authority
are one cluster, read once through the first context. One UID on two servers,
which happens when a cluster is restored from another cluster's etcd snapshot,
is a `CLUSTER_CONFLICT`: Pacto reads only the first context and marks the
answer partial.

A context whose cluster identity Pacto cannot read is refused when other
clusters are read beside it, with a `CLUSTER_UNKNOWN` limitation that names
the context, so same-named targets of two clusters never merge. A single
context keeps working without an identity.

</section>
<section data-for="signin" data-kicker="Sign-in" markdown>

## The sign-in cluster

The dashboard signs people in against one cluster, the sign-in cluster: the
in-cluster configuration when the dashboard runs in a pod, else the first
`--context`, else the current context.

</section>
<section data-for="sees" data-kicker="RBAC" markdown>

## What each person sees

Pacto asks each cluster's API server, with that context's credentials, a
SubjectAccessReview about the signed-in person. A grant on `prod` in
`eu-prod` shows `prod` in `eu-prod` only, never `prod` in `us-prod`. Each
context's credentials need `create subjectaccessreviews` in their cluster.
A removed RoleBinding hides its namespace within a minute.

Every cluster reviews the same person the sign-in cluster signed in. This is
right when every cluster maps people the same way: one OIDC issuer with the
same claim mapping. A [member](member-clusters.md#identity-models) with
another issuer reviews people under an approved group mapping.

ServiceAccount and node identities exist in one cluster only, so Pacto reviews
a person whose user starts with `system:serviceaccount:` or `system:node:`, or
who is in the `system:serviceaccounts` or `system:nodes` group, in the sign-in
cluster only. Every other cluster is hidden from them as not reviewable.

The HTTP MCP fleet tools and the MCP delivery reads review callers in each
cluster the same way. Their sign-in cluster is always the current context, or
the in-cluster configuration in a pod, since `--context` adds clusters there.
`pacto mcp` prints it at start-up and warns when the fleet does not read it;
add `--k8s` so that ServiceAccount callers see their own cluster.

</section>
<section data-for="hidden" data-kicker="Unknown" markdown>

## Hidden clusters

A cluster a person sees nothing of is named, never silently left out. Each
one adds a `CLUSTER_HIDDEN` limitation and marks the answer partial; the
other clusters' answers stay whole and the request never fails.

| Word | Meaning |
|---|---|
| `no access` | You may read no namespace in that cluster. |
| `review failed` | The review failed or took longer than 5 seconds; the cluster shows again when a review answers. |
| `not reviewable` | Pacto has no way to review you there: no context reaches it, its identity conflicts or you signed in with a ServiceAccount or node identity of another cluster. |

A cluster that stops answering is never read as empty. The dashboard and an
MCP server keep the last good read and show it as `stale`, with its targets.
A one-shot command has no earlier read, so the cluster is `unreachable` and
the answer partial.

</section>
<section data-for="status" data-kicker="Status" markdown>

## Cluster status and filter

Every fleet answer lists each cluster in `meta.clusters`, with its status,
its access word and how many targets it shows. `pacto fleet status` prints a
`Clusters:` line with each cluster's UID, such as
`Clusters: eu-prod (5b0c...) complete, us-prod (9f1c...) no access`. A context
Pacto refused to read shows why: `conflicting id` or `unidentified`.

List one cluster's targets, and the services and revisions that run there,
with its UID. Inferred services of that cluster are listed too. An id that no
cluster has, such as a cluster's name, answers an empty list with a
`CLUSTER_FILTER_UNKNOWN` limitation:

```sh
pacto fleet entities --kind target --cluster 9f1c4e2a-... --context eu-prod --context us-prod
```

The MCP tool `pacto_fleet_entities` takes the same `cluster` argument. On the dashboard, the Services and Targets
lists show a Cluster filter with a line such as
`Showing 1 of 2 clusters (us-prod: no access)`, and Data sources shows each
cluster's status, both only when two or more clusters are known.

</section>
<section data-for="across" data-kicker="Consumers and delivery" markdown>

## Consumers and delivery across clusters

A hub's impact gate reads its own cluster and every approved member's signed
snapshot. `pacto impact --k8s`, the MCP tool `pacto_impact`, Change analysis
and a promote planned on the hub all read the same clusters. A consumer in
another member that does not accept the change blocks it and names its
owners. Data a member publishes can add attention and never clears a gate
the hub alone would hold.

A breaking change waits for a person while consumers in a cluster are
unknown:

- **A cluster that is not a member yet.** Once a person approved or removed a
  member of this hub, each pending cluster that publishes to its targets
  repository is counted in `unreadClusters`, with a `CLUSTERS_UNREAD`
  limitation. The count never names a cluster. Before any approval, and for
  clusters a person removed, nothing is counted.
- **A stale or unreachable member.** A consumer with a target there turns a
  `compatible` verdict into `unknown`, with a note that names the cluster and
  how long ago it last published. An `incompatible` verdict stays.
- **A join list Pacto could not read.** The answer stays partial.

An event answer, such as `pacto impact --removed payments`, names where each
consumer runs the same way. While clusters are not members yet, an event
answer that finds no consumer waits for a person too.

`pacto delivery plan` reads the hub's members too with `--detected`, which
finds the registry as `pacto cluster list` does.

### Cluster labels

When an answer reads more than one cluster, `pacto impact` prints a
`Clusters read:` line and a `clusters:` line under each consumer, and Change
analysis names each target in the Runs on cell with its cluster, such as
`eu-prod / checkout`.

### Delivery views

The inbox, Environments and History read delivery from every kubeconfig
context the dashboard reads that you may see. On a hub, each approved member
that no context reaches is read from the Stage records it signs, verified with
its recorder key. A namespace there shows when the member's review lets you
read its Pactos, and a record that does not verify is counted, never shown. A
held change of a member is decided on the hub with
`pacto delivery approve --intent`. Each row carries its cluster, and `listing.clusters` says how completely
each cluster was read. A namespace you may not list is counted there, and a
cluster you may not see is counted in `listing.hiddenClusters`, neither
named. Rows from another cluster are read-only: acting on one is refused with
`RemoteClusterReadOnly` and the command that acts in that cluster.

</section>
<section data-for="records" data-kicker="Records" markdown>

## Operation records

Delivery runs in one cluster. The Metrics page leaves out the operation
records of a service you may read whose Stage is in another cluster, and
counts them: `12 operation records from other clusters are not shown`. The
statistics answer carries the count as `hidden.otherClusters`. When the
dashboard cannot read the sign-in cluster's identity, every record that names
a cluster is hidden, with a `HOME_CLUSTER_UNKNOWN` limitation that counts them.

</section>
</div>

## Try it

Read two clusters at once and see each one's status on the `Clusters:` line:

```sh
pacto fleet status --context eu-prod --context us-prod
```

## Next

Let a cluster join through the registry alone: [Member clusters](member-clusters.md).
