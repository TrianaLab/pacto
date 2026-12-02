---
"@pacto/starter-catalog": minor
---

The starter postgresql offering has two producers behind the same claim: CloudNativePG in the cluster (the default) and Amazon RDS through the Crossplane AWS RDS provider, which the platform team picks per environment in the ConfigMap `crossplane-system/pacto-producer-postgresql`. A team still asks only for the engine and a named size. The RDS producer keeps automated snapshots for `backupRetentionDays` with point-in-time recovery, writes the same `<name>-app` Secret and refuses to compose with reason `ProducerNotConfigured` when its network settings are missing.
