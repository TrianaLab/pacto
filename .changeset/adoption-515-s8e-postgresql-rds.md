---
"@pacto/starter-catalog": minor
---

The starter postgresql offering runs on CloudNativePG in the cluster (the default) or on Amazon RDS through the Crossplane AWS RDS provider, each an adapter of the postgresql interface that the offering binds per environment. A team still asks only for the engine and a named size. The RDS adapter keeps automated snapshots for `backupRetentionDays` with point-in-time recovery and writes the same `<name>-app` Secret; the offering's binding sets its region, subnet group and security groups.
