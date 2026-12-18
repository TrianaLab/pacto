---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

The adoptions statement the operator publishes in the cycle that records a gate removal now opens. The removal was written as free text (`GateRemoved: …`), which `TargetAdoptions.Check` refused, so `OpenTargetAdoptions` (and the Argo CD plugin) could not read the whole statement for that cycle. A removal now reads `unverified: GateRemoved`, a new delivery refusal code, and the refusal beside it still names the manager that last wrote the annotations. The reasons the operator writes and the reasons `Check` accepts come from one list, `delivery.GateReasonCodes`, built with `delivery.GateReasonOf`; `delivery.GateRemoved` replaces `delivery.GateRemovedReason`.
