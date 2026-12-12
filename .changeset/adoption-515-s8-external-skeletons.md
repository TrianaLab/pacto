---
"@pacto/core": minor
---

A golden path can name a skeleton outside its bundle: an `oci://` bundle pinned by digest or an `https://` git repository pinned by a full commit. `pacto init --from`, `pacto_create` and a golden path upgrade fetch it only from a trusted publisher (an `oci://` skeleton signed by a template key for its repository, a git one from a repository a template key's streams name) and refuse anything less with `BlockSignatureUnverified`, writing nothing. A tag, a branch or a short commit is still refused.
