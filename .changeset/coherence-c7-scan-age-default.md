---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

With no installation `vulnerabilities.scanMaxAge`, the `pacto.vulnerabilities` gate compares a Stage's `maxScanAge` against the 168h default, so a Stage never loosens past it. The operator advertises `vulnerabilities.scanMaxAge` in its detected ConfigMap (`--vulnerability-scan-max-age`), and `pacto fleet affected`, `pacto_fleet_affected` and `GET /api/fleet/affected` apply it when a query names no scan age; every answer names the age it applied in `maxScanAge`.
