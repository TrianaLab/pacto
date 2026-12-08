---
"@pacto/starter-catalog": patch
---

The vcluster starter Compositions keep the vcluster Helm release name within Helm's 53-byte limit. A resource name longer than 53 characters, such as the one an environment named `invoices-preview` produces, becomes its first 44 characters and 8 hexadecimal digits of its SHA-256 hash, and the kubeconfig server, the service account issuer and the serving certificate use that name. Shorter names do not change.
