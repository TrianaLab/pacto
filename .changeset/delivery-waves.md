---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A Stage opts into the `pacto.waves` gate with `gates.waves` (`waves`, `sizes`, `wait`): a promote moves through waves of the Stages that deliver the service to the same environment, ordered by cluster, namespace and name. A Stage of a later wave waits with the new code `WavePending` until every Stage of the waves before it verified the version and the wait passed, then moves on its own; a version that failed on one of them holds the promote for a person to approve the next wave with `WaveFailed`; Stages Pacto cannot list, or a verification time it did not record, hold it for a person to accept the unknown with `WavesUnknown`. A ladder step declares the same waves with a `progressive` gate block, which gains `sizes` and `wait`.

The plan carries `waves`, every wave with its Stages and the one the Stage is in, on `pacto delivery plan`, `pacto_delivery_operation_plan` and `POST /api/delivery/plan`, and the verdict travels in each Stage's signed record. The promoter now writes `status.verifiedAt` on a Stage when an operation verifies there. `pacto delivery plan --detected`, the MCP plan tool and the dashboard read the Stages of the hub's members through the promoter's own reader, so a client plans the same wave the promoter does.
