---
"@pacto/core": minor
---

`pacto export helm` now carries the CRD of every custom resource it exports when another component installed that CRD, such as the Crossplane `EnvironmentConfig` a platform installation writes. The chart installs on a cluster that never served those kinds, so a solo installation graduates to a second cluster with `pacto export helm` and `helm install`.
