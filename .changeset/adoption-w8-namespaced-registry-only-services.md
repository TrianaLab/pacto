---
"@pacto/core": minor
---

A namespaced caller's fleet view now shows a registry-only service, one with no Kubernetes target yet, when a Stage in a namespace the caller may read delivers it, so a service created from a golden path is visible, and `pacto_impact` reads its revisions, before it runs anywhere. The Kubernetes source reads the service each Stage names. A service name two domains share and a service no readable Stage ties stay hidden.
