# Write a source

Any tool, such as a platform, a service catalog or a deployment system, can
feed Pacto the services, calls and running workloads it knows about, with no
Pacto release and no Go code.

It uses two signed formats Pacto already reads: records for services and their
calls, and evidence for running workloads. What your tool knows then shows up
in every Pacto answer, marked as contributed.

One key signs what your tool sends down two paths:

```mermaid
flowchart LR
    %% caption: One key signs both formats; records go to the registry and evidence to the Evidence Server.
    accTitle: Write a source
    accDescr: Your tool, mapped from its own data, pushes inferred records to the registry and signed evidence to the Evidence Server, which accepts it under a grant. It can also contribute an offering. The fleet reads both.
    map("Map your tool"):::external -.-> tool("Your tool"):::external
    tool --> reg[("Records")]:::registry
    tool --> ev("Evidence Server"):::service
    grant{{"Grant the producer"}}:::gate -.-> ev
    reg -.-> offering("An offering"):::service
    reg --> fleet("Fleet"):::core
    ev --> fleet
```

- Records carry inferred services and their calls, pushed to your registry.
- Evidence carries the workloads that run a contract revision, sent to the Evidence Server.
- Contributed calls are inferred: they never satisfy a range or clear a gate.
- A contract that declares the same service wins over a record.

<div class="pd-details" markdown>
<section data-for="map" data-kicker="Start" markdown>

## Map your tool

Any tool maps to the same shape: a service dependencies export, a catalog's
`dependsOn` relations or a platform webhook. Read your tool's export, write
one `pacto.inferred.yaml` per service with a `dependencies[<name>]` field per
call, push and sign it. For each workload your tool runs, send one
`WorkloadObserved` about the contract revision it runs.

</section>
<section data-for="tool" data-kicker="Producer" markdown>

## The producer

One key signs both formats. The tool is the *producer*, and its id names it in
the fleet, such as `my-idp`.

The script below is a whole producer. It reads `REGISTRY`, `EVIDENCE_URL` and
`CONTRACT_REF` from the environment and runs as is with `bash -euo pipefail`.

```bash
# The platform sets REGISTRY (such as ghcr.io/acme), EVIDENCE_URL (https from
# CI) and CONTRACT_REF, the contract revision the reported workload runs.
KEYS="$HOME/.pacto/keys" # never inside a bundle directory
KEY="$KEYS/my-idp-2026.key"
[ -f "$KEY" ] || pacto evidence keygen --out "$KEYS" --producer my-idp --key-id my-idp-2026

# Records: one bundle per service, read from your tool's export.
bundle=$(mktemp -d)
echo '{"checkout": ["ledger"]}' > "$bundle/export.json"
digest=$(shasum -a 256 "$bundle/export.json" | cut -d' ' -f1)
cat > "$bundle/pacto.yaml" <<EOF
pactoVersion: "2.5"
service: {name: checkout, version: 0.1.0}
EOF
cat > "$bundle/pacto.inferred.yaml" <<EOF
format: pacto.inferred/v1
inputs:
  sources: [{path: export.json, digest: "sha256:$digest"}]
fields:
  - {field: "dependencies[ledger]", value: ledger, source: "export.json:1", confidence: likely}
EOF
pacto push "oci://$REGISTRY/pacto-inferred/my-idp/services" -p "$bundle" --sign-key "$KEY"

# Targets: one signed EvidenceSet per running workload.
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
subject='{"kind": "service", "name": "ledger-prod"}'
cat > evidence.json <<EOF
{"Subject": $subject, "ContractRef": "$CONTRACT_REF", "Source": "my-idp", "ObservedAt": "$now",
 "Observations": [{"kind": "WorkloadObserved", "subject": $subject, "outcome": "Observed",
  "value": {"type": "service"}, "provenance": {"collector": "my-idp", "detectedAt": "$now"}}]}
EOF
pacto evidence sign evidence.json --key "$KEY" --key-id my-idp-2026 --producer my-idp \
  --sequence "$(date +%s)" > envelope.json
pacto evidence send envelope.json --url "$EVIDENCE_URL/api/evidence/v1/envelopes"
```

The first run creates the key; hand `my-idp__my-idp-2026.pub` to the platform.

- Records live in one repository per producer,
  `<registry>/pacto-inferred/<producer>/services`, with one tag per service
  version, `<service>_<version>`. A service name holds no `_`, so the tag
  splits one way. The tag must match the bundle's `service.name` and
  `service.version`: Pacto refuses a bundle tagged otherwise.
- `pacto push --sign-key` signs the pushed digest and never writes an
  organization index entry for a contribution. Re-running it on an unchanged
  bundle signs it when no signature verifies, and renews its creation time
  once it is half the 24h freshness window old, so a producer that keeps
  pushing never reads stale. Changed content under the same version is
  refused: push a new version, or use `--force`.
- The push refuses a version that is not `MAJOR.MINOR.PATCH` semver, and a
  `pacto.yaml` that declares more than its name and version.
- The `pacto.yaml` of a record holds only `pactoVersion`, `service.name` and
  `service.version`. Everything else is a field of `pacto.inferred.yaml` with
  its `source` and `confidence`.
