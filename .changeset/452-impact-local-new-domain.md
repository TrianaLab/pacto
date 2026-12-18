---
"@pacto/core": patch
---

`pacto impact <published old> <local new>` takes the old reference's domain when a source holds the service there and none holds it in the default domain, so a published `--root` consumer that uses or depends on it is found.
