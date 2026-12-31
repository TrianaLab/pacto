# Set up pacto-k3s on generic

Pacto on a Linux host you already have, or on the cluster your current kube
context names, with the solo profile. Nothing is created in a cloud account
and no page prices the host, so the estimate counts it as an unknown cost.

<!--
Commands read on 2026-12-20 from:
- k3s quick start: https://docs.k3s.io/quick-start
- k3s v1.37.4+k3s1, its binaries' sha256 and install.sh at that tag: https://github.com/k3s-io/k3s/releases/tag/v1.37.4%2Bk3s1
- Helm OCI charts: https://helm.sh/docs/topics/registries/
-->

1. On a Linux host with no cluster yet, install k3s and point kubectl at
   it. Skip this step when your kube context already names a cluster.

   ```bash no-run
   cd "$(mktemp -d)"
   case "$(uname -m)" in x86_64) bin=k3s sum='ad6b0a993104a25431e33689048daa021c446e0dbe084da22ab3efe4cea65107  k3s' ;; aarch64) bin=k3s-arm64 sum='01b36617b995c4f796072a711c52eb82631cb7340e0de07884b80ff6125118f0  k3s' ;; *) false ;; esac &&
   curl -sfL -o k3s "https://github.com/k3s-io/k3s/releases/download/v1.37.4%2Bk3s1/$bin" &&
   echo "$sum" | sha256sum -c &&
   curl -sfL -o install.sh https://raw.githubusercontent.com/k3s-io/k3s/v1.37.4%2Bk3s1/install.sh &&
   echo 'ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b  install.sh' | sha256sum -c &&
   sudo install -m 755 k3s /usr/local/bin/k3s &&
   sudo INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_VERSION=v1.37.4+k3s1 sh install.sh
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
   out=$(helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version 6.6.0 --untar --untardir "$d" 2>&1)
   case "$out" in
     *"Digest: sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68"*) ;;
     *) printf '%s\n' "$out" >&2; echo "refusing to install: the pulled pacto-operator 6.6.0 chart is not sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68, the one the catalog pins" >&2; exit 1 ;;
   esac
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
