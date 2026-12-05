---
# Contributor-internal: how pkg/ociindex behaves for the components that read it.
search:
  boost: 0.5
---

# Registry index

`pkg/ociindex` keeps an incremental index of the artifacts and referrers in
the repositories Pacto reads, so no reader walks a repository end to end per
request. It is a derived cache: the registry stays the source of truth, and
the index can be dropped and rebuilt at any time. This page records what a
component that mounts it needs to know.

## How it stays current

The index walks each repository once, then reads deltas: a watermark over
tags and the referrers API, registry webhooks where the registry sends them
and a periodic reconciliation. A registry without the referrers API is read
through the tag schema. Requests to one registry host share a worker pool
with a concurrency cap and back off on 429 and 5xx answers; an unreachable
registry reads as unknown with its `asOf`.

Entries stay in full for 90 days by default (`Options.Window`). Older ones
keep a per-object summary, and their detail is read from the registry for
one object on demand. Readers filter on time, registry, repository, kind,
action, actor, object, subject digest and signature verdict. Action, actor
and object come from the annotations `io.pacto.action`, `io.pacto.actor`
and `io.pacto.object`; the signature verdict comes from a verifier the
consumer supplies.

## Webhooks

`ociindex.Webhook` is an `http.Handler`; the component that serves it mounts
it, one endpoint per registry host. It notes only manifest and index pushes
of repositories the index holds and ignores blob and layer pushes. A request
without the shared secret is refused.

| Registry | Event | Secret |
|---|---|---|
| CNCF distribution | notification envelope | `Authorization: Bearer <secret>` in the endpoint's headers |
| Harbor | `PUSH_ARTIFACT` | set the webhook's Auth Header to `Bearer <secret>` |
| Quay | `repo_push` | Quay notifications cannot send a custom header: put a proxy in front that adds `Authorization: Bearer <secret>` |
| GHCR | GitHub package event | `X-Hub-Signature-256`, an HMAC of the body under the secret |

Amazon ECR reaches a webhook only through EventBridge and is not read; a
periodic reconciliation covers it.

## Checkpoints

A process starts without a volume from the newest checkpoint whose signature
verifies, then reads the delta. A checkpoint is an OCI artifact in Pacto's
own repository, signed like every Pacto artifact. A checkpoint that fails
verification is logged and ignored.

After each save the store keeps the newest five verified checkpoints it
wrote (`Checkpoints.Keep`) and deletes the older ones. It never deletes a
checkpoint another writer stamped. Installations that share a checkpoint
repository set distinct `Checkpoints.Writer` values. GHCR refuses manifest
DELETE, so pruning there returns an error after the new checkpoint is
saved: log it and keep going, never fail the save.

## Budgets

`make test-ociindex-budgets` runs the 1,000,000-referrer fixture across three
fake registries and checks the p95 budgets of the initial walk, a delta and
the first page. CI runs it nightly and on dispatch only.
