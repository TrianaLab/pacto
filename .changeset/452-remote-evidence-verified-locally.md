---
"@pacto/core": minor
---

An Evidence Server serves the signed envelopes of its latest provisioning and usage reports at `GET /api/evidence/v1/reports`, and `evidenceingest.VerifiedProvisionedReader` reads them from another cluster's server and accepts each as an Evidence Server would, under the reader's own trust and the contract it resolves itself. A report that does not verify there is ignored, so a server's word that a report verified never fills a part's value. The evidence trust loaders move from the CLI to `evidenceingest` (`LoadTrustStore`, `LoadStructuredTrustStore`, `MergeManagedTrust`), unchanged.
