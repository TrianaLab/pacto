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

## Start for free or on a budget { #start-for-free }

`pacto bootstrap` answers "I have nothing yet". With no target, it lists each [starting point](glossary.md#starting-point): your laptop, a cloud's free allowance or cloud credits. Each comes with its recipe, a monthly estimate, its risks and the one command to start with.

```bash
pacto bootstrap --budget 0
```

`--budget` is your [spending budget](glossary.md#spending-budget) in USD a month, 0 when you leave it out. A starting point whose estimate passes it is left out, and so is one whose cost is unknown: an unknown cost is a cost. `pacto bootstrap <target> --plan plan.json` writes the plan with its cost and creates nothing; `pacto bootstrap --apply plan.json` asks before it creates anything. A release of Pacto reads the recipe from its own starter catalog.

## What an offering costs { #what-an-offering-costs }

Every adapter in the starter catalog says where its instances run and what they cost. One that runs on your own nodes adds nothing to what those nodes cost. One a provider bills states each class's monthly price, its price per use (a model's tokens, a secret a month) or the free allowance it fits in, with the provider page it was read from and the day it was checked. A class billed per use never fits a free tier. A price checked over a year ago counts as unknown.

- The Offerings cards and the catalog's cards say it in a few words, and the offering's page shows it under **Price and free tier**, per environment.
- `pacto block get offering/<name>` prints it and answers it as `cost`. With no registry, it reads the starter catalog this Pacto embeds, offline.

Under an installation budget, a plan over it or with an unknown cost answers `BudgetExceeded`, and one past a free allowance answers `AllowanceExceeded`. A person confirms `AllowanceExceeded`, and `BudgetExceeded` too unless the budget's mode is `refuse`; an agent confirms neither. See the [refusal reference](refusal-reference.md).

## Try it

```bash
pacto ci init
```

## Next

[Check a change in CI](ci.md)
