---
"@pacto/core": minor
---

The starter catalog's pacto-k3s recipe gains setup steps for `aws`, `gcp` and `azure`: one AWS m7i-flex.large running k3s on the Free plan's credits, one zonal GKE cluster with one e2-standard-2 node and one AKS Free tier cluster with one Standard_B2s_v2 node, each reached through Cloudflare Tunnel. The solo profile needs 8 GB, so each target runs an 8 GB node, and no page the recipe cites prices it, so `pacto bootstrap <target> --plan` counts it as an unknown cost. The AWS steps state that the Free plan suspends the account after 6 months or when the credits run out and erases it 90 days later. The recipe's catalog entry moves to 1.1.0.
