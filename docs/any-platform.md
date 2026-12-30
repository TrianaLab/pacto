# Connect your tools

Keep your platform, your portal and your Backstage, and add version ranges, impact and conformance to the services they already list.

Your tools keep their catalog, deploy engine and credentials. They send Pacto
the services and running workloads they know, signed with their own key, and
read every service back with its ranges and conformance. Backstage gets the
same services as one catalog file, and Pacto reads the owners Backstage
already holds.

Your tools and Pacto meet at a few seams, each one optional:

```mermaid
flowchart LR
    %% caption: Your tools send signed facts in and read every service back; Backstage reads and writes through the same seams.
    accTitle: Connect your tools to Pacto
    accDescr: Your platform pushes records to the registry and signed evidence to the Evidence Server. Pacto reads both, serves every service back to the platform and writes a catalog file for Backstage, and reads owners and templates from Backstage. acme-portal is a worked example of a private platform. Your own catalog of offerings and golden paths feeds Pacto with no change to Pacto.
    tool("Your platform"):::external -- "records" --> reg[("Registry")]:::registry
    tool -- "signed evidence" --> ev("Evidence Server"):::service
    reg --> pacto("Pacto"):::core
    ev --> pacto
    pacto -- "served route" --> tool
    pacto -- "catalog file" --> backstage("Backstage"):::external
    backstage -- "owners" --> pacto
    walk("acme-portal"):::service -.-> tool
    own[("Your catalog")]:::registry --> pacto
    ev ~~~ own
```

- A tool pushes the services and calls it knows as records, signed with its own key.
- It reports running workloads and provisioning as signed evidence.
- Pacto serves every service back over one route, read with the reader's own grants.
- Contributed facts stay `inferred`: they never satisfy a range or clear a gate.
- Pacto stores no platform credential and writes nothing to your tools.

<div class="pd-details" markdown>
<section data-for="tool" data-kicker="Your platform" markdown>

## What you add to the platform you run

On the services your platform already lists, Pacto adds who owns each one,
what it calls and how Pacto knows each fact. It adds the range each dependency
accepts and whether the provider revisions Pacto reads from the
registry satisfy it, so `pacto impact` names the consumers a new version breaks. It
adds each service's runtime conformance next to its contract.

### Extend Pacto { #extend-pacto }

Each seam names the version a tool builds against. **Versioned** means the
format carries its version, and a change that would break a reader ships as a
new version. **Open** means Pacto checks only the type. **Upstream** means the
format follows that project's specification.

