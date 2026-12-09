---
"@pacto/k8s-module": patch
---

A Stage that the promoter freezes for a stream conflict no longer gets an automatic promote raised in the same reconcile. Every status write the promoter makes to a Stage now reaches the rest of that reconcile, so a later step reads the freeze it just wrote.
