# Set up pacto-k3s on oracle

One Ampere A1 VM with 2 OCPUs and 12 GB in your Oracle Cloud home region,
inside the Always Free allowance, running k3s and the Pacto chart with the
solo profile. With no domain, the VM opens 443 and 80 to the dashboard's
Ingress and people reach it at an sslip.io name derived from its public IP,
with a Let's Encrypt certificate issued in the cluster. With
`--input domain=`, a name in a Cloudflare zone you own, the VM opens no port
but SSH and people reach it through Cloudflare Tunnel. The recipe signs in
with the OCI CLI's short-lived session and never asks for an API key; in CI,
`--input oidcDomainUrl=` exchanges the job's GitHub Actions OIDC token for
that session instead.

<!--
Commands read on 2026-12-30 from:
- OCI CLI reference: https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/
- OCI CLI environment variables (OCI_CLI_AUTH): https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/clienvironmentvariables.htm
- Token-based authentication: https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/clitoken.htm
- Workload identity federation (token exchange for a UPST): https://docs.oracle.com/en-us/iaas/Content/Identity/api-getstarted/json_web_token_exchange.htm
- GitHub Actions OIDC subject claims: https://docs.github.com/en/actions/reference/security/oidc
- Always Free resources: https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
- Public IP addresses: https://docs.oracle.com/en-us/iaas/Content/Network/Tasks/managingpublicIPs.htm
- Instance principals: https://docs.oracle.com/en-us/iaas/Content/Identity/Tasks/callingservicesfrominstances.htm
- k3s quick start and Traefik: https://docs.k3s.io/quick-start, https://docs.k3s.io/networking/networking-services
- cert-manager HTTP-01: https://cert-manager.io/docs/configuration/acme/http01/
- sslip.io: https://sslip.io (served as https://nip.io/)
- Let's Encrypt rate limits: https://letsencrypt.org/docs/rate-limits/
- A remotely managed tunnel: https://developers.cloudflare.com/cloudflare-one/connections/connect-networks/get-started/create-remote-tunnel/
-->

1. Install the OCI CLI, kubectl, Helm and pacto, then sign in to Oracle
   Cloud in the browser. The session expires after one hour unless it is
   refreshed, for up to 24 hours: each step that calls Oracle refreshes it
   first. The recipe never reads an API signing key.

   ```bash no-run
   oci session authenticate --region ${region} --profile-name DEFAULT
   ```

2. Write how each later step signs in to Oracle: by refreshing the
   browser session.

   ```bash when=!oidcDomainUrl
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   mkdir -p "$S"
   chmod 700 "$S"
   cat > "$S/oci-login" <<'EOF'
   export OCI_CLI_AUTH=security_token
   oci session refresh --profile DEFAULT >/dev/null || { echo "The OCI session has expired: run oci session authenticate --region ${region} --profile-name DEFAULT again, then resume with --from." >&2; exit 1; }
   EOF
   ```

