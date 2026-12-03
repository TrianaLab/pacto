---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

The chart value `profile` is one ordered scale of what Pacto may write:
`observe` (reads only), `govern` (the default: contracts, gates and approvals
over the GitOps tool you run) or `platform` (Pacto also applies and
provisions). The new value `scope: cluster | namespace` replaces the
`hardened` profile and combines with any level. `profile: default`,
`profile: hardened` and a list of levels are refused with the new spelling
(see MIGRATION.md). A settings plan that changes the level says what the next
level adds, with the RBAC it requests, or what the lower level stops, and a
lowering is refused with `BlockInUse` while Pacto still manages objects that
were not handed over.
