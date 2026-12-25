# Producers

A producer is what makes an offering: a Crossplane provider, function or
configuration package, a chart or a producer Pacto hosts for you. Each one
is a block of the kind `producer`, planned and published like any other
[building block](building-blocks.md). A producer is a signed declaration at
`<registry>/platform/producers/<name>:<version>`, never a contract bundle,
and it never holds a cloud credential.

## The declaration

```yaml
kind: Producer
name: provider-aws
version: 1.14.0
spec:
  type: provider            # provider, function, configuration, chart or hosted
  package: xpkg.upbound.io/upbound/provider-aws@sha256:4b2a...
  dependencies:
    - type: provider
      package: xpkg.upbound.io/upbound/provider-family-aws@sha256:9c1e...
  install:
    - member: hub
    - member: eu-prod
  identity:
    - member: eu-prod
      cloud: aws
      source: IRSA
      principal: arn:aws:iam::210987654321:role/pacto-provider-aws-eu-prod
```

The document is closed at every level. Pacto refuses:

- a package or dependency named by tag alone, with `BlockRefNotPinned`;
- a dependency the package declares and the producer does not list, with
  `BlockRefNotPinned` at that dependency;
- a name another producer already holds, with `NameTaken`.

Dependency resolution is always off: every dependency is installed from the
digest the declaration pins. Each member in `install` resolves to the
member's installation identity when you plan, so a renamed or spoofed member
never matches. An identity names a principal. `source: Secret` reads a static
credential through a `secrets-store` reference and carries a warning.

## What makes an offering

An offering bundle names its producers in the file `producers.yaml`:

```yaml
producers:
  staging: oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:77ab...
  production: oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:77ab...
rendersOn: workload         # or control-plane
creates:
  - {group: rds.aws.upbound.io, kind: Instance}
outputs:
  keys: [host, port, username, password]
  secret: "{name}-conn"
```

- `producers` holds one producer per environment the offering is available
  in. An environment with none is `OfferingWithoutProducer` at
  `producers.<environment>`.
- `creates` lists every object kind a claim may create. Pacto reads the
  producer at every depth: the resources of each Composition step, the
  manifest inside an `Object` of the Kubernetes provider (and an `Object`
  inside it), each `kind:` in the templates of a Helm provider `Release` and
  the extra resources a function asks for. A kind outside `creates`, a kind it cannot read and any
  RBAC, admission, CRD, certificate, `Namespace` or `ServiceAccount` kind is
  `ProducerResourceNotAllowed`.
- `outputs` names what a claim gives the workload: connection keys and the
  Secret they land in, or the claim field the workload's ServiceAccount is
  passed to (`identity`). [Connection Secrets](connection-secrets.md)
  describes how Pacto wires them.

A field that grants access in a producer, such as an AWS role policy, a
service account in an `Object` manifest or a chart's `rbac` values, is
privileged: a parameter that exposes it waits for a person
(`ParameterPrivileged`).

A claim names an offering in `configurations[]` and sets its values in the
file each environment names.

A provision records where each change renders, the Stage's cluster or the
hub for `control-plane`, and waits for that cluster to hold the
environment's producer: `ProducerNotInstalled` when its inventory lacks it,
Unknown while unread. A hosted producer is installed only when the cluster
holds its XRDs and Compositions with the content the offering pins, never by
label alone.

An `identity` output sets the bound claim field to the workload's
ServiceAccount. Once a claim is Ready the adapter compares the kinds it
composed with `creates` and reports each extra kind as
`ProducerResourceNotAllowed`.

### A control-plane offering

A control-plane offering names `outputs.secretStore` or an `identity` output,
since its keys never cross the member link. The hub's adapter stamps each
claim with the intent stream that wrote it. A member's control-plane changes
update or delete only the claims that member created, and create one only in
the namespace a rule of the hub's signed `placement` block places that
service and environment on, none without a placement block
(`HandoffOutOfScope` otherwise). A stream that skips an intent stops until
the missing one is readable. The offering and adapter sit
under the hub's `registry` (`HandoffRepositoryNotAllowed` otherwise).

### An offering that implements an interface

An offering that implements a canonical interface binds adapters instead of
producers. Its `producers.yaml` names no producers, `creates`, `outputs.keys`
or `rendersOn`, since each adapter carries its own:

```yaml
adapter: oci://ghcr.io/acme/catalog/adapters/postgresql/cloudnativepg@sha256:1f0c...
adapters:
  production:
    ref: oci://ghcr.io/acme/catalog/adapters/postgresql/aws-rds@sha256:9b2e...
    values: {region: eu-west-1, subnetGroup: db, securityGroups: [sg-1]}
```

- An environment picks, in order, its class override
  (`adapters.<env>.classes.<class>`), its own `ref`, the class default
  (`adapterByClass.<class>`) and then `adapter`. An interface with no class
  binds the class `default`.
- `adapterValues` and `adapters.<env>.values` set the adapter's
  platform-owned extension fields. A field with no default left out is
  `ParameterRequired`, and a consumer-owned field set here is
  `ExtensionOwnerMismatch`.
- Switching an adapter removes the values that no adapter bound there
  declares. The plan lists each one, such as "region will be removed".
- `allowedAccounts` lists the cloud accounts the offering's claims can
  reach: AWS account IDs, GCP project IDs or Azure subscription IDs. A
  producer's generated cloud policy leaves the offering out on a member
  whose identity is in another account. An empty list allows every
  account.
- Every ref is pinned (`OfferingRefNotPinned`), and one adapter key names
  one adapter repository in every environment (`AdapterKeyConflict`).

