---
"@pacto/core": minor
---

Reviewed edits of published services run in a preview before they publish. `POST /api/block/preview`, `pacto_block_publish` with `preview` and `pacto block preview --plan` plan each edit again with a temporary environment `preview-<id>` added (`add_environments`), built from an environment offering (the starter catalog's `vcluster` by default, or one named by name or `oci://` reference), and publish it through the same kernel publish under one change set as a prerelease `<version>-preview.<id>`. The promoter provisions the environment from that declaration and retires it at its `expires` (15 minutes to 72 hours, 4 hours by default). The reviewed plans stay publishable with the same intent digests: a prerelease never becomes a block's head while a release exists. `POST /api/block/preview/discard`, `discard_preview` and `--discard` end a preview early by publishing each preview revision again without the environment.
