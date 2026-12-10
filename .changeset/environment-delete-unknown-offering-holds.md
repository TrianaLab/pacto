---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

A delete of an environment whose offering Pacto cannot determine now waits for a person instead of being handed off: the offering gate is Unknown with `EnvironmentDeleteNeedsPerson` and names what is missing. The Crossplane adapter no longer drops a change whose kind it cannot find: it signs an Insufficient report about the revision the object last served, and logs an error when it has none to report about.
