#!/usr/bin/env bash
# The identity plumbing of the delivery demo (delivery-demo.sh), sourced by
# it, never executed directly: the providers' certificate and the kind config
# that trusts them, Dex and Keycloak in the node, their tokens and the servers
# the demo starts beside them. The delivery acceptance's identity phase runs
# on the declarative runner (scenarios/delivery-identity.yaml).
#
# The cluster trusts two identity providers through structured
# authentication: Dex for people (the dashboard signs them in) and Keycloak for
# agents reaching Pacto's MCP server over HTTP (it supports RFC 8693 token
# exchange). Both map auth_time to userInfo.extra["delivery.pacto.trianalab.io/auth-time"], but
# only for tokens issued to the clients that make a person log in again (azp
# pacto-dashboard or pacto-approve), so client-credentials and exchanged
# tokens, and a kubeconfig login (pacto-cli), never carry it.
#
# One address has to work for three parties: the apiserver (inside the
# control-plane node), the dashboard and MCP servers, and this script's test
# client on the host. So the providers, the dashboard and the MCP server all
# run as containers in the control-plane node's network namespace, and kind
# maps their ports to the host's loopback: https://127.0.0.1:5556/dex is the
# same Dex everywhere.

# mktemp -d makes the directory 0700. Keycloak runs as uid 1000, not the runner's
# uid, so it could not open the import directory and refused to start on CI.
IDP_DIR="$(mktemp -d)"; chmod 755 "$IDP_DIR"
DEX_IMG="ghcr.io/dexidp/dex@sha256:0ae7ade1bdf1c83f7f7ccb1935912ac4c116e3e8ecc7e7503b30bab77e7c896c"
KC_IMG="quay.io/keycloak/keycloak@sha256:9409c59bdfb65dbffa20b11e6f18b8abb9281d480c7ca402f51ed3d5977e6007"
DEX_ISSUER="https://127.0.0.1:5556/dex"
KC_ISSUER="https://127.0.0.1:8443/realms/pacto"
DASH_URL="http://127.0.0.1:3300"
MCP_URL="http://127.0.0.1:8585"
DASH_SECRET="dashboard-secret"
IDP_FIXTURES="$(dirname "${BASH_SOURCE[0]}")/fixtures/identity"
IDP_CONTAINERS=(pacto-e2e-dex pacto-e2e-keycloak pacto-e2e-dashboard pacto-e2e-mcp pacto-e2e-approve)

dump_identity() {
  local c
  for c in "${IDP_CONTAINERS[@]}"; do
    echo "--- logs $c ---"
    docker logs --tail 60 "$c" 2>&1 || true
  done
}

