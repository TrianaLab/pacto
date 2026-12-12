# Secrets in building blocks

A block is published to OCI, where anyone who reads the registry reads it.
Before a plan is accepted, and again at publish, Pacto scans every file and
value the block carries, with archives opened and SBOMs skipped. The scan
looks for private keys, AWS, Google Cloud and Azure keys, GitHub, GitLab
and Slack tokens, signed JWTs, bearer tokens, kubeconfig credentials,
passwords in connection strings, `.env` lines with a secret-named key and
high-entropy values on secret-named fields. A hit is refused with
`SecretInBlock`, which names the file, the line, the detector and a
fingerprint of the value, never the value itself. Set the value from a
Secret reference (`secretKeyRef`) or an external secret store offering.

The same scan runs as suite check 15, so an import, a catalog copy and the
starter catalog refuse a block that carries a secret. The operator refuses
to apply a declaration or bundle that fails it.

## Accept a false positive

A false positive takes a person's exception, written in the block as
`secret-exceptions.yaml` and published with it:

```yaml
exceptions:
  - file: values.yaml
    fingerprint: sha256:1a3505423dc4
    until: "2026-12-31"   # at most 30 days ahead
    reason: a fixture key that opens nothing
```

An exception covers one file and fingerprint until its last day. A plan it
covers lists `SecretInBlock` among the codes that need a person, and an
agent's publish of that plan is refused.
