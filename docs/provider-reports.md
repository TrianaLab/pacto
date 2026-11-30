# Provider reports

A provider adapter tells Pacto about the resources a consumer's contract asks
for: their phase with the `ResourceProvisioned` observation kind and their
usage and cost with `ResourceUsage`. Both arrive as signed
[EvidenceSets](how-pacto-works.md#collectors-and-the-evidence-boundary), and each needs a key granted that kind by name.
Every provider is optional: with no report a resource reads Unknown and its
usage reads not reported.

## Provisioning reports

A provider adapter reports the state of a resource with the
`ResourceProvisioned` observation kind. The report is about the consumer's
contract revision, and its observation subject is the consumer's
`configuration` or `dependency` that asked for the resource. Decoding rejects
any key beyond these seven:

| Key | Meaning |
|-----|---------|
| `provider` | A lowercase slug of at most 63 bytes naming the provider. Pacto keeps no list of providers. |
| `externalRef` | Optional. An opaque handle of the resource at the provider, at most 253 printable bytes. Viewers of the consumer see it; a URL with credentials is rejected. |
| `phase` | `Requested`, `Provisioning`, `Ready`, `Failed` or `Deleting`. |
| `environment` | Optional. The consumer environment the resource serves, a lowercase slug. |
| `usageNotReported` | Optional. `true` when this adapter reports no usage for the resource by design. Resources then reads "not reported by" and the producer instead of a gap. |
| `mismatches` | Optional. At most 20 dot paths where the resource observed after apply differs from the request, such as `spec.storageGi`. Paths only: a value with a colon, an equals sign or a space is rejected. A current signed report with mismatches raises `PROVISIONING_NONCONFORMANT`. |
| `wrap` | Optional. On a report about a [wrapped workload](provision-infrastructure.md#adopt-a-wrapped-workload) adopted read-only: `observe` while its render differs from what runs (`mismatches` lists the paths and raises `WrapWouldChangeWorkload` instead) or has matched too few times, `ready-to-manage` once it matched. A `ready-to-manage` report plans the switch to managed. |

Any other outcome carries no payload; the observation's
`subject.environment` names its environment. `pacto evidence
provisioned` writes the EvidenceSet; sign and send it like any other:

```bash
pacto evidence provisioned \
  --contract oci://registry.example.com/acme/orders@sha256:<digest> \
  --configuration database --environment production \
  --provider my-platform --phase Ready \
  --external-ref databases/orders-production > report.json
```

`--usage-not-reported` sets `usageNotReported`, and each `--mismatch-path`
adds a path to `mismatches`. An Evidence Server older than these fields
rejects them, so upgrade the server first.

The subject defaults to `<repository>/<environment or default>/<kind>/<name>`,
one per resource: the server keeps the latest report per producer and subject.

The server accepts a provisioning report only when:

- its key lists `ResourceProvisioned` in
  [`allowedObservationKinds`](#trust-store-and-trust-config);
- the EvidenceSet carries only `ResourceProvisioned` observations;
- its subject starts with the consumer's repository path, so the key's
  `allowedSubjects` globs scope which consumers it reports for;
- each observation names a configuration reference or a dependency the
  consumer declares, in an environment it declares;
- when its key sets `allowedProviderRepos`, that configuration reference or
  dependency is an `oci://` ref to a provider repository under one of them;
- it is dated no more than five minutes after the server accepted it.

The server evaluates no compliance findings for a provisioning report and
lists it under `provisioning` on the targets endpoint, never as a target. The
[operational graph](platform-offerings.md#provisioning-status) joins it onto
the offering's uses. A v2 target-state file carries the same reports unsigned,
for tests and demos.

## Usage reports

A provider adapter reports how much of a resource a consumer uses, and what it
costs, with the `ResourceUsage` observation kind. Its subject is the
consumer's `configuration` or `dependency`, as in a provisioning report.
Decoding rejects any key beyond these five:

| Key | Meaning |
|-----|---------|
| `provider` | A lowercase slug of at most 63 bytes naming the provider. |
| `externalRef` | Optional. The resource's handle at the provider, with the provisioning report's rules. |
| `environment` | Optional. The consumer environment the resource serves, a lowercase slug. |
| `metrics` | Up to 16 of `{name, value, unit}`: a lowercase slug, a number from 0 to 10^18 and an optional unit of at most 16 printable bytes. |
| `cost` | Optional. `{amount, currency, period}`: a decimal string such as `212.40`, an ISO 4217 code and an ISO 8601 period of one unit (`D`, `W`, `M` or `Y`) from `P1D` to `P1Y`, so `P30D` or `P1M` but never `P1M15D`. |

A report carries at least one metric or a cost. `pacto evidence usage` writes
the EvidenceSet:

```bash
pacto evidence usage \
  --contract oci://registry.example.com/acme/orders@sha256:<digest> \
  --configuration database --environment production --provider my-platform \
  --metric storage-used=31:Gi --cost 212.40:USD:P30D > usage.json
```

The subject defaults to `<repository>/<environment or default>/usage/<kind>/<name>`.
The server keeps the latest report per producer and subject, so only usage
subjects hold the `usage` segment and a usage report never replaces a
provisioning report. Otherwise the provisioning rules above apply, with
`ResourceUsage` in place of `ResourceProvisioned`.

The targets endpoint lists usage under `usage` with schema
`pacto.dev/evidence-source/v4` (v5 when the response also names a
cluster), written only when it holds usage, so a v3 reader keeps working. The operational graph shows a figure as reported only
when one signed, fresh report about the newest consumer revision that uses
the resource, named as `revision`, is contradicted by no other producer. An
unsigned, stale or foreign report reads unknown, with its figures apart as
reported; disagreeing reports read unknown, name the producers under
`conflict` and give no figures. Pacto never sums or converts a cost, and
usage never changes a service's compliance. A v2 target-state file carries
usage reports unsigned, so they always read unknown.

## Extension capability reports

A producer that checks an `extension` capability the contract declares
reports with `CapabilityObserved` under a key granted that ref by
`allowedExtensionRefs`. Its verdict feeds compliance on a revision the service
runs, or on its current revision when none runs: reported absent makes the
service NonCompliant, and a stale report reads Unknown. A provisioning or
usage report never changes compliance. The steps:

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

## Trust store and trust config {#trust-store-and-trust-config}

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
  ([Extension capabilities](#extension-capability-reports)). A key that lists any is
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

- A contribution grant ([Write a source](any-platform.md#write-a-source)): an `allowedContractRepos` entry of exactly `<registry>/pacto-inferred/<producerId>`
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
