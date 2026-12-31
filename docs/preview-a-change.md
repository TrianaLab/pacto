# Preview a change

A preview runs reviewed service changes in an environment of their own
before they publish: edits of published services and new services, from
scratch, a workload, an external system or a golden path. Each change is
planned again with a temporary environment `preview-<id>` added through
`add_environments`, built from an environment offering (the starter
catalog's `vcluster` by default), and published through the same block
publish as a prerelease `<version>-preview.<id>`. A new service previews as
a prerelease of its first version, such as `1.0.0-preview.<id>`, raised to
`pactoVersion` 2.6 when its draft is older, since 2.6 is where an
environment names an offering. The promoter provisions the environment from
that declaration, as it does for any temporary environment, and retires it
at `expires`.

```sh
pacto block plan service/payments --set summary="Payments v2" -o json > payments.json
pacto block preview --plan payments.json --registry ghcr.io/acme --ttl 2h --values '{"target":"in-cluster"}'
pacto fleet get --environment preview-1a2b3c4d
```

The answer names the preview's id, environment, `expires`, change set and the
revision each step published. Read the environment and each service running
there as fleet entity `environment/preview-<id>`, and follow
`GET /api/live/stream` for changes. An agent starts a preview with
`pacto_block_publish`, passing the reviewed `intent_digests` and a `preview`
object; its preview revisions are drafts a person accepts:

```json
{"intent_digests": ["sha256:..."], "on_behalf_of": "ana@acme.com",
 "preview": {"offering": "vcluster", "values": {"target": "in-cluster"}, "ttl_minutes": 120}}
```

- A preview lives 15 minutes to 72 hours, 4 hours when unset. The dashboard
  takes `ttlMinutes` and MCP `ttl_minutes`.
- `offering` names an environment offering in your view of the fleet, pinned
  to its newest revision, or an `oci://` reference with `compatibility`. A
  name your view lacks is refused with `NotFound`.
- A reviewed change whose plan moved since is refused with `PlanStale`.
- A preview runs services. Configuration references on a service are a
  service edit and preview with it. Every other kind publishes first and is
  refused with `ArgumentInvalid`, naming the kind: offerings, interfaces and
  adapters, since a preview's services consume a catalog block by its
  published reference; a ladder, a placement or a Stage, since each changes
  real environments; a delete or a retire, which runs nowhere to preview.
  An accept edit is refused the same way.
- The reviewed plans stay as they were. A preview's revision never counts as
  a block's head, its previous version or the baseline a declaration or a
  created service plans from, so `pacto block publish --plan`,
  `POST /api/block/publish/set` or `pacto_block_publish` publishes the same
  plans with the same intent digests afterwards.
- The promoter offers a preview's revision only to a Stage of the preview's
  own environment. Every other Stage leaves it out of its registry watch and
  of the versions Flux verified, so it never becomes a candidate there, and a
  discarded preview revision is a candidate nowhere.
- `pacto block preview --discard <ref>`, `pacto_block_publish` with
  `discard_preview` or `POST /api/block/preview/discard` ends a preview early:
  each revision it published is published again without the environment, so
  nothing declares it. A person approves that retire, as every environment
  delete before its `expires`.
- `pacto block preview --extend <ref> --ttl <duration>`, `pacto_block_publish`
  with `extend_preview` and `extend_minutes` or
  `POST /api/block/preview/extend` (`refs`, `minutes`) moves a preview's end
  to that long from now, 15 minutes to 72 hours. Each revision is published
  again with the later `expires` as the preview's next revision
  `<version>-preview.<id>.<n>`, which supersedes it, so the environment stays
  and `GET /api/block/preview/state` reads the new `expires` and `ttlLeft`.
  The answer names the new `expires` and steps: extend or discard their refs
  next. A later end needs no person. An earlier one is a shortening, and a
  person approves the retire it brings.

The dashboard route is `POST /api/block/preview`; see the
[CLI reference](cli-reference.md), the [MCP reference](mcp-reference.md) and
[Environment compositions](integrations/kubernetes/delivery-setup.md#environment-compositions) for the offering
itself.
