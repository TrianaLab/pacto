---
"@pacto/core": patch
---

An artifact's `scan` in a contract older than pactoVersion 2.6 now reads `NEEDS_PACTO_2_6` at `publish.artifacts.<n>.scan`, with the version to set, as the other 2.6 fields do. It used to read a generic schema error. A 2.0 contract still reads only `NEEDS_PACTO_2_1` for its publish section.
