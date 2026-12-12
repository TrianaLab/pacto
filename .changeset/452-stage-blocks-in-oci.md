---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

A Stage is a building block. `pacto block plan stage/<name>` (and `pacto_block_plan`, `POST /api/block/plan`) takes the Stage's namespace and spec, or one gate set over the newest declaration such as `--set spec.gates.vulnerabilities.minSeverity=critical`; a person publishes it, signed, to `<registry>/pacto-stages`, and an agent writes a draft. The promoter applies the newest declaration of each Stage block, labelled with the block and its version: it creates the Stage, applies newer declarations over it and deletes it on a person's delete. A Stage written by hand stays as it is unless the document's `adopts` names its uid, which the plan says (`STAGE_HAND_WRITTEN`, or `STAGE_UNREAD` when it cannot read the cluster). The platform map's gates gain the type `vulnerability` (`minSeverity`, `maxScanAge`), judged as a Stage's `gates.vulnerabilities` is, so the vulnerability gate can sit on a ladder step or on one Stage. The chart's `blocks.publishers[].kinds` takes `stage`.

Under profile platform, a Stage block named `<service>-<environment>` whose `applyRef` names that same applier gets its Flux objects from the promoter, derived from the accepted deploy artifact and created suspended; the first promote unsuspends them and the block's retirement deletes them.
