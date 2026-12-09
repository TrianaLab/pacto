---
"@pacto/core": patch
---

Deleting an environment whose offering keeps no state now removes what the environment composed: the plan carries `deletionPolicy: Delete` and the Crossplane adapter deletes the composite with propagation Background. An offering that declares `state.type: stateful` keeps `deletionPolicy: Orphan`, so its volumes outlive the environment, and so does a delete whose offering Pacto could not read, which waits for a person (`EnvironmentDeleteNeedsPerson`). The person gate on environment deletes does not change.
