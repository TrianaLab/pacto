# Set up pacto-k3s on hetzner

One Hetzner Cloud CPX22 server (2 vCPU, 4 GB) running k3s and the Pacto
chart with the solo profile: the cheapest paid shape with a hard monthly
cap. People reach the dashboard at your domain through Cloudflare Tunnel;
the server opens no port but SSH from this machine's address.

<!--
Commands read on 2026-12-20 from:
- hcloud CLI reference: https://github.com/hetznercloud/cli/tree/main/docs/reference/manual
- Prices: https://www.hetzner.com/cloud/regular-performance/
- k3s quick start: https://docs.k3s.io/quick-start
- k3s v1.37.4+k3s1, its binaries' sha256 and install.sh at that tag: https://github.com/k3s-io/k3s/releases/tag/v1.37.4%2Bk3s1
- A remotely managed tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/
- cloudflared on Kubernetes: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/deployment-guides/kubernetes/
-->

1. Install the hcloud CLI, kubectl, Helm and pacto, then create an hcloud
   context with an API token of your project.

   ```bash no-run
   hcloud context create pacto
   ```

2. Create the Cloudflare tunnel in the Cloudflare dashboard: under Zero
   Trust > Networks > Tunnels, create a tunnel of type Cloudflared named
   pacto. Add your domain as the public hostname, with the
   service http://pacto-dashboard.pacto-operator-system.svc:3000, which
   also creates its DNS record. Copy the tunnel's token, then export it
   with the backup bucket's keys in the shell that runs the recipe.

   ```bash no-run
   export tunnelToken='<the tunnel token>' backupAccessKeyID='<key id>' backupSecretAccessKey='<secret key>'
   ```

3. Check the tools and the login.

   ```bash
   for tool in hcloud kubectl helm ssh curl pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   hcloud server-type describe cpx22 >/dev/null
   ```

