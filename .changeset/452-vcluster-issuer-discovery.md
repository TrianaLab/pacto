---
"@pacto/starter-catalog": patch
"@pacto/dashboard-image": patch
---

The vcluster offering grants anonymous read of its issuer's discovery document and JWKS inside the virtual cluster (ClusterRole `system:service-account-issuer-discovery` to group `system:unauthenticated`), so a stack's ingest verifies its tokens with no grant from the platform team.
