---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

Every cluster Pacto manages, the hub and each member, records the writes made outside a plan. The operator chart installs the change recorder, a second, record-only `ValidatingWebhookConfiguration` that always allows, fails open (`failurePolicy: Ignore`) and answers within two seconds. It is sent every write on every resource except events, leases, token and access reviews, the system namespaces, cluster machinery and Pacto's own controllers. Each write becomes a record signed with the cluster's installation key in `<registry>/pacto-targets`: who wrote (a known agent reads as `<agent> for <person>`), the kind, name, operation and changed field paths, when, the environment and cluster, and `attempted` then `applied` once the recorder reads the change back. A bounded queue keeps admission instant; a full queue or an unreachable registry is counted and said in the Audit log. The admission policies that refuse writes are unchanged. `changeRecorder.enabled` turns it off; a namespace-scoped install renders none.

A temporary environment's retire now deletes its namespace only once the composite is gone and Flux has uninstalled the member release, waiting up to ten minutes and saying what it waits for, so the virtual cluster's Service outlives the uninstall that dials it.
