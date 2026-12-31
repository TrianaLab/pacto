# Set up pacto-k3s on aws

One Amazon EC2 m7i-flex.large instance (2 vCPU, 8 GB) running k3s and the
Pacto chart with the solo profile, paid from the credits of the AWS Free
plan. The solo profile needs 4 GB (its working set measured 2960 MiB on a 4 GB node), so the 2 GB free-tier shapes such as
t4g.small are too small. People reach the dashboard at your domain through
Cloudflare Tunnel; the instance opens no port but SSH from this machine's
address.

<!--
Prices and plans read on 2026-12-20; commands from:
- AWS CLI reference: https://awscli.amazonaws.com/v2/documentation/api/latest/reference/ec2/index.html
- Free plan and free-tier eligible instance types: https://aws.amazon.com/free/ and https://docs.aws.amazon.com/AWSEC2/latest/UserGuide/ec2-free-tier-usage.html
- Account suspension after the Free plan: https://aws.amazon.com/free/free-tier-faqs/
- Ubuntu images by SSM parameter: https://documentation.ubuntu.com/aws/aws-how-to/instances/find-ubuntu-images/
- k3s quick start: https://docs.k3s.io/quick-start
- k3s v1.37.4+k3s1, its binaries' sha256 and install.sh at that tag: https://github.com/k3s-io/k3s/releases/tag/v1.37.4%2Bk3s1
- A remotely managed tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/
- cloudflared on Kubernetes: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/deployment-guides/kubernetes/
-->

1. Install the AWS CLI, kubectl, Helm and pacto, then log in to your AWS
   account.

   ```bash no-run
   aws configure sso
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

3. Check the tools, the login and the instance type in your region.

   ```bash
   for tool in aws kubectl helm ssh curl pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   aws sts get-caller-identity --region ${region} >/dev/null
   aws ec2 describe-instance-types --instance-types m7i-flex.large --region ${region} >/dev/null
   ```

4. Import your SSH key and create a security group in the default VPC that
   opens only SSH from this machine's address.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   mkdir -p "$S"
   ip=$(curl -fsS https://api.ipify.org)
   printf '%s\n' "${sshPublicKey}" > "$S/id.pub"
   aws ec2 describe-key-pairs --key-names pacto --region ${region} >/dev/null 2>&1 ||
     aws ec2 import-key-pair --key-name pacto --public-key-material "fileb://$S/id.pub" --region ${region}
   vpc=$(aws ec2 describe-vpcs --filters Name=is-default,Values=true --query 'Vpcs[0].VpcId' --output text --region ${region})
   sg=$(aws ec2 describe-security-groups --filters Name=group-name,Values=pacto "Name=vpc-id,Values=$vpc" \
     --query 'SecurityGroups[0].GroupId' --output text --region ${region})
   if [ "$sg" = None ]; then
     sg=$(aws ec2 create-security-group --group-name pacto --description 'Pacto: SSH from the bootstrap machine' \
       --vpc-id "$vpc" --query GroupId --output text --region ${region})
     aws ec2 authorize-security-group-ingress --group-id "$sg" --protocol tcp --port 22 --cidr "$ip/32" --region ${region}
   fi
   printf 'SG=%s\n' "$sg" > "$S/aws.env"
   ```

5. Launch the m7i-flex.large instance on Ubuntu 24.04 with a 30 GB disk,
   with cloud-init installing k3s. Your credits start paying for it now.
   When the region has no capacity for the type this step fails: resume it
   later with --from 5.

   ```bash
   S="$HOME/.pacto/bootstrap/${domain}"
   . "$S/aws.env"
   ami=$(aws ssm get-parameter --name /aws/service/canonical/ubuntu/server/24.04/stable/current/amd64/hvm/ebs-gp3/ami-id \
     --query Parameter.Value --output text --region ${region})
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
   id=$(aws ec2 run-instances --image-id "$ami" --instance-type m7i-flex.large --key-name pacto --security-group-ids "$SG" \
     --block-device-mappings 'DeviceName=/dev/sda1,Ebs={VolumeSize=30,VolumeType=gp3}' --user-data "file://$S/cloud-init.yaml" \
     --tag-specifications 'ResourceType=instance,Tags=[{Key=Name,Value=pacto}]' \
     --query 'Instances[0].InstanceId' --output text --region ${region})
   aws ec2 wait instance-running --instance-ids "$id" --region ${region}
   ip=$(aws ec2 describe-instances --instance-ids "$id" --query 'Reservations[0].Instances[0].PublicIpAddress' --output text --region ${region})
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

- One m7i-flex.large instance (2 vCPU, 8 GB, a 30 GB disk) with k3s, paid from your credits.
- An imported SSH key and a security group in the default VPC that opens SSH from your address only.
- In the cluster: the Pacto chart with the solo profile, cloudflared for your domain and the nightly backup CronJob to the bucket you name.
- On this machine: ~/.pacto/bootstrap/<domain>, with the cluster's kubeconfig.

## Risks

- The AWS Free plan lasts up to 6 months or until the credits run out. Then AWS suspends the account, keeps its data for 90 days and erases it: upgrade to the paid plan before then, and keep the nightly backup in a bucket outside this account.
- The 8 GB instance is paid from your credits; no page this recipe cites prices m7i-flex.large, so the estimate counts it as an unknown cost.
- RDS on the Free plan offers one db.t4g.micro or db.t3.micro for a service database through the postgresql aws-rds adapter, inside the same 6 months.
- A region can have no capacity for the instance type; the recipe stops at that step and resumes with --from.
- Back up off the host: the recipe schedules a nightly backup to the bucket you name.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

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
