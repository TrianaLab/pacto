Set up the model offering of the Pacto starter catalog in this
installation. Ask which models the services may use, whether any runs in
the cluster and where the provider keys live, then read
`pacto block get offering/model --setup generic --registry <registry>`
and follow its steps. Keep provider keys in the secrets-store offering;
never write one into a command line or a file. Show every command before
you run it and run only the ones I approve. When done, run the check at
the end of the steps and report the result so the readiness claim
`setup-ai-gateway` can be marked done.