- A field's `source` cites a file the bundle ships and `inputs.sources`
  lists with its digest, such as `export.json` above. When a field cites a
  file the list leaves out, or a listed digest differs, Pacto reads nothing
  of the record and the service shows with no calls.

</section>
<section data-for="reg" data-kicker="Records" markdown>

## Records

**Records** carry inferred services and their calls. The tool pushes one
bundle per service, holding a `pacto.yaml` with only the service name and
version and an [inferred record](contract-reference/inferred-record.md).

</section>
<section data-for="ev" data-kicker="Evidence" markdown>

## Evidence

**Evidence** carries targets: a workload that runs a contract revision. The
tool signs an `EvidenceSet` and sends it to the
[Evidence Server](evidence.md), which serves it to the fleet as it serves
every other report.

</section>
<section data-for="grant" data-kicker="Trust" markdown>

## Grant the producer

The platform adds the producer's public key to the Evidence Server's
[trust config](evidence.md#trust-store-and-trust-config). The
`allowedContractRepos` entry under `pacto-inferred` grants it the right to
contribute records; the other entries list the contract repositories it
reports targets about.

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: my-idp-2026
    producerId: my-idp
    publicKeyFile: my-idp__my-idp-2026.pub
    allowedContractRepos:
      - ghcr.io/acme/ledger                  # targets it reports
      - ghcr.io/acme/pacto-inferred/my-idp   # records it contributes
```

The grant names the producer's own path only: loading refuses an entry under
`pacto-inferred` that names another producer or a deeper path. A key with no
`allowedContractRepos` contributes no records.

</section>
<section data-for="offering" data-kicker="Offering" markdown>

## Contribute an offering

A record may also carry an [inferred offering](inferred-offerings.md): a
platform offering your tool already describes, which a person reviews and
accepts. Its `pacto.yaml` adds `service.offering`, set to its `service.name`,
`service.summary` and one configuration with a closed parameter schema;
`source/object.yaml` names the
object your tool read it from. It uses the same key, grant and repository:

```bash
bundle=$(mktemp -d)
mkdir -p "$bundle/configuration" "$bundle/source"
cat > "$bundle/configuration/provisioning.schema.json" <<'EOF'
{"type": "object", "additionalProperties": false, "required": ["class"],
 "properties": {"class": {"type": "string", "enum": ["small", "large"]},
                "sizeGB": {"type": "integer", "minimum": 1, "maximum": 500}}}
EOF
cat > "$bundle/source/object.yaml" <<'EOF'
kind: BucketTemplate
metadata: {name: bucket, generation: 1}
EOF
digest=$(shasum -a 256 "$bundle/source/object.yaml" | cut -d' ' -f1)
cat > "$bundle/pacto.yaml" <<'EOF'
pactoVersion: "2.5"
service: {name: bucket, version: 0.0.0-inferred.1.0, offering: bucket, summary: An object storage bucket.}
configurations:
  - {name: provisioning, schema: configuration/provisioning.schema.json, required: true}
EOF
cat > "$bundle/pacto.inferred.yaml" <<EOF
format: pacto.inferred/v1
inputs:
  sources: [{path: source/object.yaml, digest: "sha256:$digest"}]
fields:
  - {field: service.offering, value: bucket, source: source/object.yaml, confidence: likely}
EOF
pacto push "oci://$REGISTRY/pacto-inferred/my-idp/services" -p "$bundle" --sign-key "$KEY"
```

Push a new version, such as `0.0.0-inferred.2.0`, when the object changes:
an offering accepted from the older one then shows drift.

</section>
<section data-for="fleet" data-kicker="Fleet" markdown>

## What Pacto does with it

The dashboard, `pacto fleet` and `pacto mcp` read the producer through the
Evidence Server. They show one `producer/my-idp` row in
[Detected providers](operational-graph-providers.md#producers) with its own
status and `asOf`.

- A contributed service is inferred: its page says `contributed by my-idp`,
  and the entities list mutes it with every other
  [inferred service](operational-graph-inferred.md#contributed-services). Its
  calls are inferred edges with `compatibility: unknown`, so they never
  satisfy a range and never clear a gate.
- A contribution is never a compliance subject: the Evidence Server refuses
  evidence about one, so a contributed service never reads Compliant.
- A target the producer reported reads `Reported by: my-idp` with its evidence
  age. When the producer stops reporting, its targets and its row go stale.
- A record older than the freshness window reads stale. A registry may keep a
  tag for ever, so to retire a service push a newer version whose record holds
  no dependencies.
- When a contract declares the same service name in the producer's registry,
  the contract wins and the record is dropped.

Readers pull records only from a repository under a registry they already
read, such as the registry of their `--oci` refs, and only when a signature
verifies with a key the Evidence Server advertises for that producer.

To read ranges and conformance back into your tool as well, see
[Sit on top of any platform](any-platform.md).

</section>
</div>

## Try it

Make the producer's signing key; the first run of the script in **The producer** does this too:

```bash
pacto evidence keygen --out "$HOME/.pacto/keys" --producer my-idp --key-id my-idp-2026
```

## Next

Read ranges and conformance back into your tool: [Sit on top of any platform](any-platform.md).