3. In CI, with `--input oidcDomainUrl=`, write how each later step signs
   in to Oracle with no stored key: it exchanges the job's GitHub Actions
   OIDC token at your identity domain for a 60-minute session, signed by
   a key pair made on the runner. The job needs `permissions: id-token:
   write`, and the OAuth client's secret comes from the environment
   variable oidcClientSecret.

   ```bash when=oidcDomainUrl
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   mkdir -p "$S/oci"
   chmod 700 "$S" "$S/oci"
   cat > "$S/oci-login" <<'EOF'
   O="$HOME/.pacto/bootstrap/oracle-${region}/oci"
   [ -s "$O/key.pem" ] || (umask 077; openssl genrsa -out "$O/key.pem" 2048 2>/dev/null)
   openssl rsa -in "$O/key.pem" -pubout 2>/dev/null | grep -v -- ----- | tr -d '\n' > "$O/pub"
   (umask 077; curl -fsS -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=${oidcAudience}" |
     sed -n 's/.*"value" *: *"\([^"]*\)".*/\1/p' > "$O/jwt")
   [ -s "$O/jwt" ] || { echo "No GitHub Actions OIDC token: run in a job with permissions id-token: write" >&2; exit 1; }
   (umask 077; printf 'user = "%s:%s"\n' "${oidcClientId}" "${oidcClientSecret}" | curl -fsS -K - "${oidcDomainUrl}/oauth2/v1/token" \
     --data-urlencode grant_type=urn:ietf:params:oauth:grant-type:token-exchange \
     --data-urlencode requested_token_type=urn:oci:token-type:oci-upst \
     --data-urlencode "public_key@$O/pub" --data-urlencode "subject_token@$O/jwt" --data-urlencode subject_token_type=jwt |
     sed -n 's/.*"token" *: *"\([^"]*\)".*/\1/p' > "$O/token")
   rm -f "$O/jwt"
   [ -s "$O/token" ] || { echo "The identity domain refused the GitHub OIDC token exchange: check its trust rule against the token's sub" >&2; exit 1; }
   printf '[DEFAULT]\ntenancy=%s\nregion=%s\nkey_file=%s\nfingerprint=%s\nsecurity_token_file=%s\n' "${tenancy}" "${region}" "$O/key.pem" \
     "$(openssl rsa -in "$O/key.pem" -pubout -outform DER 2>/dev/null | openssl md5 -c | awk '{print $NF}')" "$O/token" > "$O/config"
   export OCI_CLI_AUTH=security_token OCI_CLI_CONFIG_FILE="$O/config" OCI_CLI_SUPPRESS_FILE_PERMISSIONS_WARNING=True
   EOF
   ```

4. Create the Cloudflare tunnel in the Cloudflare dashboard: under Zero
   Trust > Networks > Tunnels, create a tunnel of type Cloudflared named
   pacto. Add your domain as the public hostname, with the
   service http://pacto-dashboard.pacto-operator-system.svc:3000, which
   also creates its DNS record. Copy the tunnel's token, then export it in
   the shell that runs the recipe.

   ```bash no-run when=domain
   export tunnelToken='<the tunnel token>'
   ```

5. Check the tools, the session and the compartment, then check that the
   Always Free totals are still unused: no A1 VM in the home region, and
   room for a 50 GB boot volume in the 200 GB of block storage. Nothing
   is created when either is taken.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   for tool in oci kubectl helm ssh ssh-keygen curl awk pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   oci iam compartment get --compartment-id ${compartment} --query data.name --raw-output
   q="query instance, bootvolume, volume resources where lifecycleState != 'TERMINATED' && lifecycleState != 'TERMINATING'"
   used=$(for id in $(oci search resource structured-search --region ${region} --query-text "$q" \
       --query 'join(`" "`, data.items[].identifier)' --raw-output); do
     case "$id" in
       ocid1.instance.*) oci compute instance get --region ${region} --instance-id "$id" --raw-output \
         --query 'data.shape == `"VM.Standard.A1.Flex"` && join(`" "`, [`"a1"`, to_string(data."shape-config".ocpus), to_string(data."shape-config"."memory-in-gbs")]) || `"other 0 0"`' ;;
       ocid1.bootvolume.*) oci bv boot-volume get --region ${region} --boot-volume-id "$id" --raw-output \
         --query 'join(`" "`, [`"disk"`, to_string(data."size-in-gbs")])' ;;
       ocid1.volume.*) oci bv volume get --region ${region} --volume-id "$id" --raw-output \
         --query 'join(`" "`, [`"disk"`, to_string(data."size-in-gbs")])' ;;
     esac
     echo
   done | awk '$1=="a1"{c+=$2; m+=$3} $1=="disk"{d+=$2} END{printf "%s %s %s", c+0, m+0, d+0}')
   set -- $used
   if [ "$1" != 0 ] || [ "$2" != 0 ]; then
     echo "FreeTierA1InUse: A1 VMs in ${region} already use $1 of the 2 Always Free OCPUs and $2 of the 12 GB, and Oracle disables A1 VMs past that total. Remove them, or the leftover of an earlier run, then run again." >&2
     exit 78
   fi
   if awk -v d="$3" 'BEGIN{exit !(d + 50 > 200)}'; then
     echo "FreeTierBlockStorage: volumes in ${region} already use $3 of the 200 GB of Always Free block storage, and the VM's boot volume needs 50 GB more." >&2
     exit 78
   fi
   ```

6. Create the network: a VCN, its internet gateway and route, a security
   list that opens only SSH from this machine's address and a subnet.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   mkdir -p "$S"
   chmod 700 "$S"
   me=$(curl -fsS https://api.ipify.org)
   vcn=$(oci network vcn create --compartment-id ${compartment} --region ${region} --cidr-blocks '["10.0.0.0/16"]' \
     --display-name pacto --query data.id --raw-output)
   igw=$(oci network internet-gateway create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" \
     --is-enabled true --display-name pacto --query data.id --raw-output)
   rt=$(oci network route-table create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$igw\"}]" \
     --query data.id --raw-output)
   sl=$(oci network security-list create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --egress-security-rules '[{"destination":"0.0.0.0/0","protocol":"all"}]' \
     --ingress-security-rules "[{\"source\":\"$me/32\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":22,\"max\":22}}}]" \
     --query data.id --raw-output)
   subnet=$(oci network subnet create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --cidr-block 10.0.0.0/24 --route-table-id "$rt" --security-list-ids "[\"$sl\"]" --query data.id --raw-output)
   printf 'VCN=%s\nSUBNET=%s\nSL=%s\nME=%s\n' "$vcn" "$subnet" "$sl" "$me" > "$S/oracle.env"
   ```

