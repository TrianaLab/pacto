---
"@pacto/starter-catalog": minor
---

The starter catalog gains the adapter `bucket-cloudflare-r2`. It creates an S3-compatible bucket on Cloudflare R2 with an API token that can only read and write that bucket, through the Crossplane Terraform provider and Cloudflare's own Terraform provider, and its connection Secret gives the same keys as every bucket adapter. It is priced at 0 USD a month against R2's free allowance of 10 GB-months, as of 2026-12-20. The `bucket` interface now lets an adapter create a Terraform `Workspace`. The `dns-record-external-dns` and `certificate-cert-manager` adapters ship setup steps for a Cloudflare zone. The `postgresql` offering ships steps for a database that the platform does not provision, such as a project on Neon's free plan, with the six connection keys its adapters give.