The adapter's own `producers.yaml` names its Crossplane package
(`producer`), the composite kind it writes (`target`), the Composition each
class picks (`classes`), where each field lands (`fields`) and its outputs.
[Interfaces and adapters](interfaces-and-adapters.md) says how a provision
picks the adapter.

## Plan and publish a producer

```bash
pacto block plan producer/provider-aws --registry ghcr.io/acme \
  --values-json '{"package":"xpkg.upbound.io/upbound/provider-aws:v1.14.0@sha256:4b2a...","install":[{"member":"hub"},{"member":"eu-prod"}]}'
pacto block publish producer/provider-aws --intent sha256:77ab...
```

The plan shows the declaration it would publish, with each member resolved to
its installation identity, and the gates it hits. A person publishes when:

- the producer installs on, upgrades on or leaves a member that hosts
  production, or a member whose environments Pacto cannot tell
  (`ProducerNeedsPerson`);
- the plan deletes or retires the producer (`DestructiveNeedsPerson`).

Deleting a producer an offering names is `BlockInUse`; `pacto block publish`
checks the uses again. A published delete or retire is the next version,
carrying a signed removal file.

For a producer that does not exist yet, plan a `hosted` producer:
`--start scratch:<folder>` reads your Composition and its definition or your
chart, and a starter drafts them from a provider package. Pacto checks every
file line by line and publishes them in the same signed artifact. A hosted
producer composes no Secret except its offering's connection Secret: pass the
offering's outputs in the values
(`offeringOutputs: {keys: [endpoint], secret: "{name}"}`), and the Secret must
be named from the composite's `metadata.name` and hold exactly those keys.
Planning and publishing the offering checks it again against its signed
outputs: a producer composing any other Secret is
`ProducerResourceNotAllowed` on the CLI, over MCP and in the dashboard.

### Import a Helm chart

A chart from a Helm https repository is an import:
`--start import:https://charts.example.com/<chart>@<version>`. Pacto reads the
chart and its `.prov`, checks the signature against a publisher trusted for
the kind `producer` and the chart's sha256, and the published declaration
names the chart in your registry by digest. A chart with no `.prov` waits
until a person accepts its digest (`BlockSignatureUnverified`); one signed by
a publisher not trusted for producers is `BlockPublisherNotTrusted`.
Pacto reads a repository on public addresses only. List an internal
repository in the chart value `blocks.helmRepositories` as
`{url: https://charts.internal.example, allowPrivate: true}`; only a person
changes that list.

## Schema and upgrades

Pacto reads the schema of the exact version in use: the CRDs installed in the
target cluster first, else the CRDs in the package or the chart's
`values.schema.json`, pulled by digest and cached by digest. When none can be
read, the schema is unknown and publish is refused. `pacto block get <ref>
--detail schema` explains each field.

An upgrade that drops a field an offering binds is `BlockInUse`, naming each
offering and field. A downgrade that no longer serves a CRD version a cluster
stores is `VersionConflict`.

## Least-privilege cloud policy

Pacto generates each provider's cloud policy from the `creates` lists of the
offerings that use it: an AWS IAM policy limited to the member's account and
to objects tagged `managed-by: pacto`, a GCP custom role or an Azure role
definition. A kind with no known actions leaves the policy unknown, and the
check fails.

Pacto never calls a cloud API. Export the policy the identity holds with your
own tools and check it:

```bash
pacto block test producer/provider-aws --registry ghcr.io/acme \
  --cluster eu-prod --attached-policy attached.json
```

Any action beyond the generated policy fails the check; a missing one is a
warning.

## Install a producer

Under profile `idp`, with `registry` set, the chart runs the producer
installer: a Deployment of its own under the ServiceAccount
`<release>-producer-installer`. Publishing a producer is what installs it.
On each cluster the installer reads the newest version of every producer,
keeps the ones signed by a publisher in `producers.installer.publishers`
whose `install` list names that cluster's installation identity, and applies
the package and each dependency pinned by digest, with dependency resolution
off. Each provider runs under a `DeploymentRuntimeConfig` named
`pacto-<provider>`. A published delete removes only what the installer
wrote. Turning the installer off removes its Deployment and keeps every
package.

```yaml
producers:
  installer:
    enabled: true
    publishers:
      - {name: platform, issuer: https://accounts.google.com, subject: '^ana@acme\.io$'}
```

The installer's ClusterRole holds six resources: the Crossplane providers,
functions, configurations, runtime configs, XRDs and Compositions. No other
Pacto identity writes them. Two admission policies bound it: the installer
writes only labelled objects and only the packages the operator saw
verified for that cluster, and no object Crossplane composes, or that a
provider Pacto installed writes, may be an RBAC, admission, CRD, Namespace
or ServiceAccount object.

A single-cluster installation can name the hub itself in `install`. The hub
advertises no environments, so that install waits for a person. The
installer and the operator verify every producer against the chart's trusted
root: `declare.trustedRoot`, else `delivery.publishers.trustedRoot`, else
public-good Sigstore.

## Read the install detail

Read what installing a producer takes on each member, without a cluster
credential:

```bash
pacto block get oci://ghcr.io/acme/platform/producers/provider-aws:1.14.0@sha256:... \
  --detail install --cluster eu-prod -o yaml
```

The answer names the producer's signer, the offerings that use it and the
level: `platform` (publishing installs), `govern` (manifests a person
applies) or `observe` (an agent prompt only). Per member it says whether it
holds the producer (`ProducerNotInstalled`, or `unread`), the cloud identity
with its generated policy and the prompt. `suggestions` names members that
host an environment it serves and lack it; `claims` names where each claim
renders. It carries `asOf` and `completeness`, never a credential.
`pacto_block_get` (`detail: install`) and `GET /api/block/get?detail=install`
answer the same; `detail: schema` answers the version's field details.
