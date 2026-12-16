---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

`pacto block test <adapter> --live` now runs under profile platform without break-glass. Each composite the live leg creates is in the live test scope: named `pacto-live-<class>`, labelled `pacto.trianalab.io/live-test` and `pacto.trianalab.io/expires` (an hour on) and annotated `pacto.trianalab.io/live-tester` with the username the cluster knows the caller by. The chart's composite-writes admission policy admits a Pacto catalog composite in that scope from a person in the new `crossplane.adapter.liveTestGroups` (`pacto:live-testers` by default), never a service account, a `system:` user or a member of `delivery.identities.agentGroups`; that person deletes only their own, nobody changes one and every other write stays `WrittenOutsideBlock`. Their RBAC still decides which composite kinds and namespaces they reach. The Crossplane provider adapter deletes a live test composite of the catalog at its expires or an hour after it was created, whichever comes first, so a run that stops halfway leaves nothing behind. `crossplane.adapter.liveTestGroups` widens who writes composites, so a settings declaration an agent signs that changes it is refused with `SettingNeedsPerson`.
