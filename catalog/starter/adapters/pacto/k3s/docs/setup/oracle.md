# Set up pacto-k3s on oracle

One Ampere A1 VM with 2 OCPUs and 12 GB in your Oracle Cloud home region,
inside the Always Free allowance, running k3s and the Pacto chart with the
solo profile. People reach the dashboard at your domain through Cloudflare
Tunnel; the VM opens no port but SSH from this machine's address.

<!--
Commands read on 2026-12-20 from:
- OCI CLI reference: https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/
- Always Free resources: https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
- k3s quick start: https://docs.k3s.io/quick-start
- A remotely managed tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/
- cloudflared on Kubernetes: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/deployment-guides/kubernetes/
-->

1. Install the OCI CLI, kubectl, Helm and pacto, then log in to Oracle
   Cloud with an API signing key.

   ```bash no-run
   oci setup config
   ```

2. Create the Cloudflare tunnel in the Cloudflare dashboard: open Zero
   Trust, then Networks, then Tunnels, and create a tunnel of type
   Cloudflared named pacto. Add your domain as the public hostname, with the
   service http://pacto-dashboard.pacto-operator-system.svc:3000, which
   also creates its DNS record. Copy the tunnel's token, then export it
   with the backup bucket's keys in the shell that runs the recipe.

   ```bash no-run
   export tunnelToken='<the tunnel token>' backupAccessKeyID='<key id>' backupSecretAccessKey='<secret key>'
   ```

3. Check the tools, the login and the compartment.

   ```bash
   for tool in oci kubectl helm ssh curl pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   oci iam availability-domain list --compartment-id ${compartment} --region ${region} --query 'data[0].name' --raw-output
   ```

4. Create the network: a VCN, its internet gateway and route, a security
   list that opens only SSH from this machine's address, and a subnet.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   mkdir -p "$S"
   ip=$(curl -fsS https://api.ipify.org)
   vcn=$(oci network vcn create --compartment-id ${compartment} --region ${region} --cidr-blocks '["10.0.0.0/16"]' \
     --display-name pacto --query data.id --raw-output)
   igw=$(oci network internet-gateway create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" \
     --is-enabled true --display-name pacto --query data.id --raw-output)
   rt=$(oci network route-table create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$igw\"}]" \
     --query data.id --raw-output)
   sl=$(oci network security-list create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --egress-security-rules '[{"destination":"0.0.0.0/0","protocol":"all"}]' \
     --ingress-security-rules "[{\"source\":\"$ip/32\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":22,\"max\":22}}}]" \
     --query data.id --raw-output)
   subnet=$(oci network subnet create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --cidr-block 10.0.0.0/24 --route-table-id "$rt" --security-list-ids "[\"$sl\"]" --query data.id --raw-output)
   printf 'VCN=%s\nSUBNET=%s\n' "$vcn" "$subnet" > "$S/oracle.env"
   ```

5. Launch the A1 VM (VM.Standard.A1.Flex, 2 OCPUs, 12 GB) on Ubuntu 24.04,
   with cloud-init installing k3s. When the region is out of host capacity
   this step fails: resume it later with --from 5.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/oracle.env"
   ad=$(oci iam availability-domain list --compartment-id ${compartment} --region ${region} --query 'data[0].name' --raw-output)
   image=$(oci compute image list --compartment-id ${compartment} --region ${region} --operating-system "Canonical Ubuntu" \
     --operating-system-version "24.04" --shape VM.Standard.A1.Flex --sort-by TIMECREATED --sort-order DESC \
     --query 'data[0].id' --raw-output)
   printf '%s\n' "${sshPublicKey}" > "$S/id.pub"
   cat > "$S/cloud-init.yaml" <<'EOF'
   #cloud-config
   runcmd:
     - curl -sfL https://get.k3s.io | sh -s - --write-kubeconfig-mode 600
   EOF
   id=$(oci compute instance launch --compartment-id ${compartment} --region ${region} --availability-domain "$ad" \
     --display-name pacto --shape VM.Standard.A1.Flex --shape-config '{"ocpus":2,"memoryInGBs":12}' --image-id "$image" \
     --subnet-id "$SUBNET" --assign-public-ip true --ssh-authorized-keys-file "$S/id.pub" \
     --user-data-file "$S/cloud-init.yaml" --wait-for-state RUNNING --query data.id --raw-output)
   ip=$(oci compute instance list-vnics --instance-id "$id" --region ${region} --query 'data[0]."public-ip"' --raw-output)
   printf 'IP=%s\nHOSTUSER=ubuntu\n' "$ip" > "$S/host.env"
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
   helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --untar --untardir "$S"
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
             image: cloudflare/cloudflared:2026.12.2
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
                 image: postgres:18-alpine
                 command: [sh, -c, 'if [ -n "$DATABASE_URL" ]; then pg_dump "$DATABASE_URL" > /backup/service.sql; fi']
                 env:
                   - {name: DATABASE_URL, valueFrom: {secretKeyRef: {name: pacto-backup-db, key: uri, optional: true}}}
                 volumeMounts: [{name: backup, mountPath: /backup}]
             containers:
               - name: upload
                 image: amazon/aws-cli:2.44.8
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

## Risks

- Oracle may reclaim an Always Free instance whose 95th-percentile CPU, network and memory stay under 20 % for 7 days.
- A1 capacity can be unavailable in a region (out of host capacity); the recipe stops at that step and resumes with --from.
- Back up off the host: the recipe schedules a nightly backup to the bucket you name.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

## Check the setup

```bash
export KUBECONFIG=~/.pacto/bootstrap/<domain>/kubeconfig
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard cloudflared
kubectl -n pacto-operator-system get cronjob pacto-backup
curl -fsS https://<domain>/health
```

When all three answer, mark the readiness claim `setup-host` done.
