---
"@pacto/core": patch
---

A provision fills a use's sibling (such as a collector's endpoint from the stack's `endpoints.otlp`) from the used service's signed report even though the plan's snapshot holds no revision of that service. The snapshot dropped the report, so the fill read unknown and the resource was refused for a missing endpoint.
