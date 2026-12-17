---
"@pacto/starter-catalog": patch
---

The lgtm adapter points Loki and Mimir at the bucket's Service by its cluster IP when the bucket's endpoint host starts with the bucket's own name, which both refuse ("the endpoint must not prefixed with the bucket name"). Loki and every Mimir component crashed on a SeaweedFS bucket.
