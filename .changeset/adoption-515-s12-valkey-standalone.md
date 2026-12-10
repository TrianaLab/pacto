---
"@pacto/core": patch
"@pacto/starter-catalog": patch
---

The starter cache now installs with its default values. The pinned Valkey chart refuses replication without a volume, and both valkey Compositions always turned replication on, so every cache with `persistence: false`, the default, failed to install. A cache without persistence now runs one standalone server and a persistent one keeps replicating, one volume per replica. Since `persistence` is set once, a cache never switches mode.

More than one replica without persistence would now run a single server, so the cache offering and interface refuse it with `ReplicasNeedPersistence`, a new refusal code, wherever Pacto checks offering values: `pacto check`, the plan and MCP. The `Cache` XRD refuses the same values at apply time.
