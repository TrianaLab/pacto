---
"@pacto/core": minor
---

`pacto init --from` no longer asks a person to confirm the sensitive files (CI, code owners, a Dockerfile or a secret reference) of a golden path whose signature a template key of the trust config verified, such as the starter catalog's or your organization's own: its trusted publisher reviewed them. An unverified golden path, and any sensitive file a plugin returns, still needs the prompt or `--confirm-sensitive` (`TemplateFileSensitive`).
