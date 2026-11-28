# worker-queue

A golden path for a worker that consumes a durable message queue.

## What a new service starts with

- The `jobs` configuration on the `queue` offering (class `jetstream`, a
  week of retention).
- Environments `staging` and `production` with their largest message.
- A readiness section of four required checks with `minScore` 80: a valid
  certificate, a tested idempotent handler, a dashboard and a runbook. The
  service reads below its minimum until its owner adds evidence.