| Seam | What it carries | Version | Stability |
|---|---|---|---|
| [Records](#write-a-source) | Services and calls a tool contributes, under `<registry>/pacto-inferred/<producer>` | `pacto.inferred/v1` | Versioned |
| [Signed evidence](#signed-evidence) | Running targets (`WorkloadObserved`), signed by the tool under a grant in the Evidence Server's trust config | `pacto.dev/evidence/v1`, trust config `pacto.dev/evidence-trust/v1` | Versioned |
| [Provider reports](operational-graph-reference.md#provider-reports) | A resource's phase (`ResourceProvisioned`) and usage (`ResourceUsage`), as signed evidence | `pacto.dev/evidence/v1` | Versioned |
| [Extension capabilities](operational-graph-reference.md#extension-capability-reports) | Your own data under the contract's [`extensions`](contract-reference/index.md#extensions), and your tool's verdict on it (`CapabilityObserved`) | `pactoVersion` `"2.0"`, `pacto.dev/evidence/v1` | Open |
| [Generate plugins](contract-reference/index.md#example-minimal-plugin-in-bash) | The contract as JSON in, files out, for `pacto generate <name>` | `protocolVersion` `"1"` | Versioned |
| [Offerings](contract-reference/index.md#platform-offering) | An offering your team publishes as an ordinary contract bundle with `service.offering` | `pactoVersion` `"2.4"` | Versioned |
| [The served route](#serve-entities-from-the-dashboard) | `GET /api/backstage/entities`: every service with its provenance, ranges, range status, conformance, offering and producer, as the reader may read it | `backstage.io/v1alpha1` | Upstream |
| [CDEvents](integrations/kubernetes/delivery-setup.md#retention-and-events) | One event for every delivery record and when a Stage is created or deleted, posted to your sink | `0.5.1` | Upstream |

### Data sources { #data-sources }

- The dashboard's **Data sources** page lists where Pacto reads from, each source with its health, and what it cannot see yet.
- Connecting a cluster, registry, catalog or trace backend plans a [source block](contract-reference/index.md#data-sources-are-source-blocks) a person publishes.
- A tool of your own contributes through [Write a source](#write-a-source).

### External systems { #external-systems }

- An external system is something your services call outside your contracts, such as a vendor API; the dashboard lists them under **External systems**.
- `pacto fleet entities --kind external` lists them with the services that call each ([external systems](operational-graph-reference.md#external-systems)).
- [An external system changes or goes down](impact-what-if.md#an-external-system-changes-or-goes-down) shows who it reaches.

</section>
<section data-for="tool-to-reg" data-kicker="Seam" markdown>

## Write a source

The tool is the *producer*, and its id names it in the fleet, such as
`my-platform`. This script is a whole producer: it reads `REGISTRY`, `EVIDENCE_URL`
and `CONTRACT_REF` from the environment and runs as is with
`bash -euo pipefail`.

```bash
# The platform sets REGISTRY (such as ghcr.io/acme), EVIDENCE_URL (https from
# CI) and CONTRACT_REF, the contract revision the reported workload runs.
KEYS="$HOME/.pacto/keys" # never inside a bundle directory
KEY="$KEYS/my-platform-2026.key"
[ -f "$KEY" ] || pacto key generate --purpose evidence --out "$KEYS" --producer my-platform --key-id my-platform-2026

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
pacto publish --ref "oci://$REGISTRY/pacto-inferred/my-platform/services" -p "$bundle" --sign-key "$KEY"

# Targets: one signed EvidenceSet per running workload.
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
subject='{"kind": "service", "name": "ledger-prod"}'
cat > evidence.json <<EOF
{"Subject": $subject, "ContractRef": "$CONTRACT_REF", "Source": "my-platform", "ObservedAt": "$now",
 "Observations": [{"kind": "WorkloadObserved", "subject": $subject, "outcome": "Observed",
  "value": {"type": "service"}, "provenance": {"collector": "my-platform", "detectedAt": "$now"}}]}
EOF
pacto evidence sign evidence.json --key "$KEY" --key-id my-platform-2026 --producer my-platform \
  --sequence "$(date +%s)" > envelope.json
pacto evidence send envelope.json --url "$EVIDENCE_URL/api/evidence/v1/envelopes"
```

The first run creates the key; hand `my-platform__my-platform-2026.pub` to the platform.
Each record's `pacto.yaml` holds only `pactoVersion`, `service.name` and
`service.version`, and every other fact is a field of the
[inferred record](contract-reference/index.md#inferred-record) with its `source`
and `confidence`.

### Contribute an offering

A record may also carry an [inferred offering](contract-reference/index.md#inferred-offerings) that a
person reviews and accepts: its `pacto.yaml` adds `service.offering`,
`service.summary` and one configuration with a closed parameter schema, with
the same key, grant and repository.

</section>
<section data-for="reg" data-kicker="Records" markdown>

## Records

Records live in `<registry>/pacto-inferred/<producer>/services`, tagged
`<service>_<version>`. Pacto refuses a bundle whose tag differs from its
service name and version, and changed content under the same version. A
record older than the 24h freshness window reads stale, and a contract that
declares the same service wins over it.

</section>
<section data-for="tool-to-ev" data-kicker="Seam" markdown>

## Signed evidence

The platform adds the producer's public key to the Evidence Server's
[trust config](operational-graph-reference.md#trust-store-and-trust-config). The entry under
`pacto-inferred` grants it the right to contribute records; the others list
the contract repositories it reports targets about:

```yaml
apiVersion: pacto.dev/evidence-trust/v1
keys:
  - keyId: my-platform-2026
    producerId: my-platform
    publicKeyFile: my-platform__my-platform-2026.pub
    allowedContractRepos:
      - ghcr.io/acme/ledger                  # targets it reports
      - ghcr.io/acme/pacto-inferred/my-platform   # records it contributes
```

</section>
<section data-for="ev" data-kicker="Store" markdown>

## Evidence Server

The Evidence Server accepts a signed report only under a grant in its trust
config, and your registry stores every accepted report. A target the producer
reported reads `Reported by: my-platform`, and goes stale when it stops reporting.

</section>
<section data-for="pacto" data-kicker="Pacto" markdown>

## What Pacto does with it

- A contributed service reads `inferred` and `contributed by my-platform`. Its
  calls never satisfy a range and never clear a gate until a person runs
  [`pacto block publish service --start workload:<name>`](integrations/kubernetes/delivery-setup.md#declare-a-running-service).
- A consumer that no producer reports on reads `Unknown`, never ready.
- Each producer shows as its own `producer/<id>` row in
  [Detected providers](operational-graph-reference.md#producers).
- Agents read the same services with `pacto_fleet_search` and
  `pacto_fleet_get`, with the same provenance names.

</section>
<section data-for="pacto-to-tool" data-kicker="Seam" markdown>

## Serve entities from the dashboard

A dashboard with a fleet serves `GET /api/backstage/entities`, with only what
the reader may read. On a dashboard with sign-in, the reader is a
ServiceAccount such as the chart's `pacto-viewer`. Mint its token, keep it in a
file and rotate it before it expires:

```bash
kubectl -n pacto create token pacto-viewer --audience pacto-dashboard --duration 720h
```

A token minted without `--audience pacto-dashboard` is refused with
`TokenAudienceRequired`. Give a whole-fleet reader a cluster-wide grant: a
namespace-scoped reader sees fewer services. When a source cannot be read, the
route answers 503 and Backstage keeps the entities it had.

Backstage's url reader sends no `Authorization` header, so add it in a proxy
endpoint and block `/api/proxy/pacto` at Backstage's ingress:

```yaml
proxy:
  endpoints:
    /pacto:
      target: http://pacto-dashboard.pacto.svc:3000
      headers:
        Authorization: Bearer ${PACTO_READER_TOKEN}
      credentials: dangerously-allow-unauthenticated
```

</section>
<section data-for="pacto-to-backstage" data-kicker="Seam" markdown>

## Export services to Backstage

`pacto export backstage` writes every service Pacto knows as one file of
Backstage entities, from the same sources as `pacto fleet`. With `--index` it
reads every service your registry's organization index lists, with no
cluster:

```bash
pacto export backstage --oci ghcr.io/acme/payments --oci ghcr.io/acme/ledger \
  -o catalog/pacto-entities.yaml
pacto export backstage --index oci://ghcr.io/acme/pacto-index > entities.yaml
```

When a source cannot be read, the command writes nothing and exits 2, so
Backstage never orphans entities. `--allow-partial` writes the file anyway.

### Who sees the file

Everyone who reads the file sees what the exporter's credentials could read.
Run the job with a reader-scoped kubeconfig or `--namespace`.

</section>
<section data-for="backstage" data-kicker="Backstage" markdown>

## Point Backstage at the file

Commit the file and add a location to `app-config.yaml`:

```yaml
catalog:
  locations:
    - type: url
      target: https://github.com/acme/catalog/blob/main/catalog/pacto-entities.yaml
```

### Annotations

A service becomes a `Component` and each interface an `API`. An inferred
entity carries the tag `pacto-inferred`, so the tag picker filters it out.

| Annotation | Meaning |
|---|---|
| `pacto.trianalab.io/provenance` | `declared`, `observed`, `declared+observed` or `inferred` |
| `pacto.trianalab.io/as-of` | When the snapshot was built |
| `pacto.trianalab.io/completeness` | `complete` or `partial` |
| `pacto.trianalab.io/service-key` | The full service key |
| `pacto.trianalab.io/owner-provenance` | `declared`, `declared-via-target`, `attested` or `inferred` |
| `pacto.trianalab.io/relation-provenance` | Provenance of each `dependsOn` ref |
| `pacto.trianalab.io/dependency-ranges` | JSON: for each `dependsOn` ref, the ranges its contract accepts and whether the provider revisions Pacto reads from the registry satisfy each: `rangeStatus` reads `satisfied`, `unsatisfied` or `unknown`, and `rangeReason` reads `INFERRED_PROVIDER` when the provider is only an inferred contract. A declared dependency that did not resolve has no `dependsOn` ref and no entry here: `unresolved-dependencies` counts it |
| `pacto.trianalab.io/conformance` | `Compliant`, `Warning`, `Unknown`, `NonCompliant`, `Invalid`, `Reference` or `NotEvaluated` |
| `pacto.trianalab.io/contributed-by` | The producer whose contribution alone describes the Component |
| `pacto.trianalab.io/hidden-relations` | How many relations your view hides |
| `pacto.trianalab.io/unresolved-dependencies` | How many declared references did not resolve |
| `pacto.trianalab.io/inferred-owner` | An owner only a catalog reported, while `spec.owner` is `unknown` |

### An exported Component

This Component comes from the [demo](examples/dashboard-demo.md):

```yaml
kind: Component
metadata:
  name: fulfillment-service
  namespace: default
  annotations:
    pacto.trianalab.io/as-of: "2026-11-16T12:00:00Z"
    pacto.trianalab.io/completeness: complete
    pacto.trianalab.io/conformance: NotEvaluated
    pacto.trianalab.io/dependency-ranges: '{"component:default/event-bus":[{"range":"^3.6.0","rangeStatus":"satisfied"}],"component:default/inventory-service":[{"range":"^2.1.0","rangeStatus":"unknown"}],"component:default/shipping-rates":[{"range":"^1.0.0","rangeStatus":"unknown"}]}'
    pacto.trianalab.io/owner-provenance: declared
    pacto.trianalab.io/provenance: declared
    pacto.trianalab.io/relation-provenance: component:default/event-bus=declared,component:default/inventory-service=declared,component:default/shipping-rates=declared
    pacto.trianalab.io/service-key: fulfillment-service
spec:
  type: service
  lifecycle: unknown
  owner: group:default/logistics-team
  system: fulfillment
  dependsOn:
    - component:default/event-bus
    - component:default/inventory-service
    - component:default/shipping-rates
  providesApis:
    - api:default/fulfillment-service-shipment-events
    - api:default/fulfillment-service-shipments
  consumesApis:
    - api:default/inventory-service-stock-events
```

</section>
<section data-for="backstage-to-pacto" data-kicker="Seam" markdown>

## Read owners from your Backstage catalog

When Backstage already records who owns a service, its system and what it
depends on, Pacto reads those values as **inferred**: context for agents and
people that never fills `owner`, routes an approval or clears a gate. Pass
`--backstage-url`; the token comes only from `PACTO_BACKSTAGE_TOKEN`:

```bash
export PACTO_BACKSTAGE_TOKEN=...
pacto fleet get oci://ghcr.io/acme/ledger --backstage-url https://backstage.acme.internal
```

### A detected catalog

The operator detects an in-cluster Backstage with a Service on port 7007, and
the dashboard reads it without a token when no URL is set. A catalog that
needs a token then refuses the read, and the source says to set
`dashboard.backstage.url` and `tokenSecret`.

Every dashboard user sees the owners and systems the reader token can read,
so give the token catalog read on the entities every user may see.

### Software templates

Every Backstage software template shows as an
[inferred golden path](developers.md#find-one), with a link to open it in
Backstage.

### Accept a template as a golden path

Accepting a template turns it into a declared golden path. The plan writes
nothing, and `pacto block publish` with `--intent <digest>` signs it:

```bash
pacto block plan golden-path/springboot-service --start inferred:default/springboot-service \
  --registry ghcr.io/acme/paths --backstage-url https://backstage.acme.internal
```

With `ladder: <name>` in `--values`, services created from the golden path
follow that ladder: the publish first writes the platform map with the origin
rule. Only a person writes the map.

</section>
<section data-for="own" data-kicker="Your catalog" markdown>

## Bring your own catalog

Your offerings, golden paths, XRDs and Compositions stay your own: publish
them as signed bundles in your registry, or let Pacto read the XRDs a cluster
runs, with no change to Pacto. The
[starter catalog](contract-reference/index.md#starter-catalog) is one optional
start: once copied, its entries are ordinary bundles you change like your own,
and you retire any of them on a schedule its consumers see with
[`service.lifecycle`](contract-reference/index.md#service-lifecycle). Platform
mode works with no catalog at all.

- [Offer a building block to teams](offer-to-teams.md)

### Map your XRD to an interface { #map-your-xrd-to-an-interface }

A platform that runs its own Crossplane API keeps it. Pacto drafts an adapter
that maps the XRD to a canonical interface, and the services that use it read
the interface's core. `pacto fleet offerings --inferred` names the interfaces
each XRD may implement and prints the command that drafts the adapter:

```bash
pacto block plan adapter/<name> --start inferred:<ref> --implements <interface>@sha256:<digest>
pacto block test <adapter ref> --live --binding <offering>@<environment> --attach
pacto block plan offering/<name> --set adapters.<env>.ref=<adapter ref>
```

A core field lands on the XRD field of its name, a camelCase suffix of it
(`pgVersion`) or, for a size such as `storageGi`, the string field of its stem
with the format `{}Gi`. A connection key your platform names differently goes
in `outputs.keyMap`, and each other XRD field becomes a platform-owned
extension set in the offering's binding. A class no Composition serves reads
`ADAPTER_PARTIAL_COVERAGE`. A person publishes the adapter with
`pacto block publish`.

The live test provisions each served class with your kube credentials, checks
the connection Secret's keys, the status and the composed kinds and attaches a
signed conformance proof; the dashboard and the shared HTTP `/mcp` answer
`LiveTestNeedsLocalCredentials`. A later change to the XRD or a class
Composition makes the provision gate refuse the binding with
`AdapterNotConformant` until a new live test attaches a fresh proof. See
[interfaces and adapters](contract-reference/index.md#interfaces-and-adapters).

- Under profile platform, only a person in `crossplane.adapter.liveTestGroups`
  (`pacto:live-testers` by default) writes a Pacto catalog composite in the
  live test scope, so the platform team runs the live test without
  break-glass. The provider adapter deletes a composite a run left behind
  within the hour.

</section>
<section data-for="walk" data-kicker="Walkthrough" markdown>

## Walk through a private platform

`acme-portal` is a whole private platform in one script: it contributes a
service, reports a running `checkout` target, reads the served route and
reports a provisioned database. Pacto's tests run this exact script. The
service, versions and database it reports are fixture facts: replace them
with what your portal knows.

```bash
--8<-- "tests/anyidp/acme-portal.sh"
```

[Port Ocean](https://github.com/TrianaLab/pacto-plugins/tree/main/examples/port-ocean)
and [Humanitec and Score](https://github.com/TrianaLab/pacto-plugins/tree/main/examples/humanitec-score)
use the same seams and nothing else.

</section>
</div>

## Try it

Read the served route with a reader token:

```bash
curl -sS -H @"$PACTO_TOKEN_FILE" "$PACTO_URL/api/backstage/entities"
```

## Next

Add your own clusters to the same view: [Several clusters](multi-cluster.md).
