---
"@pacto/core": minor
---

Agent drafts planned over HTTP wait as pending drafts in the registry until a person publishes them.

- A server that stores drafts (the dashboard's `/mcp` with a push credential for its registry, or `pacto mcp --transport http --drafts-registry <registry>`) keeps each `pacto_block_plan` draft pending in `<registry>/pacto-drafts`: unsigned, with its author, actor class agent, its intent digest and the whole change, never applied. Over HTTP the draft is the only write: nothing there publishes or approves.
- `pacto_block_drafts` lists the pending drafts in the caller's view, one cursor page at a time, and reads one whole by `id`; `pacto_block_withdraw` lets the author withdraw their own.
- A person lists the drafts with `pacto block drafts` or `GET /api/block/drafts`, publishes one with their own signature through the publish path with `pacto block publish --pending <id>` or `POST /api/block/drafts/publish` (the change is planned again and refused when it moved), and withdraws any draft with `pacto block drafts --withdraw <id>` or `POST /api/block/drafts/withdraw`.
- A draft expires after 7 days unless published or withdrawn first; `--drafts-ttl` on `pacto dashboard` and `pacto mcp` changes it.
