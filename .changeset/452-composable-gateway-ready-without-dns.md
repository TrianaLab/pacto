---
"@pacto/starter-catalog": patch
---

The gateway adapter's Compositions compose a Gateway without `dns` once Envoy Gateway assigns it an address. The readiness expression handed a missing `dns` to `ternary`, which failed the pipeline with "expected bool" and left the shared gateway Synced False.
