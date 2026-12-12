---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

`pacto push` and `pacto publish` (and `pacto ci`'s publish) write through the block kernel: the service planner plans the folder's bundle and publishes that plan, and a folder that moved between the two is refused `PlanStale`. The commands and their flags are unchanged. A brand-new interface or adapter is planned with `--start scratch`: a new interface's plan writes its XRD from its core and its outputs, and the interface core check refuses one that disagrees (`InterfaceInvalid`). A placement plan names a placement policy pushed by hand at the tag `placement` (`PLACEMENT_HAND_WRITTEN`), and a placement whose `adopts` names that policy's digest adopts it into the block. The Crossplane provider adapter keeps a composite its block owns when Argo CD or Flux marks it: a GitOps tool delivers blocks, never the objects a block owns, and admission refuses its write with `WrittenOutsideBlock`.

Migration: a placement policy pushed by hand keeps placing; plan a placement block from a context that reaches the hub, copy the digest the `PLACEMENT_HAND_WRITTEN` note names into `adopts` and publish it.
