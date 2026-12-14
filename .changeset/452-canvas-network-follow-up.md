---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/starter-catalog": minor
---

Default-deny NetworkPolicies follow the service's edges. On every pass the promoter updates a policy whose edge changed and deletes one whose edge is gone, never touching a NetworkPolicy it did not create. A service plan reads the platform map published under its registry, so its policies render where an environment denies by default. A provider, offering or adapter named by tag alone is never read, so a plan and the promoter render the same policies. The detection's Cilium network policy API reaches the plan's FQDN egress check, so an external dependency with no `cidrs` is the CNI's FQDN policy to allow there instead of `NoEgressTarget`. Observed calls carry the environment they ran in, so the would-be-denied preview counts a call only in its own environment, or in every one when that is unknown. Jobs and CronJobs get the pod labels too. The deployer and installer accounts and the trusted root Secret carry `pacto.trianalab.io/from`. The postgresql, cache and queue interfaces (1.1.0) set `interface.network`.
