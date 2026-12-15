---
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

The installation observes its own namespace. The operator applies a `Pacto` for itself, the managed dashboard and the Evidence Server, each pointing at the contract bundle of the version that runs, and the release now publishes the operator, promoter and Evidence Server contract bundles (`ghcr.io/trianalab/pacto/operator-contract`, `promoter-contract`, `evidence-contract`) beside the dashboard's. The chart value `selfContracts` (default `ghcr.io/trianalab/pacto`) points at a mirror; empty turns it off.
