---
"@pacto/k8s-module": minor
"@pacto/core": minor
---

A promote verifies its version only once the resources its revision asks the provider for are ready: after Flux applies the version, the verify window opens when every database, cache or other resource the revision creates or updates reads Ready in the signed provisioning reports (with no reports wired, when the adapter took the revision's provision). One that reads Failed fails the promote with `ProvisionFailed`, and one still not Ready after 30 minutes ends it `ProvisionTimeout`; a provision of the revision a person or a gate refused ends the wait, and the verify judges the version as it runs. An update counts the resource's report of any revision, as the resource serves the version while its change waits. Operations record the wait in `status.times.provisionDeadline` and when the window opened in `status.times.verifyStarted`. The checks run over the time since the window opened, so a version is no longer judged before the database it reads exists.
