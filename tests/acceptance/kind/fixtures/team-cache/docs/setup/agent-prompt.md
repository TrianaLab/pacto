Set up the team-cache offering in this installation. Ask which namespaces
run services that use it, then read
`pacto block get offering/team-cache --setup generic --registry <registry>`
and follow its steps. Generate the access key on the cluster; never print,
store or reuse a key from another installation. Show every command before
you run it and run only the ones I approve. When done, provision one
instance, wait until it is Ready and report the result so the readiness
claim `setup-cache-access` can be marked done.
