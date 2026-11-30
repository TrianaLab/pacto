# Evidence protocol and storage

The Evidence Server stores every accepted report in your contract registry,
which is its only store. This page covers where a record goes on each kind of
registry and how a subject prefix accepts evidence for every revision under a
registry path. It also lists the evidence commands, the wire
format, the ingestion API and what the registry must support.

## How evidence is stored

Pacto probes each registry once with the check delivery records use and picks where a new record goes:

| Registry | Referrers API | Evidence record |
|---|---|---|
| zot, Docker Hub, Harbor, ECR, ACR, Artifactory | Yes | A referrer of the contract revision |
| GHCR, CNCF distribution (`registry:2`, `registry:3`) | No | A write-once tag in `<prefix>pacto-evidence` |

The probed mode of each registry is the `Registry <host>` row in [Detected providers](operational-graph-providers.md#registry-rows). To check a registry yourself:

```bash
oras discover --distribution-spec v1.1-referrers-api <repo>@sha256:<digest>
```

A registry that serves Referrers answers `GET /v2/<name>/referrers/<digest>` with **HTTP 200** and an OCI image index; one that serves none answers `404`. When the probe cannot tell, the server stays not ready and refuses writes with `503`: an unknown answer never becomes a storage mode. Pacto never writes the shared `sha256-<digest>` referrers tag. Records in both placements are always read, so a registry that starts serving Referrers keeps its earlier records. A registry that stops serving them cannot list the records it holds as referrers: the ledger marks each subject that holds referrers with an `evidence-<hash>-native` tag, so a marked subject reads as unreadable, `/targets` reports `partial` and every write returns `503` until Referrers are served again. The probe answer lasts for the life of the process, so a change takes effect at the next restart.

An exact subject on a registry without Referrers needs a subject prefix that covers it. Uncovered, the server stays not ready with `registry <host> serves no OCI Referrers: add a subject prefix covering <ref> to store its evidence as write-once tags in <prefix>pacto-evidence`.

---

## Subject prefixes

A subject prefix such as `oci://ghcr.io/acme/` accepts evidence for every immutable revision published under it, including revisions published after the server started, with no restart. Refs must still be `@sha256` digests. A prefix never covers a repository with a `pacto-inferred`, `pacto-targets`, `pacto-index` or `pacto-evidence` path segment.

The server keeps a ledger in `<prefix>pacto-evidence`: one write-once tag `evidence-<sha256 of the subject ref>` per revision that ever received evidence. On a registry without Referrers each record is a tag `evidence-<sha256 of the subject ref>-<12 hex of the record digest>` in the same repository. Tags are named by content, so a tag is never moved or reused. The ledger keeps the server stateless: after a restart it reads every subject that holds evidence back from the registry.

The registry credentials need push on `<prefix>pacto-evidence`. The ledger holds the refs and evidence of every revision under the prefix, so keep it private or no more visible than the most restricted repository under the prefix. Only the Evidence Server's credential and people allowed to see all of those repositories should read it. On GHCR the package takes its own visibility on the first push.

Keep your existing `subjects` when you add a prefix: records written before it have no ledger entry, so dropping a subject drops its history from the replay check. Set `allowedContractRepos` on each key. A key with none may report on every revision under the prefix, and the server names such keys in a startup warning:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: adapter-2026
    producerId: platform-adapter
    publicKeyFile: platform-adapter__adapter-2026.pub
    allowedObservationKinds: [ResourceProvisioned]
    allowedContractRepos: [ghcr.io/acme/payments]
```

## CLI commands {#cli-commands}

| Command | Side | Purpose |
|---------|------|---------|
| `pacto evidence keygen` | producer | Mint an Ed25519 signing keypair. Writes `<keyId>.key` (secret, `0600`) and the public key. `--producer` is optional: with it the public key is `<producer>__<keyId>.pub`, binding the key to that producer; without it, a bare `<keyId>.pub` binds it to a producer named after the key id. |
| `pacto evidence sign` | producer | Wrap an `EvidenceSet` in a signed envelope. Reads the EvidenceSet JSON, validates it, wraps it and signs with `--key`, `--key-id`, `--producer`, `--sequence`. Default `--ttl 24h`; `--ttl 0` disables expiry. |
| `pacto evidence send` | producer | Report a signed envelope outbound to an ingestion endpoint. POSTs to `POST /api/evidence/v1/envelopes`. |
| `pacto evidence verify` | either | Verify a signed envelope against a trust store. Checks signature, freshness, producer authorization and trust. Exits non-zero on failure. |
| `pacto evidence provisioned` | producer | Write an EvidenceSet with one `ResourceProvisioned` observation about a consumer revision (`--contract`), its `--configuration` or `--dependency`, `--environment`, `--provider`, `--phase` and `--external-ref`. `--usage-not-reported` states that the adapter reports no usage for the resource, and each `--mismatch-path` names a path where the resource differs from the request after apply. See [Provisioning reports](provider-reports.md#provisioning-reports). |
| `pacto evidence usage` | producer | Write an EvidenceSet with one `ResourceUsage` observation: the `--metric` figures and `--cost` of the resource a consumer revision asked for. See [Usage reports](provider-reports.md#usage-reports). |
| `pacto evidence serve` | platform | Run the ingestion endpoint. Loads trust store from `--trust`, plus with `--trust-managed` the trust config Pacto writes for the keys it issues, such as the [first-party adapter](provision-infrastructure.md#read-the-plan)'s (a key id in both is refused). Resolves every `--subject` and accepts any revision under a `--subject-prefix` (set at least one of the two), verifies and evaluates envelopes and publishes results to the registry: OCI 1.1 referrers where the registry serves them, write-once tags in `<prefix>pacto-evidence` otherwise. Listens on `127.0.0.1:8686` or `--listen-address`. `--cluster-id`, with an optional `--cluster-name` and `--cluster-name-source`, names the cluster that accepts the records. |

## Wire format {#wire-format}

An envelope carries exactly one `EvidenceSet` plus the identity, ordering and freshness metadata the platform needs to trust and place it.

| Field | Type | Meaning |
|-------|------|---------|
| `apiVersion` | string | Protocol version. Must be `pacto.dev/evidence/v1`. |
| `kind` | string | Must be `EvidenceEnvelope`. |
| `id` | string | Unique envelope id. The CLI defaults it to a `sha256:` hash over `apiVersion`, `producer.id`, `sequence` and the evidence, so two producers reporting identical evidence get different ids. |
| `producer.id` | string | The environment that produced the envelope. Becomes the target's scope. |
| `producer.version` | string | Optional producer or collector version. |
| `producer.keyId` | string | Trust-store key id that signed this envelope. |
| `sequence` | uint64 | Monotonic per-producer counter for replay and ordering. |
| `issuedAt` | RFC3339 | When the envelope was signed. |
| `expiresAt` | RFC3339 | End of the validity window. Zero disables expiry. |
| `evidenceSet` | object | The Pacto `EvidenceSet` being reported. Top-level keys: `Subject`, `ContractRef`, `Source`, `ObservedAt`, `Observations`. |
| `signature` | object | `{ "algorithm": "Ed25519", "value": "<base64>" }` over the canonical bytes. |

A full envelope on the wire:

```json
{
  "apiVersion": "pacto.dev/evidence/v1",
  "kind": "EvidenceEnvelope",
  "id": "sha256:8f3c…",
  "producer": { "id": "edge-eu-west", "version": "1.4.2", "keyId": "edge-eu-west-2026" },
  "sequence": 42,
  "issuedAt": "2026-07-29T10:00:00Z",
  "expiresAt": "2026-07-30T10:00:00Z",
  "evidenceSet": {
    "Subject": { "kind": "service", "name": "payments-api" },
    "ContractRef": "oci://registry.example.com/acme/payments-api@sha256:1a2b…",
    "Source": "edge-collector",
    "ObservedAt": "2026-07-29T09:59:00Z",
    "Observations": [ … ]
  },
  "signature": { "algorithm": "Ed25519", "value": "2Q6d…gyZhDw==" }
}
```

**Canonical bytes.** The signature covers envelope JSON with the `signature` field omitted, re-encoded so map keys are sorted and whitespace is normalized. Transport formatting has no effect on verification.

**Immutable contract references.** A reported `ContractRef` must be an immutable `oci://…@sha256:…` digest reference. Local paths, bare refs and mutable tags are rejected.

**Bounds.** An envelope is capped at **1 MiB** and may carry at most **10,000 observations**. Oversized payloads are refused before parsing. Decoding rejects unknown fields and requires `apiVersion`, `kind`, `id`, `producer.id` and `producer.keyId`.

**Complete observation payloads.** An `Observed` observation must carry every verdict-bearing key for its kind, even when false: `present` (capability), `type` (workload), `type` and `present` (interface), `reachable` (dependency), `durable` (persistence) and `present` (configuration, plus `conformant` when `present` is `true`). Pacto rejects a missing or `null` key, so a gap never reads as a confirmed negative. Other keys, such as `protocol`, are optional.

**Freshness and replay.** `issuedAt` and `expiresAt` bound the validity window. Verification rejects expired or not-yet-valid envelopes. A zero `expiresAt` disables the expiry check. Each producer stamps a strictly increasing `sequence`. Ingestion rejects a repeated `id` or a non-increasing `sequence`. Replay protection reads its state from the registry, so it survives restarts.

## Ingestion HTTP API {#ingestion-http-api}

The ingestion host mounts five endpoints under `/api/evidence/v1`.

| Method + path | Purpose | Success |
|---------------|---------|---------|
| `POST /api/evidence/v1/envelopes` | Accept, verify, de-duplicate, evaluate and store one envelope. | `202 Accepted` with `{ id, compliance, findings, acceptedAt }` |
| `GET /api/evidence/v1/health` | Liveness. Independent of the registry. | `200 OK` with `{ "status": "ok" }` |
| `GET /api/evidence/v1/ready` | Readiness. `503` until every exact subject resolves (a live manifest check on every call), every subject prefix's ledger can be listed and each registry holding a subject has been probed once. A prefix whose ledger is empty is probed at its first commit. | `200 OK` with `{ "status": "ready" }` |
| `GET /api/evidence/v1/producers` | List the trusted producer ids the host advertises, the reporting adapters and the producers granted a contribution repository, each with its public keys. | `200 OK` with `{ "producers": [ … ], "adapters": [ … ], "contributors": [ { "producer", "repository", "keys": [ { "keyId", "publicKey" } ] } ] }`; `adapters` and `contributors` are left out when empty |
| `GET /api/evidence/v1/targets` | The latest accepted report per target for a read-only HTTP evidence source, plus the latest provisioning reports. | `200 OK` with the versioned targets DTO: schema `pacto.dev/evidence-source/v6` when it carries `extensions` (extension capability reports), `pacto.dev/evidence-source/v5` when it carries a cluster, `pacto.dev/evidence-source/v4` when it carries `usage` records, `pacto.dev/evidence-source/v3` when it carries `provisioning` records, `pacto.dev/evidence-source/v2` otherwise |

The targets endpoint takes no authentication and lists contract references,
producers and the external references of provisioned resources. Keep it behind
the same network and auth boundary as the dashboard. Targets and provisioning
records share one bound, and a response cut by it sets `truncated`.

**POST status codes.** A non-2xx response is a JSON object `{ "code": <stable-code>, "message": <generic> }`. The `code` is stable and the `message` is generic; neither contains the underlying error text, keys or signature bytes. TLS termination is the host's responsibility. Signature verification is always on and cannot be disabled.

| Status | Code | When |
|--------|------|------|
| `202 Accepted` | — | Verified, evaluated and stored. |
| `400 Bad Request` | `invalid_envelope` | The body could not be read or the envelope could not be decoded. |
| `401 Unauthorized` | `unauthorized_producer` | Signature, trust, freshness failure or the key is not authorized for this producer or subject. |
| `409 Conflict` | `replay` | A duplicate `id` or an out-of-sequence `sequence`. |
| `422 Unprocessable Entity` | `contract_ref_rejected` | The contract ref is not an approved immutable digest reference. |
| `422 Unprocessable Entity` | `invalid_evidence` | The `EvidenceSet` is invalid. |
| `502 Bad Gateway` | `contract_resolution_failed` | The referenced contract could not be resolved. |
| `503 Service Unavailable` | `store_not_ready` | The server has not yet resolved its subjects, listed its ledgers or probed its registries. |
| `503 Service Unavailable` | `registry_unavailable`, `registry_incomplete` | The accepted history could not be read or could not be read completely, so the replay check could not run. |
| `503 Service Unavailable` | `store_degraded` | The record could not be published to the registry. |
| `500 Internal Server Error` | `internal_error` | An unexpected failure. |

## Registry conformance {#registry-conformance}

| Operation | Requirement |
|-----------|-------------|
| **Permissions** | Pull (resolve contract, enumerate referrers, read payloads) and referrer push on every subject repository. Push on `<prefix>pacto-evidence` for write-once `evidence-` tags only. Never deletes, never moves a tag, never touches other repositories. Keep `<prefix>pacto-evidence` private or no more visible than the most restricted repository under the prefix: it holds the refs and evidence of every revision under it. |
| **Authentication** | Pacto OCI credential policy: explicit credential, `pacto login`, `GITHUB_TOKEN` for GHCR or Docker config. In Kubernetes: `evidence.registry.credentialsSecret` names an existing `kubernetes.io/dockerconfigjson` Secret. |
| **Subjects** | Exact immutable contract revisions (`--subject oci://registry.example.com/acme/checkout@sha256:<64 hex>`) or subject prefixes (`--subject-prefix oci://registry.example.com/acme/`). A subject or a prefix is required. Mutable tags, local paths, non-`oci://` refs and catalog-wide discovery rejected. A prefix never covers `pacto-inferred`, `pacto-targets`, `pacto-index` or `pacto-evidence`. |
| **Artifact format** | One OCI manifest per accepted report: a referrer in native mode, a record tagged in `<prefix>pacto-evidence` otherwise. `subject`: contract digest from `ContractRef`. `artifactType`: `application/vnd.pacto.evidence.record.v1+json`. One layer carrying `pacto.dev/evidence-record/v1`. |
| **Writer concurrency** | Single active writer: one replica, `Recreate` rollout strategy. Registry offers no compare-and-set. |
| **Retention and GC** | Pacto never deletes evidence. Retention, backup and GC are registry responsibilities. Exclude referrers of contract manifests from GC policies that prune untagged manifests. A deleted revision never blocks writes. Its referrers go with it, while its tagged records outlive it. A ledger reads at most 100,000 tags; past that it is unreadable and every write is `503`. Retention may delete old `evidence-<hash>-<12 hex>` record tags as long as it keeps the newest per producer and per target; keep every anchor tag and every `-native` marker tag. |

**Registry write access is evidence write access.** The signature is checked once at ingestion; the read path does not re-verify it.

**Readiness and partial state.** Writes fail closed when reads are incomplete.

| State | Meaning | `/ready` | `/targets` |
|-------|---------|----------|------------|
| **ready** | Every subject resolved, every ledger listed, every record valid. | `200` | `200`, authoritative |
| **partial** (bad artifact) | Every subject resolved, some record or ledger anchor unreadable. | `200` | `200` with `health.status: partial` |
| **partial** (bad subject) | Some subject or ledger failed, others read. | `503` | `200` with `health.status: partial` |
| **unavailable** | No subject or ledger readable. | `503` | `503` `registry_unavailable` |

A server with only subject prefixes and an empty ledger is ready, with an empty and authoritative `/targets`. Beside `status`, the `health` block carries the counts that say which half of a `partial` you have: `subjects`, `failedSubjects` and `invalidArtifacts`. Each ledger read counts as one subject.
