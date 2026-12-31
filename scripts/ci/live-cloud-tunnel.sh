#!/usr/bin/env bash
# Does the oracle recipe's one manual step for the live-cloud run's domain
# leg, as a person does it in the Cloudflare dashboard: a remotely managed
# tunnel named after the host, its public hostname routed to the dashboard
# Service and its DNS record. The token lands in $RUNNER_TEMP/tunnel/token
# (mode 600) and is masked; delete removes the record and the tunnel.
#
#   live-cloud-tunnel.sh create|delete HOST   (CF_API_TOKEN, CF_ACCOUNT_ID, CF_ZONE_ID set)
set -euo pipefail
op=$1 host=$2
api=https://api.cloudflare.com/client/v4
dir="$RUNNER_TEMP/tunnel"
mkdir -p "$dir"
chmod 700 "$dir"
cf() { # cf METHOD PATH [JSON]: the token goes to curl on stdin, never argv
  printf 'header = "Authorization: Bearer %s"\n' "$CF_API_TOKEN" |
    curl -fsS -K - -X "$1" -H 'Content-Type: application/json' "$api$2" ${3:+--data "$3"}
}
name=${host%%.*}
case $op in
  create)
    id=$(cf POST "/accounts/$CF_ACCOUNT_ID/cfd_tunnel" "{\"name\":\"$name\",\"config_src\":\"cloudflare\"}" | jq -r .result.id)
    cf PUT "/accounts/$CF_ACCOUNT_ID/cfd_tunnel/$id/configurations" \
      "{\"config\":{\"ingress\":[{\"hostname\":\"$host\",\"service\":\"http://pacto-dashboard.pacto-operator-system.svc:3000\"},{\"service\":\"http_status:404\"}]}}" >/dev/null
    cf POST "/zones/$CF_ZONE_ID/dns_records" "{\"type\":\"CNAME\",\"name\":\"$host\",\"content\":\"$id.cfargotunnel.com\",\"proxied\":true}" >/dev/null
    (umask 077; cf GET "/accounts/$CF_ACCOUNT_ID/cfd_tunnel/$id/token" | jq -r .result > "$dir/token")
    echo "::add-mask::$(cat "$dir/token")"
    ;;
  delete)
    for r in $(cf GET "/zones/$CF_ZONE_ID/dns_records?name=$host" | jq -r '.result[].id'); do
      cf DELETE "/zones/$CF_ZONE_ID/dns_records/$r" >/dev/null
    done
    for id in $(cf GET "/accounts/$CF_ACCOUNT_ID/cfd_tunnel?name=$name&is_deleted=false" | jq -r '.result[].id'); do
      cf DELETE "/accounts/$CF_ACCOUNT_ID/cfd_tunnel/$id/connections" >/dev/null || true
      cf DELETE "/accounts/$CF_ACCOUNT_ID/cfd_tunnel/$id" >/dev/null
    done
    ;;
  *) echo "usage: live-cloud-tunnel.sh create|delete HOST" >&2; exit 2 ;;
esac
