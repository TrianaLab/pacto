Set up the cloudnativepg adapter of the postgresql interface from the Pacto
starter catalog in this installation. Read
`pacto block get adapter/postgresql-cloudnativepg --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-cloudnativepg` can be
marked done.
