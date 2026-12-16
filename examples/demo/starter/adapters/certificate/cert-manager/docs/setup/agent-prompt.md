Set up the certManager adapter of the certificate interface from the Pacto
starter catalog in this installation. Ask which cloud the DNS zone lives
in (AWS, Google Cloud, Azure or another provider), which domains services
may use and the email the ACME account registers, then read
`pacto block get adapter/certificate-cert-manager --setup <provider> --registry <registry>`
and follow its steps. Grant cert-manager the zone through federated
identity only; never create or store a static key. Show every command
before you run it and run only the ones I approve. When done, request one
certificate under an allowed domain, wait until it is Ready and report the
result so the readiness claim `setup-acme-issuer` can be marked done.
