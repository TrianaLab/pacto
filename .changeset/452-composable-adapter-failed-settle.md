---
"@pacto/k8s-module": patch
---

The Crossplane adapter takes a resource as failed only once it has read Synced False for 30 seconds. Crossplane writes Synced False for any reconcile error, a write conflict included, and clears it on the next reconcile, so a shared gateway whose XR hit one conflict no longer ended its promote ProvisionFailed.
