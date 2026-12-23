---
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
"@pacto/starter-catalog": minor
---

A vcluster environment's member fills a part's need from the hub's signed provisioning reports, each verified in the member. The chart's `hub.evidenceURL` (the hub's Evidence Server as a produced cluster reaches it) and `hub.evidenceTrustSecret` (a copy of the hub's `<release>-evidence-managed-trust` the organization provisions in `pacto-environments`) reach `pacto-member-baseline` as `hubEvidence`; the vcluster compositions copy that Secret into the member's `pacto-delivery` namespace and set the member's `delivery.evidenceURLs` and `delivery.evidenceTrust`, and compose nothing (reason `HubEvidenceTrustUnread`) while it cannot be read.
