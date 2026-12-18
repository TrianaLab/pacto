---
"@pacto/starter-catalog": patch
---

A CloudNativePG restore of a database whose name is long is named within CloudNativePG's 50-character Cluster name limit: the first 33 characters of the name, `-restore-` and a hash of the whole name and the restore.
