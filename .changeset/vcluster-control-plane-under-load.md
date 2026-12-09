---
"@pacto/starter-catalog": patch
---

The vcluster starter Compositions keep a member's control plane running on a loaded node: its probes wait 10 seconds per check and restart it only after 3 minutes without an answer, and its requests rise to 500m CPU and 512Mi for `vcluster-small` and 1 CPU and 2Gi for `vcluster-standard`. The limits of each class stay as they were.
