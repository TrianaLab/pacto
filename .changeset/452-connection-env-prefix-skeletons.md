---
"@pacto/core": minor
"@pacto/starter-catalog": minor
"@pacto/k8s-module": minor
---

A connection no longer collides with another: Pacto wires each key of a configuration's connection Secret into the workload as its own environment variable, named by the configuration and the key in upper snake case and joined by `_` (`database` and `uri` give `DATABASE_URI`, `cache` and `password` give `CACHE_PASSWORD`). The prefix is the configuration, which a contract names once, so two databases or two offerings that both give `password` never share a variable. The connection patch on a Kustomization Pacto created gives an `env` entry per key, read with `secretKeyRef`, and a pod volume per Secret; it no longer reads a Secret whole with `envFrom`. Each connection key in a provision plan carries the variable it lands in (`env`), and `pacto delivery plan` prints the same entries.

The starter queue offering's natsJetstream adapter writes its connection as the Secret `<resource>-nats` (`NATS_URL`, `NATS_STREAM` and `NATS_SUBJECTS`) beside the ConfigMap of the same name and declares it, and the cache offering's valkey Secret also holds the server's `host` and `port`, so a worker or a service reads a queue and a cache under a Kustomization Pacto created.

The http-postgres and worker-queue golden paths' skeletons in every language read exactly those variables: http-postgres serves `/healthz` (a database ping) and `PUT` and `GET /items/{id}` on PostgreSQL, and worker-queue consumes its JetStream stream, logs each payload and acknowledges it. Each skeleton ships a Dockerfile, which `pacto init` writes with no prompt when a publisher the trust config names signed the golden path; an unverified one still needs a person (or `--confirm-sensitive`).

Migration: a workload that read a connection key by its bare name (`uri`, `password`, `AWS_ENDPOINT_URL`) reads it under its configuration's prefix (`DATABASE_URI`, `CACHE_PASSWORD`, `BACKUPS_AWS_ENDPOINT_URL`).
