---
"@pacto/core": patch
---

A provision through an adapter whose Crossplane package the target cluster does not hold is now refused at plan with `ProducerNotInstalled`. Before, when the cluster's inventory was read and lacked the package, the plan tried to read the package as a producer artifact and read Unknown ("a layer that names no file of its own"), so a person could accept it and the adapter wrote composites naming a Composition the cluster never installed.
