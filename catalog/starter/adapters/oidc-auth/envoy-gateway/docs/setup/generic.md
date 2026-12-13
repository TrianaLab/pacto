# Set up oidc-auth-envoy-gateway on any OpenID Connect provider

The login comes from any OpenID Connect provider, such as Keycloak, Dex,
Okta or Auth0, that serves a discovery document over HTTPS.

The Gateway (`platform.gateway.install`) must run first. Every route that uses
the login is served at `https://<host>`, and its redirect URL is
`https://<host>/oauth2/callback`.

1. Create a confidential client in the provider with the authorization code
   flow, the scopes `openid`, `email` and `profile`, and the redirect URL
   of each route, such as `https://shop.apps.example.com/oauth2/callback`.
   Read `CLIENT_ID` and `CLIENT_SECRET` and note the issuer URL.

2. Store the client secret in the release namespace and list the provider:

   ```bash
   kubectl create secret generic corp-sso-oidc -n pacto-operator-system --from-literal=client-secret="$CLIENT_SECRET"
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set-json 'platform.allowed.identityProviders=[{"name":"corp-sso","issuer":"https://sso.example.com/realms/corp","clientID":"'"$CLIENT_ID"'","clientSecret":{"name":"corp-sso-oidc","key":"client-secret"},"namespaces":["team-a"]}]'
   ```

   List only the namespaces whose services may use this provider: the
   oidc-auth Composition copies the client secret into those namespaces
   and no other.

3. If the provider's TLS certificate is issued by a private certificate
   authority, store that authority's PEM certificate in a ConfigMap in the
   release namespace and name it in the provider's entry:

   ```bash
   kubectl create configmap corp-sso-ca -n pacto-operator-system --from-file=ca.crt=corp-ca.pem
   ```

   Add `"caConfigMapRef":{"name":"corp-sso-ca","key":"ca.crt"}` to the
   entry above. The gateway's proxy then trusts that authority when it
   exchanges the login code for tokens: the Composition writes a Backend
   for the provider and a BackendTLSPolicy that references a copy of the
   certificate, and the chart turns on Envoy Gateway's Backend API. A CA is
   public, so it belongs in a ConfigMap, never in a Secret or in the
   values.

## Check the setup

Read the provider's discovery document from inside the cluster:

```bash
kubectl run oidc-check --rm -i --restart=Never --image=curlimages/curl -- -fsS <issuer>/.well-known/openid-configuration
```

When it answers, mark the readiness claim `setup-identity-provider` done.
