# shared-gateway

A golden path for a shared gateway: a service that owns one `gateway`
configuration and runs no workload. The routes of other services attach to
it by naming this service in their `gateway` field, so many services share
one entry point and one certificate.

## What a new service starts with

- The `gateway` configuration on the `gateway` interface: class `public`
  and one `https` listener on port 443 for the host the `hostname` variable
  names, serving the certificate `tls.certificate` names. Each environment
  provisions it through the offering your platform map names for the
  interface there.
- The `gateway-tls` configuration on the `certificate` interface, for the
  same host, signed by the issuer the `issuer` variable names (default
  `public-ca`). A public route through the gateway takes this certificate,
  so it is accepted rather than refused with `PublicRouteWithoutTLS`.
- No skeleton and no workload: the gateway is infrastructure only.
- A readiness section of three required checks with `minScore` 80: a valid
  certificate, a dashboard and a runbook.

## Give it a DNS name

Add a `dns-record` configuration with a `name` and a `type` and no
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
      tls: {certificate: gateway-tls}
      dns: {record: edge-dns}
  - name: edge-dns
    ref: oci://<registry>/dns-record:2.1.0@sha256:<digest>
    configuration: provisioning
    values: {name: edge.apps.example.io, type: CNAME}
```

## Make it internal

An internal gateway serves inside the cluster only: set `class` to
`internal`. Routes through it are internal too.

## Attach a route

A service attaches a route to the gateway with an `http-route` or
`grpc-route` configuration that names the gateway service in `gateway` and
one of its own interfaces in `interface`. The route's port is that
interface's port. While routes use the gateway, deleting or retiring it is
refused, naming how many routes still use it.
