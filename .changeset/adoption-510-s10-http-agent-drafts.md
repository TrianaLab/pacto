---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Agents plan every block kind over the shared HTTP MCP, as drafts that wait for a person.

- Over the dashboard's `/mcp` and `pacto mcp --transport http`, `pacto_block_plan` plans every kind (a service and the offerings it uses, provision parameters, an environment offering, a golden-path upgrade, the platform map, gates, agent access, placements, producers and cluster members) against what the registry publishes, in the caller's view of the fleet, reading a cluster only with the caller's own credential. Each answer is a draft: `draft` names the caller as its author, actor class agent, says it waits for a person and how they accept it, and `change` is what `pacto block publish --plan` reads from the saved answer. Nothing over HTTP publishes or approves it. A start that reads the server's folders or another registry (`import`, `catalog`) answers `ExecuteNeedsStdio`; a block or published subject outside the caller's view is `NotFound`.
- Offering and golden-path plans read the platform map the installation publishes, so an environment's offerings are judged instead of answering `AVAILABILITY_UNCHECKED` for want of a map. An environment the map lists no offerings for stays unknown.
- A local dashboard plans with the installation `--detected` names, so an environment offering at scope namespace answers `EnvironmentNeedsPlatform` there as on the CLI and MCP.
- The chart adds the read-only `pacto-operator-delivery-planner` ClusterRole (list on Pactos and the Flux objects that place them). Bind it cluster-wide to the agents and people who plan, so an agent's plan lists every consumer a person's does.
