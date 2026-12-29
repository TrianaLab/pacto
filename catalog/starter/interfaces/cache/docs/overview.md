# cache

A [Valkey](https://valkey.io) cache for one service, served from its
namespace. Valkey is a Linux Foundation project. The cache runs from the
official Valkey Helm chart (`valkey-io/valkey-helm`), pinned by digest.

## Before you use it

The platform team runs Flux once per installation (the steps: `pacto block
get offering/cache --setup generic`) and applies the `cache` and
`cache-valkey` Configuration packages of this catalog. No cloud account is
needed.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `persistence` | contract | `true` or `false`, set once |
| `memoryMiB` | tunable | 64 to 8192, default 256 |
| `replicas` | tunable | 1 to 5, default 1 |
| `evictionPolicy` | tunable | `allkeys-lru` (default), `allkeys-lfu`, `volatile-lru`, `volatile-ttl` or `noeviction` |

Each replica keeps its data on a volume, so more than one replica needs
`persistence: true`. Pacto refuses `replicas` above 1 without it with
`ReplicasNeedPersistence`, and the resource refuses it too. A cache without
persistence runs one server.

## What the service reads

The resource status names `host`, `port` and `passwordSecretName`, the
Secret whose keys `host`, `port` and `password` hold the server's address
and the password. Pacto shows the Secret name, never the password. Only pods
in the same namespace reach the cache.

## Outputs

Every adapter writes the connection Secret keys `host`, `port` and
`password` and the status `host`, `port` and `passwordSecretName`. Pacto
wires each key into the workload as an environment variable named by the
configuration and the key in upper snake case, joined by `_`: a
configuration `cache` reads `CACHE_HOST`, `CACHE_PORT` and `CACHE_PASSWORD`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateful, shared,
ephemeral, `dataCriticality: low`).

## Adapters

- **valkey** (the starter offering's binding): valkey caches from the
  official chart, served from the service's namespace. Extensions: `tls`
  (the certificate configuration the cache serves TLS with).
- **upstash**: an Upstash Redis database outside the cluster, through the
  Crossplane Terraform provider, reached with TLS. The Upstash plan fixes
  `memoryMiB`, `replicas` and `persistence`. The offering's binding sets
  `primaryRegion`.

The starter `cache` offering binds valkey in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
