---
"@pacto/core": minor
"@pacto/dashboard-image": minor
---

Agents read composable blocks whole. `pacto_block_get` and `pacto block get` answer an offering's `needs` (each sibling configuration its schema needs, by path and offering) and `serves` (each name its interface serves, with protocol, port, route and allow list). A service plan answers `parts` (each head with the configurations folded under it) and `slots` (each required need left empty, with `next`: the configuration to add and the value to set), printed by `pacto block plan`. A refusal may carry `next`, the exact call that clears it: `UseNotAllowed` names the draft of the used service and the allow entry that admits the consumer. `pacto_fleet_get` lists a service's `consumers`: who sends to it through a use, with environment, cluster, tenant and whether its allow list admits them. The `pacto_create_infrastructure` prompt fills each slot from its `next`. On the dashboard any signed-in person may store a draft on any service (`POST /api/block/drafts`, actor class person), such as Ask for access; the owner sees it among the pending drafts and publishes it with a fresh sign-in.
