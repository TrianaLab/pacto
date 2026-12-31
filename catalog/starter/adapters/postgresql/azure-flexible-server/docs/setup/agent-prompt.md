Set up the azureFlexibleServer adapter of the postgresql interface from the
Pacto starter catalog in this installation. Ask which Azure subscription,
location, resource group, delegated subnet and private DNS zone each
environment uses, then read
`pacto block get adapter/postgresql-azure-flexible-server --setup generic --registry <registry>`
and follow its steps. Use a workload identity for the provider; never write
a client secret into a command line or a file. Show every command before
you run it and run only the ones I approve. When done, run the check at the
end of the steps and report the result so the readiness claim
`setup-azure-subscription` can be marked done.
