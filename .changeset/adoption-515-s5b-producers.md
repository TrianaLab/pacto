---
"@pacto/core": minor
---

A new building block kind, `producer`, describes what makes an offering: a Crossplane provider, function or configuration package, a chart, or a producer Pacto hosts. The new [Producers](https://pacto.run/latest/producers/) page describes it.

- `pacto block plan|publish producer/<name>` plans and publishes a signed declaration at `<registry>/platform/producers/<name>`, with the package and every dependency pinned by digest, the members it installs on resolved to their installation identity and a cloud principal per member, never a credential. Deleting a producer an offering names is `BlockInUse`.
- A hosted producer starts from a scratch folder or a starter and publishes its Composition or chart in the same signed artifact. A chart from a Helm https repository is an import: its `.prov` is verified against a publisher trusted for producers and the declaration names the chart by digest in your registry.
- An offering's `producers.yaml` names one producer per environment, where it renders, the object kinds a claim may create and its outputs. Pacto checks those kinds at every depth of the producer.
- Pacto reads the schema of the exact producer version; an upgrade that drops a field an offering binds is `BlockInUse` and a downgrade that strands a stored CRD version is `VersionConflict`.
- Pacto generates each provider's least-privilege cloud policy, and `pacto block test producer/<name> --cluster <member> --attached-policy <file>` refuses an attached policy with one extra action.
- New refusal codes: `ProducerResourceNotAllowed` and `ProducerNeedsPerson`.
