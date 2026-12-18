---
"@pacto/starter-catalog": patch
---

A CloudNativePG restore of a database whose name is long is named within CloudNativePG's 50-character Cluster name limit: the first 33 characters of the name, `-restore-` and a hash of the whole name and the restore.

The CloudNativePG daily backup also takes its first base backup at once (`immediate: true`), so a database can be recovered to a point in time from its creation instead of only after the first 03:00 backup.
