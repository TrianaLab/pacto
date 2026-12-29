Set up the gcpCloudSql adapter of the postgresql interface from the Pacto
starter catalog in this installation. Ask which Google Cloud project,
region and VPC network each environment uses, then read
`pacto block get adapter/postgresql-gcp-cloud-sql --setup generic --registry <registry>`
and follow its steps. Use a workload identity for the provider; never write
a service account key into a command line or a file. Show every command
before you run it and run only the ones I approve. When done, run the check
at the end of the steps and report the result so the readiness claim
`setup-gcp-project` can be marked done.
