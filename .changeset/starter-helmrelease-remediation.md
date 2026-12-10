---
"@pacto/starter-catalog": patch
---

Every HelmRelease the starter catalog composes now recovers from a failed install. The valkey, pacto and vcluster Compositions give each Helm attempt a 10m `timeout`, room for a cold image pull, and set `install.remediation.retries` and `upgrade.remediation.retries` to 5, with `remediateLastFailure` on upgrade. Before, Flux's default of no install retry left a release that timed out once Failed for good, so its composite never turned Ready.
