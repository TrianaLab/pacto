# Set up pacto-k3s on generic

Pacto on a Linux host you already have, or on the cluster your current kube
context names, with the solo profile. Nothing is created in a cloud account
and no page prices the host, so the estimate counts it as an unknown cost.

<!--
Commands read on 2026-12-20 from:
- k3s quick start: https://docs.k3s.io/quick-start
- Helm OCI charts: https://helm.sh/docs/topics/registries/
-->

1. On a Linux host with no cluster yet, install k3s and point kubectl at
   it. Skip this step when your kube context already names a cluster.

   ```bash no-run
   curl -sfL https://get.k3s.io | sh -
   export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
   ```

2. Check the tools and the cluster.

   ```bash
   for tool in kubectl helm pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   kubectl get --raw /readyz
   ```

3. Install the Pacto chart with the solo profile.

   ```bash
   d=$(mktemp -d)
   helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --untar --untardir "$d"
   helm upgrade --install pacto-operator "$d/pacto-operator" -n pacto-operator-system --create-namespace \
     -f "$d/pacto-operator/values-solo.yaml" --set fullnameOverride=pacto-operator \
     --set registry=pacto-zot.pacto-operator-system.svc:5000/pacto --wait --timeout 900s
   ```

4. Wait for the operator, the registry and the dashboard.

   ```bash
   kubectl -n pacto-operator-system rollout status deploy/pacto-operator --timeout=300s
   kubectl -n pacto-operator-system rollout status statefulset/pacto-zot --timeout=300s
   until kubectl -n pacto-operator-system get deploy/pacto-dashboard >/dev/null 2>&1; do sleep 5; done
   kubectl -n pacto-operator-system rollout status deploy/pacto-dashboard --timeout=300s
   ```

5. Adopt the settings the release runs with as the installation's first
   declaration, signed by you, through a port-forward to the bundled
   registry.

   ```bash
   kubectl -n pacto-operator-system port-forward svc/pacto-zot 15000:5000 >/dev/null 2>&1 &
   pf=$!
   trap 'kill $pf' EXIT
   sleep 3
   export HTTP_PROXY=http://127.0.0.1:15000 NO_PROXY= no_proxy= PACTO_INSECURE_REGISTRIES=pacto-zot.pacto-operator-system.svc:5000
   reg=pacto-zot.pacto-operator-system.svc:5000/pacto
   plan=$(mktemp)
   pacto block plan settings --registry "$reg" --detected k8s:pacto-operator-system/pacto-operator -o json > "$plan" || true
   intent=$(sed -n 's/^ *"intentDigest": *"\([^"]*\)".*/\1/p' "$plan" | head -n 1)
   pacto block publish settings --registry "$reg" --detected k8s:pacto-operator-system/pacto-operator --intent "$intent"
   ```

6. Reach the dashboard through a port-forward, then open
   http://127.0.0.1:3000 and sign in with your Kubernetes token.

   ```bash no-run
   kubectl -n pacto-operator-system port-forward svc/pacto-dashboard 3000:3000
   ```

## Creates

- Nothing in a cloud account: in the cluster your kube context names, the Pacto chart with the solo profile.

## Risks

- The bundled registry speaks plain HTTP without authentication inside the cluster: keep the host's ports closed and reach the dashboard through a port-forward or a tunnel.
- Nothing backs this host up: copy the registry's volume and your databases off the host yourself.

## Check the setup

```bash
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard
kubectl -n pacto-operator-system get statefulset pacto-zot
# Reach the dashboard from another shell first:
#   kubectl -n pacto-operator-system port-forward svc/pacto-dashboard 3000:3000
# Sign in within 10 minutes with this link: it reads the fleet as pacto-viewer.
echo "http://127.0.0.1:3000/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
# To act as yourself (propose, approve), run the dashboard on your laptop
# with this kubeconfig instead: pacto dashboard
```

When both answer, mark the readiness claim `setup-host` done.
