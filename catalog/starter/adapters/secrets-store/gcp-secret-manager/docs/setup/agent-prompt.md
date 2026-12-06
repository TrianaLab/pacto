Set up the gcpSecretManager adapter of the secrets-store interface from
the Pacto starter catalog in this installation, which reads Google Secret
Manager. Read
`pacto block get adapter/secrets-store-gcp-secret-manager --setup generic --registry <registry>`
and follow its steps. Grant backend access through workload identity only;
never create or store a static credential. Show every command before you
run it and run only the ones I approve. When done, run the check at the
end of the steps and report the result so the readiness claim
`setup-external-secrets` can be marked done.
