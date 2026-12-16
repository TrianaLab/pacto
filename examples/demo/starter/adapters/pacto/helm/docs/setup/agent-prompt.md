Set up the helm adapter of the pacto interface from the Pacto starter
catalog in this installation. Ask whether the cluster already runs Flux
and which cluster the child installation runs in, then read
`pacto block get adapter/pacto-helm --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-flux` can be marked done.
