---
"@pacto/core": patch
---

A ladder's gates key is the segment `<from>><to>`, such as `staging>production`. `pacto_block_plan`, `POST /api/block/plan` and `pacto block plan --set` now take the edit path `ladders.<ladder>.gates.<from>><to>`, which the edit path check refused before, and a refused path names that form with an example. A gates key in the values that is not `<from>><to>` is refused at that key, such as `values.ladders.0.gates.production`, naming the form and the example, where it was refused at `values` before. Any object key a schema's `propertyNames` refuses is now reported at the key.
