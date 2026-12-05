# secrets-store

The keys one service reads from a secret backend, synced into the Secret
`<resource>-secrets` in its namespace by
[External Secrets Operator](https://external-secrets.io).

## Before you use it

The platform team installs External Secrets Operator and, for the
`openbao` class, OpenBao (`docs/setup/generic.md`), then applies the
`secrets-store` Configuration package of this catalog.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `openbao`, `aws-secrets-manager`, `gcp-secret-manager` or `azure-key-vault` |
| `serviceAccountName` | contract | the service account the store authenticates as, set once |
| `region` | contract | the region, project or vault name of a cloud backend |
| `entries` | tunable | up to 32 pairs of a Secret key and a backend key |
| `refreshMinutes` | tunable | 1 to 1440, default 60 |
| `ui` | contract | the OpenBao web UI, cluster-internal unless `expose` is on |

## Expose the UI

The UI stays inside the cluster by default. Set `ui.expose: true` to serve
it outside the cluster, and fill its four slots, each the name of another
configuration of the service that provisions it from the catalog:

| Slot | Offering | What it adds |
|---|---|---|
| `route` | `http-route` | the route on the Gateway |
| `tls` | `certificate` | the certificate for the route's host |
| `hostname` | `dns-record` | the DNS record for the route's host |
| `login` | `oidc-auth` | the login in front of the route |

Each slot is replaceable with any configuration that provides the same
offering. On the offering page of the dashboard, "Expose the UI" fills the
four slots from the catalog, shows the address the team gets, what each
slot adds and its labels, and turns the snippet into the composite as one
declaration; `pacto_fleet_get` returns the same composite as
`consume.exposeUI`. An exposed UI with no `login` slot is refused with
`UIExposedWithoutLogin` by `pacto check`, the plan, MCP and the dashboard.

## What the service reads

The resource status names the Secret in `secretName`. Mount it or read
its keys as environment variables. Pacto shows the Secret name and its
keys, never a value. The backend is reached through workload identity: no
static credential is stored.
