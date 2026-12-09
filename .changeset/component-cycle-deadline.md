---
"@pacto/k8s-module": patch
---

Each periodic cycle of the operator's sub-components (the linker, settings, the dashboard, the Evidence Server, the node agent, the revision mirror and the composition installer) now has a deadline of two intervals. A cycle that hangs, such as a linker cycle stuck on an API server call, is cancelled at the deadline, logged as `<component> cycle passed its <deadline> deadline` even when the cycle swallows the cancellation, and retried on the next tick. Before, a hung cycle could stall the loop until the operator restarted, so `linked.json` went stale and the fleet read the `kubernetes-linked` source as stale.
