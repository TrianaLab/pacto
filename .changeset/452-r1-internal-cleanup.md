---
"@pacto/core": patch
---

`pacto_block_plan` now answers the same plan view as `pacto block plan -o json`: the change (with a wrap source's secret values redacted), the notes and the engine's own plan (`declare`, `accept`, `pullRequest` and `environment`). A bracketed or host:port loopback address (`[::1]`, `[::1]:8080`, `localhost:0`) now counts as loopback for `pacto dashboard` and `pacto mcp --host`. The `pacto ci` plan summary and the pull request body `pacto block publish --pr` opens keep a backtick inside a longer code span, where they used to turn it into a quote or drop it. A cursor printed by an older `pacto fleet search` or `pacto fleet status` is refused as stale: ask for the list again.
