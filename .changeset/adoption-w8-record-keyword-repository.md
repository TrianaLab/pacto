---
"@pacto/core": patch
---

A delivery record that cites a reference whose repository path ends in a keyword, such as `producers/kube-secret:1.0.0@sha256:...`, is recorded again: the pre-sign check read `secret:1.0.0@sha256:...` as a password pair and refused the record as a sensitive value. A keyword ending a path segment followed by a version tag or a digest is now read as a reference; a password pair beside it is still refused.
