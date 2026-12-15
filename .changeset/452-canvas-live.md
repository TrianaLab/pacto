---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

An open dashboard page learns of changes as they are published. `GET /api/live/stream` is a Server-Sent Events stream: each event names the snapshot's `asOf` and the services, revisions and targets that changed for the caller, split into `changed` (in place, such as a status update) and `structural` (appeared or disappeared), so the page rereads only those; a comment keeps an idle stream open, the server closes a stream after 15 minutes and serves at most 64 at once, and polling stays the fallback. Provisioning reports name the native objects a resource composed in `objects`, each with its kind, name, a hash of its spec and one condition: Gateway `Programmed`, HTTPRoute and GRPCRoute `Accepted` then `ResolvedRefs`, NetworkPolicy `Enforced`, Certificate and the claim `Ready`, DNSEndpoint `Synced`. The Crossplane adapter watches those kinds when the cluster serves them (a missing CRD is skipped), reports again as soon as a condition changes, and reads a NetworkPolicy as enforced only when it finds a Cilium or Calico DaemonSet, `Unknown` otherwise; its ClusterRole gains `get`, `list` and `watch` on those kinds and `get` by name on the `cilium` and `calico-node` DaemonSets.
