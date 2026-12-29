---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

An installation's settings can hold a monthly budget. The chart value `budget` takes `monthly`, a ceiling of at least 0, `currency`, an ISO 4217 code (default `USD`), and `mode`, `warn` (the default) or `refuse`. The chart renders it into the `<fullname>-blocks` ConfigMap beside the trust list, and Pacto reads it from there for the planner. The chart default is `budget: {}`, no ceiling, so an existing installation plans as before. Only a person changes the budget. The settings schema refuses a negative ceiling, a lowercase currency and any other mode.
