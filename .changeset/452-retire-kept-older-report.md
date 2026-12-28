---
"@pacto/core": patch
---

A retire lists what each stateful resource keeps even when its newest signed report is about an older revision of the service (a resource unchanged since then): the plan reads the signed reports beside the fleet snapshot, as delete-data already does.
