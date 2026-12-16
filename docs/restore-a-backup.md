# Restore a backup

A restore is the delivery operation `delivery.pacto.trianalab.io/restore`.
It applies to a configuration whose offering keeps a backup: an offering
lists what it can restore under `x-pacto-restore` (`snapshot`,
`pointInTime`, `namespace`). Plan and propose it like any other operation:

```bash
pacto delivery plan -n team-a --stage invoices-staging --type restore \
  --configuration database --point-in-time 2026-11-30T10:00:00Z
```

Agents call `pacto_delivery_operation_plan` and
`pacto_delivery_operation_propose` with the `restore_*` fields. The restore
targets the namespace the backup came from, or a new namespace a person
names. Any other namespace is refused with
[`RestoreNotAllowed`](refusal-reference.md#provision). A restore that
replaces objects lists them and waits for a person
(`DestructiveNeedsPerson`), and a target Pacto cannot read also waits for a
person. Once approved, the first-party adapter writes `spec.restore` on the
claim and the offering's Composition runs the restore. To undo a restore,
restore an earlier backup. To delete what a retire kept on purpose, see
[Delete the data a retire kept](delete-kept-data.md).
