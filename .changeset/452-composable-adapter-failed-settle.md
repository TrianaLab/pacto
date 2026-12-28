---
"@pacto/k8s-module": patch
---

The Crossplane adapter takes a resource as failed only once it has read Synced False for 30 seconds. Crossplane writes Synced False for any reconcile error, a transient one included (such as "failed waiting for Informer to sync" while it starts watching a new kind), and clears it on the next reconcile, so a route that hit one no longer ended its promote ProvisionFailed.
