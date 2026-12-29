# Compose blocks

A building block can be made of other building blocks. A Grafana LGTM stack
is one configuration that names a database, a bucket, two routes, two
certificates, two DNS records and a login, each a configuration of the same
service. Other services send to the stack once its owner admits them. This
page describes the words Pacto uses for that, then runs the starter
`observability-stack` golden path as the worked example.

## The words { #words }

| Word | Meaning | Written as |
|---|---|---|
| need | A core field that names another configuration of the same service | `x-pacto-dependency: <offering>` on the property |
| use | A core field that names another service by a name that service serves | `x-pacto-service: <served name>` on the property |
| serves | What an interface offers to uses: its protocol, port, route and who may use it | `interface.serves[]` |
| fills | The sibling fields a use writes from the used configuration's signed report | `x-pacto-fills` beside `x-pacto-service` |
| part | A configuration a need of another configuration names | derived, never written |
| head | A configuration no need of another configuration names | derived, never written |
| allow | The list of services that may use what a head serves | the core field `serves[].allow` names |

## What an interface serves { #serves }

The starter `lgtm` interface serves `otlp` to the services its allow list
admits and `ui` to its own service:

```yaml
interface:
  kind: LGTM
  serves:
    - {name: otlp, protocol: grpc, port: 4317, route: ingest.route, allow: ingest.allow}
    - {name: ui, protocol: http, port: 3000, route: ui.route}
  outputs:
    status:
      - {path: endpoints.otlp, required: true}
      - {path: endpoints.ui, required: true}
```

An entry with no `allow` serves only its own service, and `allow: any`
serves every service, as the `gateway` interface does. The adapter labels
the Kubernetes Service it composes for each entry with
`pacto.trianalab.io/claim` and `pacto.trianalab.io/serves`. A route that
`serves[].route` names is a part of the head and selects that Service by
those labels, so it sends to what the head serves and never to the
workload of its service.

## Uses and fills { #uses-and-fills }

A use may sit on any property of a core. Its value is `<service>` for the
same environment or `<service>@<environment>` for another one. The plan
reads the named service at the head of its repository and pins it by
digest. The starter `observability` interface 1.1.0 has one:

```yaml
backend:
  type: string
  x-pacto-service: otlp
  x-pacto-fills: {endpoint: endpoints.otlp}
```

A collector that sets `backend` gets its `endpoint` from the stack's signed
provisioning report. A report carries status values only at the paths its
interface declares in `outputs.status`: at most 16 values of at most 512
bytes each, and never a path the schema marks secret. With no signed report,
or one Pacto cannot read or verify, the value is Unknown and the plan waits
for a person. Pacto never guesses an address.

## An offering names what it needs { #offering-needs }

An offering names the configurations it needs in its core, with
`x-pacto-dependency`, and the service that uses it makes the claims. An
offering that declares `configurations[]` with a `ref` is refused with
`OfferingClaimsDirectly`: move each ref into a core field marked
`x-pacto-dependency` and remove the `configurations[].ref` entries.

## Parts never reach the workload { #parts }

A part's connection keys reach only its head's adapter, which reads the
part's Secret in its own namespace. The workload of the service receives no
key of a part, and no key crosses a cluster. A workload that also needs
those keys declares a claim of its own that no need names.

When a new revision makes a configuration a part, the plan adds the note
`ConnectionNowPart`. It names the variables the workload stops receiving and
the head that now receives them. A route, the certificate it names and the
DNS record beside it keep one host, or `pacto check` refuses them with
`HostsDisagree`.

## Run an LGTM stack { #lgtm-stack }

The `observability-stack` golden path creates a service with no workload
that owns one stack. Create one named `obs-platform` from the starter
catalog's copy in your registry:

```bash
pacto block plan golden-path/obs-platform \
  --start golden-path:<registry>/observability-stack:1.0.0@sha256:<digest> \
  --registry <registry>
```

The stack holds 11 configurations. `lgtm` is the head and the other 10 are
its parts:

- `grafana-db`, the PostgreSQL database Grafana keeps its users and
  dashboards in, with its backups in the `backups` bucket.
- `telemetry`, the bucket Loki, Tempo and Mimir keep their data in.
- `ui-route`, `ui-cert`, `ui-dns` and `ui-login`: Grafana on its own host,
  behind a sign-in through your identity provider.
