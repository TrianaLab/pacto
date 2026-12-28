# vcluster

The vcluster interface: a virtual Kubernetes cluster for one environment,
the same on every adapter. The starter adapter runs
[vcluster](https://www.vcluster.com) in the environment's namespace of the
host cluster. It needs no cloud account, which makes it the default for
previews. Inside it runs the member baseline: the Pacto operator at the
host's version with profile `platform`, Flux, the gateway and cert-manager.

## Before you use it

The platform team runs the Pacto operator chart with profile `platform` and
`platform.flux.install` (or its own Flux) and Crossplane, then applies the
`vcluster` and `vcluster-vcluster` Configuration packages of this catalog. Crossplane composes
ServiceAccounts, Roles, RoleBindings, Flux sources and HelmReleases in the
environment's namespace: the platform team grants that to Crossplane's
ServiceAccount with a ClusterRole labelled
`rbac.crossplane.io/aggregate-to-crossplane: "true"`, including `escalate`
and `bind` on Roles.

The Composition reads the member operator chart from the ConfigMap
`pacto-operator-idp-member` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.
`platform.member.chart` names the chart, `platform.member.chartDigest` (required) is
the digest it is pulled by and `platform.member.values` adds values such as an
image mirror. The baseline values always win. Without a digest the
Composition composes nothing (`MemberChartUnpinned`).

## Core

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `vcluster-small` or `vcluster-standard` |
| `kubernetesVersion` | contract | `1.35` or `1.36`, default `1.36`, set once |
| `ttlHours` | tunable | 0 to 720, default 0: the virtual cluster never expires |

`vcluster-small` caps the control plane at 1 CPU and 2Gi with a 5Gi volume;
`vcluster-standard` at 2 CPU and 4Gi with a 20Gi volume.

## Outputs

The resource status names the Secret `<environment>-kubeconfig`
(`kubeconfigSecret`), whose key `kubeconfig` holds a kubeconfig for the
virtual cluster with the server `https://<resource>.<namespace>.svc:443`,
reachable inside the host cluster. A `<resource>` name longer than 52
characters becomes its first 43 characters and 8 hexadecimal digits of its
SHA-256 hash: the vcluster StatefulSet takes that name, and the
`controller-revision-hash` label on its pods adds 11 characters to it within
the 63-byte label limit. `<environment>` is the resource's
label `pacto.trianalab.io/environment`, else its name. `cluster.oidcIssuer` is the
issuer of the virtual cluster's service account tokens and
`cluster.issuerCA` the certificate authority it serves them with; `cluster.uid` and
`cluster.memberKeyID` follow once the member Pacto runs, and `expiresAt`
with `ttlHours`.

## Guarantees

Every adapter keeps the cluster's state (`state`: stateful, local,
persistent, `dataCriticality: medium`) and reports the identity above, by
which a produced cluster joins the hub.

## Adapters

- **vcluster** (the starter offering's binding): vcluster in the
  environment's namespace through Flux, with the member baseline inside it.
  No extensions. Its `docs/setup/generic.md` lists what the host runs for it.

## As an environment

The offering produces a cluster: it declares the capability
`pacto.trianalab.io/cluster`, and its status carries `cluster.uid`,
`cluster.oidcIssuer` and `cluster.memberKeyID`. A service names it in
`environments[].offering`, and Pacto plans the environment with
`pacto block plan environment-offering/<name>`. The virtual cluster syncs
its ConfigMaps to the host namespace, so the Composition reads the member
operator's cluster id and installation key from its `pacto-operator-detected`
ConfigMap once it runs. The cluster then joins the hub as a member with no
manual step.

Under a hub the Composition also reads the hub's EnvironmentConfig
`pacto-member-baseline`. The member then dials the hub, publishes to its
registry, trusts its publishers, runs Crossplane for its own offerings and
takes member requests for its environment only. It trusts the hub's
publishers: the publisher rule, the signed delivery policy with its signers
and, when the baseline names one, the hub's Sigstore trusted root. The
organization provisions the hub's CA ConfigMap and the registry pull Secret
the baseline names in the virtual cluster, and the trusted-root Secret the
baseline names (key `trusted_root.json`) in the resource's namespace. While
that Secret cannot be read the Composition composes nothing
(`TrustedRootUnread`).

The admin kubeconfig and its copy `<environment>-kubeconfig` stay in the
resource's namespace. The Composition composes no RBAC there, and Pacto
reads no Secret there. The installer ServiceAccount the HelmReleases run as
owns the cluster it installs; only Crossplane and Pacto make it act. People
and a PactoInstallation (`cluster.kubeconfigRef`, read by Flux) reach the
cluster through the copy.

## Expiry and deletion

With `ttlHours` the resource status carries `expiresAt`. Pacto raises an
attention item 14 days before it and an error once it is past; deleting the
environment stays a person's decision. Deleting the resource uninstalls the
member release first, then the virtual cluster. Its volume is kept: delete
the PersistentVolumeClaim `data-<resource>-0` to drop its data.