7. Open 443 to everyone, and 80 for the Let's Encrypt HTTP-01 challenge and
   the redirect to HTTPS. SSH stays open to this machine's address only.

   ```bash when=!domain
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/oracle.env"
   oci network security-list update --region ${region} --security-list-id "$SL" --force --ingress-security-rules "[
     {\"source\":\"$ME/32\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":22,\"max\":22}}},
     {\"source\":\"0.0.0.0/0\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":443,\"max\":443}}},
     {\"source\":\"0.0.0.0/0\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":80,\"max\":80}}}]" \
     --query data.id --raw-output
   ```

8. Launch the A1 VM (VM.Standard.A1.Flex, 2 OCPUs, 12 GB, a 50 GB boot
   volume) on Ubuntu 24.04 with a public IP assigned at launch and an SSH key made
   for this installation, with cloud-init installing k3s. When the region
   is out of host capacity, the step tries every availability domain up to
   5 times, waiting 1, 2, 4 and then 8 minutes between tries, then stops
   with no VM launched.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/oracle.env"
   [ -f "$S/id" ] || ssh-keygen -q -t ed25519 -N '' -C pacto-oracle -f "$S/id"
   ads=$(oci iam availability-domain list --compartment-id ${compartment} --region ${region} \
     --query 'join(`" "`, data[].name)' --raw-output)
   image=$(oci compute image list --compartment-id ${compartment} --region ${region} --operating-system "Canonical Ubuntu" \
     --operating-system-version "24.04" --shape VM.Standard.A1.Flex --sort-by TIMECREATED --sort-order DESC \
     --query 'data[0].id' --raw-output)
   # The security list is the boundary. The host firewall lets 80 and 443 in
   # and lets the pod network forward, before k3s starts.
   cat > "$S/cloud-init.yaml" <<'EOF'
   #cloud-config
   runcmd:
     - iptables -I INPUT 1 -p tcp -m multiport --dports 80,443 -j ACCEPT
     - iptables -I FORWARD 1 -s 10.42.0.0/16 -j ACCEPT
     - iptables -I FORWARD 1 -d 10.42.0.0/16 -j ACCEPT
     - if command -v netfilter-persistent >/dev/null; then netfilter-persistent save; fi
     - curl -sfL https://get.k3s.io | sh -s - --write-kubeconfig-mode 600
   EOF
   id=
   for pause in 60 120 240 480 0; do
     for ad in $ads; do
       if id=$(oci compute instance launch --compartment-id ${compartment} --region ${region} --availability-domain "$ad" \
         --display-name pacto --shape VM.Standard.A1.Flex --shape-config '{"ocpus":2,"memoryInGBs":12}' --image-id "$image" \
         --boot-volume-size-in-gbs 50 --subnet-id "$SUBNET" --assign-public-ip true --ssh-authorized-keys-file "$S/id.pub" \
         --user-data-file "$S/cloud-init.yaml" --wait-for-state RUNNING --query data.id --raw-output 2>"$S/launch.err"); then
         break 2
       fi
       grep -qi 'out of host capacity' "$S/launch.err" || { cat "$S/launch.err" >&2; exit 1; }
       id=
     done
     [ "$pause" -gt 0 ] || break
     echo "Oracle has no A1 capacity in ${region} yet: trying again in $pause seconds" >&2
     sleep "$pause"
   done
   if [ -z "$id" ]; then
     echo "Oracle has no A1 capacity in ${region} right now, and no VM was launched. Run again later with --from 8, or choose another home region." >&2
     exit 75
   fi
   ip=$(oci compute instance list-vnics --instance-id "$id" --region ${region} --query 'data[0]."public-ip"' --raw-output)
   printf 'ID=%s\nIP=%s\n' "$id" "$ip" > "$S/host.env"
   printf 'Host pacto\n  HostName %s\n  User ubuntu\n  IdentityFile %s/id\n  IdentitiesOnly yes\n  StrictHostKeyChecking accept-new\n  UserKnownHostsFile %s/known_hosts\n' \
     "$ip" "$S" "$S" > "$S/ssh_config"
   ```

9. Name the host after its public IP through sslip.io, and write the chart
   values that serve the dashboard there with a Let's Encrypt certificate.

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/host.env"
   HOST="$(printf %s "$IP" | tr . -).sslip.io"
   printf 'HOST=%s\n' "$HOST" > "$S/hostname.env"
   cat > "$S/public.yaml" <<EOF
   platform:
     certManager:
       install: true
   dashboard:
     ingress:
       enabled: true
       className: traefik
       annotations:
         cert-manager.io/cluster-issuer: letsencrypt
         traefik.ingress.kubernetes.io/router.middlewares: pacto-operator-system-https-redirect@kubernetescrd
       hosts:
         - host: $HOST
           paths: [{path: /, pathType: Prefix}]
       tls:
         - hosts: [$HOST]
           secretName: pacto-dashboard-tls
   EOF
   ```

