---
"@pacto/core": patch
---

`pacto run` no longer reports a served interface as Unknown in its final round when the command exits on a busy host. A poll taken while the command was exiting, before its background processes were handed back to `pacto run`, could be published after the command was reaped and become the final round's view. Once `/proc` stops showing the command, its snapshots are dropped, as they already were while it showed as exiting.
