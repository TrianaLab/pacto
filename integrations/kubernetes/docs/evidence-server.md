# The Evidence Server

The Evidence Server lets places the operator cannot watch, such as CI runners
or edge sites, send signed reports about a service into your cluster. Pacto
checks each report against the contract and stores it in your registry.
*Evidence* here means a record of what a tool saw in a running system.

It is off by default (`evidence.enabled: false`). Turning it on needs three
things the chart cannot guess. Settle the first before you publish anything: it
decides which subjects you list.

## Check how your registry stores evidence

On a registry that serves the OCI 1.1 Referrers API (zot, Docker Hub, Harbor,
ECR, ACR, Artifactory), each report is stored next to the contract version it
is about as a *referrer* (an artifact that points at another artifact). GHCR
and CNCF distribution (`registry:2`, `registry:3`) serve no Referrers API:
there the server stores each report as a write-once tag in
`<prefix>pacto-evidence`, which needs a subject prefix that covers the
revision. Pacto probes each registry once and never writes the shared
`sha256-<digest>` referrers tag; see
[How evidence is stored](../../evidence-storage.md#how-evidence-is-stored). The
`Registry <host>` row in
[Detected providers](../../operational-graph-providers.md#registry-rows) shows
the mode it found.

## Create the trust store

`pacto evidence keygen` mints an Ed25519 pair (or an ML-DSA one with
`--algorithm ml-dsa-65`) and
names the public key after the trust binding the server reads:
`<producerId>__<keyId>.pub`, or a bare `<keyId>.pub` when there is a single
producer:

```bash
pacto evidence keygen --out ./keys --producer acme-ci --key-id release-2026
```

```text
key id:      release-2026
private key: keys/release-2026.key
public key:  keys/acme-ci__release-2026.pub
```

The Secret is mounted whole and read-only at `/etc/pacto/trust`, so **each
Secret key has to be the public-key filename**, which is what
`--from-file` gives you. One `--from-file` per trusted producer:

```bash
kubectl create secret generic pacto-evidence-trust \
  --namespace pacto-operator-system \
  --from-file=keys/acme-ci__release-2026.pub
```

The private `.key` stays with the producer that signs; the cluster needs only
the public key. [Evidence security](../../evidence.md#trust-store-and-trust-config) covers rotation and
multi-producer trust.

## Choose the subjects

A subject is one immutable contract revision, and
`pacto push` prints the digest of the revision it just published:

```text
Pushed payments-api@2.1.0 -> registry.example.com/your-org/your-service-pacto:2.1.0
Digest: sha256:<64 hex characters>
```

Then install:

```bash
helm install pacto-operator \
  oci://ghcr.io/trianalab/pacto/charts/pacto-operator \
  --namespace pacto-operator-system --create-namespace \
  --set evidence.enabled=true \
  --set 'evidence.registry.subjects[0]=oci://registry.example.com/your-org/your-service-pacto@sha256:<digest>' \
  --set evidence.trust.existingSecret=pacto-evidence-trust
```

To accept evidence for every revision published under a registry path,
including revisions published after install, set a subject prefix instead of
or beside the exact subjects. No Helm edit and no restart is needed per new
revision:

```yaml
evidence:
  enabled: true
  registry:
    subjectPrefixes: ["oci://registry.example.com/your-org/"]
    credentialsSecret: pacto-evidence-registry
  trust:
    existingSecret: pacto-evidence-trust
```

The server records each subject in `registry.example.com/your-org/pacto-evidence`,
so `credentialsSecret` must allow push there. That repository holds the refs
and evidence of every revision under the prefix: keep it private, or no more
visible than the most restricted repository under the prefix. Keep the
existing `subjects` when you add a prefix, so their earlier evidence stays in
the replay check. See [Subject prefixes](../../evidence-storage.md#subject-prefixes).

- **At least one subject or subject prefix.** `evidence.registry.subjects`
  lists exact, immutable contract revisions, each an
  `oci://<repo>@sha256:<digest>` reference, and
  `evidence.registry.subjectPrefixes` lists registry prefixes ending in `/`.
  The chart's schema rejects an install with neither, so `helm install` fails
  before anything reaches the cluster:
  `at '/evidence/registry': 'anyOf' failed`. It rejects a short or tag-shaped
  subject the same way: the digest has to be all 64 hex characters.
- **A trust store.** `evidence.trust.existingSecret` names the Secret you
  created above. The chart does **not** check this one, so an install without
  it succeeds and the operator then exits at startup with `evidence enabled but
  no trust secret set: signature verification is mandatory`. Verification is
  mandatory.
- **A subject prefix for a registry without Referrers**, as above. Nothing
  checks it at install time: an exact subject on GHCR that no prefix covers
  surfaces later as an Evidence Server that never becomes ready.

If that registry is private, there is a fourth thing you create yourself: a
`kubernetes.io/dockerconfigjson` Secret named by
`evidence.registry.credentialsSecret`, mounted read-only as a `DOCKER_CONFIG`
directory so the server authenticates the way `pacto pull` does. Leave the value
empty for an anonymous or in-cluster registry.

See the [Helm reference](helm-reference.md) for the full value list and
[Operator configuration](operator-configuration.md) for the controller flags
each value maps to.

## Under profile platform

With `profile: platform` and `evidence.enabled` unset, the operator runs the
Evidence Server only while all of these hold:

- the registry serves the OCI Referrers API;
- a subject or subject prefix is set, on that registry; the prefix defaults
  to `oci://<registry>/` when `registry` has a path, such as `ghcr.io/acme`;
- the trust Secret, `evidence.trust.existingSecret` or
  `<fullname>-evidence-trust`, holds a non-empty `.pub` key, or the
  `evidence.trust.configKey` key when that is set, since the server then
  reads only that key.

The `Evidence` row in
[Detected providers](../../operational-graph-providers.md) says which one is
missing:

| Row | Why |
|---|---|
| `off` | `no registry value`, `set evidence.registry.subjectPrefixes`, `<host> does not serve OCI Referrers`, `the trust Secret does not exist`, `the trust Secret holds no public key` or `the trust Secret holds no <configKey>` |
| `unknown` | no target snapshot pushed yet, the last push failed, the Referrers probe failed, a subject is on another registry or the trust Secret could not be read; the Evidence Server stays as it was, and after an operator restart it is wired again while its Deployment runs |

See [Choose an installation profile](profiles.md#what-platform-turns-on-when-the-cluster-supports-it).

## Verifying the install

`evidence.enabled=true` adds a third Deployment, `pacto-evidence`, created by
the controller the same way the dashboard is:

```text
NAME              READY   UP-TO-DATE   AVAILABLE   AGE
pacto-dashboard   1/1     1            1           16s
pacto-evidence    1/1     1            1           14s
pacto-operator    1/1     1            1           21s
```

`1/1` means more than "the process started". Readiness is
`GET /api/evidence/v1/ready`, which answers `503` until **every** exact
subject resolves (a live manifest check on every call), every subject
prefix's ledger can be listed *and* each registry has been probed once. A `pacto-evidence` stuck at `0/1` is nearly
always a subject the cluster cannot pull or a registry the probe cannot
classify. Read the server's own log:

```bash
kubectl -n pacto-operator-system logs deploy/pacto-evidence
```

| Log message | Fix |
|---|---|
| `registry <host> serves no OCI Referrers: add a subject prefix covering <ref> ...` | Add a `subjectPrefixes` entry that covers that subject. |
| `ledger <prefix>pacto-evidence holds more than 100000 tags ...` | Let registry retention delete old `evidence-<hash>-<12 hex>` record tags, keeping the newest per producer and per target and every anchor tag. Until then every write is `503`. |
| `evidence key <id> has no allowedContractRepos: it may report on every revision under the subject prefixes` | Set `allowedContractRepos` for that key in the trust config. |

The Service is `pacto-evidence` on port `8686`. Producers inside the cluster
POST signed envelopes to it:

```text
http://pacto-evidence.pacto-operator-system.svc:8686/api/evidence/v1/envelopes
```

A `pacto fleet` outside the cluster consumes the same server's read-only
contribution by **base** URL. `--evidence-url` appends
`/api/evidence/v1/targets` itself, so leave it out:

```bash
kubectl port-forward -n pacto-operator-system svc/pacto-evidence 8686:8686 &
pacto fleet search --evidence-url http://127.0.0.1:8686
```

The targets endpoint takes no authentication and knows no caller, so no
viewer restriction applies to it. It lists contract references, producers, the
external references of provisioned resources and the usage and cost of every
consumer's resources, so keep the Service behind the same network and auth
boundary as the dashboard.

A `pacto fleet` or dashboard reads every provisioning and usage record that
endpoint lists as signed, because the server checked each signature before it
stored the record; the reader re-checks none. Point `--evidence-url` only at
your own Evidence Server over a path you trust, such as TLS to its host or the
port-forward above. Anyone who can answer on that URL can make a forged phase
or cost read as signed.

## Provisioning reports

A provider adapter reports the state of a resource a consumer's contract asked
for as a [`ResourceProvisioned`](../../provider-reports.md#provisioning-reports)
EvidenceSet, written with `pacto evidence provisioned`. The report is stored on
the consumer's contract revision, so that revision must be one of the
`evidence.registry.subjects` or sit under one of the
`evidence.registry.subjectPrefixes`. Use one EvidenceSet subject per resource: the
default, `<repository>/<environment or default>/<kind>/<name>`, keeps each resource's
latest report apart.

### Grant the adapter's key

Only a key whose trust entry lists `ResourceProvisioned` in
`allowedObservationKinds` may report it, so give the adapter its own key. By
default the server trusts every `.pub` key in the trust Secret, which grants
every runtime kind and withholds `ResourceProvisioned`. To accept provisioning
reports, add a
[structured trust config](../../evidence.md#trust-store-and-trust-config) to
the same Secret and name its key in `evidence.trust.configKey`:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: release-2026
    producerId: acme-ci
    publicKeyFile: acme-ci__release-2026.pub
  - keyId: adapter-2026
    producerId: platform-adapter
    publicKeyFile: platform-adapter__adapter-2026.pub
    allowedObservationKinds: [ResourceProvisioned]
    allowedProviderRepos: [ghcr.io/acme/platform/postgresql]
  - keyId: acme-backup-2026
    producerId: acme-backup
    publicKeyFile: acme-backup__acme-backup-2026.pub
    allowedObservationKinds: [CapabilityObserved]
    allowedExtensionRefs: [x.acme.io/backup]
```

The `acme-backup` key is an extension verifier:

- It reports only on the listed
  [extension capabilities](../../evidence.md#extension-capabilities), and only
  with `CapabilityObserved`.
- The Pacto resource status reports only what the operator observes in its cluster.
- Extension verdicts from producers appear in the fleet: pacto fleet get, the dashboard and MCP.

A usage adapter's key lists
[`ResourceUsage`](../../provider-reports.md#usage-reports) instead.
Give each adapter its own key, scoped with `allowedProviderRepos` to the
provider repositories it serves. A report is in scope when the consumer's
declared configuration or dependency ref names a repository under one of the
prefixes, so the PostgreSQL adapter above can never mark a Redis cache Ready.
The server refuses a report outside the scope with HTTP 403 and the code
`provider_not_allowed`, and logs a startup warning for every provisioning or
usage key with no scope. Reports accepted before a key is narrowed stay until a newer
report replaces them or they pass the provisioning window. The field needs Pacto core 4.5.0 or later; older servers
refuse the config. The unsigned target-state file has no keys, so the scope
cannot protect it.

```bash
kubectl create secret generic pacto-evidence-trust \
  --namespace pacto-operator-system \
  --from-file=trust.yaml \
  --from-file=keys/acme-ci__release-2026.pub \
  --from-file=keys/platform-adapter__adapter-2026.pub \
  --from-file=keys/acme-backup__acme-backup-2026.pub
```

Add `--set evidence.trust.configKey=trust.yaml` to the install command above.
The server then starts with `--trust /etc/pacto/trust/trust.yaml`, and each
`publicKeyFile` names another key of the Secret. The config replaces the
directory scan, so list every key you trust: a `.pub` key it omits is no
longer trusted. The chart accepts only a `.yaml` or `.yml` key.

### Read provisioning reports

The targets endpoint answers with schema `pacto.dev/evidence-source/v6` and an
`extensions` list when it holds extension capability reports, and with
`pacto.dev/evidence-source/v5` when it carries a cluster, which the operator
passes, so upgrade older readers that accept only v2 to v5. Without a cluster it answers with
`pacto.dev/evidence-source/v4` and a `usage` list when it holds usage reports, with
`pacto.dev/evidence-source/v3` and a `provisioning` list when it holds only
provisioning reports, and with `pacto.dev/evidence-source/v2` otherwise, so an
older reader keeps working against a server that holds none. A provider report
is never a target.

Nothing durable lives in the cluster: no PersistentVolumeClaim, no data volume,
because the registry is the store. Delete and recreate the Deployment and the
accepted evidence is still there.
[Evidence in OCI](../../evidence.md#registry-conformance) covers what is written
and where; [the ingestion API](../../evidence.md#ingestion-http-api) lists all
five endpoints.
