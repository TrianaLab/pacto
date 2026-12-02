# vcluster

A virtual Kubernetes cluster for one environment, run by
[vcluster](https://www.vcluster.com) in the environment's namespace of the
host cluster. It needs no cloud account, which makes it the default for
previews. Inside it runs the member baseline: the Pacto operator at the
host's version with profile `platform`, Flux, the gateway and cert-manager.

## Before you use it

The platform team runs the Pacto operator chart with profile `platform` and
`platform.flux.install` (or its own Flux) and Crossplane, then applies the
`vcluster` Configuration package of this catalog. Crossplane composes
ServiceAccounts, Roles, RoleBindings, Flux sources and HelmReleases in the
environment's namespace: the platform team grants that to Crossplane's
ServiceAccount with a ClusterRole labelled
`rbac.crossplane.io/aggregate-to-crossplane: "true"`, including `escalate`
and `bind` on Roles.

The Composition reads the member operator chart from the ConfigMap
`pacto-operator-idp-member` in `pacto-operator-system`, which the operator
chart renders when installed as release `pacto-operator` in that namespace.
`platform.member.chart` names the chart, `platform.member.chartDigest` pins it by
digest (the host's chart version otherwise) and `platform.member.values` adds
values such as an image mirror. The baseline values always win.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `vcluster-small`, `vcluster-standard` |
| `kubernetesVersion` | contract | `1.35` or `1.36`, default `1.36`, set once |
| `ttlHours` | tunable | 1 to 720; without it the virtual cluster never expires |

`vcluster-small` caps the control plane at 1 CPU and 1Gi with a 5Gi volume;
`vcluster-standard` at 2 CPU and 4Gi with a 20Gi volume.

## What the service reads

The resource status names the Secret `<resource>-kubeconfig`, whose key
`config` holds a kubeconfig for the virtual cluster with the server
`https://<resource>.<namespace>.svc:443`, reachable inside the host
cluster. `oidcIssuer` is the issuer of the virtual cluster's service account
tokens, `https://<resource>.<namespace>.svc`.

## Expiry and deletion

With `ttlHours` the resource status carries `expiresAt`. Pacto raises an
attention item 14 days before it and an error once it is past; deleting the
environment stays a person's decision. Deleting the resource uninstalls the
member release first, then the virtual cluster. Its volume is kept: delete
the PersistentVolumeClaim `data-<resource>-0` to drop its data.
