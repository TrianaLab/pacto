# Environment compositions

An environment offering produces a cluster. A service names it in
`environments[].offering`, Pacto plans the environment with
`pacto block plan environment-offering/<name>`, and once the produced cluster
reports Ready it joins the hub as a member. The starter catalog ships one
environment offering, `vcluster`, which runs on any cluster with no cloud
account. Cloud compositions live on this page only: copy one and adapt it.

## What every environment offering exposes

Pacto reads version 1 of the cluster interface and checks it when the
platform accepts the offering:

- The XRD carries the annotation `pacto.trianalab.io/produces: cluster`.
- Its status types `cluster.uid`, `cluster.oidcIssuer` and
  `cluster.memberKeyID` as strings. `uid` and `memberKeyID` are the cluster
  id and installation key the member Pacto inside the produced cluster
  publishes in its `pacto-operator-detected` ConfigMap; the composition
  reads them from there.
- Its Composition composes the Secret `<environment>-kubeconfig` with the
  key `kubeconfig`. A v2 XRD lists no `connectionSecretKeys`, so it names
  the key in the annotation `pacto.trianalab.io/connection-secret-keys`.

An offering that misses a field is refused with `ClusterInterfaceMissing`.
Pacto names the Secret and never reads it.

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
the chart value `idp.environments.providerConfigResources` so Pacto may read
its name and `spec.credentials.source`. A ProviderConfig that is missing
makes its target unavailable (`ProviderConfigMissing`). Under profile `idp` a
ProviderConfig with `source: Secret` is refused (`StaticCredentialsRefused`)
unless `idp.environments.allowStaticCredentials` lists it.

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
