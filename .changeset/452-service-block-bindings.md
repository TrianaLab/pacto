---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

A service's Kubernetes bindings live in its service block. `set_bindings` (on `pacto_edit`, `pacto_block_plan` with kind `service` and `edit`, and `pacto block plan service/<name> --set set_bindings=...`) writes the bundle's `bindings.yaml`: the Service, the workload, each interface's Service port and the ConfigMap or Secret behind each configuration. `pacto check` refuses one that binds what the contract does not declare (`BINDINGS_INVALID`). For a service with no deploy artifact, the promoter writes the Pacto resource of each environment it is placed in from those bindings, against the accepted version, and removes it when the bindings or the placement go; it creates no Stage for such a service. Admission lets the promoter write only the Pacto resources it labels `managed-by=pacto`, never take over a hand-written one, and a hand edit of one it wrote is refused `WrittenOutsideBlock`. The `kubectl apply` path in "Bind your first contract" is gone.