10. Name the host after your domain; Cloudflare Tunnel serves it, so the
   chart takes no Ingress.

   ```bash when=domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   printf 'HOST=%s\n' "${domain}" > "$S/hostname.env"
   printf '{}\n' > "$S/public.yaml"
   ```

11. Copy the cluster's kubeconfig once k3s answers, and reach its API
   through an SSH tunnel: the API never listens on a public port.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   for i in $(seq 60); do
     ssh -F "$S/ssh_config" -o ConnectTimeout=5 pacto sudo test -s /etc/rancher/k3s/k3s.yaml && break
     sleep 10
   done
   ssh -F "$S/ssh_config" pacto sudo cat /etc/rancher/k3s/k3s.yaml | sed 's#https://127.0.0.1:6443#https://127.0.0.1:16443#' > "$S/kubeconfig"
   chmod 600 "$S/kubeconfig"
   ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   KUBECONFIG="$S/kubeconfig" kubectl wait --for=condition=Ready node --all --timeout=300s
   ```

12. Make Traefik send plain HTTP to HTTPS, keep its dashboard, ping and
   metrics off the public entry points and see each caller's own address.
   Its Service keeps traffic on the node (`externalTrafficPolicy: Local`), so
   ServiceLB hands Traefik the client's IP and not its own: the dashboard
   counts refused sign-ins per caller, and one scanner cannot lock you out.

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   for i in $(seq 60); do kubectl get crd middlewares.traefik.io >/dev/null 2>&1 && break; sleep 5; done
   kubectl create namespace pacto-operator-system --dry-run=client -o yaml | kubectl apply -f -
   kubectl apply -f - <<'EOF'
   apiVersion: traefik.io/v1alpha1
   kind: Middleware
   metadata: {name: https-redirect, namespace: pacto-operator-system}
   spec:
     redirectScheme: {scheme: https, permanent: true}
   ---
   apiVersion: helm.cattle.io/v1
   kind: HelmChartConfig
   metadata: {name: traefik, namespace: kube-system}
   spec:
     valuesContent: |-
       service:
         spec:
           externalTrafficPolicy: Local
       ingressRoute:
         dashboard:
           enabled: false
       ports:
         traefik:
           expose:
             default: false
         metrics:
           expose:
             default: false
   EOF
   ```

