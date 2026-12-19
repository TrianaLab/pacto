---
"@pacto/k8s-module": patch
"@pacto/operator-chart": patch
---

The operator asks Argo CD to drop its cached render whenever an Application's gate changes, not only when its `pacto.trianalab.io/gate` annotation does. A namespace or object-label selector that starts or stops matching, and a change in the operator's own impact verdict, now each patch one hard refresh, so an Application that falls under a gate is never served a render Argo CD cached while it was ungated. The refresh is sent after the adoptions statement that lists the change is pushed, so the render it triggers reads that statement. `pacto.trianalab.io/gate-refreshed` now records the gate the refresh was for: the step (`impact` or `oci`), then the verdict after a colon, such as `impact:clear`. After an upgrade, each gated Application is refreshed once. The Flux gate already judges every declared object each resync, by annotation or selector, and is unchanged.
