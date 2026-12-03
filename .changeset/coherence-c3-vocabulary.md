---
"@pacto/core": patch
"@pacto/k8s-module": patch
---

CLI help, MCP descriptions, API descriptions, refusal messages, CRD
descriptions and the docs now use one name per concept and no serial comma.
The fleet MCP instructions say which consumers a problem affects, and the
refusal for a block whose users Pacto cannot check names the block's kind.
A new architecture test (`TestVocabulary`) holds the vocabulary on every
surface.
