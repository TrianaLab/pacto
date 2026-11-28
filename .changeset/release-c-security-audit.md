---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

Release-C security audit fixes. The promoter dials a gate provider on a loopback, private or link-local address (cloud metadata endpoints included) only when the provider sets `allowPrivate: true`; it checks the address after name resolution, and a refused provider's checks are Unknown. A provider inside the cluster now needs `allowPrivate: true` in `delivery.gates.providers`. The operator's ClusterRole writes only the `pacto-dashboard` ClusterRole and ClusterRoleBinding, by name, and no longer lists or watches any. The dashboard's OpenAPI document declares the session cookie, launch cookie and CSRF header its state-changing routes need. Release workflows pass dispatch inputs and event fields to shell through `env`, and a recovery refuses a `source_sha` that is not a full commit SHA. The release-C audit ledger is `release/security/release-c-findings.yaml`.
