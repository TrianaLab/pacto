---
"@pacto/k8s-module": patch
---

Every comma-separated flag of the operator, the promoter, the Crossplane adapter and the producer installer now trims its items and drops blanks the same way, so `a, b,` reads as `a` and `b`. Before, `--dashboard-oidc-extra-scopes` and `--dashboard-repositories` kept a leading space and an empty item, and the member allowlists, the dashboard badges and the adapter's provider repositories kept the leading space. The list flags also repeat now.