- `ingest-route`, `ingest-cert` and `ingest-dns`: the gRPC host collectors
  send to.

Both routes and both DNS records name the `shared-gateway` service, so
create that service from the `shared-gateway` golden path first. The files
`environments/staging.yaml` and `environments/production.yaml` set the hosts
of each environment. The provision plans 11 changes, grouped under the
stack, and completes once all 11 read Ready in signed reports.

## Send telemetry to the stack { #send-telemetry }

A service sends to the stack with an `observability` configuration whose
`backend` names the stack's service:

```yaml
configurations:
  - name: telemetry
    ref: oci://<registry>/observability:1.1.0@sha256:<digest>
    configuration: provisioning
    values:
      backend: obs-platform
      auth: {mode: workloadIdentity}
```

Consent takes both owners. The collector's owner writes `backend`, and the
stack's owner adds the service to `ingest.allow` as `<domain>/<service>`
for the stack's own environment or `<domain>/<service>@<environment>` for
another one. An entry holds no `*`. Until both are published, the
collector's plan is refused with `UseNotAllowed`.

The collector's owner can then choose **Ask for access**. It stores a block
draft on the stack that adds the allow entry, and the stack's owner reviews
it and publishes it with a fresh sign-in. Agents plan the same draft with
`pacto_block_plan`; a person publishes it.

Each entry is a tenant of its own: `<domain>.<service>` or
`<domain>.<service>.<environment>`. Grafana gets one organisation per
tenant, with data sources pinned to that tenant, and maps a person to it by
the group `pacto:<tenant>` in the sign-in token.

## Workload identity { #workload-identity }

A collector identifies itself with a projected ServiceAccount token whose
audience is the ingest host, sent on every export. No secret is copied and
none crosses a cluster.

The stack trusts (issuer, subject) pairs and nothing else. For each
`ingest.allow` entry, Pacto writes the subject of the admitted service on
each cluster placement names for it in that environment. Trust is pinned to
those placed clusters. The ingest maps each pair to its tenant, sets the
tenant on everything it stores and ignores a tenant a client sends.
Removing an entry removes its pairs on the next provision.

The operator writes the issuers into the ConfigMap
`pacto-operator-idp-members` (named after the release), which the ingest
reads, so a new member cluster changes no stack revision. The issuer comes
from the environment: the host cluster for a namespace environment, the
vcluster's own API server for a vcluster, and `status.cluster.oidcIssuer`
for a member cluster. Collectors on the stack's own cluster send through
the ingest route too.

## One stack per service { #one-stack-per-service }

A stack is 11 changes, and a plan provisions at most 20. A second stack in
the same service plans 22 changes and is refused with `ProvisionTooLarge`,
whose hint says to create another service from the `observability-stack`
golden path.

Removing `lgtm` while a collector names the service is refused with
`BlockInUse`, naming each user with its environment and cluster. With no
users, the plan proposes removing the parts only the stack uses. The
database and both buckets are kept with `DeletionPolicy: Orphan`, and
deleting their data always needs a person.

## Behind its golden path { #behind }

When the platform team publishes a newer revision of `observability-stack`,
each stack created from an older one reads **Behind** in the dashboard and
the fleet. Nothing fails while it waits. The stack's owner plans the
upgrade in the service's working tree, reviews it and publishes it with
their own sign-in:

```bash
pacto block plan golden-path --upgrade-origin --dir .
```

## Fill from another cluster { #fill-from-another-cluster }

A collector in a member cluster or a vcluster fills its `endpoint` from the
stack's signed report on the hub. The cluster downloads the hub's reports
and verifies each signature itself; see
[Fill parts from the hub's evidence](integrations/kubernetes/delivery-setup.md#hub-evidence-for-fills).

## Combine blocks in the dashboard { #combine-blocks }

**Build** > **The catalog** > **Combine blocks into one offering** makes one
block teams request from blocks a service already uses:

1. Open the service in the builder.
2. Shift-click two or more of the blocks it uses.
3. Choose **Combine into one offering**. **Offer to teams** opens at **From
   blocks you combined**.

What one block uses of another stays as you drew it. The values you set
become the defaults teams start from, and the fields you left open are what
teams fill when they request it. **Review and publish** plans it like any
other block.

## Next

Offer the stack, or a block you compose yourself, to every team:
[Offer a building block to teams](offer-to-teams.md).
