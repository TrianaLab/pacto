---
"@pacto/k8s-module": patch
---

A retire that keeps its data (deletionPolicy Orphan) now keeps it. The Crossplane adapter pauses the composite before the delete, deletes it once Crossplane reads it paused and resumes it once the garbage collector has orphaned what it composed. Before, a compose in flight could put back the owner references the collector had just stripped, and the collector then deleted the kept objects as soon as the composite was gone. A persistent environment's releases and a stateful configuration's volumes now outlive the retire, unowned, until a person's delete-data removes them.