13. Install the Pacto chart with the solo profile.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   rm -rf "$S/pacto-operator"
   helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --untar --untardir "$S"
   helm upgrade --install pacto-operator "$S/pacto-operator" -n pacto-operator-system --create-namespace \
     -f "$S/pacto-operator/values-solo.yaml" -f "$S/public.yaml" --set fullnameOverride=pacto-operator \
     --set registry=pacto-zot.pacto-operator-system.svc:5000/pacto --wait --timeout 900s
   ```

14. Wait for the operator, the registry and the dashboard.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   kubectl -n pacto-operator-system rollout status deploy/pacto-operator --timeout=300s
   kubectl -n pacto-operator-system rollout status statefulset/pacto-zot --timeout=300s
   until kubectl -n pacto-operator-system get deploy/pacto-dashboard >/dev/null 2>&1; do sleep 5; done
   kubectl -n pacto-operator-system rollout status deploy/pacto-dashboard --timeout=300s
   ```

15. Issue the dashboard's certificate from Let's Encrypt in the cluster:
   cert-manager answers the HTTP-01 challenge on port 80 and keeps the
   certificate in a Secret, so a restart issues nothing again.

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   for i in $(seq 90); do kubectl get crd clusterissuers.cert-manager.io >/dev/null 2>&1 && break; sleep 10; done
   kubectl wait --for condition=established crd/clusterissuers.cert-manager.io --timeout=60s
   ok=
   for i in $(seq 30); do
     if kubectl apply -f - <<'EOF'
   apiVersion: cert-manager.io/v1
   kind: ClusterIssuer
   metadata: {name: letsencrypt}
   spec:
     acme:
       server: ${acmeServer}
       privateKeySecretRef: {name: letsencrypt-account}
       solvers:
         - http01:
             ingress: {ingressClassName: traefik}
   EOF
     then ok=1; break; fi
     sleep 10
   done
   [ -n "$ok" ] || { echo "cert-manager never took the ClusterIssuer" >&2; exit 1; }
   for i in $(seq 60); do kubectl -n pacto-operator-system get certificate/pacto-dashboard-tls >/dev/null 2>&1 && break; sleep 5; done
   kubectl -n pacto-operator-system wait certificate/pacto-dashboard-tls --for condition=Ready --timeout 600s
   ```

16. Run cloudflared in the cluster with the tunnel's token, so your domain
   reaches the dashboard with no public port and no load balancer.

   ```bash when=domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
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

17. Adopt the settings the release runs with as the installation's first
   declaration, signed by you, through a port-forward to the bundled
   registry.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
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

