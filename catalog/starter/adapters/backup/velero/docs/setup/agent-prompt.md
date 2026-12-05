Set up the velero adapter of the backup interface from the Pacto starter
catalog in this installation. Ask which cloud holds the backup bucket and
which methods the services need, then read
`pacto block get adapter/backup-velero --setup generic --registry <registry>`
and follow its steps. Grant bucket access through workload identity only;
never create or store a static key. Show every command before you run it
and run only the ones I approve. When done, run the check at the end of
the steps and report the result so the readiness claim `setup-velero` can
be marked done.
