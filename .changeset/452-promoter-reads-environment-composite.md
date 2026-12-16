---
"@pacto/k8s-module": patch
---

The delivery promoter may now read the composites of the Pacto catalog (`get` on `catalog.pacto.trianalab.io`). Retiring a temporary environment deletes its namespace once the environment's composite is gone. Without that read, the promoter could not tell whether the composite was gone, so it waited the whole ten-minute bound and then deleted the namespace while the virtual cluster's pod still held its volume claim.