# identity_prepare writes the TLS certificate the providers serve, the
# apiserver's authentication and audit configuration and the kind cluster
# config that mounts them, then prints the kind config path.
identity_prepare() {
  openssl req -x509 -newkey rsa:2048 -nodes -days 2 -keyout "$IDP_DIR/tls.key" -out "$IDP_DIR/tls.crt" \
    -subj /CN=127.0.0.1 -addext "subjectAltName=IP:127.0.0.1,DNS:localhost" >/dev/null 2>&1 \
    || fail "openssl could not make the providers' certificate"
  chmod 644 "$IDP_DIR/tls.key"
  local ca; ca="$(sed 's/^/      /' "$IDP_DIR/tls.crt")"
  {
    echo "apiVersion: apiserver.config.k8s.io/v1"
    echo "kind: AuthenticationConfiguration"
    echo "jwt:"
    for iss in "$DEX_ISSUER" "$KC_ISSUER"; do
      local auds="[pacto-dashboard, pacto-cli]"
      [ "$iss" = "$KC_ISSUER" ] && auds="[pacto-cli]"
      # auth_time is a JSON number and extra values are strings. Only tokens
      # issued to the interactive clients count; a claim-mapping error would
      # fail the whole token, hence the has() guards.
      cat <<YAML
- issuer:
    url: $iss
    audiences: $auds
    audienceMatchPolicy: MatchAny
    certificateAuthority: |
$ca
  claimMappings:
    username: {expression: "'$iss#' + claims.sub"}
    groups: {claim: groups, prefix: ""}
    extra:
    - key: delivery.pacto.trianalab.io/auth-time
      valueExpression: "has(claims.auth_time) && has(claims.azp) && claims.azp in ['pacto-dashboard', 'pacto-approve'] ? string(int(claims.auth_time)) : ''"
YAML
    done
  } > "$IDP_DIR/authn.yaml"
  cp "$IDP_FIXTURES/audit-policy.yaml" "$IDP_DIR/audit-policy.yaml"
  cat > "$IDP_DIR/kind.yaml" <<YAML
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
- role: control-plane
  extraPortMappings:
  - {containerPort: 5556, hostPort: 5556, listenAddress: 127.0.0.1}
  - {containerPort: 8443, hostPort: 8443, listenAddress: 127.0.0.1}
  - {containerPort: 3300, hostPort: 3300, listenAddress: 127.0.0.1}
  - {containerPort: 8585, hostPort: 8585, listenAddress: 127.0.0.1}
  extraMounts:
  - {hostPath: $IDP_DIR, containerPath: /etc/kubernetes/pacto-identity, readOnly: true}
  kubeadmConfigPatches:
  - |
    kind: ClusterConfiguration
    apiServer:
      extraArgs:
        authentication-config: /etc/kubernetes/pacto-identity/authn.yaml
        audit-policy-file: /etc/kubernetes/pacto-identity/audit-policy.yaml
        audit-log-path: /var/log/kubernetes/audit/audit.log
      extraVolumes:
      - {name: pacto-identity, hostPath: /etc/kubernetes/pacto-identity, mountPath: /etc/kubernetes/pacto-identity, readOnly: true, pathType: Directory}
      - {name: audit-log, hostPath: /var/log/kubernetes/audit, mountPath: /var/log/kubernetes/audit, pathType: DirectoryOrCreate}
YAML
  echo "$IDP_DIR/kind.yaml"
}

# in_node NAME IMAGE ARGS... — a container in the control-plane's network
# namespace, the one address every party shares.
in_node() {
  local name="$1"; shift
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" --network "container:${CLUSTER}-control-plane" "$@" >/dev/null
}

# identity_up waits until Dex and Keycloak answer and the apiserver trusts
# both: a token from each authenticates.
identity_up() {
  up() { curl -sf --cacert "$IDP_DIR/tls.crt" "$1/.well-known/openid-configuration" >/dev/null; }
  eventually 60 up "$DEX_ISSUER" || { docker logs pacto-e2e-dex 2>&1 | tail -20; fail "Dex did not start"; }
  eventually 100 up "$KC_ISSUER" || { docker logs pacto-e2e-keycloak 2>&1 | tail -20; fail "Keycloak did not start"; }
  local kc dex
  kc="$(kc_exchange "$(kc_agent_token)")"
  dex="$(dex_token alice)"
  trusted() { # TOKEN ISSUER — the apiserver authenticates TOKEN as ISSUER#sub
    whoami_json "$1" 2>/dev/null | jq -e --arg iss "$2#" '.status.userInfo.username | startswith($iss)' >/dev/null
  }
  # The apiserver reads a provider's keys in the background after it starts.
  eventually 40 trusted "$kc" "$KC_ISSUER" || fail "the apiserver does not trust Keycloak: $(whoami_json "$kc" 2>&1)"
  eventually 40 trusted "$dex" "$DEX_ISSUER" || fail "the apiserver does not trust Dex: $(whoami_json "$dex" 2>&1)"
  pass "Dex and Keycloak are up and the apiserver trusts both"
}

# dex_token USER [SCOPE] — an ID token for the dashboard client. The default
# scope names the CLI client too, so the token has two audiences and Dex sets
# azp; without it Dex sets no azp.
dex_token() {
  oidc token -issuer "$DEX_ISSUER" -client pacto-dashboard -secret "$DASH_SECRET" -redirect "$DASH_URL/auth/callback" \
    -scope "${2:-openid profile groups audience:server:client_id:pacto-cli}" -user "$1@example.com" -password password -jar "$IDP_DIR/jar-$1-token"
}

