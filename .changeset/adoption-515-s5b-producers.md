---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A new building block kind, `producer`, describes what makes an offering: a Crossplane provider, function or configuration package, a chart or a producer Pacto hosts. The new [Producers](https://pacto.run/latest/producers/) page describes it.

- `pacto block plan|publish producer/<name>` plans and publishes a signed declaration at `<registry>/platform/producers/<name>`, with the package and every dependency pinned by digest, the members it installs on resolved to their installation identity and a cloud principal per member, never a credential. Deleting a producer an offering names is `BlockInUse`.
- A hosted producer starts from a scratch folder or a starter and publishes its Composition or chart in the same signed artifact. A chart from a Helm https repository is an import: its `.prov` is verified against a publisher trusted for producers and the declaration names the chart by digest in your registry.
- An offering's `producers.yaml` names one producer per environment, where it renders, the object kinds a claim may create and its outputs. Pacto checks those kinds at every depth of the producer.
- Pacto reads the schema of the exact producer version; an upgrade that drops a field an offering binds is `BlockInUse` and a downgrade that strands a stored CRD version is `VersionConflict`.
- Pacto generates each provider's least-privilege cloud policy, and `pacto block test producer/<name> --cluster <member> --attached-policy <file>` refuses an attached policy with one extra action.
- Under profile `idp` the chart runs the producer installer, the one identity that may write Crossplane packages and compositions: it installs the verified producers naming its cluster, pinned and with dependency resolution off. Its ClusterRole holds six resources, and two admission policies keep it to the packages the operator saw verified and refuse any access object a composition or a Pacto-installed provider writes. Set `producers.installer.publishers` to the signers you trust for producers; `producers.installer.enabled=false` removes it and keeps every package.
- `pacto block get <producer> --detail install [--cluster <member>]` answers per member whether it holds the producer, the manifests to apply and its cloud identity, never a credential.
- A provision of an offering that names its producers records where each change renders (`rendersOn` and the cluster uid on the Operation's plan) and waits until that cluster holds the environment's producer: `pacto.offering` fails with `ProducerNotInstalled` when the cluster's inventory lacks it and is Unknown while the inventory is unread. A control-plane offering whose connection keys name no `outputs.secretStore` is refused with `ParameterRequired`. A member hands a control-plane change to the hub on its own stream, `provisions/<hub uid>/<member uid>`; the hub verifies it only with that member's recorder key, which the hub's promoter publishes for its provider adapter from the members it approved. The promoter reads the producer packages its own cluster holds.
- New refusal codes: `ProducerResourceNotAllowed`, `ProducerNeedsPerson` and `ProducerNotInstalled`.
