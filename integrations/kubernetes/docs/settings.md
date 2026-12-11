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

The settings block still wins when a GitOps tool applies Pacto's own Helm
release: Git holds no setting. `--detected` lets the plan see the tool, and
the plan and its publish work as above. The operator applies the newest
verified declaration to the ConfigMap `<deployment>-settings` and pushes its
values to `<registry>/pacto-settings-values:values`, a one-layer OCI artifact
that holds `values.yaml`. Wire the tool once, and every published change
reaches the release with no `helm upgrade`.

Flux reads the ConfigMap, which the operator labels
`reconcile.fluxcd.io/watch: Enabled`, so helm-controller upgrades the release
as soon as a declaration is applied:

```yaml
spec:
  valuesFrom:
    - kind: ConfigMap
      name: pacto-operator-settings
      valuesKey: values.yaml
```

Flux reads `valuesFrom` in the HelmRelease's own namespace, so keep the
HelmRelease in the release namespace.

Argo CD reads the values artifact as a second source of the Application:

```yaml
spec:
  sources:
    - repoURL: oci://ghcr.io/trianalab/charts
      chart: pacto-operator
      targetRevision: <chart version>
      helm:
        valueFiles: [$values/values.yaml]
    - repoURL: oci://ghcr.io/acme/pacto-settings-values
      targetRevision: values
      ref: values
```

The plan's `gitOpsPath` and the ConfigMap's state name the wiring for the
tool that applies the release. A release that `helm` applies by hand takes
the keys the operator applies itself; for the others, such as `profile`, the
state names the `helm upgrade` a person runs.

## History and rollback

`pacto block list --registry ghcr.io/acme --kind settings` lists every
published declaration, newest first. To roll back, plan an earlier one again
with `--start revision:<digest>` and publish that plan: it becomes the next
`settings-<n>`, naming the digest it restores.

The dashboard's Settings page shows the same form, the plan, its code and
keys that need a second person.
