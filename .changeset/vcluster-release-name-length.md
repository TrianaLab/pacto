---
"@pacto/starter-catalog": patch
---

The vcluster starter Compositions keep the vcluster Helm release name within 52 bytes, so the `controller-revision-hash` label the vcluster StatefulSet puts on its pods stays within the 63-byte label limit. A resource name longer than 52 characters, such as the one an environment named `invoices-preview` produces, becomes its first 43 characters and 8 hexadecimal digits of its SHA-256 hash, and the kubeconfig server, the service account issuer and the serving certificate use that name. Shorter names do not change.