18. Schedule the nightly backup off the host to a private Object Storage
   bucket in the compartment: the registry's data and, once the Secret
   pacto-backup-db holds the service database's connection URI (key uri),
   a pg_dump of it, kept one per weekday. The VM writes with its own
   instance principal, so no access key exists.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/host.env"
   export KUBECONFIG="$S/kubeconfig"
   kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
   ns=$(oci os ns get --region ${region} --query data --raw-output)
   oci os bucket get --region ${region} --bucket-name ${backupBucket} >/dev/null 2>&1 ||
     oci os bucket create --region ${region} --compartment-id ${compartment} --name ${backupBucket} --public-access-type NoPublicAccess >/dev/null
   # A dynamic group lives in the tenancy: walk up from the compartment.
   t=${compartment}
   for i in 1 2 3 4 5 6 7; do
     [ "${t#ocid1.tenancy.}" = "$t" ] || break
     t=$(oci iam compartment get --compartment-id "$t" --query 'data."compartment-id"' --raw-output)
   done
   rule="ALL {instance.id = '$ID'}"
   dg=$(oci iam dynamic-group list --compartment-id "$t" --name pacto-backup --query 'data[0].id' --raw-output)
   if [ -n "$dg" ]; then
     oci iam dynamic-group update --dynamic-group-id "$dg" --matching-rule "$rule" --force >/dev/null
   else
     oci iam dynamic-group create --compartment-id "$t" --name pacto-backup --matching-rule "$rule" \
       --description "The Pacto host that writes its nightly backup" >/dev/null
   fi
   statements="[\"Allow dynamic-group pacto-backup to read buckets in compartment id ${compartment} where target.bucket.name = '${backupBucket}'\",
     \"Allow dynamic-group pacto-backup to manage objects in compartment id ${compartment} where target.bucket.name = '${backupBucket}'\"]"
   pol=$(oci iam policy list --compartment-id ${compartment} --name pacto-backup --query 'data[0].id' --raw-output)
   if [ -n "$pol" ]; then
     oci iam policy update --policy-id "$pol" --statements "$statements" --force >/dev/null
   else
     oci iam policy create --compartment-id ${compartment} --name pacto-backup --statements "$statements" \
       --description "The Pacto host writes only its backup bucket" >/dev/null
   fi
   kubectl -n pacto-operator-system create configmap pacto-backup --from-literal=OS_NAMESPACE="$ns" \
     --from-literal=BUCKET=${backupBucket} --dry-run=client -o yaml | kubectl apply -f -
   # ponytail: the registry syncs to one prefix (blobs never change, so only
   # new ones upload, one PUT each); prune old blobs by hand if 20 GB fills.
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
                 image: ghcr.io/oracle/oci-cli:20261223
                 command: [sh, -c, 'oci os object sync --auth instance_principal -ns "$OS_NAMESPACE" -bn "$BUCKET" --src-dir /var/lib/registry --prefix registry/ && if [ -f /backup/service.sql ]; then oci os object put --auth instance_principal -ns "$OS_NAMESPACE" -bn "$BUCKET" --file /backup/service.sql --name "service/$(date +%u).sql" --force; fi']
                 envFrom: [{configMapRef: {name: pacto-backup}}]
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

- One A1 VM, pacto (VM.Standard.A1.Flex, 2 OCPUs, 12 GB, a 50 GB boot volume), with a public IPv4 and k3s, in your home region.
- A VCN, pacto, with an internet gateway, a route table, a subnet and a security list: SSH from your address only, and 443 and 80 for everyone when you pass no domain.
- A private Object Storage bucket, pacto-backup by default, and the dynamic group and policy pacto-backup that let the VM write to it.
- In the cluster: the Pacto chart with the solo profile, then cert-manager and a Let's Encrypt certificate for the sslip.io name, or cloudflared for your domain, and the nightly backup CronJob.
- On this machine: ~/.pacto/bootstrap/oracle-<region>, with the VM's SSH key and the cluster's kubeconfig.

## Risks

- Oracle may reclaim an Always Free instance whose 95th-percentile CPU, network and memory stay under 20 % for 7 days.
- A1 capacity can be unavailable in a region (out of host capacity); the launch step tries again for about 15 minutes, then stops with no VM launched, and resumes with --from.
- With no domain, 443 and 80 are open to the internet: every route but sign-in, its callback and the static assets needs sign-in, and 80 only answers the ACME challenge and redirects to HTTPS.
- With no domain, the name comes from sslip.io, which says it is for development only and that a name is lost for good on a takedown notice: pass --input domain= for production.
- The sslip.io name follows the public IP Oracle assigned the VM at launch: it survives a stop and start, and a new VM gets a new name.
- Let's Encrypt issues at most 5 certificates a week for the same name: reinstalling the cluster more often than that leaves the dashboard without one until the week passes.
- Back up off the host: the recipe schedules a nightly backup to a private bucket in the compartment, inside the 20 GB and 50,000 requests a month Always Free gives Object Storage.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- The OCI session expires one hour after its last refresh and lasts 24 hours at most: when a step says it has expired, run oci session authenticate --region <home-region> --profile-name DEFAULT again and resume with --from.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

## Tear down

Removes everything the steps create, found by its name pacto in the
compartment, so it also sweeps what an earlier run left behind. Set REGION
and COMPARTMENT to the inputs you planned with; BUCKET is the backup bucket
(pacto-backup by default). It fails while anything is left.

