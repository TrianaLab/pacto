---
"@pacto/core": patch
---

A producer's connection Secret may name the composite's own namespace, copied as is from `metadata.namespace`, as a namespaced provider-kubernetes Object's manifest must. Any other namespace, or one transformed, still makes it a Secret the offering's outputs do not declare.
