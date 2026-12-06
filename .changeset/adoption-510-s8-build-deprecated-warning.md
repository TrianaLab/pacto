---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

A contract at pactoVersion 2.5 or later that still declares `publish.artifacts[].build` gets the finding `PUBLISH_BUILD_DEPRECATED` at severity warning, as `pacto validate` already reported it. The code was missing from the finding registry, so the operator stamped it as an error, read the running service as NonCompliant and failed the post-deploy verification of every promote of such a contract.
