# Run Pacto alone or as a small team

You can run Pacto with one or two services and no platform team.

Start on your laptop with no account. Add a CI check when a second person changes the code, and one small node when you want the dashboard and delivery.

Each box in the diagram is one step you add when you need it:

```mermaid
flowchart LR
  %% caption: Start on your laptop, then add a CI check or one small node.
  accTitle: Run Pacto alone or as a small team
  accDescr: Start on your laptop with pacto impact, then add a CI check with pacto ci init, or install Pacto on one small node.
  laptop("Your laptop"):::core --> ci{{"A CI check"}}:::gate
  laptop --> node[["One small node"]]:::stage
```

- Your laptop needs no account, registry or cluster.
- A CI check names each consumer a change breaks, on every pull request.
- One small node adds the dashboard, live state and delivery.

<div class="pd-details" markdown>
<section data-for="laptop" data-kicker="Step one" markdown>

## Your laptop

`pacto impact` tells you which services a change breaks, with no account, registry or cluster. The [quickstart](quickstart.md) walks it in five steps.

</section>
<section data-for="ci" data-kicker="Step two" markdown>

## A CI check

`pacto ci init` writes the check that runs on every pull request. [Check a change in CI](ci.md) covers the setup.

</section>
<section data-for="node" data-kicker="Step three" markdown>

## One small node

Install Pacto on one small node for the dashboard, live state and delivery. [Install and upgrade](integrations/kubernetes/installation.md) covers the install.

### Free on Oracle Cloud

`pacto bootstrap oracle` creates one Ampere A1 VM inside Oracle Cloud's [Always Free](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm) allowance and installs Pacto on it. You need an Oracle Cloud account and nothing else.

```mermaid
flowchart LR
  %% caption: The recipe creates one A1 VM; people reach the dashboard on 443.
  accTitle: Free on Oracle Cloud
  accDescr: pacto bootstrap oracle creates one A1 VM, and people reach its dashboard on port 443 at an sslip.io name.
  boot("pacto bootstrap oracle"):::core --> vm[["A1 VM"]]:::stage --> dash{{"Dashboard on 443"}}:::gate
```

</section>
<section data-for="boot" data-kicker="Free on Oracle Cloud" markdown>

## pacto bootstrap oracle

- It lists what the plan needs, its monthly estimate and its risks before anything is created.
- Own a domain? Add `--input domain=` and the VM opens no public port: people reach it through Cloudflare Tunnel.

</section>
<section data-for="vm" data-kicker="Free on Oracle Cloud" markdown>

## The A1 VM

- 2 OCPUs and 12 GB with a public IPv4, in your home region.
- It opens 443, and 80 for the certificate challenge. SSH stays open to your address only.

</section>
<section data-for="dash" data-kicker="Free on Oracle Cloud" markdown>

## The dashboard on 443

- The VM gets a name from its public IP, such as `1-2-3-4.sslip.io`, and a [Let's Encrypt](https://letsencrypt.org/docs/rate-limits/) certificate issued in the cluster.
- Every page but sign-in and the page's own files asks you to sign in.
- [sslip.io](https://sslip.io) is meant for development and can lose a name to a takedown notice: use a domain for production.

</section>
</div>

## Try it

```bash
pacto ci init
```

## Next

[Check a change in CI](ci.md)
