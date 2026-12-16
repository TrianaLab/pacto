Set up the otelCollector adapter of the observability interface from the
Pacto starter catalog in this installation. Ask which backend telemetry
goes to and whether the cluster runs cert-manager, then read
`pacto block get adapter/observability-otel-collector --setup generic --registry <registry>`
and follow its steps. Keep backend tokens in Secrets; never write one into
a command line or a file. Show every command before you run it and run
only the ones I approve. When done, run the check at the end of the steps
and report the result so the readiness claim
`setup-opentelemetry-operator` can be marked done.
