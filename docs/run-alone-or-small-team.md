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

`pacto bootstrap oracle` creates one Ampere A1 VM inside Oracle Cloud's [Always Free](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm) allowance and installs Pacto on it, for 0 USD a month. It needs no domain and no Cloudflare account.

You need an Oracle Cloud account and, on your machine, the OCI CLI, kubectl, Helm, ssh, curl and pacto. The plan checks each one before it creates anything.

```bash
oci session authenticate --region <home-region> --profile-name DEFAULT
pacto bootstrap oracle --input region=<home-region> --input compartment=<compartment-ocid> --plan plan.json
pacto bootstrap --apply plan.json
```

- `region` is your home region: Always Free A1 VMs run only there. The console shows it under Profile > Tenancy.
- `compartment` is the OCID of the compartment that holds everything. The root compartment's OCID is your tenancy OCID, on the same page.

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
- `--apply` asks you to confirm at a terminal, then runs each step. A step that fails names the `--from` that resumes the run.
- Own a domain? Add `--input domain=` and the VM opens no public port: people reach it through Cloudflare Tunnel.

</section>
<section data-for="vm" data-kicker="Free on Oracle Cloud" markdown>

## The A1 VM

- One A1 VM with 2 OCPUs, 12 GB and a 50 GB boot volume. It takes nothing from the internet.
- A VCN with an internet gateway, a route table and two subnets. The Always Free Network Load Balancer is the only public entry, on 443 and on 80 for the certificate challenge.
- An OCI Bastion for admin access. No port 22 is open to the internet.
- Before each step creates something, it checks that it stays in your home region and inside the Always Free totals. Unless you pass `--input existingGuardrails=`, the recipe also sets the quota policy and budget `pacto-free-tier` on the compartment; `--input alertEmail=` gets the budget's alert.
- A private Object Storage bucket, `pacto-backup`, for the nightly backup, and the dynamic group and policy that let the VM write to it.
- On your machine, `~/.pacto/bootstrap/oracle-<region>` holds the SSH key and the cluster's kubeconfig.

</section>
<section data-for="dash" data-kicker="Free on Oracle Cloud" markdown>

## The dashboard on 443

- The dashboard gets a name from the load balancer's public IP, such as `1-2-3-4.sslip.io`, and a [Let's Encrypt](https://letsencrypt.org/docs/rate-limits/) certificate issued in the cluster.
- The plan ends with the setup check, and `--apply` prints it again when the last step is done. It prints the dashboard's address and a sign-in link that lasts 10 minutes and reads the fleet as `pacto-viewer`.
- To act as yourself, such as to approve a change, run `pacto dashboard` on your machine with `KUBECONFIG=~/.pacto/bootstrap/oracle-<region>/kubeconfig`. [Token sign-in](integrations/kubernetes/access-and-security.md#token-sign-in) covers the link.
- [sslip.io](https://sslip.io) is meant for development and can lose a name to a takedown notice: use a domain for production.

</section>
</div>

## Try it

`pacto bootstrap` lists each starting point under your budget, 0 USD when you name none, with its cost, its risks and the command that starts it.

```bash
pacto bootstrap
```

## Next

[Check a change in CI](ci.md)
