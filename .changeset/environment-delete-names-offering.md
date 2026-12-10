---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

Retiring an environment that no revision declares any more now deletes its composite. The delete the promoter raises reads the offering from the environment's creation record, so the Crossplane adapter finds the kind to delete; before, it named no offering and the composite stayed.
