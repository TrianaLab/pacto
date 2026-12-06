# model

An OpenAI-compatible model endpoint for one service, from a model on the
offering's allowlist. Self-hosted models run on [KServe](https://kserve.github.io/website/)
(a CNCF incubating project) with the vLLM runtime; provider models go
through [Envoy AI Gateway](https://aigateway.envoyproxy.io), which holds the
provider key.

## Before you use it

The platform team installs Envoy Gateway, Envoy AI Gateway and, for
self-hosted models, KServe and GPU nodes (`docs/setup/generic.md`), then
applies the `model` Configuration package of this catalog.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `granite-3-1-8b`, `gpt-oss-20b` or `claude-sonnet-4-5` |
| `maxContextTokens` | contract | 1024 to 131072, default 8192 |
| `providerAuthRef` | contract | with `claude-sonnet-4-5`, the Secret holding the provider key |
| `requestsPerMinute` | tunable | 1 to 600 per calling workload, default 60 |

A model outside the allowlist is refused with `ClassNotOffered`; a quota
above 600 is refused with `ParameterOutOfRange`.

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
