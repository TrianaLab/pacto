# model

The model interface: an OpenAI-compatible model endpoint for one service,
the same on every adapter. Each adapter serves its own models: self-hosted
models run on [KServe](https://kserve.github.io/website/) (a CNCF incubating
project) with the vLLM runtime; provider models go through
[Envoy AI Gateway](https://aigateway.envoyproxy.io), which holds the
provider key.

## Before you use it

The platform team installs Envoy Gateway, Envoy AI Gateway and, for
self-hosted models, KServe and GPU nodes (each adapter's
`docs/setup/generic.md`), then applies the `model` Configuration package of
this catalog and the package of each adapter it binds.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | the model: one an adapter the offering binds serves |
| `maxContextTokens` | contract | 1024 to 131072, default 8192 |
| `requestsPerMinute` | tunable | 1 to 600 per calling workload, default 60 |

A model no bound adapter serves, or outside the allowlist, is refused with
`ClassNotOffered`; a quota above 600 is refused with `ParameterOutOfRange`.

## Outputs and guarantees

The resource status names `endpoint`, `model` and `audience` on every
adapter. Every adapter is stateless (`state`: local, ephemeral,
`dataCriticality: medium`) and keys the quota on the calling workload.

## Adapters

- **kserve**: serves `granite-3-1-8b` and `gpt-oss-20b` on KServe with
  vLLM. No extensions.
- **envoyAiGateway**: serves `claude-sonnet-4-5` from Anthropic. The
  offering's binding names the Secret holding the provider key
  (`providerAuthRef`), synced into each claiming service's namespace by the
  secrets-store offering.

## Where each model is allowed

Each environment allows only the models its installation lists in
`platform.allowed.models`, so a provider model can stay out of production while
development uses it. The provision gate refuses a model the target
installation does not list with `ClassNotOffered`, and the Composition
checks the same list again, so a raw resource composes nothing. An empty
list allows no model.

## What the service reads

The resource status names `endpoint`, `model` and `audience`. A workload
sends a projected service account token with that audience as its bearer
token; the gateway verifies it and keys the quota on the workload's
identity. When the provider or the rate limit service cannot be reached,
the gateway refuses the call. Prompt and completion bodies are never
logged or exported. Usage and latency reach the `observability` offering
through the gateway's metrics.
