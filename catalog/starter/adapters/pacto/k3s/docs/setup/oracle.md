# Set up pacto-k3s on oracle

One Ampere A1 VM with 2 OCPUs and 12 GB in your Oracle Cloud home region,
inside the Always Free allowance, running k3s and the Pacto chart with the
solo profile. The VM takes nothing from the internet: with no domain, the
Always Free Network Load Balancer is the only public entry, on 443 and on
80 for the Let's Encrypt challenge, and people reach the dashboard at an
sslip.io name derived from its IP, with a certificate issued in the
cluster. With `--input domain=`, a name in a Cloudflare zone you own, there
is no public entry and people reach it through Cloudflare Tunnel. Admin
access goes through OCI Bastion; no port 22 is open to the internet. Every
step that creates something first checks that it stays inside Always Free,
and the recipe sets a quota policy and a budget that hold the compartment
there. The recipe signs in with the OCI CLI's short-lived session and never
asks for an API key; in CI, `--input oidcDomainUrl=` exchanges the job's
GitHub Actions OIDC token for that session instead.

<!--
Commands read on 2026-12-31 from:
- OCI CLI reference: https://docs.oracle.com/en-us/iaas/tools/oci-cli/latest/oci_cli_docs/
- OCI CLI environment variables (OCI_CLI_AUTH): https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/clienvironmentvariables.htm
- Token-based authentication: https://docs.oracle.com/en-us/iaas/Content/API/SDKDocs/clitoken.htm
- Workload identity federation (token exchange for a UPST): https://docs.oracle.com/en-us/iaas/Content/Identity/api-getstarted/json_web_token_exchange.htm
- GitHub Actions OIDC subject claims: https://docs.github.com/en/actions/reference/security/oidc
- Always Free resources: https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
- Public IP addresses: https://docs.oracle.com/en-us/iaas/Content/Network/Tasks/managingpublicIPs.htm
- Network Load Balancer (listeners, backend sets, PROXY protocol v2): https://docs.oracle.com/en-us/iaas/Content/NetworkLoadBalancer/home.htm
- OCI Bastion port forwarding: https://docs.oracle.com/en-us/iaas/Content/Bastion/Tasks/managingsessions.htm
- Compartment quotas (syntax, quota names): https://docs.oracle.com/en-us/iaas/Content/Quotas/Concepts/quota_policy_syntax.htm, https://docs.oracle.com/en-us/iaas/Content/Quotas/Concepts/resourcequotas_topic-Available_Quotas_by_Service.htm
- Budgets and alert rules: https://docs.oracle.com/en-us/iaas/Content/Billing/Concepts/budgetsoverview.htm
- Region subscriptions (the home region): https://docs.oracle.com/en-us/iaas/Content/Identity/regions/managingregions.htm
- Instance principals: https://docs.oracle.com/en-us/iaas/Content/Identity/Tasks/callingservicesfrominstances.htm
- k3s quick start, installation options and Traefik: https://docs.k3s.io/quick-start, https://docs.k3s.io/installation/configuration, https://docs.k3s.io/networking/networking-services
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

