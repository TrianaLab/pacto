---
"@pacto/core": minor
---

A new contract and a wrapped offering publish from their block plans. `pacto block plan service/<name> --start scratch` drafts the contract at version 1.0.0 when it names none, and `pacto block publish` (or `pacto_block_publish`) signs it and pushes it to `<registry>/<name>`. Over HTTP the scratch plan is a pending draft a person publishes, like every other start: the `folderOnly` field of `pacto_block_plan` is removed. A wrapped draft (`--start wrap:<file>`) publishes the same way. `pacto publish` from the folder stays an alternative.
