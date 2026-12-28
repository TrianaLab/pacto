# bucket

An S3-compatible bucket for one service, served by a
[SeaweedFS](https://github.com/seaweedfs/seaweedfs) server in the service's
namespace.

## Before you use it

The platform team applies the `bucket` and `bucket-seaweedfs` Configuration
packages of this catalog. No cloud account is needed.

## Core

| Parameter | Tier | Values |
|---|---|---|
| `quotaGi` | tunable | 1 to 1000, default 10 |

## What the service reads

The Secret `<resource>-s3` holds `AWS_ENDPOINT_URL`, `BUCKET`,
`AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`, the names an AWS SDK reads;
the workload reads them under its configuration's prefix (see Outputs). The
resource status names it in `secretName`. The credentials are generated once
and kept. Only pods in the same namespace reach the server.

## Outputs

Every adapter writes the connection Secret keys `AWS_ENDPOINT_URL`,
`BUCKET`, `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` and the status
`secretName`. Pacto wires each key into the workload as an environment
variable named by the configuration and the key in upper snake case, joined
by `_`: a configuration `uploads` reads `UPLOADS_AWS_ENDPOINT_URL`,
`UPLOADS_BUCKET`, `UPLOADS_AWS_ACCESS_KEY_ID` and
`UPLOADS_AWS_SECRET_ACCESS_KEY`. Pass them to the SDK's client, or set the
unprefixed names from them. A bucket another configuration needs (a database's
backup bucket) is a part of it: its keys reach only that configuration's
adapter, and the workload receives none of them.

## Guarantees

Every adapter keeps the interface's state (`state`: stateful, shared,
persistent, `dataCriticality: high`) and the guarantees of its `s3`
interface (idempotent True, timeout 30s).

## Adapters

- **seaweedfs** (the starter offering's binding): s3-compatible buckets
  served by SeaweedFS from the service's namespace. No extensions.

The starter `bucket` offering binds seaweedfs in every environment; an
environment binds another adapter under `adapters.<environment>` in the
offering's `producers.yaml`.
