---
"@pacto/core": minor
"@pacto/k8s-module": minor
---

Governed day-2 operations join the operation path (`pacto delivery plan|propose
--type restart|scale-override|rotate-secret|pause|resume|break-glass`, the same
types over MCP). Each type takes a closed set of parameters
(`ParameterNotDeclared`, `ParameterRequired`, `ParameterOutOfRange`) and an
optional idempotency key, so a retry does nothing. An agent only prepares one: a
person approves it. A restart rolls the Stage's workload out again; a
scale-override sets a temporary replica count, records its expiry on the Stage
and is reverted at expiry, and is refused with `ApplierConflict` and the
hand-over snippet while the applier owns `spec.replicas`; a rotate-secret hands
the key of a secrets-store claim to the offering's adapter and never records a
value; a pause refuses every promote, rollback, provision, adopt and release
until a resume. Under profile govern Pacto writes no workload and refuses a
restart or scale-override with the command a person runs; profile platform
grants the workload patch. `break-glass` is the only way to elevate: with
`delivery.breakGlass.enabled`, a person asks for the `view` or `edit` role in a
Stage's namespace for at most `windowMinutes`, another person approves, and the
promoter hands over a token of the chart's `pacto-break-glass-<role>`
ServiceAccount that expires on its own. A gate plan says how many open changes
it would hold now on the steps that reference it, and a settings plan shows
each key the newest declaration sets differently from the deployed Helm
release, with its source and a fix.

A change without a plan, a `kubectl` edit, scale or rollout restart of a
Stage's workload that no operation made, is reported without blocking: the
promoter records it as a witnessed `unplanned-change` operation, whose record
is the Audit log entry, sets `status.unplannedChange` on the Stage (shown by
`pacto delivery history` and `explain`) and emits a `ChangeWithoutPlan` Event.
A hand edit within an hour of a workload operation on the Stage, such as the
command a refused restart hands a person under govern, counts as that plan.
A hand edit in the second the Stage was created cannot be ordered against it,
since both times are whole seconds: it is reported as a possible change without
a plan, with `status.unplannedChange.unknown` naming why, for a person to
decide.
