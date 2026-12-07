---
"@pacto/core": patch
---

A Secret reaches a consumer only through an interface's `outputs.keys`, never through `creates`, and the adapter conformance kit now holds adapters to that. Its static leg refuses an adapter whose `creates` lists a Secret or a kind that grants access (`ProducerResourceNotAllowed`); its render and live legs allow a composed Secret only when it is the connection Secret the adapter's `outputs.secret` names, whatever `creates` lists. An adapter drafted from an accepted brownfield source no longer copies a Secret from the interface's `creates`. The starter `postgresql`, `cache`, `oidc-auth`, `bucket` and `vcluster` interfaces and their `awsRds`, `valkey`, `envoyGateway`, `seaweedfs` and `vcluster` adapters drop the `{group: "", kind: Secret}` entry, which had no effect.
