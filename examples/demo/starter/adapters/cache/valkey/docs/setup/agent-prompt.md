Set up the valkey adapter of the cache interface from the Pacto starter
catalog in this installation. Ask whether the cluster already runs Flux,
then read
`pacto block get adapter/cache-valkey --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-flux` can be marked done.
