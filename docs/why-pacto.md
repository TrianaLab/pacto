# Why Pacto

Pacto lets agents and people change your platform safely: every change goes
through a contract and is checked against who it affects before it applies.

The checks work because Pacto knows who owns each service, what it calls,
which versions it accepts and what actually runs. This page follows one
harmless-looking change through review with and without Pacto, then shows where
Pacto fits next to the tools you already run.

`orders` 2.4.0 adds one enum value and moves a deprecation date:

```mermaid
flowchart LR
    %% caption: The same change reviewed twice: without Pacto it breaks billing, with Pacto billing's team knows first.
    accTitle: One change, two ways
    accDescr: orders 2.4.0 adds an enum value and moves a deprecation date. Without Pacto it breaks billing in production. With Pacto it is validated, diffed, its consumers are listed and billing's next build sees the change.
    change("orders 2.4.0"):::service --> without("Without Pacto"):::bad
    change --> validate("pacto validate"):::core
    validate --> diff("pacto diff"):::core
    diff --> consumers{{"Who breaks"}}:::gate
    consumers --> build("billing's next build"):::service
```

- Without Pacto, the reviewer approves and `billing` breaks in production.
- `pacto diff` classifies the added enum value as breaking.
- `pacto impact` names `billing` and its owner, `finance`, before the merge.
- `billing`'s next build warns `finance` about the earlier sunset date.

<div class="pd-details" markdown>
<section data-for="change" data-kicker="The change" markdown>

## One change, two ways

The `commerce` team owns `orders`. Version 2.4.0 adds the value `refunded` to
the order `status` in the `orders-api` response, and moves the sunset of the
deprecated `orders-v1` interface from 2027-06-01 to 2026-12-01.

```yaml title="orders-2.4.0/interfaces/orders-api.yaml (excerpt)"
components:
  schemas:
    OrderStatus:
      type: string
      enum: [pending, paid, shipped, refunded]   # 2.3.0 had pending, paid, shipped
```

The `finance` team owns `billing`. Its contract accepts any 2.x version of
`orders` and relies on per-key ordering of the `order-events` stream:

```yaml title="billing/pacto.yaml (excerpt)"
dependencies:
  - name: orders
    ref: ../orders
    required: true
    compatibility: "^2.0.0"
    requires:
      - interface: order-events
        ordering: per-key
```

</section>
<section data-for="without" data-kicker="Without Pacto" markdown>

## Without Pacto

The reviewer sees one added enum value and a minor version bump. Adding a
value looks additive, so the reviewer approves. Nothing in the diff names
`billing`. The first refunded order reaches `billing`, which rejects the
response, and invoices stop. On 2026-12-01 `orders-v1` disappears and
`billing` learns the new date from its error rate.

</section>
<section data-for="validate" data-kicker="With Pacto" markdown>

## With Pacto: validate the new revision

`pacto validate` checks the contract in stages and names the next command to
run:

```console
$ pacto validate orders-2.4.0
orders-2.4.0 is valid
PASS load
SKIP lock               no pacto.lock
PASS structural
PASS cross-field
PASS policy
SKIP configuration-refs no configuration references
SKIP environments       no environments declared
SKIP guarantees         no dependency declares requires
SKIP readiness          not requested (--readiness)
SKIP closure            not requested (--closure)
Next: pacto impact PUBLISHED_REF orders-2.4.0
```

</section>
<section data-for="diff" data-kicker="With Pacto" markdown>

## With Pacto: diff the two revisions

`pacto diff` compares 2.3.0 with 2.4.0. It resolves the `$ref` and judges the
enum where the response uses it. A new value in a response is `BREAKING`,
because a consumer that reads the old set of values cannot read the new one:

