---
"@pacto/core": minor
---

`configurations[].env` (pactoVersion 2.6) names the environment variable the workload reads each connection key as, for example `env: {uri: DB_URL}`. The promoter's connection patch gives each key its env entry, and `GET /api/block/connection` shows what a connection gives the app. A key the offering does not give, or a name another key already has, is `ConnectionEnvInvalid`. The http-postgres golden path maps `uri` to `DATABASE_URL`, which its skeletons read.
