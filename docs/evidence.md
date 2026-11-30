# External evidence

Places your platform cannot watch, such as edge sites, air-gapped estates,
customer tenants and short-lived CI runners, sign a report about themselves and
push it to you, and Pacto checks it against the contract.

*Evidence* is what a tool saw in a running system. A remote site signs a
report, the Evidence Server checks it against the keys you trust and your
registry stores it, so a place you cannot reach still counts in every answer.

Select a box for each side of the protocol:

```mermaid
flowchart LR
    %% caption: Traffic goes one way: the remote side signs and pushes, Pacto never connects out.
    accTitle: External evidence
    accDescr: A remote site signs an envelope and sends it to the Evidence Server, which accepts it under the trust config and stores it in your registry. Provider reports and extension capabilities arrive the same way. Pacto checks the evidence against the contract.
    prov("Provider reports"):::external -.-> producer(["Remote site"]):::actor
    ext("Extension checks"):::unknown -.-> producer
    producer -- "signed envelope" --> server("Evidence Server"):::service
    server -.-> trust{{"Trust config"}}:::gate
    server --> reg[("Registry")]:::registry
    reg --> pacto("Pacto checks it"):::core
```

- Traffic goes one way: the remote site starts every request and Pacto never connects out.
- Every envelope is signed, and a key can sign only for the producer it is bound to.
- Your registry is the only store, so the Evidence Server needs no bucket, volume or database.
- `pacto agent` and `pacto run` send signed evidence with no code of your own.
- An extension capability your own tool checks is reported the same way.

<div class="pd-details" markdown>
<section data-for="producer" data-kicker="Producer" markdown>

## Remote site { #quick-example }

An `EvidenceSet` is a list of observations about one service. In Kubernetes
the operator gathers evidence itself (see [runtime conformance](runtime-conformance.md));
this page covers evidence that arrives from outside.

The producer (the remote environment) makes a key, signs a report and sends it. The platform runs the receiving server.

```bash
# Producer: create a signing key bound to the producer "edge-eu-west".
pacto evidence keygen --producer edge-eu-west --key-id edge-eu-west-2026

# Producer: sign an EvidenceSet and send it.
pacto evidence sign evidence.json --key edge-eu-west-2026.key \
  --key-id edge-eu-west-2026 --producer edge-eu-west --sequence 1 > envelope.json
pacto evidence send envelope.json --url https://pacto.example.com/api/evidence/v1/envelopes

# Platform: accept reports about one exact contract revision.
pacto evidence serve --trust ./trust \
  --subject oci://registry.example.com/acme/payments-api@sha256:<digest>

# Platform: or about every revision published under a registry prefix.
pacto evidence serve --trust ./trust \
  --subject-prefix oci://registry.example.com/acme/
```

Hand the `edge-eu-west__edge-eu-west-2026.pub` file to the platform and put it in `./trust`.

### Producers that ship with Pacto

Two Pacto commands observe a running service and send signed envelopes with the
same `--evidence-url`, `--evidence-key`, `--evidence-key-id` and
`--evidence-producer` flags, so you can use the protocol without building an
`EvidenceSet` yourself:

