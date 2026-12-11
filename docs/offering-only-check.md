# How Pacto checks the offering-only path

One end-to-end check stands behind "infrastructure only through offerings;
every change planned and checked before it applies". It runs as two required
legs of the kind job, `ci-e2e-kind (agent-infra)` and
`ci-e2e-kind (agent-infra-refusals)`, on every change to the code an agent
reaches. Each leg starts a kind cluster with `profile: platform`, Crossplane, Flux
and the starter catalog.

The agent connects only to the dashboard's `/mcp` with its own
ServiceAccount token. It reads the consumable offerings, checks values with
the block tools (`pacto_block_plan`, `pacto_block_check` and
`pacto_block_test`), plans and proposes delivery Operations on behalf of a
named person and follows the outcome on `pacto://changes/delivery`. It never
runs `kubectl` or a CLI write. People accept drafts and approve Operations.

| Case | Answer |
|---|---|
| A `go-http-postgres` service with `postgresql small` | Planned, approved by a person, Ready, with a signed `ResourceProvisioned` report |
| Each row of the conformance table a cluster can reach: a raw XR in the deploy artifact, an open offering, a parameter out of range, a class fixed at creation, an unaccepted offering and more | Refused with the row's code and a next step |
| Shrink the database | Waits for a person, even with autonomy raised for the Stage |
| Override or unfreeze | No MCP tool; a propose is refused with `NotPermitted` |
| Write a workload | Not allowed: the agent's ServiceAccount holds no workload write in any namespace |
| A gate with a field its type does not declare, or a literal credential in the installation's settings | Refused with `ParameterNotDeclared` or `ParameterSensitive` |
| Roll the agent's own access back to a wider grant | Waits for a person (`SettingNeedsPerson`) |
| A hosted producer from a folder | Refused with `ExecuteNeedsStdio`, naming the command a person runs beside the folder |
| Add a `perf` environment to a ladder | A pending draft a person publishes; dropping an environment a service runs in is refused with `EnvironmentInUse` |
| A break-glass | Its token stops working at its expiry, even with the operator stopped |

The refusal cases come from the one conformance table,
`pkg/block/testdata/conformance.yaml`, so the cluster answers with the same
code as `pacto check` and MCP. Around each case the check snapshots every
Crossplane composite and managed resource, the provision intents, the Stage
pointer and the Flux source; a refused case passes only when the snapshot
after it matches the one before. The job also records every MCP call with
the size of its answer and fails when a read goes over its size budget.
Each leg uploads those calls, one row per case, as a run artifact:
`kind-agent-infra-metrics` holds `agent-infra.json` and
`kind-agent-infra-refusals-metrics` holds `agent-infra-refusals.json`.

The codes and their next steps are in the
[refusal reference](refusal-reference.md). To connect your own agent, see
[Drive Pacto from an agent](mcp-integration.md).
