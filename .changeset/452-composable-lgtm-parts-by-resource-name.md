---
"@pacto/starter-catalog": patch
---

The lgtm adapter finds the stack's database, bucket, routes and login by the resource name Pacto writes in each slot. It matched them by configuration name, which a slot no longer holds once planned, so the stack waited for its database forever.
