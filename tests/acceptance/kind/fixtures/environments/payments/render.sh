#!/bin/sh
# The deploy artifact of payments: its Deployment and its Pacto. pacto ci
# --publish runs it with PACTO_OUT and PACTO_VERSION; REG_HOST and
# PAUSE_IMG_REF come from the environment-offerings scenarios. route and certificate
# declare no outputs, so no connection patch adds their Secrets; the
# container is named like the service all the same, as a patch needs once the
# Deployment has several.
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
