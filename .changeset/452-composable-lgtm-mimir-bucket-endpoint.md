---
"@pacto/starter-catalog": patch
---

The lgtm adapter points Mimir at the bucket's Service by its cluster IP when the bucket's endpoint host starts with the bucket's own name, which Mimir refuses ("the endpoint must not prefixed with the bucket name"). Every Mimir component crashed on a SeaweedFS bucket.
