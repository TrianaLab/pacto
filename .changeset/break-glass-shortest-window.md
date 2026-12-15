---
"@pacto/core": patch
"@pacto/k8s-module": patch
"@pacto/operator-chart": patch
---

A break-glass now asks for at least 10 minutes. The apiserver issues no ServiceAccount token that expires sooner, so a shorter break-glass was approved and then failed at the hand-over; it is now refused `ParameterOutOfRange` when it is proposed, and the chart refuses a `delivery.breakGlass.windowMinutes` under 10.
