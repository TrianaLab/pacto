---
"@pacto/core": minor
---

An interface's core and an adapter's mapping change through block plans. `pacto block plan interface/<name> --set core.properties.<property>=<schema>` edits the newest published revision's core and declares the property on its embedded XRD too; `interface.<field>` and `core.required` are edit paths as well. `pacto block plan adapter/<name>` sets the `producers.yaml` mapping (`producer`, `target`, `classes.<class>`, `creates`, `outputs.<field>`, `outputs.keyMap.<key>`) and the Compositions it carries (`compositions.<name>`). Each plan is graded against the revision it edits, raised to the version the grade needs and published signed. A brownfield adapter drafted from an inferred offering takes only `implements`.
