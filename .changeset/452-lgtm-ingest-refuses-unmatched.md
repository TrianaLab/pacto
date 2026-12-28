---
"@pacto/starter-catalog": patch
---

The lgtm adapter's ingest refuses a valid token whose issuer and subject no trust pair names with gRPC status `Unauthenticated`, instead of accepting the export and dropping it. A collector that is not admitted, or whose allow entry was removed, now sees its exports fail.
