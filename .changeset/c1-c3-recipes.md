---
"@pacto/core": minor
---

The starter catalog ships the `pacto-k3s` adapter, the recipe `pacto bootstrap` runs by default. It sets up Pacto on one small host with k3s and the solo profile on three targets: `oracle` (one Ampere A1 VM with 2 OCPUs and 12 GB inside Oracle Cloud's Always Free allowance), `hetzner` (one CPX22 server) and `generic` (a Linux host you already have, or your current kube context). The cloud targets create the host with the provider's own command line tool, open no port but SSH from your address, reach the dashboard at your domain through Cloudflare Tunnel and schedule a nightly backup to an off-host bucket. Each target's setup file states its risks, such as Oracle reclaiming an idle Always Free instance and an A1 region running out of host capacity.

`pacto bootstrap <target> --plan` prints the estimate of the host the target creates: `oracle` costs 0 USD a month and draws 8760 of the 9000 A1 GB-hours a month, `hetzner` is billed in EUR, so a USD budget counts it as an unknown cost, and `generic` has no price, also an unknown cost. A recipe prices its targets under `cost.targets` in its `producers.yaml`, and a price can name the `source` page and the `checked` date it was read on. A price checked more than a year ago counts as an unknown cost, as an allowance does.
