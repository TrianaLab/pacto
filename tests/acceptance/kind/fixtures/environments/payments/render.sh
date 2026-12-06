#!/bin/sh
# The deploy artifact of payments: its Deployment and its Pacto. pacto ci
# --publish runs it with PACTO_OUT and PACTO_VERSION; REG_HOST and
# PAUSE_IMG_REF come from environment-offerings.sh. The container is named
# like the service: the Kustomization's connection patch adds the route and
# certificate Secrets as envFrom to the container named payments, and a
# container of another name gains a second, imageless one.
set -e
cat > "$PACTO_OUT/deployment.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: payments}
spec:
  replicas: 1
  selector: {matchLabels: {app: payments}}
  template:
    metadata: {labels: {app: payments}, annotations: {version: "$PACTO_VERSION"}}
    spec:
      containers: [{name: payments, image: "$PAUSE_IMG_REF"}]
YAML
cat > "$PACTO_OUT/pacto.yaml" <<YAML
apiVersion: pacto.trianalab.io/v1
kind: Pacto
metadata: {name: payments}
spec:
  checkIntervalSeconds: 30
  contractRef: {oci: "oci://$REG_HOST/acme/payments:$PACTO_VERSION"}
  target: {workloadRef: {name: payments, kind: Deployment}}
YAML
