---
"@pacto/core": patch
---

A person's retire of an environment, the delete that follows a revision that stops declaring it, now removes what the environment composed when the offering keeps no state, or when the environment was created with `lifetime: temporary`: the plan carries `deletionPolicy: Delete` and the Crossplane adapter deletes the composite with propagation Background. For a temporary environment the retire then deletes its namespace too (see the changeset for the namespace retire). The retire of a stateful environment created `persistent` or with no lifetime declared, and a retire whose offering Pacto could not read, keep `deletionPolicy: Orphan`. An expiry still deletes the composite with no person and orphans what it composed, whatever the offering, so it removes no data. The person gate on environment deletes does not change.
