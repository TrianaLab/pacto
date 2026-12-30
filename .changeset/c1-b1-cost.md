---
"@pacto/core": minor
---

An adapter's `producers.yaml` can say what its instances cost. Beside the scalar `cost: none`, which keeps its meaning, `cost.classes` gives each class it serves a monthly estimate in an ISO 4217 currency and the free allowance an instance draws from: the provider, the metric, the monthly limit, what one instance uses, the https page that states it and the date it was checked. An adapter whose classes all cost 0 and draw from an allowance checked within the last year counts as `none`. Pacto refuses a file that prices a class the adapter does not serve, a negative price, a price with no currency, a source that is not an https URL and a `checked` value that is not a date, each as `ContractInvalid` at its `cost.classes` path.
