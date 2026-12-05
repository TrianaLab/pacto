# agent-sandbox

Isolated sandboxes one agent runs code in, from
[agent-sandbox](https://github.com/kubernetes-sigs/agent-sandbox), a
Kubernetes SIG Apps project. Each sandbox runs under an isolating
RuntimeClass, with no service account token and all egress denied but the
CIDRs the claim allows.

## Before you use it

The platform team installs the agent-sandbox controller and the RuntimeClass
(the `agent-sandbox-gvisor` adapter's `docs/setup/generic.md`), then applies
the `agent-sandbox` and `agent-sandbox-gvisor` Configuration packages of
this catalog.

## Core

| Parameter | Tier | Values |
|---|---|---|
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

## Outputs

Every adapter writes the status `sandboxTemplate` and `idleTimeoutMinutes`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateless, local,
ephemeral, `dataCriticality: medium`).

## Adapters

- **gvisor** (the starter offering's binding): agent sandboxes whose pods
  run under the gVisor RuntimeClass. No extensions.
- **kata**: agent sandboxes whose pods run under the Kata Containers
  RuntimeClass. No extensions.

The starter `agent-sandbox` offering binds gvisor in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
