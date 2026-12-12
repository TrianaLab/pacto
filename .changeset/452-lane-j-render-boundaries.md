---
"@pacto/core": patch
"@pacto/starter-catalog": patch
---

The starter catalog's http-route and pacto XRDs now admit the empty `rewrite` and `readerAuthRef` their parameter schemas default to, so a composite that carries the default is no longer refused by the API server. A consumer can now set the model offering's `maxContextTokens`: a field typed as a number or a boolean is no longer refused with `ParameterSensitive` because its name reads like a credential.
