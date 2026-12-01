# agent-sandbox

Isolated sandboxes one agent runs code in, from
[agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox), a
Kubernetes SIG Apps project. Each sandbox runs under an isolating
RuntimeClass, with no service account token and all egress denied but the
CIDRs the claim allows.

## Before you use it

The platform team installs the agent-sandbox controller and the RuntimeClass
(`docs/setup/generic.md`), then applies the `agent-sandbox` Configuration
package of this catalog.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `gvisor` or `kata` |
| `egressCIDRs` | contract | up to 16 CIDRs; empty denies all egress |
| `warmPoolSize` | tunable | 0 to 10, default 1 |
| `cpuMillis` | tunable | 100 to 4000, default 500 |
| `memoryMiB` | tunable | 128 to 8192, default 512 |
| `idleTimeoutMinutes` | tunable | 5 to 1440, default 30 |

## What the service reads

The resource status names the SandboxTemplate in `sandboxTemplate`. The
agent creates a SandboxClaim naming it to get a sandbox from the warm pool.
The agent's mcp interface says which tools it may call; the sandbox says
where its code runs.
