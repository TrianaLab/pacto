---
"@pacto/core": minor
---

`pacto_edit` and a service's `pacto block plan` take `set_environment_expires`, which moves the `expires` of declared temporary environments: a later time renews one and the current time expires it. The dashboard's Temporary environments panel plans Renew, Expire and Delete through it. A platform map plan now refuses an offering an environment newly lists while its registry holds no published version of it (`NotPublished`, or `RegistryUnreadable` when that cannot be read), so availability never lands before the offering exists.
