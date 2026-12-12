---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

A fresh install offers the starter catalog's canonical offerings. With `registry` set, the operator runs a Job once per Pacto version that runs the new `pacto block starter` from the dashboard image, signed with the installation key: it plans the catalog start of the offering kind and publishes that plan, keeps every offering the platform already published under the same name, and records "Pacto imported the starter catalog `<version>`" in `<registry>/pacto-starter-catalog`, which the Audit log reads. A rerun changes nothing. After an upgrade the newer catalog is stored as a pending draft by Pacto that a person publishes with `pacto block publish --pending`; it is never applied by itself. `pacto fleet offerings` lists the imported offerings with the publisher `Pacto starter catalog`. The chart adds `starterCatalog.import` (default `true`), `starterCatalog.ref` for a mirror and `starterCatalog.trustKey` for a mirror signed by your own key, and the operator's Role gains create, get and patch on Jobs in its namespace while the import is on. Profile observe imports nothing.
