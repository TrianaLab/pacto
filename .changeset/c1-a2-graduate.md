---
"@pacto/core": minor
---

`pacto export helm` writes a chart that installs on a cluster that never ran Pacto. It now carries the Crossplane the pacto-operator chart installs under `platform.crossplane.install`, and the CRD of every custom resource it exports when another component installed that CRD, such as the Crossplane `EnvironmentConfig` a platform installation writes. It carries each Secret and ConfigMap a workload of Pacto's mounts or reads, such as the Evidence Server's trust Secret a person created, with Secret values supplied at install like every other Secret. It also leaves out the selector and the `controller-uid` and `job-name` labels the API server gives a Job, which a reinstall used to be refused for, and the rules the aggregation controller fills in an aggregated ClusterRole. A solo installation graduates to a second cluster with `pacto export helm` and `helm install`.