```console
$ pacto diff fleet/orders orders-2.4.0
Classification: BREAKING
Required bump: major
Changes (3):
  [NON_BREAKING] service.version (modified): service.version modified [2.3.0 -> 2.4.0]
  [BREAKING] openapi.paths[/orders/{id}].methods[GET].responses[200].content.application/json.schema.properties.status.enum[refunded] (added): openapi.paths[/orders/{id}].methods[GET].responses[200].content.application/json.schema.properties.status.enum refunded added (in #/components/schemas/OrderStatus) [+ refunded]
  [POTENTIAL_BREAKING] interfaces.lifecycle.sunset (modified): interfaces.lifecycle.sunset modified: orders-v1 sunset moved earlier, from 2027-06-01 to 2026-12-01 [orders-v1: 2027-06-01 -> orders-v1: 2026-12-01]
breaking changes detected
```

The command exits 1. The `Required bump` line says the change needs a major
version, so 2.4.0 claims less than the change does. The reason names the
component, `#/components/schemas/OrderStatus`, so the reviewer knows which file
to read.

</section>
<section data-for="consumers" data-kicker="With Pacto" markdown>

## With Pacto: list the consumers

`pacto impact` joins the diff with the contracts in the `fleet` folder and
names the services that depend on `orders`:

```console
$ pacto impact fleet/orders orders-2.4.0 --local fleet
Impact: orders 2.3.0 -> 2.4.0
Classification: BREAKING
Breaking changes: 1
Potentially breaking changes: 1
Ranges: 1 declared and 0 accepted of 1 dependency edges (100%)
Affected consumers (1):
  billing                      direct     confidence=contractual  compat=compatible   owner=finance
    path: billing > orders  provenance: declared  via: dependency
    note: compatible only means the range ^2.0.0 accepts 2.4.0; this change is BREAKING, so check that billing does not use what it removes or changes
By outcome: 0 incompatible, 0 unknown, 1 compatible
Most affected owners: finance 1
Release gate: unverified
unverified: the change is BREAKING and 1 consumer depends on orders, but none is shown to be both incompatible and running. Review each consumer, and add a source that knows where services run (for example --target-state) to tell deployed impact apart
```

