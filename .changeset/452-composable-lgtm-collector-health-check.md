---
"@pacto/starter-catalog": patch
---

The lgtm adapter's ingest collector runs the health_check extension its chart requires; without it the chart refused to install and the stack never read Ready.
