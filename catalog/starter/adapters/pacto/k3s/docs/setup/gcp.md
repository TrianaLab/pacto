# Set up pacto-k3s on gcp

One zonal GKE Standard cluster with one e2-standard-2 node (2 vCPU, 8 GB)
running the Pacto chart with the solo profile. The solo profile
needs 4 GB (its working set measured 2960 MiB on a 4 GB node), so e2-micro is too small. GKE's monthly credit covers the fee
of one zonal cluster; the node is paid. People reach the dashboard at your domain
through Cloudflare Tunnel, and the cluster's API answers only this
machine's address.

<!--
Prices and plans read on 2026-12-20; commands from:
- gcloud container clusters create: https://cloud.google.com/sdk/gcloud/reference/container/clusters/create
- GKE pricing and the cluster fee credit: https://cloud.google.com/kubernetes-engine/pricing
- Free features and the new account credit: https://docs.cloud.google.com/free/docs/free-cloud-features
- Helm OCI charts: https://helm.sh/docs/topics/registries/
- A remotely managed tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/
- cloudflared on Kubernetes: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/deployment-guides/kubernetes/
-->

1. Install the gcloud CLI with its GKE auth plugin, kubectl, Helm and pacto,
   then log in and pick the project the cluster lands in.

   ```bash no-run
   gcloud auth login
   gcloud config set project <your project>
   gcloud components install gke-gcloud-auth-plugin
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
   for tool in gcloud kubectl helm curl pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   test -n "$(gcloud config get-value project 2>/dev/null)"
   gcloud services enable container.googleapis.com
   ```

4. Create the zonal cluster with one e2-standard-2 node in your zone and
   copy its kubeconfig. The node is billed from now on.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   mkdir -p "$S"
   ip=$(curl -fsS https://api.ipify.org)
   gcloud container clusters create pacto --zone ${region} --num-nodes 1 --machine-type e2-standard-2 --disk-size 30 \
     --enable-master-authorized-networks --master-authorized-networks "$ip/32"
   KUBECONFIG="$S/kubeconfig" gcloud container clusters get-credentials pacto --zone ${region}
   chmod 600 "$S/kubeconfig"
   KUBECONFIG="$S/kubeconfig" kubectl wait --for=condition=Ready node --all --timeout=300s
   ```

5. Install the Pacto chart with the solo profile.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   export KUBECONFIG="$S/kubeconfig"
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

6. Wait for the operator, the registry and the dashboard.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl -n pacto-operator-system rollout status deploy/pacto-operator --timeout=300s
   kubectl -n pacto-operator-system rollout status statefulset/pacto-zot --timeout=300s
   until kubectl -n pacto-operator-system get deploy/pacto-dashboard >/dev/null 2>&1; do sleep 5; done
   kubectl -n pacto-operator-system rollout status deploy/pacto-dashboard --timeout=300s
   ```

7. Run cloudflared in the cluster with the tunnel's token, so your domain
   reaches the dashboard with no public port and no load balancer.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   export KUBECONFIG="$S/kubeconfig"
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

8. Adopt the settings the release runs with as the installation's first
   declaration, signed by you, through a port-forward to the bundled
   registry.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   export KUBECONFIG="$S/kubeconfig"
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

9. Schedule the nightly backup off the host: the registry's data and, once
   the Secret pacto-backup-db holds the service database's connection URI
   (key uri), a pg_dump of it, to the bucket you name.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   export KUBECONFIG="$S/kubeconfig"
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

- One zonal GKE Standard cluster with one e2-standard-2 node (2 vCPU, 8 GB) in your zone, billed from the moment it exists.
- In the cluster: the Pacto chart with the solo profile, cloudflared for your domain and the nightly backup CronJob to the bucket you name.
- On this machine: ~/.pacto/bootstrap/<domain>, with the cluster's kubeconfig.

## Risks

- GKE's credit of 74.40 USD a month per billing account covers the fee of one zonal cluster, never its compute; no page this recipe cites prices the 8 GB e2-standard-2 node, so the estimate counts it as an unknown cost.
- A second cluster or a regional one pays its own fee.
- A new account's 300 USD credit lasts 90 days.
- The cluster's API answers only the address this machine had at create time: add another one with gcloud container clusters update pacto --master-authorized-networks.
- Back up off the host: the recipe schedules a nightly backup to the bucket you name.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

## Check the setup

```bash
export KUBECONFIG="$HOME/.pacto/bootstrap/${domain}/kubeconfig"
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard cloudflared
kubectl -n pacto-operator-system get cronjob pacto-backup
curl -fsS https://${domain}/health
# Sign in within 10 minutes with this link: it reads the fleet as pacto-viewer.
echo "https://${domain}/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
# To act as yourself (propose, approve), run the dashboard on your laptop
# with this kubeconfig instead: pacto dashboard
```

When all three answer, mark the readiness claim `setup-host` done.
