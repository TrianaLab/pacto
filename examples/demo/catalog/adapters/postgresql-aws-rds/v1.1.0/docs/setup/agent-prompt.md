Set up the awsRds adapter of the postgresql interface from the Pacto
starter catalog in this installation. Ask which AWS account, region,
subnet group and security groups each environment uses, then read
`pacto block get adapter/postgresql-aws-rds --setup generic --registry <registry>`
and follow its steps. Use a workload identity for the provider; never write
a static key into a command line or a file. Show every command before you
run it and run only the ones I approve. When done, run the check at the
end of the steps and report the result so the readiness claim
`setup-aws-account` can be marked done.
