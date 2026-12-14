---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A preview runs new services too: a service from scratch, a workload, an external system or a golden path previews as a prerelease of its first version, such as `1.0.0-preview.<id>`, with the preview's environment added through every start's draft. A preview's revision never counts as a block's head, its previous version or a declaration's baseline, so the reviewed plans publish afterwards with the same intent digests. Every other kind publishes first and a preview refuses it with `ArgumentInvalid`, naming the kind. The promoter offers a preview's revision only to a Stage of the preview's own environment, from its registry watch and from what Flux verified, and a discarded preview revision to no Stage.
