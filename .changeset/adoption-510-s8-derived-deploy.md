---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

A service whose publish section `pacto ci --publish` derived is now delivered by the installation ladder. The published bundle keeps the contract as written, with no publish section, so its inferred record (`pacto.inferred.yaml`) now names the deploy artifact the derived section published (`publish.artifacts[manifests].ref` or `publish.artifacts[chart].ref`), and the promoter reads it when the contract declares none. Before, the ladder skipped such a service and gave it no Stage.