- [`pacto agent --sink evidence`](runtime-agent.md#sending-evidence) watches
  every bound workload on a host and sends one envelope per workload each round.
- [`pacto run --evidence-url ...`](runtime-run.md#send-the-result-to-your-platform)
  sends one envelope per round about the command it wraps.

Both sign with a 24-hour expiry and sequences that keep increasing across
restarts. Both need the contract
pinned as `oci://...@sha256:<digest>`, which must also be one of the server's
`--subject` values or sit under one of its `--subject-prefix` values.

### CLI commands

| Command | Side | Purpose |
|---------|------|---------|
| `pacto evidence keygen` | producer | Mint an Ed25519 signing keypair. Writes `<keyId>.key` (secret, `0600`) and the public key. `--producer` is optional: with it the public key is `<producer>__<keyId>.pub`, binding the key to that producer; without it, a bare `<keyId>.pub` binds it to a producer named after the key id. |
| `pacto evidence sign` | producer | Wrap an `EvidenceSet` in a signed envelope. Reads the EvidenceSet JSON, validates it, wraps it and signs with `--key`, `--key-id`, `--producer`, `--sequence`. Default `--ttl 24h`; `--ttl 0` disables expiry. |
| `pacto evidence send` | producer | Report a signed envelope outbound to an ingestion endpoint. POSTs to `POST /api/evidence/v1/envelopes`. |
| `pacto evidence verify` | either | Verify a signed envelope against a trust store. Checks signature, freshness, producer authorization and trust. Exits non-zero on failure. |
| `pacto evidence provisioned` | producer | Write an EvidenceSet with one `ResourceProvisioned` observation about a consumer revision (`--contract`), its `--configuration` or `--dependency`, `--environment`, `--provider`, `--phase` and `--external-ref`. `--usage-not-reported` states that the adapter reports no usage for the resource, and each `--mismatch-path` names a path where the resource differs from the request after apply. See [Provisioning reports](provider-reports.md#provisioning-reports). |
| `pacto evidence usage` | producer | Write an EvidenceSet with one `ResourceUsage` observation: the `--metric` figures and `--cost` of the resource a consumer revision asked for. See [Usage reports](provider-reports.md#usage-reports). |
| `pacto evidence serve` | platform | Run the ingestion endpoint. Loads trust store from `--trust`, plus with `--trust-managed` the trust config Pacto writes for the keys it issues, such as the [first-party adapter](first-party-adapter.md)'s (a key id in both is refused). Resolves every `--subject` and accepts any revision under a `--subject-prefix` (set at least one of the two), verifies and evaluates envelopes and publishes results to the registry: OCI 1.1 referrers where the registry serves them, write-once tags in `<prefix>pacto-evidence` otherwise. Listens on `127.0.0.1:8686` or `--listen-address`. `--cluster-id`, with an optional `--cluster-name` and `--cluster-name-source`, names the cluster that accepts the records. |

</section>
<section data-for="producer-to-server" data-kicker="Arrow" markdown>

## Wire format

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

</section>
<section data-for="prov" data-kicker="Producer" markdown>

## Provider reports

A provider adapter reports the phase of a resource a consumer asked for with
`ResourceProvisioned`, and its usage and cost with `ResourceUsage`. Both kinds
need a key granted them by name. See [Provider reports](provider-reports.md).

</section>
<section data-for="ext" data-kicker="Producer" markdown>

## Extension capabilities

1. Pacto has no built-in evaluator for an `extension` capability, so your own
   tool checks it. Give that producer its own key that names each ref it
   checks:

   ```yaml
   apiVersion: pacto.dev/evidence-trust/v1
   keys:
     - keyId: acme-backup-2026
       producerId: acme-backup
       publicKeyFile: acme-backup__acme-backup-2026.pub
       allowedObservationKinds: [CapabilityObserved]
       allowedExtensionRefs: [x.acme.io/backup]
       allowedContractRepos: [registry.example.com/acme/payments]
   ```

2. The producer signs one EvidenceSet about the contract revision with
   `pacto evidence sign` and sends it with `pacto evidence send`:

   ```json
   {
     "subject": {"kind": "service", "name": "registry.example.com/acme/payments/prod/extension/backup"},
     "contractRef": "oci://registry.example.com/acme/payments@sha256:<digest>",
     "source": "acme-backup",
     "observedAt": "2026-11-22T03:00:00Z",
     "observations": [{
       "kind": "CapabilityObserved",
       "subject": {"kind": "capability", "name": "x.acme.io/backup"},
       "outcome": "Observed",
       "value": {"present": true, "details": {"lastBackup": "2026-11-22T03:00:00Z"}},
       "provenance": {"collector": "acme-backup", "detectedAt": "2026-11-22T03:00:00Z"}
     }]
   }
   ```

3. The server accepts the report when:
   - the contract revision is one of its `--subject` values and declares every
     ref the set names, each named once;
   - the subject is `<contract repository>/<segment>/extension/<name>`, such as
     `<repository>/<environment>/extension/<name>`;
   - `details`, when present, is a JSON object of at most 2 KiB. Pacto passes
     it through unread;
   - it is dated no more than five minutes after the server accepted it.
   - Otherwise it answers 401 `unauthorized_producer` to a key without the ref
     and to a granted key that sends any other observation, and 422
     `invalid_evidence` to an undeclared or repeated ref, a subject outside the
     repository and a report dated too far ahead.
   - It keeps the latest report per producer and subject, so send every ref you
     check on one revision in one set, or give each ref its own subject.

4. The fleet shows each reported extension of a revision as one check that
   names the producer and its `asOf`:
   - **covered**: every fresh report says `present: true`.
   - **failing**: a fresh report says `present: false`. The service is
     NonCompliant with `CAPABILITY_ABSENT`.
   - **unknown**: the producer is silent, its last report being older than the
     24-hour freshness window or about another revision, or it reported
     another outcome. The service reads Unknown.
   - **no check**: no producer reports on the extension. It stays in
     `coverage.unverified` and never counts against compliance.
   - A check moves the service status only on a revision the service runs, or
     on its current revision when none runs.

- The Pacto resource status reports only what the operator observes in its cluster.
- Extension verdicts from producers appear in the fleet: pacto fleet get, the dashboard and MCP.

</section>
<section data-for="trust" data-kicker="Check" markdown>

## Trust store and trust config

A trust store is a single `.pub` file or a directory of `.pub` files (base64 Ed25519 public keys). The filename binds the producer: `<producerId>__<keyId>.pub` authorizes key `keyId` for producer `producerId`, while a bare `<keyId>.pub` binds the producer whose id equals the key id.

**Authentication and authorization are separate.** An envelope whose `keyId` is not in the trust store is rejected as an unknown key. An unsigned envelope, an unsupported algorithm or a bad signature is rejected. The envelope's `producer.id` must then match the key's bound producer, so a trusted key cannot sign as another producer.

**Rotation.** Add a new `<producerId>__<newKeyId>.pub`, sign with the new `keyId` and remove the old entry. The producer identity survives the key change.

**Structured trust configuration** for per-key allowlists:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: edge-eu-west-2026
    producerId: edge-eu-west
    publicKeyFile: edge-eu-west__edge-eu-west-2026.pub
    allowedSubjects: [payments-*]                  # glob patterns; empty = any
    allowedContractRepos: [registry.example.com/acme/contracts]  # prefixes; empty = any
    allowedObservationKinds: [ResourceProvisioned]  # empty = every runtime kind
    allowedProviderRepos: [ghcr.io/acme/platform/postgresql]  # prefixes of provider repositories; empty = any provider
    # allowedExtensionRefs: [x.acme.io/backup]     # exact extension refs, on an extension-only key; empty = none
```

- `allowedExtensionRefs` lists the exact extension refs a key may report on
  ([Extension capabilities](#extension-capabilities)). A key that lists any is
  extension-only and lists exactly `allowedObservationKinds: [CapabilityObserved]`.

An empty `allowedObservationKinds` withholds `ResourceProvisioned` and
`ResourceUsage`, so a team's runtime key cannot mark its own resources Ready.
Give a provider adapter its own key that lists them. A key that lists only `ResourceProvisioned` cannot
send an empty EvidenceSet.

`allowedProviderRepos` scopes a provisioning or usage key to its providers (Pacto core
4.5.0 or later):

- The Evidence Server accepts a report only when the consumer's declared configuration or
  dependency ref is an `oci://` ref to a repository under one of the prefixes, and refuses any
  other, a local path or a dependency with no ref included, with HTTP 403 and the code `provider_not_allowed`.
- A scope requires `ResourceProvisioned` or `ResourceUsage` in `allowedObservationKinds`.
- No key, scoped or not, accepts a report whose ref names a `pacto-inferred`
  repository, and loading refuses a prefix under one: an
  [inferred contract](inferred-contracts.md) never anchors provisioning or
  usage evidence.
- The server logs a warning at startup for every provisioning or usage key with no scope.
- The scope applies to reports accepted after the change. Reports already
  accepted stay until a newer report replaces them or they pass the
  provisioning window, so after narrowing a key have the right adapter report
  again.
- `pacto evidence verify` holds no consumer contract, so it checks the
  signature, producer, subject and kind only.

- A contribution grant ([Write a source](write-a-source.md)): an `allowedContractRepos` entry of exactly `<registry>/pacto-inferred/<producerId>`
  lets the producer contribute signed records to
  `<registry>/pacto-inferred/<producerId>/services`. `GET
  /api/evidence/v1/producers` advertises the grant with the producer's public
  keys.
- Loading refuses an entry under `pacto-inferred` that names another
  producer, a deeper path or the bare root.
- The server refuses an envelope whose contract ref is a contribution with
  `contract_ref_rejected`: a record is never a compliance subject.
- The endpoint shares the dashboard's network boundary, so CI reads it over
  https only.

Loading validates the schema version, identifier grammar, duplicate key ids, contradictory producer bindings, missing or traversing key files and malformed patterns.

**Distributing the trust store is an out-of-band operator responsibility.** The protocol verifies against whatever keys the host trusts and never fetches them. In Kubernetes the trust store is a Secret mounted read-only (`evidence.trust.existingSecret`).

For Kubernetes deployment (trust store, trust config, subjects, registry credentials), see [The Evidence Server](integrations/kubernetes/evidence-server.md).

</section>
<section data-for="server" data-kicker="Receiver" markdown>

## Evidence Server { #how-it-works }

Traffic goes one way: Pacto never connects to a remote environment, which starts every request. Accepted evidence is stored in your contract registry. Where the registry serves the OCI 1.1 Referrers API, each record is a *referrer*: an artifact attached to the contract revision it is about. On a registry that serves none, such as GHCR, it is a write-once tag in `<prefix>pacto-evidence` under a [subject prefix](evidence-storage.md#subject-prefixes); see [Evidence storage](evidence-storage.md). The registry is the only store, so the Evidence Server needs no bucket, volume or database. Records stored as referrers appear in the referrers list on the revision's dashboard page; see [Bundle signatures and referrers](dashboard-service-page.md#bundle-signatures-and-referrers). Tag records appear through `/targets` and the fleet views.

**The protocol signs evidence *envelopes*:** the wrapper around one report. Every envelope is Ed25519-signed and checked against a trust store (the list of public keys you accept) before it is stored.

### Ingestion HTTP API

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

### Clusters

The operator sets `--cluster-id`, the UID of the `kube-system` namespace, and a
name when it has one. Each accepted record carries the id of the cluster that
accepted it, which may differ from where the subject runs. One subject has
exactly one accepting server, the single-writer rule behind replay protection.
Two sources that report one record with two clusters raise `CLUSTER_CONFLICT`.

The targets endpoint answers `pacto.dev/evidence-source/v5` when it carries a
cluster, and older readers accept only v2 to v4: upgrade them before you set
`--cluster-id`. See [Clusters and target keys](operational-graph-clusters.md).

With the operator chart's `registry` set, accepted targets reach CI through
the operator's signed target snapshot. The server still needs
`evidence.enabled`, its subjects and its trust config.

</section>
<section data-for="reg" data-kicker="Store" markdown>

## Registry conformance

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

</section>
<section data-for="pacto" data-kicker="Pacto" markdown>

## Pacto checks it { #whats-next }

Pacto checks each accepted report against the contract revision it names.

- [Operational graph](operational-graph.md): where ingested targets appear and how freshness and completeness work
- [Collectors and the evidence boundary](model.md#collectors-and-the-evidence-boundary): how an `EvidenceSet` is produced and evaluated
- [CLI reference](cli-reference.md): the full command surface

</section>
</div>

## Try it

Make a signing key for a remote site; the public half goes to the platform:

```bash
pacto evidence keygen --producer edge-eu-west --key-id edge-eu-west-2026
```

## Next

See where accepted evidence shows up: [The operational graph](operational-graph.md).