5. Check the tools, the session and the compartment, then write the
   free-tier guard that every later step runs before it creates anything,
   and run it for the whole installation. The guard refuses, with exit 78
   and a code that names the limit, unless the region is the tenancy's home
   region (Always Free exists only there) and what the step adds fits the
   Always Free totals still unused in it: 2 A1 OCPUs and 12 GB, 200 GB of
   block storage and one Network Load Balancer. Nothing is created when it
   refuses.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   for tool in oci kubectl helm ssh ssh-keygen curl awk pacto; do
     command -v "$tool" >/dev/null || { echo "install $tool first" >&2; exit 1; }
   done
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   oci iam compartment get --compartment-id ${compartment} --query data.name --raw-output
   cat > "$S/free-tier" <<'EOF'
   # The Always Free totals of the home region, read on 2026-12-31 from
   # https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm
   FREE_A1_OCPUS=2 FREE_A1_GB=12 FREE_BLOCK_GB=200 FREE_NLBS=1
   tenancy_of() {
     t=$1
     for i in 1 2 3 4 5 6 7; do
       [ "${t#ocid1.tenancy.}" = "$t" ] || break
       t=$(oci iam compartment get --compartment-id "$t" --query 'data."compartment-id"' --raw-output)
     done
     printf %s "$t"
   }
   # free_tier OCPUS GB DISK_GB NLBS: what the step is about to add.
   free_tier() {
     home=$(oci iam region-subscription list --tenancy-id "$(tenancy_of ${compartment})" \
       --query 'data[?"is-home-region"]|[0]."region-name"' --raw-output)
     if [ "$home" != "${region}" ]; then
       echo "FreeTierNotHomeRegion: ${region} is not the tenancy's home region ($home), and Always Free A1 VMs and block storage exist only in the home region. Plan again with --input region=$home." >&2
       exit 78
     fi
     q="query instance, bootvolume, volume, networkloadbalancer resources where lifecycleState != 'TERMINATED' && lifecycleState != 'TERMINATING' && lifecycleState != 'DELETED'"
     used=$(for id in $(oci search resource structured-search --region ${region} --query-text "$q" \
         --query 'join(`" "`, data.items[].identifier)' --raw-output); do
       case "$id" in
         ocid1.instance.*) oci compute instance get --region ${region} --instance-id "$id" --raw-output \
           --query 'data.shape == `"VM.Standard.A1.Flex"` && join(`" "`, [`"a1"`, to_string(data."shape-config".ocpus), to_string(data."shape-config"."memory-in-gbs")]) || `"other 0 0"`' ;;
         ocid1.bootvolume.*) oci bv boot-volume get --region ${region} --boot-volume-id "$id" --raw-output \
           --query 'join(`" "`, [`"disk"`, to_string(data."size-in-gbs")])' ;;
         ocid1.volume.*) oci bv volume get --region ${region} --volume-id "$id" --raw-output \
           --query 'join(`" "`, [`"disk"`, to_string(data."size-in-gbs")])' ;;
         ocid1.networkloadbalancer.*) printf nlb ;;
       esac
       echo
     done | awk '$1=="a1"{c+=$2; m+=$3} $1=="disk"{d+=$2} $1=="nlb"{n++} END{printf "%s %s %s %s", c+0, m+0, d+0, n+0}')
     set -- "$1" "$2" "$3" "$4" $used
     if awk -v a="$1" -v b="$2" -v c="$5" -v m="$6" -v o=$FREE_A1_OCPUS -v g=$FREE_A1_GB 'BEGIN{exit !(c + a > o || m + b > g)}'; then
       echo "FreeTierA1InUse: A1 VMs in ${region} already use $5 of the $FREE_A1_OCPUS Always Free OCPUs and $6 of the $FREE_A1_GB GB, and this step adds $1 and $2; Oracle disables A1 VMs past that total. Remove them, or the leftover of an earlier run (the recipe's tear down), then run again." >&2
       exit 78
     fi
     if awk -v a="$3" -v d="$7" -v f=$FREE_BLOCK_GB 'BEGIN{exit !(d + a > f)}'; then
       echo "FreeTierBlockStorage: volumes in ${region} already use $7 of the $FREE_BLOCK_GB GB of Always Free block storage, and this step adds $3 GB." >&2
       exit 78
     fi
     if [ $(($4 + $8)) -gt $FREE_NLBS ]; then
       echo "FreeTierNLBInUse: ${region} already holds $8 Network Load Balancer, and Always Free gives $FREE_NLBS. Remove it, or the leftover of an earlier run, then run again." >&2
       exit 78
     fi
   }
   EOF
   . "$S/free-tier"
   free_tier 2 12 50 0
   ```

6. Unless the tenancy already carries free-tier guardrails you manage
   (`--input existingGuardrails=` names them), set them on the compartment
   before anything is created: a quota policy, pacto-free-tier, that zeroes
   every compute shape but the A1 one, all block storage, Object Storage,
   load balancers, databases and file storage, then allows back exactly the
   Always Free share in the home region; and a budget on the compartment
   that alerts on actual and forecast spend above 0.01 USD, by mail to
   `--input alertEmail=` when you pass one. Each quota name is checked with
   `oci limits definition list` first. Tear down keeps both: they cost
   nothing.

   ```bash when=!existingGuardrails
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   free_tier 0 0 0 0
   t=$(tenancy_of ${compartment})
   for q in compute:standard-a1-core-count compute:standard-a1-memory-count block-storage:total-storage-gb; do
     got=$(oci limits definition list --compartment-id "$t" --service-name "${q%%:*}" --name "${q#*:}" --query 'data[0].name' --raw-output)
     [ "$got" = "${q#*:}" ] || { echo "GuardrailQuotaUnknown: Oracle lists no limit ${q#*:} in ${q%%:*}; no guardrail was set." >&2; exit 78; }
   done
   # Quotas name a compartment by its path; block storage counts per
   # availability domain, so the 200 GB are shared among them.
   path=
   c=${compartment}
   for i in 1 2 3 4 5 6 7; do
     [ "${c#ocid1.tenancy.}" = "$c" ] || break
     n=$(oci iam compartment get --compartment-id "$c" --query data.name --raw-output)
     [[ $n =~ ^[A-Za-z0-9._-]+$ ]] || { echo "GuardrailCompartmentName: the compartment name $n cannot be named in a quota statement" >&2; exit 78; }
     path="$n${path:+:$path}"
     c=$(oci iam compartment get --compartment-id "$c" --query 'data."compartment-id"' --raw-output)
   done
   in="in compartment $path"
   [ -n "$path" ] || in="in tenancy"
   ads=$(oci iam availability-domain list --compartment-id ${compartment} --region ${region} --query 'length(data)' --raw-output)
   at="where request.region = '${region}'"
   statements="[\"zero compute-core quotas $in\", \"set compute-core quota standard-a1-core-count to 2 $in $at\",
     \"zero compute-memory quotas $in\", \"set compute-memory quota standard-a1-memory-count to 12 $in $at\",
     \"zero block-storage quotas $in\", \"set block-storage quota total-storage-gb to $((200 / ads)) $in $at\",
     \"zero object-storage quotas $in\", \"set object-storage quota storage-bytes to 10000000000 $in $at\",
     \"zero load-balancer quotas $in\", \"zero database quotas $in\", \"zero filesystem quotas $in\"]"
   qid=$(oci limits quota list --compartment-id "$t" --name pacto-free-tier --query 'data[0].id' --raw-output)
   if [ -n "$qid" ]; then
     oci limits quota update --quota-id "$qid" --statements "$statements" --force >/dev/null
   else
     oci limits quota create --compartment-id "$t" --name pacto-free-tier --statements "$statements" \
       --description "Pacto: only the Always Free share in the home region" >/dev/null
   fi
   bid=$(oci budgets budget budget list --compartment-id "$t" --display-name pacto-free-tier --query 'data[0].id' --raw-output)
   [ -n "$bid" ] || bid=$(oci budgets budget budget create --compartment-id "$t" --display-name pacto-free-tier --amount 1 \
     --reset-period MONTHLY --target-type COMPARTMENT --targets "[\"${compartment}\"]" \
     --description "Pacto: any spend leaves the free tier" --query data.id --raw-output)
   for kind in ACTUAL FORECAST; do
     [ -z "$(oci budgets budget alert-rule list --budget-id "$bid" --display-name "pacto-$kind" --query 'data[0].id' --raw-output)" ] || continue
     to=()
     [ -z "${alertEmail}" ] || to=(--recipients "${alertEmail}")
     oci budgets budget alert-rule create --budget-id "$bid" --display-name "pacto-$kind" --type "$kind" --threshold 0.01 \
       --threshold-type ABSOLUTE ${to[@]+"${to[@]}"} --message "Spend in the Pacto compartment left the Always Free tier" >/dev/null
   done
   ```

7. Create the network: a VCN, its internet gateway and route, and the
   VM's subnet with a security list that lets nothing in from the
   internet. A VCN named pacto left by an earlier run stops the step: run
   the recipe's tear down first.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   free_tier 0 0 0 0
   left=$(oci network vcn list --compartment-id ${compartment} --region ${region} --display-name pacto --query 'data[0].id' --raw-output)
   [ -z "$left" ] || { echo "PactoLeftover: the VCN pacto of an earlier run is still in the compartment: run the recipe's tear down, then run again." >&2; exit 78; }
   vcn=$(oci network vcn create --compartment-id ${compartment} --region ${region} --cidr-blocks '["10.0.0.0/16"]' \
     --display-name pacto --query data.id --raw-output)
   igw=$(oci network internet-gateway create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" \
     --is-enabled true --display-name pacto --query data.id --raw-output)
   rt=$(oci network route-table create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --route-rules "[{\"destination\":\"0.0.0.0/0\",\"destinationType\":\"CIDR_BLOCK\",\"networkEntityId\":\"$igw\"}]" \
     --query data.id --raw-output)
   sl=$(oci network security-list create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --egress-security-rules '[{"destination":"0.0.0.0/0","protocol":"all"}]' --ingress-security-rules '[]' \
     --query data.id --raw-output)
   subnet=$(oci network subnet create --compartment-id ${compartment} --region ${region} --vcn-id "$vcn" --display-name pacto \
     --cidr-block 10.0.0.0/24 --route-table-id "$rt" --security-list-ids "[\"$sl\"]" --query data.id --raw-output)
   printf '%s=%q\n' VCN "$vcn" RT "$rt" SUBNET "$subnet" SL "$sl" > "$S/oracle.env"
   ```