```bash
S="$HOME/.pacto/bootstrap/oracle-$REGION"
. "$S/oci-login"
c="--compartment-id $COMPARTMENT --region $REGION"
pkill -f "$S/ssh_config" 2>/dev/null || true
for id in $(oci compute instance list $c --display-name pacto --all --raw-output \
    --query 'join(`" "`, data[?"lifecycle-state" != `"TERMINATED"`].id)'); do
  oci compute instance terminate --region "$REGION" --instance-id "$id" --preserve-boot-volume false --force --wait-for-state TERMINATED >/dev/null
done
for vcn in $(oci network vcn list $c --display-name pacto --all --raw-output --query 'join(`" "`, data[].id)'); do
  for id in $(oci network subnet list $c --vcn-id "$vcn" --all --raw-output --query 'join(`" "`, data[].id)'); do
    oci network subnet delete --region "$REGION" --subnet-id "$id" --force --wait-for-state TERMINATED >/dev/null
  done
  for id in $(oci network route-table list $c --vcn-id "$vcn" --display-name pacto --all --raw-output --query 'join(`" "`, data[].id)'); do
    oci network route-table delete --region "$REGION" --rt-id "$id" --force --wait-for-state TERMINATED >/dev/null
  done
  for id in $(oci network internet-gateway list $c --vcn-id "$vcn" --display-name pacto --all --raw-output --query 'join(`" "`, data[].id)'); do
    oci network internet-gateway delete --region "$REGION" --ig-id "$id" --force --wait-for-state TERMINATED >/dev/null
  done
  for id in $(oci network security-list list $c --vcn-id "$vcn" --display-name pacto --all --raw-output --query 'join(`" "`, data[].id)'); do
    oci network security-list delete --region "$REGION" --security-list-id "$id" --force --wait-for-state TERMINATED >/dev/null
  done
  oci network vcn delete --region "$REGION" --vcn-id "$vcn" --force --wait-for-state TERMINATED >/dev/null
done
b="${BUCKET:-pacto-backup}"
if oci os bucket get --region "$REGION" --bucket-name "$b" >/dev/null 2>&1; then
  oci os object bulk-delete --region "$REGION" --bucket-name "$b" --force >/dev/null
  oci os bucket delete --region "$REGION" --bucket-name "$b" --force
fi
for id in $(oci iam policy list --compartment-id "$COMPARTMENT" --name pacto-backup --all --raw-output --query 'join(`" "`, data[].id)'); do
  oci iam policy delete --policy-id "$id" --force
done
t="$COMPARTMENT"
for i in 1 2 3 4 5 6 7; do
  [ "${t#ocid1.tenancy.}" = "$t" ] || break
  t=$(oci iam compartment get --compartment-id "$t" --query 'data."compartment-id"' --raw-output)
done
for id in $(oci iam dynamic-group list --compartment-id "$t" --name pacto-backup --all --raw-output --query 'join(`" "`, data[].id)'); do
  oci iam dynamic-group delete --dynamic-group-id "$id" --force
done
left=$(oci search resource structured-search --region "$REGION" --raw-output \
  --query-text "query all resources where compartmentId = '$COMPARTMENT' && displayName = 'pacto' && lifecycleState != 'TERMINATED' && lifecycleState != 'TERMINATING'" \
  --query 'join(`" "`, data.items[].identifier)')
if [ -n "$left" ]; then
  echo "Still in the compartment: $left" >&2
  exit 1
fi
rm -rf "$S"
```

## Check the setup

```bash
S="$HOME/.pacto/bootstrap/oracle-${region}"
export KUBECONFIG="$S/kubeconfig"
. "$S/hostname.env"
kubectl get --raw /readyz >/dev/null 2>&1 || ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard
kubectl -n pacto-operator-system get cronjob pacto-backup
curl -fsS "https://$HOST/health"
# Sign in within 10 minutes with this link: it reads the fleet as pacto-viewer.
echo "https://$HOST/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
# To act as yourself (propose, approve), run the dashboard on your laptop
# with this kubeconfig instead: pacto dashboard
```

When all three answer, mark the readiness claim `setup-host` done.
