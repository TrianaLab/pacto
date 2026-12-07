Set up the envoyAiGateway adapter of the model interface from the Pacto
starter catalog in this installation. Ask which provider models the
services may use and where the provider keys live, then read
`pacto block get adapter/model-envoy-ai-gateway --setup generic --registry <registry>`
and follow its steps. Keep provider keys in the secrets-store offering;
never write one into a command line or a file. Show every command before
you run it and run only the ones I approve. When done, run the check at
the end of the steps and report the result so the readiness claim
`setup-ai-gateway` can be marked done.