8. Create the OCI Bastion that every admin connection goes through, in
   the VM's subnet: the VM opens SSH only to the bastion's private
   address, never to the internet. Then write how each later step reaches
   the cluster: a port-forwarding session on the bastion, made again once
   it expires, and an SSH tunnel to the API through it.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   . "$S/oracle.env"
   free_tier 0 0 0 0
   [ -f "$S/id" ] || ssh-keygen -q -t ed25519 -N '' -C pacto-oracle -f "$S/id"
   b=$(oci bastion bastion list --compartment-id ${compartment} --region ${region} --name pacto --bastion-lifecycle-state ACTIVE \
     --query 'data[0].id' --raw-output)
   if [ -z "$b" ]; then
     # Who may open a session is decided by IAM and each session's own key,
     # so the bastion takes connections from any address.
     oci bastion bastion create --bastion-type STANDARD --compartment-id ${compartment} --region ${region} --name pacto \
       --target-subnet-id "$SUBNET" --client-cidr-list '["0.0.0.0/0"]' --max-session-ttl 10800 --wait-for-state SUCCEEDED >/dev/null
     b=$(oci bastion bastion list --compartment-id ${compartment} --region ${region} --name pacto --bastion-lifecycle-state ACTIVE \
       --query 'data[0].id' --raw-output)
   fi
   bip=$(oci bastion bastion get --region ${region} --bastion-id "$b" --query 'data."private-endpoint-ip-address"' --raw-output)
   [[ $bip =~ ^10\.0\.0\.[0-9]{1,3}$ ]] || { echo "the bastion has no private address in the VM's subnet: $bip" >&2; exit 1; }
   oci network security-list update --region ${region} --security-list-id "$SL" --force --ingress-security-rules \
     "[{\"source\":\"$bip/32\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":22,\"max\":22}}}]" >/dev/null
   printf '%s=%q\n' BASTION "$b" BIP "$bip" >> "$S/oracle.env"
   cat > "$S/reach" <<'EOF'
   # Reach the cluster's API on 127.0.0.1:16443 through the bastion.
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   export KUBECONFIG="$S/kubeconfig"
   if ! kubectl get --raw /readyz >/dev/null 2>&1; then
     . "$S/oci-login"
     . "$S/oracle.env"
     . "$S/host.env"
     pkill -f "$S/(ssh_config|known_hosts)" 2>/dev/null || true
     sid=$(oci bastion session list --region ${region} --bastion-id "$BASTION" --display-name pacto --session-lifecycle-state ACTIVE \
       --sort-by timeCreated --sort-order DESC --query 'data[0].id' --raw-output)
     if [ -z "$sid" ]; then
       oci bastion session create-port-forwarding --region ${region} --bastion-id "$BASTION" --display-name pacto \
         --ssh-public-key-file "$S/id.pub" --key-type PUB --target-private-ip "$PRIVATE" --target-port 22 --session-ttl 10800 \
         --wait-for-state SUCCEEDED >/dev/null
       sid=$(oci bastion session list --region ${region} --bastion-id "$BASTION" --display-name pacto --session-lifecycle-state ACTIVE \
         --sort-by timeCreated --sort-order DESC --query 'data[0].id' --raw-output)
     fi
     ssh -i "$S/id" -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o "UserKnownHostsFile=$S/known_hosts.bastion" \
       -fN -o ExitOnForwardFailure=yes -L "16422:$PRIVATE:22" -p 22 "$sid@host.bastion.${region}.oci.oraclecloud.com"
     printf 'Host pacto\n  HostName 127.0.0.1\n  Port 16422\n  HostKeyAlias pacto\n  User ubuntu\n  IdentityFile %s/id\n  IdentitiesOnly yes\n  StrictHostKeyChecking accept-new\n  UserKnownHostsFile %s/known_hosts\n' \
       "$S" "$S" > "$S/ssh_config"
     if [ -s "$S/kubeconfig" ]; then
       ssh -F "$S/ssh_config" -fN -o ExitOnForwardFailure=yes -L 16443:127.0.0.1:6443 pacto
     fi
   fi
   EOF
   ```

9. Without a domain, make the public entry's own subnet, which takes 443
   from everyone and 80 for the Let's Encrypt HTTP-01 challenge and the
   redirect to HTTPS, and let the VM take 80 and 443 only from it. SSH
   stays open to the bastion only.

   ```bash when=!domain
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   . "$S/oracle.env"
   free_tier 0 0 0 1
   c="--compartment-id ${compartment} --region ${region} --vcn-id $VCN"
   psl=$(oci network security-list list $c --display-name pacto-public --query 'data[0].id' --raw-output)
   [ -n "$psl" ] || psl=$(oci network security-list create $c --display-name pacto-public \
     --egress-security-rules '[{"destination":"10.0.0.0/24","protocol":"6"}]' --ingress-security-rules "[
     {\"source\":\"0.0.0.0/0\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":443,\"max\":443}}},
     {\"source\":\"0.0.0.0/0\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":80,\"max\":80}}}]" \
     --query data.id --raw-output)
   psub=$(oci network subnet list $c --display-name pacto-public --query 'data[0].id' --raw-output)
   [ -n "$psub" ] || psub=$(oci network subnet create $c --display-name pacto-public \
     --cidr-block 10.0.1.0/24 --route-table-id "$RT" --security-list-ids "[\"$psl\"]" --query data.id --raw-output)
   oci network security-list update --region ${region} --security-list-id "$SL" --force --ingress-security-rules "[
     {\"source\":\"$BIP/32\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":22,\"max\":22}}},
     {\"source\":\"10.0.1.0/24\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":443,\"max\":443}}},
     {\"source\":\"10.0.1.0/24\",\"protocol\":\"6\",\"tcpOptions\":{\"destinationPortRange\":{\"min\":80,\"max\":80}}}]" >/dev/null
   printf '%s=%q\n' PUBLIC_SUBNET "$psub" >> "$S/oracle.env"
   ```

10. Launch the A1 VM (VM.Standard.A1.Flex, 2 OCPUs, 12 GB, a 50 GB boot
   volume) on Ubuntu 24.04 with an SSH key made for this installation and
   cloud-init installing a pinned k3s release, checked by its SHA-256. Its
   public IP only carries its own outbound traffic: nothing reaches it
   from the internet. A VM named pacto already running is taken as it is,
   so resuming never launches a second one. When the region is out of host
   capacity, the step tries every availability domain up to 5 times,
   waiting 1, 2, 4 and then 8 minutes between tries, then stops with no VM
   launched.

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   . "$S/oracle.env"
   id=$(oci compute instance list --compartment-id ${compartment} --region ${region} --display-name pacto --all --raw-output \
     --query 'data[?"lifecycle-state" != `"TERMINATED"` && "lifecycle-state" != `"TERMINATING"`]|[0].id')
   if [ -z "$id" ]; then
     free_tier 2 12 50 0
     ads=$(oci iam availability-domain list --compartment-id ${compartment} --region ${region} \
       --query 'join(`" "`, data[].name)' --raw-output)
     image=$(oci compute image list --compartment-id ${compartment} --region ${region} --operating-system "Canonical Ubuntu" \
       --operating-system-version "24.04" --shape VM.Standard.A1.Flex --sort-by TIMECREATED --sort-order DESC \
       --query 'data[0].id' --raw-output)
     # The security lists are the boundary. The host firewall lets 80 and
     # 443 in and lets the pod network forward, before k3s starts.
     cat > "$S/cloud-init.yaml" <<'EOF'
   #cloud-config
   package_upgrade: true
   packages: [unattended-upgrades]
   runcmd:
     - iptables -I INPUT 1 -p tcp -m multiport --dports 80,443 -j ACCEPT
     - iptables -I FORWARD 1 -s 10.42.0.0/16 -j ACCEPT
     - iptables -I FORWARD 1 -d 10.42.0.0/16 -j ACCEPT
     - if command -v netfilter-persistent >/dev/null; then netfilter-persistent save; fi
     - cd /root && curl -fsSLo k3s https://github.com/k3s-io/k3s/releases/download/v1.37.4%2Bk3s1/k3s-arm64 && echo "01b36617b995c4f796072a711c52eb82631cb7340e0de07884b80ff6125118f0  k3s" | sha256sum -c - && install -m 755 k3s /usr/local/bin/k3s && curl -fsSLo k3s-install.sh https://raw.githubusercontent.com/k3s-io/k3s/v1.37.4%2Bk3s1/install.sh && echo "ed01f89fd977bf20ac1516bbebf8370bf3ddbaa55dac8aba610956a4c78cc00b  k3s-install.sh" | sha256sum -c - && INSTALL_K3S_SKIP_DOWNLOAD=true INSTALL_K3S_VERSION=v1.37.4+k3s1 sh k3s-install.sh --write-kubeconfig-mode 600
   EOF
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
       echo "Oracle has no A1 capacity in ${region} right now, and no VM was launched. Run again later with --from 10." >&2
       exit 75
     fi
   fi
   oci compute instance get --region ${region} --instance-id "$id" --query 'data."lifecycle-state"' --raw-output | grep -qx RUNNING ||
     oci compute instance action --region ${region} --instance-id "$id" --action START --wait-for-state RUNNING >/dev/null
   vnic=$(oci compute instance list-vnics --instance-id "$id" --region ${region} --query 'data[0].[ "private-ip", "public-ip" ] | join(`" "`, @)' --raw-output)
   set -- $vnic
   printf '%s=%q\n' ID "$id" PRIVATE "$1" VMIP "$2" > "$S/host.env"
   ```

11. Without a domain, put the Always Free Network Load Balancer in front
   of the VM as its only public entry: 443 and 80, passed through to the
   VM with the caller's address in a PROXY protocol v2 header, so the
   dashboard counts refused sign-ins per caller. Its public IP names the
   host.

   ```bash when=!domain
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   . "$S/oracle.env"
   . "$S/host.env"
   nlb=$(oci nlb network-load-balancer list --compartment-id ${compartment} --region ${region} --display-name pacto \
     --lifecycle-state ACTIVE --query 'data.items[0].id' --raw-output)
   if [ -z "$nlb" ]; then
     free_tier 0 0 0 1
     sets=
     listeners=
     for p in 80 443; do
       sets="$sets${sets:+,}\"p$p\":{\"name\":\"p$p\",\"policy\":\"FIVE_TUPLE\",\"isPreserveSource\":false,
         \"healthChecker\":{\"protocol\":\"TCP\",\"port\":$p},\"backends\":[{\"targetId\":\"$ID\",\"port\":$p}]}"
       listeners="$listeners${listeners:+,}\"p$p\":{\"name\":\"p$p\",\"defaultBackendSetName\":\"p$p\",\"port\":$p,\"protocol\":\"TCP\",\"isPpv2Enabled\":true}"
     done
     oci nlb network-load-balancer create --compartment-id ${compartment} --region ${region} --display-name pacto \
       --subnet-id "$PUBLIC_SUBNET" --is-private false --is-preserve-source-destination false \
       --backend-sets "{$sets}" --listeners "{$listeners}" --wait-for-state SUCCEEDED >/dev/null
     nlb=$(oci nlb network-load-balancer list --compartment-id ${compartment} --region ${region} --display-name pacto \
       --lifecycle-state ACTIVE --query 'data.items[0].id' --raw-output)
   fi
   ip=$(oci nlb network-load-balancer get --region ${region} --network-load-balancer-id "$nlb" \
     --query 'data."ip-addresses"[?"is-public"]|[0]."ip-address"' --raw-output)
   [[ $ip =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}$ ]] || { echo "the Network Load Balancer has no public IPv4: $ip" >&2; exit 1; }
   printf '%s=%q\n' IP "$ip" >> "$S/host.env"
   ```

12. Name the host after the public entry's IP through sslip.io, and write
   the chart values that serve the dashboard there with a Let's Encrypt
   certificate.

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/host.env"
   HOST="$(printf %s "$IP" | tr . -).sslip.io"
   printf 'HOST=%q\n' "$HOST" > "$S/hostname.env"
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

13. Name the host after your domain; Cloudflare Tunnel serves it, so the
   chart takes no Ingress.

   ```bash when=domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   printf 'HOST=%q\n' "${domain}" > "$S/hostname.env"
   printf '{}\n' > "$S/public.yaml"
   ```

14. Copy the cluster's kubeconfig through the bastion once k3s answers,
   and reach its API through an SSH tunnel: the API never listens on a
   public port.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
   for i in $(seq 60); do
     ssh -F "$S/ssh_config" -o ConnectTimeout=5 pacto sudo test -s /etc/rancher/k3s/k3s.yaml && break
     sleep 10
   done
   ssh -F "$S/ssh_config" pacto sudo cat /etc/rancher/k3s/k3s.yaml | sed 's#https://127.0.0.1:6443#https://127.0.0.1:16443#' > "$S/kubeconfig"
   chmod 600 "$S/kubeconfig"
   . "$S/reach"
   kubectl wait --for=condition=Ready node --all --timeout=300s
   ```

15. Make Traefik send plain HTTP to HTTPS, keep its dashboard, ping and
   metrics off the public entry points and read each caller's own address
   from the PROXY protocol header the load balancer sends, trusted only
   from inside the VCN and the pod network: the dashboard counts refused
   sign-ins per caller, and one scanner cannot lock you out. Its Service
   keeps traffic on the node (`externalTrafficPolicy: Local`).

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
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
         web:
           proxyProtocol:
             trustedIPs: [10.0.0.0/16, 10.42.0.0/16]
         websecure:
           proxyProtocol:
             trustedIPs: [10.0.0.0/16, 10.42.0.0/16]
         traefik:
           expose:
             default: false
         metrics:
           expose:
             default: false
   EOF
   ```

16. Install the Pacto chart with the solo profile, at the version the
   catalog pins and only when its digest matches the pin.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
   rm -rf "$S/pacto-operator"
   out=$(helm pull oci://ghcr.io/trianalab/pacto/charts/pacto-operator --version 6.6.0 --untar --untardir "$S" 2>&1)
   case "$out" in
     *"Digest: sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68"*) ;;
     *) printf '%s\n' "$out" >&2; echo "refusing to install: the pulled pacto-operator 6.6.0 chart is not sha256:94372d08d795e09e62513f9021ea2ff9debd58df78839c07d91db670536f5a68, the one the catalog pins" >&2; exit 1 ;;
   esac
   helm upgrade --install pacto-operator "$S/pacto-operator" -n pacto-operator-system --create-namespace \
     -f "$S/pacto-operator/values-solo.yaml" -f "$S/public.yaml" --set fullnameOverride=pacto-operator \
     --set registry=pacto-zot.pacto-operator-system.svc:5000/pacto --wait --timeout 900s
   ```

17. Wait for the operator, the registry and the dashboard.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
   kubectl -n pacto-operator-system rollout status deploy/pacto-operator --timeout=300s
   kubectl -n pacto-operator-system rollout status statefulset/pacto-zot --timeout=300s
   until kubectl -n pacto-operator-system get deploy/pacto-dashboard >/dev/null 2>&1; do sleep 5; done
   kubectl -n pacto-operator-system rollout status deploy/pacto-dashboard --timeout=300s
   ```

18. Issue the dashboard's certificate from Let's Encrypt in the cluster:
   cert-manager answers the HTTP-01 challenge on port 80 and keeps the
   certificate in a Secret, so a restart issues nothing again.

   ```bash when=!domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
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

19. Run cloudflared in the cluster with the tunnel's token, so your domain
   reaches the dashboard with no public port and no load balancer.

   ```bash when=domain
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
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

20. Adopt the settings the release runs with as the installation's first
   declaration, signed by you, through a port-forward to the bundled
   registry.

   ```bash
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/reach"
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

21. Schedule the nightly backup off the host to a private Object Storage
   bucket in the compartment: the registry's data and, once the Secret
   pacto-backup-db holds the service database's connection URI (key uri),
   a pg_dump of it, kept one per weekday. The VM writes with its own
   instance principal, so no access key exists. A night that finds the
   bucket past 9 GB uploads nothing and says so, which keeps it inside
   the Object Storage every tenancy gets free (10 GB on a paid account).

   ```bash
   case ${auth} in securityToken) export OCI_CLI_AUTH=security_token ;; *) exit 64 ;; esac
   . "$HOME/.pacto/bootstrap/oracle-${region}/oci-login"
   S="$HOME/.pacto/bootstrap/oracle-${region}"
   . "$S/free-tier"
   . "$S/host.env"
   . "$S/reach"
   free_tier 0 0 0 0
   ns=$(oci os ns get --region ${region} --query data --raw-output)
   oci os bucket get --region ${region} --bucket-name ${backupBucket} >/dev/null 2>&1 ||
     oci os bucket create --region ${region} --compartment-id ${compartment} --name ${backupBucket} --public-access-type NoPublicAccess >/dev/null
   # A dynamic group lives in the tenancy.
   t=$(tenancy_of ${compartment})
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
   # The registry syncs to one prefix (blobs never change, so only new ones
   # upload, one PUT each).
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
                 image: ghcr.io/oracle/oci-cli:20261223@sha256:5ad53f08cbad4a1ea3656b522added41b2db9c9e1ad4cb5aca6823cb30f9c813
                 command:
                   - sh
                   - -c
                   - |
                     size=$(oci os bucket get --auth instance_principal -ns "$OS_NAMESPACE" -bn "$BUCKET" --fields approximateSize --query 'data."approximate-size"' --raw-output)
                     case "$size" in ''|null) size=0 ;; esac
                     if [ "$size" -gt 9000000000 ]; then
                       echo "FreeTierObjectStorage: the bucket $BUCKET holds $size bytes, past the 9 GB this backup keeps under the free Object Storage: nothing uploaded. Delete old registry blobs from it, then the next night uploads again." >&2
                       exit 1
                     fi
                     oci os object sync --auth instance_principal -ns "$OS_NAMESPACE" -bn "$BUCKET" --src-dir /var/lib/registry --prefix registry/
                     if [ -f /backup/service.sql ]; then
                       oci os object put --auth instance_principal -ns "$OS_NAMESPACE" -bn "$BUCKET" --file /backup/service.sql --name "service/$(date +%u).sql" --force
                     fi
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

- One A1 VM, pacto (VM.Standard.A1.Flex, 2 OCPUs, 12 GB, a 50 GB boot volume), with k3s, in your home region. Its ephemeral public IPv4 carries only its own outbound traffic: nothing reaches it from the internet.
- A VCN, pacto, with an internet gateway, a route table, the VM's subnet and its security list: SSH from the bastion only, and 80 and 443 from the load balancer's subnet only.
- An OCI Bastion, pacto, in the VM's subnet, for every admin connection, with port-forwarding sessions that last 3 hours.
- With no domain, the Always Free Network Load Balancer, pacto, with an ephemeral public IPv4 in its own subnet, the only public entry: 443 and 80 for everyone.
- Unless you pass existingGuardrails, the quota policy pacto-free-tier and the budget pacto-free-tier with its two alert rules, in the tenancy; tear down keeps them.
- A private Object Storage bucket, pacto-backup by default, and the dynamic group and policy pacto-backup that let the VM write to it.
- In the cluster: the Pacto chart with the solo profile, then cert-manager and a Let's Encrypt certificate for the sslip.io name, or cloudflared for your domain, and the nightly backup CronJob.
- On this machine: ~/.pacto/bootstrap/oracle-<region>, with the VM's SSH key and the cluster's kubeconfig.

## Risks

- Oracle may reclaim an Always Free instance whose 95th-percentile CPU, network and memory stay under 20 % for 7 days.
- A1 capacity can be unavailable in a region (out of host capacity); the launch step tries again for about 15 minutes, then stops with no VM launched, and resumes with --from.
- With no domain, the load balancer opens 443 and 80 to the internet: every route but sign-in, its callback and the static assets needs sign-in, and 80 only answers the ACME challenge and redirects to HTTPS.
- Each step that creates something refuses with exit 78 outside the home region or past the Always Free totals; the quota policy pacto-free-tier also blocks every other shape, block storage past the free share, Object Storage past 10 GB, load balancers, databases and file storage in the compartment, and a run in it of anything else you meant to pay for.
- With no domain, the name comes from sslip.io, which says it is for development only and that a name is lost for good on a takedown notice: pass --input domain= for production.
- The sslip.io name follows the public IP Oracle assigned the load balancer: it survives a VM restart, and a new load balancer gets a new name.
- Let's Encrypt issues at most 5 certificates a week for the same name: reinstalling the cluster more often than that leaves the dashboard without one until the week passes.
- Back up off the host: the recipe schedules a nightly backup to a private bucket in the compartment, kept under 9 GB, inside the Object Storage Always Free gives every tenancy (10 GB of standard storage on a paid account, 20 GB on a free one) and its 50,000 requests a month; past 9 GB a night uploads nothing and its job fails, naming the limit.
- The nightly backup dumps PostgreSQL only once the Secret pacto-backup-db in pacto-operator-system holds the service database's connection URI under the key uri.
- The OCI session expires one hour after its last refresh and lasts 24 hours at most: when a step says it has expired, run oci session authenticate --region <home-region> --profile-name DEFAULT again and resume with --from.
- A step that fails part way can leave what it already created: check the provider's console before you resume with --from.

## Tear down

Removes everything the steps create, found by its name pacto in the
compartment, so it also sweeps what an earlier run left behind. Set REGION
and COMPARTMENT to the inputs you planned with; BUCKET is the backup bucket
(pacto-backup by default). It fails while anything is left. It keeps the
quota policy and the budget pacto-free-tier, which cost nothing and keep
the compartment inside Always Free; delete them in the console when you no
longer want them.

```bash
S="$HOME/.pacto/bootstrap/oracle-$REGION"
. "$S/oci-login"
c="--compartment-id $COMPARTMENT --region $REGION"
pkill -f "$S/(ssh_config|known_hosts)" 2>/dev/null || true
for id in $(oci compute instance list $c --display-name pacto --all --raw-output \
    --query 'join(`" "`, data[?"lifecycle-state" != `"TERMINATED"`].id)'); do
  oci compute instance terminate --region "$REGION" --instance-id "$id" --preserve-boot-volume false --force --wait-for-state TERMINATED >/dev/null
done
for id in $(oci nlb network-load-balancer list $c --display-name pacto --all --raw-output \
    --query 'join(`" "`, data.items[?"lifecycle-state" != `"DELETED"`].id)'); do
  oci nlb network-load-balancer delete --region "$REGION" --network-load-balancer-id "$id" --force --wait-for-state SUCCEEDED >/dev/null
done
for id in $(oci bastion bastion list $c --name pacto --all --raw-output \
    --query 'join(`" "`, data[?"lifecycle-state" != `"DELETED"`].id)'); do
  oci bastion bastion delete --region "$REGION" --bastion-id "$id" --force --wait-for-state SUCCEEDED >/dev/null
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
  for id in $(oci network security-list list $c --vcn-id "$vcn" --all --raw-output \
      --query 'join(`" "`, data[?starts_with("display-name", `"pacto"`)].id)'); do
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
. "$S/reach"
. "$S/hostname.env"
kubectl -n pacto-operator-system get deploy pacto-operator pacto-dashboard
kubectl -n pacto-operator-system get cronjob pacto-backup
curl -fsS "https://$HOST/health"
# Sign in within 10 minutes with this link: it reads the fleet as pacto-viewer.
echo "https://$HOST/#token=$(kubectl -n pacto-operator-system create token pacto-viewer --audience pacto-dashboard --duration 10m)"
# To act as yourself (propose, approve), run the dashboard on your laptop
# with this kubeconfig instead: pacto dashboard
```

When all three answer, mark the readiness claim `setup-host` done.