The command exits 2. The reviewer now has a name and an owner: ask `finance`
whether `billing` handles `refunded`. The range `^2.0.0` accepts 2.4.0, and
the note says that a range match leaves the breaking change to check. A local
folder knows no deployments, so the gate is `unverified`. With a source that
knows where services run, such as `--target-state` or `--k8s`, the gate can
tell deployed consumers apart. See [impact analysis](how-pacto-works.md#check-a-change-before-it-ships).

</section>
<section data-for="build" data-kicker="With Pacto" markdown>

## With Pacto: the consumer's next build

Once 2.4.0 is published, the `billing` pipeline checks the contracts it
depends on. The new sunset reaches `finance` as a warning with the date and
the successor:

```console
$ pacto validate --closure billing
billing is valid
…
PASS guarantees
SKIP readiness          not requested (--readiness)
PASS closure
  WARN  [DEPENDENCY_INTERFACE_DEPRECATED] dependencies[0]: orders@2.4.0 interface orders-v1 is deprecated since 2026-09-01, sunset 2026-12-01; successor orders-api
Next: pacto impact PUBLISHED_REF billing
```

The `guarantees` stage passes because `orders` still offers per-key ordering.
When a provider stops meeting a requirement, the stage fails. Here `billing`
asks for global ordering instead:

```console
$ pacto validate billing
billing is invalid
…
FAIL guarantees
  billing/pacto.yaml:16:5: ERROR [GUARANTEE_UNMET] dependencies[0].requires: billing requires order-events ordering global from orders, which offers per-key
…
Next: fix dependencies[0].requires at billing/pacto.yaml:16:5 [GUARANTEE_UNMET], then run pacto validate billing
validation failed with 1 error(s)
```

</section>
</div>

The same contracts that caught this change connect Pacto to the tools around it:

```mermaid
flowchart LR
    %% caption: Pacto sits between the tools that describe a service and the tools that run it, with the registry as its source of truth.
    accTitle: Where Pacto fits
    accDescr: Interface tools feed Pacto. People and agents take the same path through it. Pacto keeps signed versions in an OCI registry, leaves deploying to tools such as Flux and Argo CD and sits on top of your platform.
    iface("Interface tools"):::service --> pacto("Pacto"):::core
    agent(["People and agents"]):::agent --> pacto
    pacto -- "signed versions" --> registry[("OCI registry")]:::registry
    pacto --> deploy("Deploy tools"):::external
    pacto --> platform("Your platform"):::external
```

- Pacto reads the OpenAPI and schemas you already have inside the contract.
- People, CI and agents get the same checks, the same answer and the same next step.
- With OCIOps your registry decides what runs where, and Git stays optional.
- Flux, Argo CD, Helm and Terraform keep deploying, and your platform keeps its catalog.

<div class="pd-details" markdown>
<section data-for="iface" data-kicker="Composes" markdown>

## Interface tools

Pacto composes the interface tools it sits between. A contract references the
OpenAPI, AsyncAPI and configuration schemas a service already has, so it stays
correct when they change.

</section>
<section data-for="agent" data-kicker="Same path" markdown>

## Agents take the same path {#agents-take-the-same-path}

A person, a CI job and an agent over MCP get the same checks for each kind of
change. An agent creates a service through the same checked building blocks as
a person, and those blocks are the only way Pacto makes a change. Agents get no
approve tool, and the admission policies refuse an approval from an agent.

- [Connect an agent](mcp-integration.md)

</section>
<section data-for="pacto" data-kicker="Pacto" markdown>

## Tenets {#tenets}

These tenets decide Pacto's design, in priority order:

1. Every feature answers who a change breaks.
2. A confirmed contradiction is an error. A missing observation is Unknown.
3. The contract describes the service you already run, with no change to service code.
4. Declaration stays separate from observation.
5. Every dependency states what it relies on.
6. Compatibility is computed from the contract.
7. Contracts travel through existing infrastructure.
8. The core observes. When acting is opted in, Pacto acts only through declared, planned, gated and refusable operations.
9. People, CI and agents take the same path.

The [manifesto](https://github.com/TrianaLab/pacto/blob/main/MANIFEST.md)
explains each one.

### How Pacto compares {#how-pacto-compares}

Reviewed on 2026-11-16. Maintainers review this table at every minor release;
check the source page before you rely on a cell. ✅ is first-class, Partial is
adjacent or limited and "not verified" means the source page alone does not
settle it.

| Tool | Versioned artifact | Semantic diff | Dependency graph | Transitive policy | Runtime verify | Deploys? | Source |
|---|---|---|---|---|---|---|---|
| **Score** | not verified | not verified | Partial | not verified | not verified | No | [Score specification](https://docs.score.dev/docs/score-specification/score-spec-reference/) |
| **Crossplane Configuration** | ✅ | not verified | Partial | not verified | Partial | Yes | [Configurations](https://docs.crossplane.io/latest/packages/configurations/) |
| **KubeVela** | Partial | Partial | not verified | not verified | not verified | Yes | [Version control](https://kubevela.io/docs/end-user/version-control/) |
| **Kratix** | Partial | not verified | Partial | not verified | not verified | Yes | [Promise reference](https://docs.kratix.io/main/reference/promises/intro) |
| **Kargo** | Partial | not verified | not verified | not verified | not verified | No | [Core concepts](https://docs.kargo.io/user-guide/core-concepts/) |
| **Argo CD** | not verified | Partial | not verified | not verified | Partial | Yes | [Argo CD overview](https://argo-cd.readthedocs.io/en/stable/) |
| **Flux** | not verified | not verified | Partial | not verified | Partial | Yes | [Kustomization](https://fluxcd.io/flux/components/kustomize/kustomizations/) |
| **Backstage** | not verified | not verified | ✅ | not verified | not verified | not verified | [Descriptor format](https://backstage.io/docs/features/software-catalog/descriptor-format) |
| **Port** | not verified | not verified | not verified | not verified | not verified | not verified | [Relate blueprints](https://docs.port.io/context-lake/data-model/setup-blueprint/relate-blueprints/) |
| **Pact** | not verified | Partial | ✅ | not verified | Partial | No | [Pact Broker introduction](https://docs.pact.io/pact_broker) |
| **oasdiff** | not verified | ✅ | not verified | not verified | not verified | No | [oasdiff README](https://github.com/oasdiff/oasdiff) |
| **buf** | not verified | ✅ | Partial | not verified | not verified | No | [buf README](https://github.com/bufbuild/buf) |
| **Pacto** | ✅ | ✅ | ✅ | ✅ (opt-in) | ✅ | No (delivery promotes, opt-in) | This site |

Transitive policy is opt-in: `pacto validate --closure` checks every contract
in the dependency closure against the policies and fails closed when one
cannot be resolved ([dependency closure](contract-reference/index.md#dependency-closure)).

Pacto runs in two modes. On top of a platform you already run, public or
private, it connects through the same [seams](any-platform.md#extend-pacto)
for both. With no platform, [platform mode](glossary.md#platform-mode) makes
Pacto your platform, with Crossplane provisioning and Flux applying every
version.

</section>
<section data-for="registry" data-kicker="OCIOps" markdown>

## OCIOps: the registry is the source of truth

Signed artifacts and evidence decide which version runs where. CI publishes
each version with `pacto publish`, signed as an OCI [digest](glossary.md#digest).
The hub operator reads it by digest, never by a tag that can move, and with the
[recorder](glossary.md#recorder) on records every decision back as a signed
[referrer](glossary.md#referrer) you check with `oras` and `cosign`. A member
cluster joins through the registry alone. Teams that keep manifests in Git
still can, and move one application at a time:
[From GitOps to OCIOps](integrations/kubernetes/delivery-setup.md#from-gitops-to-ociops),
[Pacto with Argo CD](integrations/kubernetes/delivery-setup.md#pacto-with-argo-cd)
and [Pacto with Flux](integrations/kubernetes/delivery-setup.md#pacto-with-flux).

Every published object reads back as code:
`pacto block get oci://<repo>:<version>@<digest> -o json` prints a block and
`pacto pull <ref>` writes a bundle's files to disk. `pacto export helm`
writes what Pacto installed and governs on the hub and its members as one Helm
chart with no Secret values, and `--push` pushes it to OCI signed, so nothing
is locked in. Agents call `pacto_export`.

<!-- TODO(494-rebase): once #600 ships the Code button, add: the Code button shows each object's code in the dashboard. -->

In the CLI
:   `pacto publish --plan` shows what a signed publish would push, and writes nothing

</section>
<section data-for="pacto-to-registry" data-kicker="Arrow" markdown>

## Signed versions

Each version arrives in the registry signed, so a Stage can check who
published it. The hub reads it by digest and writes it onto a Flux
[OCIRepository](glossary.md#ocirepository) or an OCI-sourced Argo CD
Application, which applies it.

</section>
<section data-for="deploy" data-kicker="Complements" markdown>

## Deploy tools

Pacto's core deploys nothing. Opt-in delivery moves the version digest on a
Flux or Argo CD source, and Flux or Argo CD applies it. With the
[GitOps promotion gates](integrations/kubernetes/delivery-operations.md#gate-every-argo-cd-sync),
an Argo CD Application goes Degraded and a Flux Kustomization turns unready
while its Pacto is `NonCompliant` or `Invalid`. Kargo keeps promoting Freight;
Pacto adds which consumers would reject the new version.

</section>
<section data-for="platform" data-kicker="On top" markdown>

## Your platform

Pacto sits on top of the platform you run, public such as Backstage or Port or
your own private portal. Your catalog keeps what each service depends on;
Pacto adds the versions each dependency accepts, so `pacto impact` names the
consumers a new version breaks, and keeps declared relationships apart from
observed ones.

- [Connect your tools](any-platform.md)

</section>
</div>

## Try it

See the same review on your machine in five short steps: the [Quickstart](quickstart.md) breaks a consumer and lets Pacto name it.

## Next

Describe a service you own: [Describe a service](developers.md).
