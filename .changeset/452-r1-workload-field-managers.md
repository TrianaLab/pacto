---
"@pacto/k8s-module": patch
---

The provider adapter and the producer installer now server-side apply their objects as their own field managers, `pacto-operator-adapter` and `pacto-operator-producer-installer`, in place of the Evidence Server's `pacto-operator-evidence`. On the first sync after the upgrade the operator hands each object over, so a field a later release stops setting is removed rather than kept by the old manager.
