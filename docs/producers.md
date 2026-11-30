# Producers

A producer is what makes an offering: a Crossplane provider, function or
configuration package, a chart, or a producer Pacto hosts for you. Each one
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
- `outputs` names the connection keys a claim's Secret holds, or the claim
  field the workload's ServiceAccount is passed to (`identity`).

A field that grants access in a producer, such as an AWS role policy, a
service account in an `Object` manifest or a chart's `rbac` values, is
privileged: a parameter that exposes it waits for a person
(`ParameterPrivileged`).

A claim names an offering in `configurations[]` and sets its values in the
file each environment names, the same shape on every path that reads one.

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
file line by line and publishes them in the same signed artifact.

A chart from a Helm https repository is an import:
`--start import:https://charts.example.com/<chart>@<version>`. Pacto reads the
chart and its `.prov`, checks the signature against a publisher trusted for
the kind `producer` and the chart's sha256, and the published declaration
names the chart in your registry by digest. A chart with no `.prov` waits
until a person accepts its digest (`BlockSignatureUnverified`); one signed by
a publisher not trusted for producers is `BlockPublisherNotTrusted`.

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
