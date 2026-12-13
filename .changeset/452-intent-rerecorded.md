---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

An intent record now says which approvals repository it names (`status.intentRecord.approvals`). When an operation was held before anyone could approve it keylessly (a member's first signer listed after its autonomous Stage raised the promote), the recorder records its intent again once the stream anchors its approvals repository, unless a decision was already recorded on the first, so a person's signed decision can answer it. The producer installer's composed-access policy guards an access kind carrying the composed label when Crossplane core writes it; an operator a composition drives (the OpenTelemetry Operator's collector ServiceAccount) writes under its own account.
