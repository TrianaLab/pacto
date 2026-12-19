# Set up dns-record-external-dns on any DNS provider

external-dns supports many DNS providers. Under profile `platform` the Pacto
operator chart refuses static DNS keys, so pick a provider external-dns
reaches through federated identity, or run your own external-dns (or
another DNS controller that reads the route annotation and the
`DNSEndpoint` resource) and leave `platform.externalDNS.install` off.

1. Delegate each allowed domain to a zone at your DNS provider.

2. Grant the external-dns ServiceAccount (`external-dns` in the
   `external-dns` namespace) the right to change records in that zone
   through the provider's workload identity, and note the ServiceAccount
   annotation it needs.

3. Install external-dns through the Pacto operator chart, with the
   provider name external-dns uses:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.externalDNS.install=true --set platform.externalDNS.provider=<provider> \
     --set 'platform.allowed.domains={apps.example.com}' \
     --set-string 'platform.externalDNS.serviceAccountAnnotations.<annotation>=<value>'
   ```

   A provider that reads settings from its environment or its flags gets
   them through `platform.externalDNS.env` and
   `platform.externalDNS.extraArgs`. For example, provider `coredns` reads
   the etcd that serves the zone from `ETCD_URLS`:

   ```bash
   helm upgrade pacto-operator oci://ghcr.io/trianalab/pacto-operator/charts/pacto-operator -n pacto-operator-system --reuse-values \
     --set platform.externalDNS.install=true --set platform.externalDNS.provider=coredns \
     --set 'platform.externalDNS.env[0].name=ETCD_URLS' --set 'platform.externalDNS.env[0].value=http://etcd.dns.svc:2379'
   ```

   Provider `rfc2136` takes its server and zone as flags, such as
   `--set 'platform.externalDNS.extraArgs={--rfc2136-host=dns.example.com,--rfc2136-zone=apps.example.com}'`.
   An environment variable read from a Secret (`valueFrom.secretKeyRef`) is
   a static credential and is refused, as are the flags the chart sets
   itself: provider, sources, domain filters, policy, registry and owner ID.

   With your own external-dns, list the same domains in
   `platform.allowed.domains` and give it the `crd` and `gateway-httproute`
   sources.

## Check the setup

Create a TXT dns-record under the allowed domain and look it up:

```bash
dig +short TXT pacto-check.apps.example.com
```

When the record answers, mark the readiness claim `setup-dns-zone` done.
