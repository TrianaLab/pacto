---
"@pacto/core": minor
---

`pacto bootstrap` with no target now answers "I have nothing yet". For each place to run (`laptop`, `free-cloud` or `credits`, or the one `--where` names) under a monthly `--budget` in USD (0 when left out), it gives the rung, the recipe, the monthly estimate with each free allowance's share, the risks and the one command to start with, the cheapest first. An unknown cost is a cost, so a target whose estimate passes the budget, or is unknown, is left out. The dashboard API serves the same answer at `GET /api/door?where=&budget=`, and `pacto_capabilities` on an MCP server that reaches no installation carries it in `door` for every place at a 0 USD budget. Bare `pacto` with no `pacto.yaml` here and no kube context ends its help with `No installation found. Start from nothing: pacto bootstrap`.

`pacto init --from` also takes the name of a starter catalog golden path, such as `http-postgres`, when no folder here has that name: it reads the golden path from the starter catalog at this version, pinned by digest. The laptop door's command is `pacto init my-service --from http-postgres --owner my-team`.
