---
"@pacto/starter-catalog": patch
---

The valkey starter Compositions set `persistence.size` only when persistence is on. The pinned valkey chart refuses a size with persistence off, so a cache without persistence no longer fails to install.
