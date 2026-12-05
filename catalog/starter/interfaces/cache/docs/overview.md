# cache

A [Valkey](https://valkey.io) cache for one service, served from its
namespace. Valkey is a Linux Foundation project. The cache runs from the
official Valkey Helm chart (`valkey-io/valkey-helm`), pinned by digest.

## Before you use it

The platform team runs Flux once per installation (the steps:
`pacto block get offering/cache --setup generic`) and applies the `cache`
Configuration package of this catalog. No cloud account is needed.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `valkey` |
| `persistence` | contract | `true` or `false`, set once |
| `memoryMiB` | tunable | 64 to 8192, default 256 |
| `replicas` | tunable | 1 to 5, default 1 |
| `evictionPolicy` | tunable | `allkeys-lru` (default), `allkeys-lfu`, `volatile-lru`, `volatile-ttl` or `noeviction` |

## What the service reads

The resource status names `host`, `port` and `passwordSecretName`, the
Secret whose key `password` holds the password. Pacto shows the Secret
name, never the password. Only pods in the same namespace reach the cache.
