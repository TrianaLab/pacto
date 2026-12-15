---
"@pacto/core": patch
---

`fleet.ResolveStages` takes a context and a finder that receives it, and asks the finder once per service and environment; a nil finder resolves nothing. The MCP fleet attention tool passes its Stage finder straight through. No answer changes.
