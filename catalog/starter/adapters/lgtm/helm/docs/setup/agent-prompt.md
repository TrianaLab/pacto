Set up the helm adapter of the lgtm interface from the Pacto starter
catalog in this installation. Ask whether the cluster already runs
provider-helm, then read
`pacto block get adapter/lgtm-helm --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-provider-helm` can be
marked done.
