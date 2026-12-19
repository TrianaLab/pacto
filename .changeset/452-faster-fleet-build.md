---
"@pacto/core": patch
---

A fleet snapshot builds faster: a version range is parsed once (up to 4096 distinct ranges), a configuration schema is compiled once per distinct content (up to 256), and an adapter's canonical digest skips files that pin no reference. The dashboard no longer builds the offering list when it publishes a snapshot; the first read of the Offerings list builds it. In the WASM demo the engine holds the garbage collector until its boot is done, and answers about a second sooner.
