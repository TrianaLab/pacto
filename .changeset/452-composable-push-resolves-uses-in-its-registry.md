---
"@pacto/core": patch
---

`pacto push` resolves the services a contract's uses name (such as a route's `gateway: shared-gateway`) in the registry path it pushes to, and `pacto publish` in its `--registry`. A push resolved them as bare Docker Hub references and was refused RegistryUnreadable.
