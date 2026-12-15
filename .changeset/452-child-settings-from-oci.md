---
"@pacto/k8s-module": minor
---

A child Pacto installation's chart values come from its settings block. The provider adapter reads the newest settings declaration in the child's registry (`<registry>/pacto-settings`), verifies it under the parent's approver signers (`--approver-policy-configmap`, which the operator sets to `pacto-delivery-identities`) and writes it to the PactoInstallation's `spec.settings`. The `pacto-installation` and `pacto-helm` Compositions build the child's values from it, with the claim's `profile` and the parent's publisher rule filling only what it leaves out. A declaration no approver signed, or one where an agent set a sensitive key, refuses the change; a consumer value in `spec.settings` is dropped.
