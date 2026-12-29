# Set up dns-record-external-dns on Cloudflare

external-dns publishes records in a Cloudflare zone. Cloudflare reaches a
zone only through an API token, a static key, and under profile `platform`
the Pacto operator chart refuses static DNS keys. So run your own
external-dns with the token and leave `platform.externalDNS.install` off.
A person creates the token in the Cloudflare dashboard and stores it from
their own terminal. An agent never handles it.

1. Add each allowed domain to Cloudflare as a zone, or delegate a
   subdomain such as `apps.example.com` to it, and note the zone.

2. Create an API token (**My Profile**, **API Tokens**, **Create Token**,
   **Edit zone DNS** template) with **Zone**, **DNS**, Edit on that zone
   only.

3. Store the token in the namespace external-dns runs in:

   ```bash
   kubectl create namespace external-dns
   read -rs CF_TOKEN && kubectl create secret generic cloudflare-dns-token \
     -n external-dns --from-literal=token="$CF_TOKEN" && unset CF_TOKEN
   ```

4. Install external-dns with the provider `cloudflare`, the `crd` and
   `gateway-httproute` sources the dns-record adapter and the routes use,
   and one domain filter per allowed domain:

   ```bash
   helm upgrade --install external-dns oci://registry.k8s.io/external-dns/charts/external-dns \
     --version 1.24.0 -n external-dns \
     --set provider.name=cloudflare --set policy=sync --set txtOwnerId=pacto \
     --set 'sources={crd,gateway-httproute}' --set 'domainFilters={apps.example.com}' \
     --set 'env[0].name=CF_API_TOKEN' \
     --set 'env[0].valueFrom.secretKeyRef.name=cloudflare-dns-token' \
     --set 'env[0].valueFrom.secretKeyRef.key=token'
   ```

   Behind Cloudflare Tunnel, add `--set 'extraArgs={--cloudflare-proxied}'`
   so the records go through Cloudflare's edge.

5. List the same domains in the operator chart, so offerings accept hosts
   under them:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set 'platform.allowed.domains={apps.example.com}'
   ```

## Risks

- The token can change every record of the zone. Scope it to the one zone
  and revoke it in the dashboard when you remove external-dns.
- The DNS zone is free on Cloudflare's free plan. A domain registered
  through Cloudflare is billed by its registrar.

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
