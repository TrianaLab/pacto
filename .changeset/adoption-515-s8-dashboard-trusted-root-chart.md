---
"@pacto/operator-chart": patch
"@pacto/k8s-module": patch
---

The dashboard gets the installation's Sigstore trusted root (`declare.trustedRoot`, else `delivery.publishers.trustedRoot`) whenever one is set, also without `registry`, and verifies the registry signatures it shows with it, so it reads a signature as `pacto fleet --trusted-root` and the promoter do.
