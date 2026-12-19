---
"@pacto/core": minor
---

A data box (a service's configuration that holds state) has its own dashboard page, `#/services/<service>/data/<configuration>`. It shows a Backups section only when a backup policy is attached and the offering declares `x-pacto-restore`. The section lists the runs and the range you can return to, with Back up now (the new delivery operation `delivery.pacto.trianalab.io/backup`) and Restore…. `GET /api/fleet/backups` and `pacto_fleet_get` read the same. A service page lists its data stores with their backup status, and the Stage page no longer lists Restore for every service.
