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

</section>
</div>

## Try it

```bash
pacto ci init
```

## Next

[Check a change in CI](ci.md)
