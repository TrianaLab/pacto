---
"@pacto/k8s-module": patch
---

A Stage's registry watch reads an unsigned version's signature again on its next pass, so a release that pushes its artifact before it signs it is published as soon as the signature lands. A failed signature read still waits five minutes before it is read again.
