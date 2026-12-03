---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

An environment runs on one or more targets, each a placement planned with
`pacto block plan placement/<name>`: a cluster member, a namespace on one, or
an environment offering such as a vcluster, pinned by digest. The platform
map's `environments[].limits` set the namespace's ResourceQuota, LimitRange,
default-deny NetworkPolicy, node selector and labels. The plan renders them,
judged against the target cluster's OpenAPI when a context reaches it
(`LIMITS_UNCHECKED` otherwise). Under `profile: platform` the promoter
creates them with each namespace it creates. A vcluster target takes
`limits.offering`, checked against the offering's schema. A gate provider
names its credential as a `secretKeyRef`, and a `mira` or `http` verdict is
advisory: it never clears a production Stage. The settings planner refuses a
literal for a writeOnly key (`ParameterSensitive`) and judges credentials by
the schema, never by a key's name.
