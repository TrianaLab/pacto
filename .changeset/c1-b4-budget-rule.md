---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A plan is judged against the installation's budget. When the monthly estimate of every claim the installation holds, plus the one planned, is over `budget.monthly`, or part of it has an unknown cost, the plan answers `BudgetExceeded`. When it draws more of a provider's free allowance than its limit, it answers `AllowanceExceeded`. An agent is always refused. A person sees the estimate and confirms it, unless `budget.mode` is `refuse`, which refuses a plan past the ceiling for everyone. An unset cost, a price in another currency, a price checked over a year ago and an allowance checked never or over a year ago count as unknown cost, never as 0. The block summary, `pacto block` and the agent tools read a price by the same rule. Every refusal message carries the estimate as `<monthly> <currency> a month, ceiling <ceiling>; unknown: <list>`, and `pacto block plan -o json` and `pacto_block_plan` answer it as `estimate`. An installation with no budget plans as before.

The Crossplane adapter applies the same rule where a signed provision intent reaches the cluster. The operator passes the chart's `budget` values to the adapter, and an intent requested by an agent identity whose claim goes past the ceiling, or has an unknown cost, writes nothing and reports `BudgetExceeded` with the estimate. A person's intent passes, since their approval confirmed the estimate, unless `budget.mode` is `refuse`.
