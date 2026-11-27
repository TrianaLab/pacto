---
"@pacto/core": patch
---

`pacto delivery status`, `pacto delivery lifecycle`, `pacto delivery history --all --service` and `--at`, and their MCP tools, now read a service's Stages in every registry domain when you name no `--domain`. Each row names its domain. Before, `pacto delivery status --service payments` answered no Stage, complete, for a service the installation ladder had placed: the ladder writes the registry domain on the Stage, and a query with no domain kept only Stages that name none.
