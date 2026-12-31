---
"@pacto/core": minor
---

Attachments are moldable. A canonical interface declares what it attaches to with `interface.attaches: {to, hint}` (pactoVersion 2.6). A target takes an attachable through an input marked `x-pacto-dependency`, in its interface core or in an adapter's extensions. One rule, `block.Attach`, serves the service plan's `edit.attach`, `GET /api/block/attachments`, `pacto block plan --attach <attachable>=<target>` and `pacto_block_plan`. An incompatible pair is refused with `AttachmentNotAccepted` and the compatible targets as the next action. The starter catalog declares where certificates, DNS records, secrets stores, backups, observability and identity attach. A certificate on PostgreSQL becomes the database's TLS, and backups go on the data store.
