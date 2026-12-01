# team-cache

A cache for one service. Each instance publishes its endpoint as the
ConfigMap `<name>-endpoint` in the service's namespace and reads its access
key from the Secret `team-cache-access`, which the platform team creates once
per namespace (`docs/setup/generic.md`).
