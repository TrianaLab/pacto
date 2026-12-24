Set up the cloudflareR2 adapter of the bucket interface from the Pacto
starter catalog in this installation. Ask which Cloudflare account and
location hint each environment uses, then read
`pacto block get adapter/bucket-cloudflare-r2 --setup generic --registry <registry>`
and follow its steps. I create the Cloudflare API token and its Secret
myself; never ask me for the token, never print it and never write it into
a command line or a file. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-cloudflare-account` can be
marked done.
