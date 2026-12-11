---
"@pacto/core": minor
---

A producer's install detail (`pacto block get --detail install`, `pacto_block_get` with `detail: install` and `GET /api/block/get?detail=install`) gains `claims`, each claim on an offering the producer makes with where it renders: the member its environment is placed on for a `workload` offering, the hub for a `control-plane` one. Its `suggestions` now name the members the installation's placements put an environment the producer serves on that lack it, falling back to the producer's own `install` list when no placements are read. A wrapped offering reads with origin `wrapped`, and its summary names the Helm release or objects and the namespace it was wrapped from.
