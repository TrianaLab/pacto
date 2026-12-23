---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A plan is judged against the installation's budget. When the monthly estimate of every claim the installation holds, plus the one planned, is over `budget.monthly`, or part of it has an unknown cost, the plan answers `BudgetExceeded`. When it draws more of a provider's free allowance than its limit, it answers `AllowanceExceeded`. An agent is always refused. A person sees the estimate and confirms it, unless `budget.mode` is `refuse`, which refuses a plan past the ceiling for everyone. An unset cost, a price in another currency and an allowance checked never or over a year ago count as unknown cost, never as 0. Every refusal message carries the estimate as `<monthly> <currency> a month, ceiling <ceiling>; unknown: <list>`, and `pacto block plan -o json` and `pacto_block_plan` answer it as `estimate`. An installation with no budget plans as before.
