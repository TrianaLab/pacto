# Set up dns-record on any DNS provider

external-dns supports many DNS providers. Under profile `idp` the Pacto
operator chart refuses static DNS keys, so pick a provider external-dns
reaches through federated identity, or run your own external-dns (or
another DNS controller that reads the route annotation and the
`DNSEndpoint` resource) and leave `idp.externalDNS.install` off.

1. Delegate each allowed domain to a zone at your DNS provider.

2. Grant the external-dns ServiceAccount (`external-dns` in the
   `external-dns` namespace) the right to change records in that zone
   through the provider's workload identity, and note the ServiceAccount
   annotation it needs.

3. Install external-dns through the Pacto operator chart, with the
   provider name external-dns uses:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set idp.externalDNS.install=true --set idp.externalDNS.provider=<provider> \
     --set 'idp.allowed.domains={apps.example.com}' \
     --set-string 'idp.externalDNS.serviceAccountAnnotations.<annotation>=<value>'
   ```

   With your own external-dns, list the same domains in
   `idp.allowed.domains` and give it the `crd` and `gateway-httproute`
   sources.

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