4. Add your SSH key and a firewall that opens only SSH from this machine's
   address.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   mkdir -p "$S"
   ip=$(curl -fsS https://api.ipify.org)
   hcloud ssh-key describe pacto >/dev/null 2>&1 || hcloud ssh-key create --name pacto --public-key "${sshPublicKey}"
   hcloud firewall describe pacto >/dev/null 2>&1 || hcloud firewall create --name pacto
   hcloud firewall add-rule pacto --direction in --protocol tcp --port 22 --source-ips "$ip/32" --description ssh
   ```

5. Create the CPX22 server on Ubuntu 24.04 in your location, with cloud-init
   installing k3s. Billing starts now.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   cat > "$S/cloud-init.yaml" <<'EOF'
   #cloud-config
   runcmd:
     - |
       cd /root &&
       case "$(uname -m)" in x86_64) bin=k3s sum='ad6b0a993104a25431e33689048daa021c446e0dbe084da22ab3efe4cea65107  k3s' ;; aarch64) bin=k3s-arm64 sum='01b36617b995c4f796072a711c52eb82631cb7340e0de07884b80ff6125118f0  k3s' ;; *) false ;; esac &&
       curl -sfL -o k3s "https://github.com/k3s-io/k3s/releases/download/v1.37.4%2Bk3s1/$bin" &&
       echo "$sum" | sha256sum -c &&
       curl -sfL -o install.sh https://raw.githubusercontent.com/k3s-io/k3s/v1.37.4%2Bk3s1/install.sh &&
       echo 'ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b  install.sh' | sha256sum -c &&
       install -m 755 k3s /usr/local/bin/k3s &&
       INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_VERSION=v1.37.4+k3s1 sh install.sh --write-kubeconfig-mode 600
   EOF
   hcloud server create --name pacto --type cpx22 --image ubuntu-24.04 --location ${region} --ssh-key pacto \
     --firewall pacto --user-data-from-file "$S/cloud-init.yaml"
   printf 'IP=%s\nHOSTUSER=root\n' "$(hcloud server ip pacto)" > "$S/host.env"
   ```

6. Copy the cluster's kubeconfig once k3s answers, and reach its API
   through an SSH tunnel: the host opens no port but SSH.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   for i in $(seq 60); do
     ssh -o StrictHostKeyChecking=accept-new -o ConnectTimeout=5 "$HOSTUSER@$IP" sudo test -s /etc/rancher/k3s/k3s.yaml && break
     sleep 10
   done
   ssh "$HOSTUSER@$IP" sudo cat /etc/rancher/k3s/k3s.yaml | sed 's#https://127.0.0.1:6443#https://127.0.0.1:16443#' > "$S/kubeconfig"
   chmod 600 "$S/kubeconfig"
   ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   KUBECONFIG="$S/kubeconfig" kubectl wait --for=condition=Ready node --all --timeout=300s
   ```

7. Install the Pacto chart with the solo profile.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   rm -rf "$S/pacto-operator"
   out=$(helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version 6.6.0 --untar --untardir "$S" 2>&1)
   case "$out" in
     *"Digest: sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68"*) ;;
     *) printf '%s\n' "$out" >&2; echo "refusing to install: the pulled pacto-operator 6.6.0 chart is not sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68, the one the catalog pins" >&2; exit 1 ;;
   esac
   helm upgrade --install pacto-operator "$S/pacto-operator" -n pacto-operator-system --create-namespace \
     -f "$S/pacto-operator/values-solo.yaml" --set fullnameOverride=pacto-operator \
     --set registry=pacto-zot.pacto-operator-system.svc:5000/pacto --wait --timeout 900s
   ```

8. Wait for the operator, the registry and the dashboard.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   kubectl -n pacto-operator-system rollout status deploy/pacto-operator --timeout=300s
   kubectl -n pacto-operator-system rollout status statefulset/pacto-zot --timeout=300s
   until kubectl -n pacto-operator-system get deploy/pacto-dashboard >/dev/null 2>&1; do sleep 5; done
   kubectl -n pacto-operator-system rollout status deploy/pacto-dashboard --timeout=300s
   ```

9. Run cloudflared in the cluster with the tunnel's token, so your domain
   reaches the dashboard with no public port and no load balancer.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   kubectl -n pacto-operator-system create secret generic cloudflared-token --from-literal=token="${tunnelToken}" \
     --dry-run=client -o yaml | kubectl apply -f -
   kubectl apply -f - <<'EOF'
   apiVersion: apps/v1
   kind: Deployment
   metadata: {name: cloudflared, namespace: pacto-operator-system}
   spec:
     replicas: 1
     selector: {matchLabels: {app: cloudflared}}
     template:
       metadata: {labels: {app: cloudflared}}
       spec:
         containers:
           - name: cloudflared
             image: cloudflare/cloudflared:2026.12.2@sha256:1984c699f48667554b8249e4f4953bf3d217ec20a9f6974a3770fb79712087e4
             args: [tunnel, --no-autoupdate, run]
             env:
               - {name: TUNNEL_TOKEN, valueFrom: {secretKeyRef: {name: cloudflared-token, key: token}}}
             resources: {requests: {cpu: 10m, memory: 32Mi}, limits: {memory: 128Mi}}
   EOF
   kubectl -n pacto-operator-system rollout status deploy/cloudflared --timeout=300s
   ```

10. Adopt the settings the release runs with as the installation's first
   declaration, signed by you, through a port-forward to the bundled
   registry.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   kubectl -n pacto-operator-system port-forward svc/pacto-zot 15000:5000 >/dev/null 2>&1 &
   pf=$!
   trap 'kill $pf' EXIT
   sleep 3
   export HTTP_PROXY=http://127.0.0.1:15000 NO_PROXY= no_proxy= PACTO_INSECURE_REGISTRIES=pacto-zot.pacto-operator-system.svc:5000
   reg=pacto-zot.pacto-operator-system.svc:5000/pacto
   pacto block plan settings --registry "$reg" --detected k8s:pacto-operator-system/pacto-operator -o json > "$S/settings-plan.json" || true
   intent=$(sed -n 's/^ *"intentDigest": *"\([^"]*\)".*/\1/p' "$S/settings-plan.json" | head -n 1)
   pacto block publish settings --registry "$reg" --detected k8s:pacto-operator-system/pacto-operator --intent "$intent"
   ```

11. Schedule the nightly backup off the host: the registry's data and, once
   the Secret pacto-backup-db holds the service database's connection URI
   (key uri), a pg_dump of it, to the bucket you name.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
   kubectl -n pacto-operator-system create secret generic pacto-backup-s3 --from-literal=AWS_ACCESS_KEY_ID="${backupAccessKeyID}" \
     --from-literal=AWS_SECRET_ACCESS_KEY="${backupSecretAccessKey}" --dry-run=client -o yaml | kubectl apply -f -
   kubectl apply -f - <<'EOF'
   apiVersion: batch/v1
   kind: CronJob
   metadata: {name: pacto-backup, namespace: pacto-operator-system}
   spec:
     schedule: "17 3 * * *"
     concurrencyPolicy: Forbid
     jobTemplate:
       spec:
         backoffLimit: 2
         template:
           spec:
             restartPolicy: OnFailure
             initContainers:
               - name: pg-dump
                 image: postgres:18-alpine@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5
                 command: [sh, -c, 'if [ -n "$DATABASE_URL" ]; then pg_dump "$DATABASE_URL" > /backup/service.sql; fi']
                 env:
                   - {name: DATABASE_URL, valueFrom: {secretKeyRef: {name: pacto-backup-db, key: uri, optional: true}}}
                 volumeMounts: [{name: backup, mountPath: /backup}]
             containers:
               - name: upload
                 image: amazon/aws-cli:2.44.8@sha256:907b541299a1205cec6fb80ac7c4aec3c7bff7159b1cf5e2241a03fe253e60a1
                 command: [sh, -c, 'd=$(date +%F); aws s3 sync /var/lib/registry "s3://${backupBucket}/$d/registry" --endpoint-url "${backupS3Endpoint}" && if [ -f /backup/service.sql ]; then aws s3 cp /backup/service.sql "s3://${backupBucket}/$d/service.sql" --endpoint-url "${backupS3Endpoint}"; fi']
                 env:
                   - {name: AWS_REGION, value: auto}
                 envFrom: [{secretRef: {name: pacto-backup-s3}}]
                 volumeMounts:
                   - {name: backup, mountPath: /backup}
                   - {name: registry, mountPath: /var/lib/registry, readOnly: true}
             volumes:
               - {name: backup, emptyDir: {}}
               # The bundled zot's volume: release pacto-operator, StatefulSet pacto-zot.
               - {name: registry, persistentVolumeClaim: {claimName: pacto-operator-pvc-pacto-zot-0, readOnly: true}}
   EOF
   ```

## Creates

- One CPX22 server, pacto (2 vCPU, 4 GB), with k3s, billed from the moment it exists.
- An SSH key and a firewall, both pacto: the firewall opens SSH from your address only.
- In the cluster: the Pacto chart with the solo profile, cloudflared for your domain and the nightly backup CronJob to the bucket you name.
- On this machine: ~/.pacto/bootstrap/<domain>, with the cluster's kubeconfig.

## Risks

- The server costs 16.99 EUR a month (CPX22 in HEL1) from the moment it exists; a budget in USD counts it as an unknown cost.
- A location can show the server type as currently unavailable; the recipe stops at that step and resumes with --from.
- Back up off the host: the recipe schedules a nightly backup to the bucket you name.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

## Tear down

Removes the server, its firewall and its SSH key, found by their name
pacto, so it also sweeps what an earlier run left behind. Set DOMAIN to the
input you planned with. The backup bucket and the tunnel are yours: delete
them where you made them. It fails while anything is left.

```bash
pkill -f "16443:127.0.0.1:6443" 2>/dev/null || true
if hcloud server describe pacto >/dev/null 2>&1; then hcloud server delete pacto; fi
if hcloud firewall describe pacto >/dev/null 2>&1; then hcloud firewall delete pacto; fi
if hcloud ssh-key describe pacto >/dev/null 2>&1; then hcloud ssh-key delete pacto; fi
left=$(hcloud server list -o noheader -o columns=name | grep -x pacto || true)
if [ -n "$left" ]; then
  echo "Still in the project: server $left" >&2
  exit 1
fi
rm -rf "$HOME/.pacto/bootstrap/$DOMAIN"
```

## Check the setup

```bash
S="$HOME/.pacto/bootstrap/${domain}"
. "$S/host.env"
export KUBECONFIG="$S/kubeconfig"
kubectl get --raw /readyz >/dev/null 2>&1 || ssh -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 "$HOSTUSER@$IP"
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard cloudflared
kubectl -n pacto-operator-system get cronjob pacto-backup
curl -fsS https://${domain}/health
# Sign in within 10 minutes with this link: it reads the fleet as pacto-viewer.
echo "https://${domain}/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
# To act as yourself (propose, approve), run the dashboard on your laptop
# with this kubeconfig instead: pacto dashboard
```

When all three answer, mark the readiness claim `setup-host` done.
