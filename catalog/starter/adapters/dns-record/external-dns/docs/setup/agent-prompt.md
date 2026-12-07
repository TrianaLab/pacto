Set up the externalDns adapter of the dns-record interface from the Pacto
starter catalog in this installation. Ask which cloud the DNS zone lives
in (AWS, Google Cloud, Azure or another provider) and which domains
services may use, then read
`pacto block get adapter/dns-record-external-dns --setup <provider> --registry <registry>`
and follow its steps. Grant external-dns the zone through federated
identity only; never create or store a static DNS key. Show every command
before you run it and run only the ones I approve. When done, create a TXT
record under one allowed domain, check that it answers and report the
result so the readiness claim `setup-dns-zone` can be marked done.
