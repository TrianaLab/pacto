---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

Pending agent drafts stay bounded and publish from the dashboard whatever their kind.

- A repository keeps at most 50 pending drafts per author besides the 500 in all; past either, `pacto_block_plan` answers `NotAllowed` with the next step.
- An expired, published or withdrawn draft stops counting at once. The registry deletes its tags where it allows DELETE, and a listing reads only the drafts that expire from today on, so it stays bounded on a registry that keeps every tag.
- The chart's `dashboard.declare.draftsTTL` sets how long a draft stays pending in the cluster (default `168h`, at most `744h`).
- `POST /api/block/drafts/plan` plans a pending draft of any kind for the person, with the ticket of their signing login, and `POST /api/block/drafts/publish` publishes it as `pacto block publish --pending` does, signed by their fresh login on a shared dashboard.
- `pacto block drafts --withdraw` records the identity the apiserver names, never the local user name.
- `pacto_block_drafts` has its row in the budget table, 20 drafts a page.
