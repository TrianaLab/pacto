# Provider reports

A provider adapter tells Pacto about the resources a consumer's contract asks
for: their phase with the `ResourceProvisioned` observation kind and their
usage and cost with `ResourceUsage`. Both arrive as signed
[EvidenceSets](evidence.md), and each needs a key granted that kind by name.
Every provider is optional: with no report a resource reads Unknown and its
usage reads not reported.

## Provisioning reports

A provider adapter reports the state of a resource with the
`ResourceProvisioned` observation kind. The report is about the consumer's
contract revision, and its observation subject is the consumer's
`configuration` or `dependency` that asked for the resource. Decoding rejects
any key beyond these:

| Key | Meaning |
|-----|---------|
| `provider` | A lowercase slug of at most 63 bytes naming the provider. Pacto keeps no list of providers. |
| `externalRef` | Optional. An opaque handle of the resource at the provider, at most 253 printable bytes. Viewers of the consumer see it; a URL with credentials is rejected. |
| `phase` | `Requested`, `Provisioning`, `Ready`, `Failed` or `Deleting`. |
| `environment` | Optional. The consumer environment the resource serves, a lowercase slug. |
| `usageNotReported` | Optional. `true` when this adapter reports no usage for the resource by design. Resources then reads "not reported by" and the producer instead of a gap. |
| `mismatches` | Optional. At most 20 dot paths where the resource observed after apply differs from the request, such as `spec.storageGi`. Paths only: a value with a colon, an equals sign or a space is rejected. A current signed report with mismatches raises `PROVISIONING_NONCONFORMANT`. |
| `wrap` | Optional. On a report about a [wrapped workload](first-party-adapter.md#adopt-a-wrapped-workload) adopted read-only: `observe` while its render differs from what runs (`mismatches` lists the paths and raises `WrapWouldChangeWorkload` instead) or has matched too few times, `ready-to-manage` once it matched, `values-unobservable` for a Helm release whose values its provider does not report (`mismatches` then lists where the render differs from the values captured at draft, evidence only, and raises `WrapValuesUnobservable`). A `ready-to-manage` report plans the switch to managed; a `values-unobservable` report with no paths offers it as unknown for a person. |
| `connectionSecret` | Optional. The name of the Secret, in the consumer's namespace, that holds the resource's connection keys, for an offering that gives its keys to the workload. Resources reads `wired: yes` when a workload of the consumer references it, `no` when the workloads were read and none does (a provisioning attention item) and `unknown` when they could not be read in full. A name, never a value. |
| `expiresAt` | Optional. When the resource stops being usable unless renewed (RFC 3339), such as a certificate's end of validity. Within 14 days of it the resource raises `PROVISIONING_EXPIRING` as a warning, and as an error once past. |
| `reason` | Optional. Why the resource is not Ready, in the provider's words: at most 256 printable bytes, and a URL with credentials is rejected. A `Failed` report's reason reaches its attention item, and a current `Requested` or `Provisioning` report with a reason raises `PROVISIONING_NOT_READY` naming it. |
| `objects` | Optional. At most 32 native objects the resource composed, each with `kind` (`Claim` for the resource itself, `Gateway`, `HTTPRoute`, `GRPCRoute`, `NetworkPolicy`, `Certificate` or `DNSEndpoint`), `name` (`namespace/name`), `hash` (`sha256:` of its spec) and one `condition` with its `status` (`True`, `False` or `Unknown`): `Programmed` for a Gateway, `Accepted` then `ResolvedRefs` for a route (the first that is not `True`), `Enforced` for a NetworkPolicy, `Ready` for a Certificate and the claim, `Synced` for a DNSEndpoint. A NetworkPolicy reads `Enforced` `True` only when the provider found a running CNI that implements NetworkPolicy (Cilium or Calico), and `Unknown` otherwise. The first-party Crossplane adapter watches these kinds when the cluster serves them and reports again when a condition or a spec changes. |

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

`--usage-not-reported` sets `usageNotReported`, each `--mismatch-path`
adds a path to `mismatches`, and `--expires-at` and `--reason` set
`expiresAt` and `reason`. An Evidence Server older than these fields
rejects them, so upgrade the server first.

The subject defaults to `<repository>/<environment or default>/<kind>/<name>`,
one per resource: the server keeps the latest report per producer and subject.

The server accepts a provisioning report only when:

- its key lists `ResourceProvisioned` in
  [`allowedObservationKinds`](evidence.md#trust-store-and-trust-config);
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

### Unchanged requests

A new revision that asks for the same resources as the one before raises no
provision, so no adapter reports about it. A report about an earlier revision
covers a configuration of the current revision only when all of these hold:

- it is signed, fresh and `Observed` `Ready`;
- the earlier revision lives in the current revision's repository;
- the resource its `externalRef` names (`<Kind> <namespace>/<name>`) is in the
  namespace the current revision runs in, in that environment;
- both revisions ask the same of the configuration in that environment: the
  same `ref`, pinned by digest and resolving to an offering, never an
  interface, and the same values, with the environment's values file applied.
  Both declare the environment, unless one declares none;
- no report is about the current revision itself, and every other fresh
  report on the configuration in that environment covers it too.

The current revision's own report always speaks for it, so a `Failed`,
`Deleting` or `Provisioning` report about it is never covered by the past. A
newer `Deleting` or `Failed` report about the earlier revision, from any
adapter, leaves the configuration `Unknown`.

The operational graph then reads the report's phase and names the earlier
revision in `revision`. The Kubernetes integration's `contractStatus` and the
promoter's verify gate apply the same rule to the contract as published,
before the Pacto's `spec.overrides`, as the provision plan compares it. If any
condition fails, the configuration stays `Unknown`, and a required
configuration reads `EVIDENCE_INSUFFICIENT`.

An adapter that deletes a resource reports `Deleting` about the revision whose
request the resource served, which replaces that revision's last `Ready`
report. The first-party adapter reads that revision from the resource's
`pacto.trianalab.io/revision` annotation.

### Resources deleted outside Pacto

A `Ready` report stands until a newer report replaces it, the provisioning
window of 24 hours passes or its adapter falls silent. So when someone deletes a resource outside Pacto,
for example with `kubectl delete`, its adapter must report it. Every adapter
must follow this rule:

- when a resource it reported on no longer exists, report `Deleting` about the
  revision whose request the resource served, with a `reason`;
- report it only after it reads the resource as not found. A resource it
  cannot read keeps its last report: the adapter cannot observe it, which
  contradicts nothing;
- remember the resources it reports on across restarts, so it also reports a
  resource deleted while it was down.

The `Deleting` report makes a configuration about the current revision
NonCompliant with the reason. It leaves a configuration whose earlier
revision's report carried it `Unknown`. While an adapter is down, nothing
replaces its last report, so its reports read `Unknown` once the adapter
falls silent (see [Adapter liveness](#adapter-liveness)).

The first-party adapter checks on every tick and reports `Deleting` with the
reason `the resource no longer exists on the cluster`. It keeps the resources
it reports on in its state ConfigMap.

### Adapter liveness

A signed `Ready` report is evidence only while its adapter keeps observing
the resource. Pacto reads when an adapter last reported from its reports
themselves: the newest provisioning report signed by the same key, about any
consumer, resource, phase or outcome. An unsigned report never renews a signed
one, and only the freshness window ages it.

When an adapter has not reported for longer than the adapter silence, three
hours by default, every report it signed reads `Unknown`, stale, with the reason
`the provisioning adapter has not reported since <T>`. This includes a report
about an earlier revision that would otherwise cover an
[unchanged request](#unchanged-requests). A required configuration then reads
`EVIDENCE_INSUFFICIENT` in the Kubernetes integration's `contractStatus`, and
the operational graph raises `PROVISIONING_STALE` for it.

To set a longer or shorter bound, use the `controller.adapterSilence` chart
value, which sets `--adapter-silence` on the operator and the promoter, or the
`--adapter-silence` flag of every command that takes `--freshness`, such as
`pacto fleet`, `pacto impact` and `pacto mcp`. A program sets `BuildOptions.AdapterSilence` or
`ConfigurationsRead.AdapterSilence`. The bound must be positive.

Every adapter must follow this rule:

- report again at least once an hour, even when nothing changed, so a running
  adapter never falls silent;
- sign every report with the same key, so each one renews the others.

The first-party adapter reports every unchanged resource again each hour.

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
usage report never changes compliance. See
[Extension capabilities](evidence.md#extension-capabilities).
