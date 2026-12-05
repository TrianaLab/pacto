---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

Delivery records and accepted evidence records name themselves with the registry index's shared annotations (`io.pacto.action`, `io.pacto.actor`, `io.pacto.object` and the created time), so the audit log lists a delivery operation with its type, who asked, its service and when it finished, and an accepted evidence record (usage and cost figures included) with its producer, service and acceptance time. Every other delivery record and a publish refusal name their kind as the action and their time where they carry one. The index folds these records past its window by that time instead of keeping them in full. The keys have one home, `pkg/ociindex`.
