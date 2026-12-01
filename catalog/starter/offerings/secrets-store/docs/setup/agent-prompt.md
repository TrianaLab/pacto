Set up the secrets-store offering of the Pacto starter catalog in this
installation. Ask which backend the services use (OpenBao in the cluster,
AWS Secrets Manager, Google Secret Manager or Azure Key Vault), then read
`pacto block get offering/secrets-store --setup generic --registry <registry>`
and follow its steps. Grant backend access through workload identity only;
never create or store a static credential. Show every command before you
run it and run only the ones I approve. When done, run the check at the
end of the steps and report the result so the readiness claim
`setup-external-secrets` can be marked done.
