# secrets-store

The keys one service reads from a secret backend, synced into the Secret
`<resource>-secrets` in its namespace by [External Secrets
Operator](https://external-secrets.io).

## Before you use it

The platform team installs External Secrets Operator and the backend of the
adapter it binds (each adapter's `docs/setup/generic.md`; the openbao
adapter needs OpenBao in the cluster), then applies the `secrets-store`
package and the adapter's package of this catalog, such as
`secrets-store-openbao`. A cloud adapter takes its region, vault or project
from the offering's binding (`region`, platform-owned).

## Core

| Parameter | Tier | Values |
|---|---|---|
| `serviceAccountName` | contract | the service account the store authenticates as, set once |
| `entries` | tunable | up to 32 pairs of a Secret key and a backend key |
| `refreshMinutes` | tunable | 1 to 1440, default 60 |

## Expose the OpenBao UI

The openbao adapter's extension `ui` serves the OpenBao web UI. It stays
inside the cluster by default. Set `extensions.openbao.ui.expose: true` to
serve it outside the cluster, and fill its four slots, each the name of
another configuration of the service that provisions it from the catalog:

| Slot | Offering | What it adds |
|---|---|---|
| `route` | `http-route` | the route on the Gateway |
| `tls` | `certificate` | the certificate for the route's host |
| `hostname` | `dns-record` | the DNS record for the route's host |
| `login` | `oidc-auth` | the login in front of the route |

Each slot is replaceable with any configuration that provides the same
offering. On the offering page of the dashboard, "Expose the UI" fills the
four slots from the catalog, shows the address the team gets, what each slot
adds and its labels, and turns the snippet into the composite as one
declaration; `pacto_fleet_get` returns the same composite as
`consume.exposeUI`. An exposed UI with no `login` slot is refused with
`UIExposedWithoutLogin` by `pacto check`, the plan, MCP and the dashboard.

## What the service reads

The resource status names the Secret in `secretName`. Mount it or read its
keys as environment variables. Pacto shows the Secret name and its keys,
never a value. The backend is reached through workload identity: no static
credential is stored.

## Outputs

Every adapter writes the status `secretName`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **openbao** (the starter offering's binding): secrets from OpenBao in the
  cluster, synced by External Secrets Operator. Extensions: `ui`
  (consumer-owned).
- **awsSecretsManager**: secrets from AWS Secrets Manager, synced by
  External Secrets Operator. Extensions: `region` (platform-owned).
- **azureKeyVault**: secrets from Azure Key Vault, synced by External
  Secrets Operator. Extensions: `region` (platform-owned).
- **gcpSecretManager**: secrets from Google Secret Manager, synced by
  External Secrets Operator. Extensions: `region` (platform-owned).

The starter `secrets-store` offering binds openbao in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
