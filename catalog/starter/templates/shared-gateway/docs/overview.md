# shared-gateway

A golden path for a shared gateway: a service that owns one `gateway`
configuration and runs no workload. The routes of other services attach to
it by naming this service in their `gateway` field, so many services share
one entry point and one certificate.

## What a new service starts with

- The `gateway` configuration on the `gateway` interface: class `internal`
  and one `http` listener on port 80 for the host the `hostname` variable
  names. Each environment provisions it through the offering your platform
  map names for the interface there.
- No skeleton and no workload: the gateway is infrastructure only.
- A readiness section of three required checks with `minScore` 80: a valid
  certificate, a dashboard and a runbook.

## Make it public

A public gateway serves HTTPS with a certificate. Add a `certificate`
configuration and point `tls.certificate` at it, then set `class` to
`public` and the listener to `https` on port 443. A public gateway with no
certificate is refused with `PublicGatewayWithoutTLS`. To give it a DNS
name, add a `dns-record` configuration with a `name` and a `type` and no
`target`, and point `dns.record` at it: the adapter points the record at
the gateway's address.

```yaml
configurations:
  - name: gateway
    ref: oci://<registry>/gateway:1.0.0@sha256:<digest>
    configuration: provisioning
    values:
      class: public
      listeners:
        - {protocol: https, port: 443, hostname: edge.apps.example.io}
      tls: {certificate: edge-tls}
      dns: {record: edge-dns}
  - name: edge-tls
    ref: oci://<registry>/certificate:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {host: edge.apps.example.io, issuer: letsencrypt}
  - name: edge-dns
    ref: oci://<registry>/dns-record:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {name: edge.apps.example.io, type: CNAME}
```

## Attach a route

A service attaches a route to the gateway with an `http-route` or
`grpc-route` configuration that names the gateway service in `gateway` and
one of its own interfaces in `interface`. The route's port is that
interface's port. While routes use the gateway, deleting or retiring it is
refused, naming how many routes still use it.
