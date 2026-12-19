# queue

A durable message queue for one service: a [NATS](https://nats.io) JetStream
stream served from the service's namespace.

## Before you use it

The platform team applies the `queue` and `queue-nats-jetstream`
Configuration packages of this catalog. No cloud account is needed.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `retentionHours` | contract | 168 to 720, default 168 |
| `maxMessageKiB` | tunable | 1 to 8192, default 1024 |

## What the service reads

The connection Secret `<resource>-nats` holds `NATS_URL`, `NATS_STREAM` and
`NATS_SUBJECTS`, and so does the ConfigMap of the same name, which the
resource status names in `configMapName`. Publish to
a subject under `NATS_SUBJECTS` and consume with acknowledgements: delivery
is at least once and the messages of one subject arrive in order. Only pods
in the same namespace reach the server.

## Outputs

Every adapter writes the connection Secret keys `NATS_URL`, `NATS_STREAM`
and `NATS_SUBJECTS` and the status `configMapName`. Pacto wires each key
into the workload as an environment variable named by the configuration
and the key in upper snake case, joined by `_`: a configuration `jobs`
reads `JOBS_NATS_URL`, `JOBS_NATS_STREAM` and `JOBS_NATS_SUBJECTS`.

## Guarantees

Every adapter keeps the interface's state (`state`: stateful, shared,
persistent, `dataCriticality: high`) and the guarantees of its `messages`
interface (delivery at-least-once, ordering per-key, retention 168h).

## Adapters

- **natsJetstream** (the starter offering's binding): durable message queues
  on NATS JetStream, served from the service's namespace. No extensions.

The starter `queue` offering binds natsJetstream in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
