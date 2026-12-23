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

## Back up now

A backup outside the schedule is the delivery operation
`delivery.pacto.trianalab.io/backup`. It names the configuration whose
offering keeps the backup, such as the backup policy attached to a
database:

```bash
pacto delivery plan -n team-a --stage invoices-staging --type backup \
  --configuration nightly
```

Agents call `pacto_delivery_operation_plan` with `restore_configuration`.
`pacto.backup` admits only a configuration of the running revision whose
offering keeps a backup, and refuses any other with
[`BackupNotAllowed`](refusal-reference.md#provision). A backup replaces no
data, so the Stage's policy decides who may run it. Once admitted, the
first-party adapter writes `spec.backupNow` on the claim, the time the
operation concluded, and the offering's Composition takes one backup.

## Read the backups of a data box

A data box is a configuration that claims PostgreSQL, a bucket or a volume.
Its page in the dashboard shows a Backups section when a backup policy is
attached to it and its offering lists what it restores under
`x-pacto-restore`. The section shows the policy (schedule, retention and
kind), the runs that succeeded or failed and the range a restore can return
to. The same answer is `GET /api/fleet/backups?service=<name>&configuration=<name>`,
and agents read it with `pacto_fleet_get` and `backups`. Pacto lists only
the runs it reads from the cluster; `unread` says why when it cannot.
