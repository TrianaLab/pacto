# Set up oidc-auth-envoy-gateway on Azure

The login comes from Microsoft Entra ID through an app registration.

The Gateway (`platform.gateway.install`) must run first. Every route that uses
the login is served at `https://<host>`, and its redirect URL is
`https://<host>/oauth2/callback`.

1. Register the app and give it a client secret:

   ```bash
   CLIENT_ID=$(az ad app create --display-name pacto-apps --sign-in-audience AzureADMyOrg \
     --web-redirect-uris https://shop.apps.example.com/oauth2/callback --query appId -o tsv)
   CLIENT_SECRET=$(az ad app credential reset --id "$CLIENT_ID" --display-name pacto --query password -o tsv)
   TENANT_ID=$(az account show --query tenantId -o tsv)
   ```

   The issuer is `https://login.microsoftonline.com/<tenant id>/v2.0`.

2. Store the client secret in the release namespace and list the provider:

   ```bash
   kubectl create secret generic entra-oidc -n pacto-operator-system --from-literal=client-secret="$CLIENT_SECRET"
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set-json 'platform.allowed.identityProviders=[{"name":"entra","issuer":"https://login.microsoftonline.com/<tenant id>/v2.0","clientID":"'"$CLIENT_ID"'","clientSecret":{"name":"entra-oidc","key":"client-secret"},"namespaces":["team-a"]}]'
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
