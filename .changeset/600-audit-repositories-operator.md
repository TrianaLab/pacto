---
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

The managed dashboard's Audit log reads more repositories and keeps a signed index. The operator takes `--dashboard-audit-repositories` (comma-separated `<registry>/<path>`, no scheme or tag) and the chart value `dashboard.audit.repositories`, listing repositories such as block, settings and catalog repositories that the Audit log reads beside the dashboard's sources and the stats repository; a repository it cannot read shows as Unknown, never as empty. With a registry and a dashboard, the operator ensures a key in a Secret of its own (`<deployment>-audit-index-key`) that the dashboard signs its Audit log index checkpoints with, kept in `<registry>/pacto-audit-index`, so the dashboard never holds the installation key; the operator's Role covers that Secret. Without a registry or a dashboard the dashboard rebuilds its index on every start.
