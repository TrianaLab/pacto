---
"@pacto/operator-chart": minor
"@pacto/starter-catalog": patch
---

`delivery.environments.provision` (default `true`) turns off, under profile platform, the provision operations the promoter raises for environments declared on an offering. The vcluster compositions set it to `false` in the member they produce, so the member never provisions its own environment and never supersedes the hub's provisioning report with one of its own.
