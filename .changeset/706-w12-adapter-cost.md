---
"@pacto/core": minor
"@pacto/starter-catalog": minor
---

Every starter adapter states what an instance costs, and a block's summary says it per environment.

- An adapter whose instances run on the installation's own nodes says `cost: none`. Amazon RDS, AWS Secrets Manager, Azure Key Vault and Google Secret Manager name the provider's pricing page and the date it was read for each class; where that page shows no price per instance, the class carries none and a plan counts it as unknown cost. Every adapter and the offerings that bind them take a new minor version.
- `pacto block get`, `pacto_block_get` and the dashboard's block API answer `cost`: per environment (`*` for every environment no override names), where an instance runs (`in-cluster` or `provider`), whether it fits a free tier (`yes`, `no` or `unknown`) and each class's monthly price with the page it comes from. An offering's cost in an environment is the cost of the adapter that environment binds.
- One rule decides whether a class fits a free tier, and the producer requirement, the summary and the budget estimate all read it: a class priced at 0 fits, a priced class does not, and a class with no price or an allowance with no checked date is unknown. A class at 0 with no allowance now counts as `cost: none` for a sandbox instance, as the estimate already counted it.
