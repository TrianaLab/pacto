#!/usr/bin/env bash
# The publisher's own smoke suite: the endpoint ConfigMap of one instance
# names a host and a port. Pacto packs it and never runs it.
set -euo pipefail
kubectl -n "$1" get configmap "$2-endpoint" -o jsonpath='{.data.host}:{.data.port}' | grep -Eq '^[a-z0-9.-]+:[0-9]+$'
