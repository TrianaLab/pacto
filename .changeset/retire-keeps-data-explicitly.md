---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Retiring a stateful offering still keeps its data (`deletionPolicy: Orphan`), and now says exactly what it keeps. The `provision` plan lists, per configuration, the objects the resource composed under `kept`, a `DATA_KEPT` note names the next step, the `pacto.destructive` verdict in the operation's record lists them, and the Crossplane adapter's signed `Deleting` report carries them under `composed`. `pacto delivery plan` and `pacto delivery get` print `keeps <objects>`, and the dashboard shows it on the change.

The new operation type `delivery.pacto.trianalab.io/delete-data` (`pacto delivery plan --type delete-data --configuration <name>`, `delete_data_configuration` over MCP, `deleteData` on the dashboard API) deletes exactly what the adapter's report of that retire lists. A person always approves it (`DestructiveNeedsPerson`); an agent may propose it but never approve it. A configuration that is not retired, or whose retire kept nothing, is refused with `NotFound`. The adapter deletes each listed object only while it still carries the service's and environment's labels and no controller owns it, and never from a member's hand-off stream. The chart's new ClusterRole `<fullname>-crossplane-adapter-data` aggregates the roles labelled `pacto.trianalab.io/aggregate-to-crossplane-adapter-data: "true"`, with which the platform team grants `get` and `delete` on the kinds its offerings compose.
