# Environment compositions

An environment offering produces a cluster. A service names it in
`environments[].offering`, Pacto plans the environment with
`pacto block plan environment-offering/<name>`, and once the produced cluster
reports Ready it joins the hub as a member. The starter catalog ships one
environment offering, `vcluster`, which runs on any cluster with no cloud
account. Cloud compositions live on this page only: copy one and adapt it.

## Declare and plan an environment

A service asks for a preview in its contract (`pactoVersion: "2.6"`):

```yaml
environments:
  - name: pr-482
    lifetime: temporary
    expires: "2026-11-30T18:00:00Z"
    offering:
      ref: oci://ghcr.io/acme/environment-vcluster@sha256:<digest>
      compatibility: ^1.0.0
      values: {target: in-cluster}
```

Once the platform accepts that revision, plan and publish the environment as
a block:

```sh
pacto block plan environment-offering/pr-482 --registry ghcr.io/acme
pacto block publish environment-offering/pr-482 --registry ghcr.io/acme
```

The plan is one provision Operation with the offering pinned, its values
checked against the offering's closed parameters and the impact and
destructive gates. A temporary, non-production environment on a target in
`platform.environments.unattendedTargets`, or on one that needs no ProviderConfig,
proceeds with no person; production, a rung, any other target, a contract's
environment that is not temporary and an owner past
`platform.environments.maxUnattendedPerOwner` wait for a person. The cap
counts every environment the service's accepted contract declares, under the
service's own owner. A contract declares at most 32 environments, and Pacto
provisions at most 32 from one accepted revision. An agent drafts the same request with `pacto_edit add_environments`
and `pacto_block_plan`. A rung of the installation ladder comes from the chart
value `delivery.environments.offerings` instead
([Delivery reference: environments](integrations/kubernetes/delivery-environments.md#rungs-built-from-offerings)).
An environment nothing declares is refused with `EnvironmentNotDeclared`.

## What every environment offering exposes

Pacto reads version 1 of the cluster interface and checks it when the
platform accepts the offering:

- The XRD carries the annotation `pacto.trianalab.io/produces: cluster`.
- Its status types `cluster.uid`, `cluster.oidcIssuer` and
  `cluster.memberKeyID` as strings. `uid` and `memberKeyID` are the cluster
  id and installation key the member Pacto inside the produced cluster
  publishes in its `pacto-operator-detected` ConfigMap; the composition
  reads them from there.
- Its status may also carry `cluster.issuerCA`, the PEM certificate authority
  the issuer serves its discovery document with. The operator lists it by cluster uid in
  `pacto-operator-idp-members` (key `issuerCAs`), so a stack's ingest
  verifies collector tokens from that environment. An issuer a public CA
  signs needs none.
- Its Composition composes the Secret `<environment>-kubeconfig` with the
  key `kubeconfig`. A v2 XRD lists no `connectionSecretKeys`, so it names
  the key in the annotation `pacto.trianalab.io/connection-secret-keys`.

An offering that misses a field is refused with `ClusterInterfaceMissing`.
Pacto names the Secret and never reads it.

## What the member baseline carries

Under a hub the operator writes the EnvironmentConfig `pacto-member-baseline`
with names and public values only: the hub URL, its registry, the names of
the hub's CA ConfigMap and the registry pull Secret, the publisher rule, the
signed delivery policy with its signers' public keys and, when the hub
verifies publishers against a private Sigstore root, `trustedRootRef.secret`.
The organization provisions what the baseline names: the CA ConfigMap and the
pull Secret in the produced cluster, and the trusted-root Secret
`member-trusted-root` (key `trusted_root.json`) in `pacto-environments`. It is a Secret of its own because only the promoter or
break-glass writes `pacto-trusted-root` in a namespace Pacto manages. The composition
passes the trusted root and the policy to the member chart
(`delivery.publishers.trustedRoot`, `policy` and `policySigners`), so the
member accepts the same publishers as the hub and the OCIRepositories its
Pacto creates verify against the same root. The vcluster composition
composes nothing while the Secret it names cannot be read
(`TrustedRootUnread`).

## Keys, chart and kubeconfig of a produced cluster

A produced cluster provisions its own offerings, such as an `http-route` or a
`certificate`, only when its recorder and Evidence Server have keys. Set
`hub.memberRecorderKeySecret` and `hub.memberEvidenceTrustSecret` and provision
both Secrets in `pacto-environments`: the recorder's Ed25519 key (key
`key.pem`) and the trusted producer public keys (`*.pub`). The baseline names
them as `recorderKeyRef.secret` and `evidenceTrustRef.secret`. The vcluster
composition copies both into the namespace of the composite and has vcluster
sync the copies into the member by name. It composes nothing while either
cannot be read (`MemberSecretsUnread`). Every produced cluster signs with that
one recorder key.

The member chart is pulled from OCI by digest only: set
`platform.member.chartDigest` on the hub. Without it the vcluster composition
composes nothing (`MemberChartUnpinned`).

### Who writes in an environment's namespace

Each environment's composite lives in a namespace of its own,
`pacto-env-<environment>`, which the promoter creates and deletes only on a
[temporary retire](#what-retires-and-what-orphans). The admin kubeconfig
and its copy `<environment>-kubeconfig` stay there, where Pacto reads no
Secret; the composition composes no RBAC. Its HelmReleases run as
`pacto-composition-installer`, which the promoter binds there to the chart's
`<release>-composition-installer` ClusterRole by a RoleBinding. That account
and the vcluster reach their own environment alone, never another
environment's admin kubeconfig. An admission policy lets only Crossplane
core and Pacto make the account act, and in the environment's namespace only
Crossplane core, Pacto, the installer and the vcluster it installs write Flux
sources, releases, ConfigMaps and Secrets, so nothing a release reads comes
from anyone else (`InstallerAccountRefused`). Members of the
`delivery.identities.breakGlassGroups` groups write there too, as an
audited emergency path. An object another writer
created under a name the composition uses keeps the composite unready until it is removed
([troubleshooting](integrations/kubernetes/troubleshooting.md#a-composition-stays-unready-with-installeraccountrefused)). People and a
PactoInstallation (`cluster.kubeconfigRef`, which Flux reads) reach the
cluster through the copy. For the Cache and PactoInstallation
compositions, list the namespaces their composites are written in under
`platform.compositionInstaller.namespaces`. Teams keep their own Flux
objects there; only those writers write an installer release, a composed
object or a `pacto-installer-*` source, and an installer release reads its
chart from such a source and no `valuesFrom` or `postBuild.substituteFrom`.

## The vcluster reference composition

The [starter catalog](starter-catalog.md) ships `vcluster`: a virtual cluster
inside the hub, so it needs no cloud account and no ProviderConfig. Its one
target, `in-cluster`, maps to none. The composition installs vcluster and the
member baseline inside it through Flux: the Pacto operator as a member, the
gateway and the certificates, so a service previewed there can expose an
`http-route` with a `certificate`. Accept it like any other offering from the
catalog.

## A managed cluster in a cloud account

This sketch provisions a managed Kubernetes cluster through your cloud's
Crossplane provider. The `target` parameter is the closed list of places the
cluster may be created: each value names one ProviderConfig, which the
platform admin creates with federated identity.

```yaml
apiVersion: apiextensions.crossplane.io/v2
kind: CompositeResourceDefinition
metadata:
  name: managedclusters.platform.acme.io
  annotations:
    pacto.trianalab.io/produces: cluster
    pacto.trianalab.io/connection-secret-keys: kubeconfig
spec:
  group: platform.acme.io
  names: {kind: ManagedCluster, plural: managedclusters}
  scope: Namespaced
  versions:
    - name: v1
      served: true
      referenceable: true
      schema:
        openAPIV3Schema:
          type: object
          properties:
            spec:
              type: object
              required: [target]
              properties:
                target: {type: string, enum: [dev-eu, prod-eu]}
            status:
              type: object
              properties:
                cluster:
                  type: object
                  properties:
                    uid: {type: string}
                    oidcIssuer: {type: string}
                    memberKeyID: {type: string}
```

The offering's configuration schema marks `target`, so Pacto checks each
ProviderConfig before a plan uses it:

```json
{
  "target": {
    "type": "string",
    "enum": ["dev-eu", "prod-eu"],
    "x-pacto-tier": "contract",
    "x-pacto-provider-config": {"apiVersion": "aws.upbound.io/v1beta1", "kind": "ProviderConfig"}
  }
}
```

The Composition sets `providerConfigRef.name` of every managed resource to
`spec.target`, composes the kubeconfig Secret from the cluster's connection
details, installs the Pacto operator chart in the new cluster as the
vcluster composition does (a Flux HelmRelease through that kubeconfig, with
the values of the EnvironmentConfig `pacto-member-baseline`) and reads the
member's `pacto-operator-detected` ConfigMap back with an observe-only
object into `status.cluster`.

## Credentials stay with the organization

Pacto never holds a cloud credential. The platform admin creates each
ProviderConfig with a federated credential source, such as `IRSA`,
`WebIdentity`, `PodIdentity` or `InjectedIdentity`, and lists its resource in
the chart value `platform.environments.providerConfigResources` so Pacto may read
its name and `spec.credentials.source`. A ProviderConfig that is missing
makes its target unavailable (`ProviderConfigMissing`). Under profile `idp` a
ProviderConfig with `source: Secret` is refused (`StaticCredentialsRefused`)
unless `platform.environments.allowStaticCredentials` lists it.

The provider's identity needs only the permissions the managed cluster
takes. A minimal AWS policy for the sketch above:

```json
{
  "Version": "2012-10-17",
  "Statement": [{
    "Effect": "Allow",
    "Action": ["eks:CreateCluster", "eks:DescribeCluster", "eks:DeleteCluster", "eks:TagResource",
               "eks:CreateNodegroup", "eks:DescribeNodegroup", "eks:DeleteNodegroup", "iam:PassRole"],
    "Resource": "*"
  }]
}
```

To federate it, trust the hub cluster's OIDC issuer for the provider's
ServiceAccount: create an IAM OIDC identity provider for the issuer URL, a
role with that policy whose trust policy names the provider's ServiceAccount
as `sub`, and a ProviderConfig with `credentials.source: IRSA` that the
provider's DeploymentRuntimeConfig annotates with the role ARN.

Pacto writes only Kubernetes claims, the EnvironmentConfig
`pacto-member-baseline` and join records. It never holds cloud credentials.

## What retires and what orphans

An expiry runs with no person only when every declaration that shares the
environment is temporary and expired, it was created temporary and it is not
production. Every other delete is a retire and waits for a person
(`EnvironmentDeleteNeedsPerson`).

| Delete | What the composition created |
|---|---|
| Expiry | Orphaned (`deletionPolicy: Orphan`): no data is removed |
| Retire, offering declares no state | Deleted (propagation Background) |
| Retire, created `lifetime: temporary` | Deleted with its namespace, stateful offerings included |
| Retire, stateful and `persistent` or no lifetime | Orphaned: its data stays |

The plan of a temporary retire names the data, the namespace and its volume
claims. While the composite deletes, the promoter deletes the namespace,
retained claims included, and admission holds it to namespaces it created.
One still terminating past ten minutes raises `NamespaceNotRetired`. An
expiry keeps it. The produced cluster leaves the hub as a member.

Every code above is in the [refusal reference](refusal-reference.md#provision).
For the provision Operation itself, see
[Provision infrastructure through contracts](provision-infrastructure.md).
