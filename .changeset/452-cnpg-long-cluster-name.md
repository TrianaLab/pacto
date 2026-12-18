---
"@pacto/starter-catalog": patch
---

A CloudNativePG database whose resource name is longer than 50 characters gets a Cluster name CloudNativePG accepts: its first 41 characters and 8 hex of a hash of the whole name. The daily backup, the archive path, a restore's origin and the reported connection Secret (`<cluster>-app`) follow that name; shorter names are unchanged.
