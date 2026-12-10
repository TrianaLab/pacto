---
"@pacto/starter-catalog": patch
---

The `vcluster-small` control plane memory limit is now 2Gi, up from 1Gi, and its request stays at 512Mi. At 1Gi the control plane was OOMKilled under ordinary load. The `vcluster-standard` class keeps its 2Gi request and 4Gi limit.
