---
"@pacto/operator-chart": minor
"@pacto/starter-catalog": patch
---

`delivery.environments.provision` (default `true`) turns off, under profile platform, the provision operations the promoter raises for environments declared on an offering. The vcluster compositions set it to `false` in the member they produce, so the member never provisions its own environment and never supersedes the hub's provisioning report with one of its own. They also list the environment's namespace in `delivery.publishers.trustedRootNamespaces` whenever they pass the hub's trusted root, so the member's promoter may copy that root where it places the environment's services.
