---
"@pacto/core": minor
"@pacto/k8s-module": minor
"@pacto/operator-chart": minor
---

The platform map is the one store of the ladders. The chart value `delivery.environments.ladder` only seeds an installation: until a person publishes a platform map the promoter follows it and offers it, as `seed` in the `pacto-delivery-environments` view, as the first map to sign with `pacto block plan ladder --values`. Once a map is published, the view's declared ladder, the readiness gate and every production check read the map alone, and the published policy's `productionEnvironments` no longer adds the chart ladder's last rung.
