Set up the agent-sandbox offering of the Pacto starter catalog in this
installation. Ask whether sandboxes run under gVisor or Kata Containers and
which nodes run them, then read
`pacto block get offering/agent-sandbox --setup generic --registry <registry>`
and follow its steps. Show every command before you run it and run only
the ones I approve. When done, run the check at the end of the steps and
report the result so the readiness claim `setup-agent-sandbox-controller`
can be marked done.
