---
"@pacto/k8s-module": patch
---

A cluster an environment offering produced now joins its hub even when the Crossplane adapter reports its composite again. The adapter's report of a composite that is Ready again, or that names its cluster only after it read Ready, carries that cluster, and a cluster that appears or changes is reported on the next tick. The recorder logs why an automatic join waits while the newest report is missing, not Ready or names no cluster.
