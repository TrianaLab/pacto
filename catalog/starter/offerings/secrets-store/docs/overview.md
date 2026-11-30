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

## What the service reads

The resource status names the Secret in `secretName`. Mount it or read
its keys as environment variables. Pacto shows the Secret name and its
keys, never a value. The backend is reached through workload identity: no
static credential is stored.
