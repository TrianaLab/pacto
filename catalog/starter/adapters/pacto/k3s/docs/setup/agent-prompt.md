Set up a Pacto installation on one small host from the pacto-k3s recipe of
the Pacto starter catalog. Ask where it runs (oracle for Oracle Cloud
Always Free, hetzner for a paid Hetzner server, aws, gcp or azure for one
8 GB node on credits, generic for a host or a cluster I already have),
then run `pacto bootstrap <target> --input name=value ... --plan plan.json` and show
me the plan, its estimate and its risks. On oracle the domain is optional:
with none the host opens 443 at an sslip.io name, and with one I own in
Cloudflare it opens no port and uses Cloudflare Tunnel. Never run the plan yourself: I run
`pacto bootstrap --apply plan.json` at my terminal. When it is done, run the
check at the end of the setup steps
(`pacto block get adapter/pacto-k3s --setup <target>`) and report the result
so the readiness claim `setup-host` can be marked done.
