# Set up oidc-auth-envoy-gateway on Google Cloud

The login comes from Google accounts through an OAuth client of your Google
Cloud project.

The Gateway (`platform.gateway.install`) must run first. Every route that uses
the login is served at `https://<host>`, and its redirect URL is
`https://<host>/oauth2/callback`.

1. Configure the OAuth consent screen of the project, then create an OAuth
   client ID of type Web application in the Google Cloud console (APIs and
   services, Credentials) with the redirect URL of each route, such as
   `https://shop.apps.example.com/oauth2/callback`. Read `CLIENT_ID` and
   `CLIENT_SECRET` from the answer. The issuer is
   `https://accounts.google.com`.

2. Store the client secret in the release namespace and list the provider:

   ```bash
   kubectl create secret generic google-oidc -n pacto-operator-system --from-literal=client-secret="$CLIENT_SECRET"
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set-json 'platform.allowed.identityProviders=[{"name":"google","issuer":"https://accounts.google.com","clientID":"'"$CLIENT_ID"'","clientSecret":{"name":"google-oidc","key":"client-secret"},"namespaces":["team-a"]}]'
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
