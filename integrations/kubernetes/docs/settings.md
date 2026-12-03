# Change Pacto's settings

Pacto's own settings are the chart's values document, and a change to them is
a signed declaration in the registry that the operator applies. You plan the
change, a person signs what only a person may change, and the operator rolls
itself when a key needs a restart.

## Plan a change

Write the whole values document you want, then plan it:

```bash
pacto block plan settings --values settings.yaml --registry ghcr.io/acme \
  --detected k8s:pacto-operator-system/pacto-operator-detected
```

The plan lists the keys that change against the newest declaration in
`<registry>/pacto-settings`, checks every value against the chart's schema
and prints the intent digest. A key the schema marks
`x-pacto-tier: sensitive-person`, such as who is trusted, who approves,
break-glass and which agents may act, reads `SettingNeedsPerson`: an agent
may plan it and only a person publishes it. `pacto block get settings
--detail schema` prints the schema. An agent calls `pacto_block_plan` with
`{"kind": "settings"}` and gets the same plan.

## Publish it

```bash
pacto block publish settings --values settings.yaml --registry ghcr.io/acme \
  --intent sha256:...
```

The publish signs the declaration as you, keyless after a fresh login, or
with `--sign-key`, and pushes it as the next `settings-<n>` tag. A plan that
moved since you reviewed it is refused with `PlanStale`. With `registry` set,
the operator applies the newest declaration that verifies under the
installation's signers to the ConfigMap `<deployment>-settings`, and rolls
its Deployment when a key marked `x-pacto-restart` changed. A declaration
that does not verify, or changes a sensitive key no person signed, is never
applied: the last good one stays and the ConfigMap says why.

## When Argo CD or Flux applies Pacto

When a GitOps tool applies Pacto's own Helm release, `--detected` lets the
plan see it. The plan is then the change as code: the values, the keys it
changes and the Helm, Flux and Argo CD snippets to commit. Publishing it
writes nothing, so Pacto never fights the tool that owns its release.

## History and rollback

`pacto block list --registry ghcr.io/acme --kind settings` lists every
published declaration, newest first. To roll back, plan an earlier one again
with `--start revision:<digest>` and publish that plan: it becomes the next
`settings-<n>`, naming the digest it restores.

The dashboard's Settings page shows the same form, the plan and the code to
commit, and keys that need a second person.
