---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

A Stage opts into the `pacto.errorbudget` gate with `gates.errorBudget` (`min`, `source`): a promote holds for a person to approve while less than `min` percent of the service's error budget remains in the environment, with the new code `ErrorBudgetLow`, and to accept the unknown while no source answers, with `ErrorBudgetUnknown`. An unknown budget never passes. A `progressive` gate block's `budget` and `budgetSource` now judge the same budget once its waves pass, and `pacto block plan` refuses a `budgetSource` Settings does not list.

The budget comes from your SLO source, configured as a provider of `delivery.gates.providers`: `prometheus` (a PromQL query), `grafana` (the same query through a Prometheus data source) or `openslo` (OpenSLO SLOs over Prometheus queries). When none is configured, a `mira` provider with an `objective` answers from Mira's error ratio. The promoter writes the budget it read, with its source, query, `asOf` and completeness, to the Stage's `status.errorBudget`, shown on each Stage row of `pacto delivery status`, `pacto_delivery_status` and `GET /api/delivery/environments`; the plan carries the budget it judged as `errorBudget`.

A service's fleet read carries each Stage's error budget on request: `pacto fleet get --error-budget`, `pacto_fleet_get` with `errorBudget` and `GET /api/fleet/service?errorBudget=true` answer `errorBudgets`, read as you, with why when they could not be read.
