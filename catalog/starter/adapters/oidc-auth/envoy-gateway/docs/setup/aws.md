# Set up oidc-auth-envoy-gateway on AWS

The login comes from an Amazon Cognito user pool. The oidc-auth offering
puts it in front of a route through an OpenID Connect app client.

The Gateway (`platform.gateway.install`) must run first. Every route that uses
the login is served at `https://<host>`, and its redirect URL is
`https://<host>/oauth2/callback`.

1. Create the user pool, or reuse the one you have, and an app client with
   a secret:

   ```bash
   POOL_ID=$(aws cognito-idp create-user-pool --pool-name pacto-apps --query UserPool.Id --output text)
   aws cognito-idp create-user-pool-client --user-pool-id "$POOL_ID" --client-name pacto-apps --generate-secret \
     --allowed-o-auth-flows code --allowed-o-auth-scopes openid email profile --allowed-o-auth-flows-user-pool-client \
     --callback-urls https://shop.apps.example.com/oauth2/callback --supported-identity-providers COGNITO
   ```

   Read `CLIENT_ID` and `CLIENT_SECRET` from the answer. The issuer is
   `https://cognito-idp.<region>.amazonaws.com/<pool id>`.

2. Store the client secret in the release namespace and list the provider:

   ```bash
   kubectl create secret generic cognito-oidc -n pacto-operator-system --from-literal=client-secret="$CLIENT_SECRET"
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set-json 'platform.allowed.identityProviders=[{"name":"cognito","issuer":"https://cognito-idp.<region>.amazonaws.com/<pool id>","clientID":"'"$CLIENT_ID"'","clientSecret":{"name":"cognito-oidc","key":"client-secret"},"namespaces":["team-a"]}]'
   ```

   List only the namespaces whose services may use this provider: the
   oidc-auth Composition copies the client secret into those namespaces
   and no other.

## Check the setup

Read the provider's discovery document from inside the cluster:

```bash
kubectl run oidc-check --rm -i --restart=Never --image=curlimages/curl -- -fsS <issuer>/.well-known/openid-configuration
```

When it answers, mark the readiness claim `setup-identity-provider` done.