kc_token() { # -d ... — a Keycloak token-endpoint answer's access token
  curl -sf --cacert "$IDP_DIR/tls.crt" "$KC_ISSUER/protocol/openid-connect/token" "$@" | jq -r .access_token
}
kc_agent_token() { kc_token -u agent-bot:agent-secret -d grant_type=client_credentials; }
# kc_exchange TOKEN — what the MCP server does with a caller's token.
kc_exchange() {
  kc_token -u pacto-mcp:mcp-secret -d grant_type=urn:ietf:params:oauth:grant-type:token-exchange -d subject_token="$1" \
    -d subject_token_type=urn:ietf:params:oauth:token-type:access_token \
    -d requested_token_type=urn:ietf:params:oauth:token-type:access_token -d audience=pacto-cli
}

# oidc ARGS... — the login helper, trusting the providers' certificate.
oidc() { "$OIDC_BIN" "$@" -ca "$IDP_DIR/tls.crt"; }

# as_token TOKEN ARGS... — kubectl with TOKEN as the only credential (the
# admin kubeconfig's client certificate would win over --token).
as_token() {
  local tok="$1" f; shift
  f="$(mktemp "$IDP_DIR/token-kubeconfig.XXXX")"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.server}')", certificate-authority-data: "$(kubectl config view --raw --minify -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')"}}]
users: [{name: u, user: {token: "$tok"}}]
contexts: [{name: c, context: {cluster: kind, user: u}}]
current-context: c
YAML
  KUBECONFIG="$f" kubectl "$@"
}

# Callers may not list CRDs, which kubectl's client-side validation needs, so
# the apiserver validates instead (--validate=false).
whoami_json() { as_token "$1" create --validate=false -o json -f - <<'YAML'
apiVersion: authentication.k8s.io/v1
kind: SelfSubjectReview
YAML
}

# kubeconfig_for TOKEN — the cluster as the node sees it, with TOKEN or with no
# credentials at all. The dashboard and the MCP server hold the dashboard's
# ServiceAccount token to read Pactos and review RBAC, and add callers' tokens
# for everything a caller does.
kubeconfig_for() {
  local f; f="$(mktemp "$IDP_DIR/kubeconfig.XXXX")"
  local user="{}"; [ -n "${1:-}" ] && user="{token: \"$1\"}"
  cat > "$f" <<YAML
apiVersion: v1
kind: Config
clusters: [{name: kind, cluster: {server: "https://127.0.0.1:6443", certificate-authority-data: "$CA"}}]
users: [{name: u, user: $user}]
contexts: [{name: c, context: {cluster: kind, user: u}}]
current-context: c
YAML
  chmod 644 "$f"
  echo "$f"
}

# dash SESSION METHOD PATH [BODY] [CSRF] — a dashboard API call as the browser
# would make it: the session cookie, the dashboard's own Origin and the CSRF
# header. Prints the status line's code, then the body.
dash() {
  local args=(-s -o "$IDP_DIR/body" -w '%{http_code}' -X "$2" -H "Origin: $DASH_URL" -H 'Content-Type: application/json')
  [ -n "$1" ] && args+=(-H "Cookie: __Host-pacto-session=$1")
  [ -n "${5:-}" ] && args+=(-H "X-Pacto-CSRF: $5")
  [ -n "${4:-}" ] && args+=(-d "$4")
  local code; code="$(curl "${args[@]}" "$DASH_URL$3")"
  echo "$code $(cat "$IDP_DIR/body")"
}
# login USER — the session cookie USER's password sign-in to the dashboard sets.
login() { oidc dashboard -dashboard "$DASH_URL" -user "$1@example.com" -password password -jar "$IDP_DIR/jar-$1" "${@:2}"; }

# servers_up — wait for the dashboard and the MCP server in_node started.
dash_up() { curl -sf "$DASH_URL/health" >/dev/null; }
mcp_up() { [ "$(curl -s -o /dev/null -w '%{http_code}' "$MCP_URL/mcp")" = 401 ]; }
servers_up() {
  eventually 40 dash_up || { docker logs pacto-e2e-dashboard 2>&1 | tail; fail "the dashboard did not start"; }
  eventually 40 mcp_up || { docker logs pacto-e2e-mcp 2>&1 | tail; fail "the MCP server did not start"; }
}
