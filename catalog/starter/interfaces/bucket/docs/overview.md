# bucket

An S3-compatible bucket for one service, served by a
[SeaweedFS](https://github.com/seaweedfs/seaweedfs) server in the service's
namespace.

## Before you use it

The platform team applies the `bucket` Configuration package of this
catalog. No cloud account is needed.

## Parameters

| Parameter | Tier | Values |
|---|---|---|
| `class` | contract | `seaweedfs` |
| `quotaGi` | tunable | 1 to 1000, default 10 |

## What the service reads

The Secret `<resource>-s3` holds `AWS_ENDPOINT_URL`, `BUCKET`,
`AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`, so an AWS SDK reads it as
environment variables. The resource status names it in `secretName`. The
credentials are generated once and kept. Only pods in the same namespace
reach the server.
