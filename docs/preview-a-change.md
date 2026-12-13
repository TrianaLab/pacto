# Preview a change

A preview runs reviewed edits of published services in an environment of
their own before they publish. Each edit is planned again with a temporary
environment `preview-<id>` added through `add_environments`, built from an
environment offering (the starter catalog's `vcluster` by default), and
published through the same block publish as a prerelease
`<version>-preview.<id>`. The promoter provisions the environment from that
declaration, as it does for any temporary environment, and retires it at
`expires`.

```sh
pacto block plan service/payments --set summary="Payments v2" -o json > payments.json
pacto block preview --plan payments.json --registry ghcr.io/acme --ttl 2h --values '{"target":"in-cluster"}'
pacto fleet entity environment preview-1a2b3c4d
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
- A reviewed change whose plan moved since is refused with `PlanStale`. A new
  service or another kind of block is refused with `ArgumentInvalid`: publish
  it first, since a published block runs nowhere until it is promoted, then
  preview the edits that use it.
- The reviewed plans stay as they were. A prerelease never becomes a block's
  head while a release exists, and an edit plans from the newest release, so
  `pacto block publish --plan`, `POST /api/block/publish/set` or
  `pacto_block_publish` publishes the same plans with the same intent digests
  afterwards.
- `pacto block preview --discard <ref>`, `pacto_block_publish` with
  `discard_preview` or `POST /api/block/preview/discard` ends a preview early:
  each revision it published is published again without the environment, so
  nothing declares it. A person approves that retire, as every environment
  delete before its `expires`.

The dashboard route is `POST /api/block/preview`; see the
[CLI reference](cli-reference.md), the [MCP reference](mcp-reference.md) and
[Environment compositions](environment-compositions.md) for the offering
itself.
