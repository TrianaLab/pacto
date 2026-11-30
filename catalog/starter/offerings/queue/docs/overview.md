# queue

A durable message queue for one service: a [NATS](https://nats.io)
JetStream stream served from the service's namespace.

## Before you use it

The platform team applies the `queue` Configuration package of this
catalog. No cloud account is needed.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `jetstream` |
| `retentionHours` | contract | 168 to 720, default 168 |
| `maxMessageKiB` | tunable | 1 to 8192, default 1024 |

## What the service reads

The ConfigMap `<resource>-nats` holds `NATS_URL`, `NATS_STREAM` and
`NATS_SUBJECTS`. The resource status names it in `configMapName`. Publish
to a subject under `NATS_SUBJECTS` and consume with acknowledgements:
delivery is at least once and the messages of one subject arrive in order.
Only pods in the same namespace reach the server.
