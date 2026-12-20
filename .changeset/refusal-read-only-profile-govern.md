---
"@pacto/core": patch
---

The `ReadOnlyProfile` refusal now says to `helm upgrade with profile=govern and delivery.enabled=true`. It used to name `profile=default`, which the chart refuses since the profiles became `observe`, `govern` and `platform`.
