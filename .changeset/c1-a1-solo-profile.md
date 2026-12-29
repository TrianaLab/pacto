---
"@pacto/k8s-module": minor
---

The chart ships a `values-solo.yaml` profile for one person or a small team on one small node, such as the 12 GB arm64 A1 shape. It runs profile platform with its Flux and Crossplane, the bundled zot registry (which takes the starter catalog's Docker schema 2 packages) and the delivery recorder, and turns off the node agent and fingerprints. People sign in with a Kubernetes token, and no Dex runs. A fresh solo installation starts with a budget of 0 USD in `warn` mode: a person sees the estimate and confirms, and an agent is refused.
