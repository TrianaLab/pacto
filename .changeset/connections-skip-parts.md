---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": patch
"@pacto/dashboard-image": patch
---

Connections skip parts. A configuration that another configuration of the same service needs (an `x-pacto-dependency` field naming it, such as PostgreSQL's `backupBucket`) is a part of the head that needs it, and its keys reach only that head's adapter: the workload no longer receives them. Before, the backup bucket of `http-postgres` gave the workload `BACKUPS_AWS_ENDPOINT_URL` and three more keys it never read. Each provision change carries `partOf`, the head it is a part of, or `sharedBy`, the heads of a part that two or more heads need; neither changes the resource name. When a plan's new revision makes a configuration a part while the running revision gave the workload its keys, the plan adds the note `ConnectionNowPart`, naming the variables the workload stops receiving and the head that now reads them. If the workload reads those keys, declare a claim of its own that no need names.
