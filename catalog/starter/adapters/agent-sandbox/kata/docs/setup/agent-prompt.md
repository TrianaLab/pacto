Set up the kata adapter of the agent-sandbox interface from the Pacto
starter catalog in this installation. Ask which nodes run sandboxes under
Kata Containers, then read
`pacto block get adapter/agent-sandbox-kata --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-agent-sandbox-controller`
can be marked done.
