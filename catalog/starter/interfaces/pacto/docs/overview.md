# pacto

A child Pacto installation, provisioned by its parent through the normal
offering path. Flux installs the Pacto operator chart, pinned by digest,
into the cluster a kubeconfig Secret names. The child ships with its own
contract and self-adopts its release.

## Before you use it

The platform team runs Flux once per installation (the steps: `pacto block
get offering/pacto --setup generic`), sets the parent's publisher rule and
applies the `pacto` and `pacto-helm` Configuration packages of this catalog.
The child's cluster runs no other Pacto installation.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `profile` | contract | `platform` (default) or `default` |
| `registry` | contract | the child's registry, `host[/path]` |
| `cluster` | contract | `kubeconfigRef` and `kubeconfigEntry` (default `value`), set once |
| `memberClusters` | tunable | approved members of the parent (`pacto cluster list`), distinct, up to 32 |
| `sharedCatalogs` | tunable | shared catalogs from the parent's Settings, distinct, up to 16 |
| `readerAuthRef` | contract | the Secret with a read-only pull credential for the child's registry |
| `ui` | contract | the child's dashboard, cluster-internal unless `expose` is on |

## The child's settings

The child's chart values come from its settings block. A person publishes
the child's settings to its registry (`<registry>/pacto-settings`), and
the provider adapter seeds the child's chart with the newest declaration
there once one of the parent's approvers signed it. A declaration no
approver signed, or one where an agent set a sensitive key, refuses the
change. With none published, the child starts on the chart's defaults.
The child's own settings reconciler reads the same declaration once it
runs. The core's `profile` and the inherited publisher rule fill only what
the settings leave out, and `registry` is always the core's.

## What the child inherits

The child takes the parent's publisher rule: the registry and the default
branch of `delivery.publishers` in the parent's operator chart. A parent
with no publisher rule gives the child none, so only a person's confirmation
in the child's delivery inbox accepts a signer.

The ConfigMap `<name>-pacto-bootstrap` records the member clusters and the
shared catalogs the child starts with. The child's team approves each member
(`pacto cluster approve`) and imports each catalog.

## The child governs itself

Once the release is Ready, the parent suspends it and never writes into the
child again. Changes to the child go through the child's own Settings and
`pacto block plan`. The parent influences it only through shared catalogs.
Deleting the resource leaves the child running.

## Expose the dashboard

The dashboard stays inside the child's cluster by default. Set `ui.expose:
true` and fill the `route`, `tls`, `hostname` and `login` slots, each the
name of another configuration of the service that provides `http-route`,
`certificate`, `dns-record` and `oidc-auth`. An exposed dashboard with no
`login` slot is refused with `UIExposedWithoutLogin`.

## What the parent reads

The resource status names `endpoint` (the child's dashboard inside its
cluster), `targetsRef` (the repository the child publishes its signed target
snapshots to), `credentialSecretName` (the Secret the parent reads them
with) and `bootstrapConfigMap`. Pacto shows Secret names, never a
credential.

## Outputs

Every adapter writes the status `endpoint`, `targetsRef` and
`bootstrapConfigMap`. `credentialSecretName` follows where the adapter
reports it.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **helm** (the starter offering's binding): a child Pacto installation from
  the Pacto operator chart, installed by Flux through the kubeconfig Secret.
  No extensions.

The starter `pacto` offering binds helm in every environment; an environment
binds another adapter under `adapters.<environment>` in the offering's
`producers.yaml`.
