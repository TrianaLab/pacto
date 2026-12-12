---
"@pacto/k8s-module": minor
"@pacto/core": minor
---

The operator reads the revisions of a contract, and the fleet's registry sources (CLI, dashboard and MCP) the tags of a repository, through a shared registry index (`pkg/ociindex`): one walk of the repository, then a delta per read instead of a full tag listing. A repository the index cannot answer completely, or a Pacto with its own pull secret, is still listed directly. `ociindex.Index.Tags` answers every tag of a repository with its coverage, and the index's p95 budgets now cover every consumer read (operator reconcile, promotion plan, contract compare, Audit log first paint and filter change), the MCP page size and the heap per referrer, at 1,000,000 referrers nightly and 3,000 on every pull request.
