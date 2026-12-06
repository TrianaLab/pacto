---
"@pacto/core": minor
---

Golden paths offer the languages a service starts from in `service.template.skeletons` and name the ladder their services follow in `service.template.ladder` (pactoVersion 2.6). `pacto init --from --language <id>`, `pacto block plan golden-path --language` and `pacto_block_plan` with `language` (and `language` on `POST /api/block/plan` and `POST /api/fleet/services`) copy the picked skeleton into the new service, and `service.origin.skeleton` records it so an upgrade merges the same skeleton. The starter golden paths `http-postgres` (renamed from `go-http-postgres`) and `worker-queue` ship Go, Python, Java (Spring), Node (TypeScript) and .NET skeletons. A repeated skeleton id reports `DUPLICATE_TEMPLATE_SKELETON`, and a template variable that chooses a language or an offering fails `pacto block test`.

A create from a golden path is refused with `OfferingNotAccepted` at `environments.<env>` when an environment of its ladder does not offer an offering it bundles. A producer in `producers.yaml` may name the environments it makes the offering in; an environment the offering is available in with no producer is `OfferingWithoutProducer` at `producers.<env>`. While no platform map is read, both rules note the new info code `AVAILABILITY_UNCHECKED`, never a pass.

Deleting a golden path is refused with `GoldenPathInUse` while any service's `service.origin` names a revision of it; retiring one is always allowed. A golden path's fleet detail carries its ladder and skeletons, and the dashboard shows them on its page. The Create service form offers the skeletons as a language choice and shows the ladder read-only, and `POST /api/fleet/services` and `pacto_create_service` take `language`.
