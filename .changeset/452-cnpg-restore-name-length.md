---
"@pacto/starter-catalog": patch
---

A CloudNativePG restore of a database whose name is long gets a name of at most 40 characters (the first 23 characters of the name, `-restore-` and a hash of the whole name and the restore), within CloudNativePG's 50-character Cluster name limit and short enough for its recovery Job's name to fit a label.

The CloudNativePG daily backup also takes its first base backup at once (`immediate: true`), so a database can be recovered to a point in time from its creation instead of only after the first 03:00 backup.

A CloudNativePG point-in-time restore writes its target time in the form PostgreSQL reads (`2026-12-18 09:33:43.000000+00`), so the recovery starts instead of failing on `recovery_target_time`.
