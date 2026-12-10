# Connect your CI and add a badge { #connect-your-ci-and-add-a-badge }

Pacto lists every repository it knows from a verified CI publish or from the
`pacto.inferred.yaml` of a service, with what calls Pacto in its CI, its last
CI plan and its services. A repository a declared service names as its source,
with no verified CI publish from it, is an
[adoption gap](glossary.md#adoption-gap).

1. Find the repositories with no CI connected: `pacto fleet repositories
   --no-ci`, `pacto_fleet_entities` with `kind: repository` and `no_ci: true`,
   or the dashboard's Services page, **By repository**.
2. In each one, run `pacto ci init` and commit the caller it writes
   ([Add Pacto to your pipeline](ci.md#add-pacto-to-your-pipeline)). The gap closes
   with its first verified CI publish.
3. Record the last plan. `pacto ci` in plan mode never publishes a run record,
   and `--stats-registry` applies only to `pacto ci --publish`, so the plan
   job writes one file per impacted service, `pacto-run.<service>.json`, and
   a job with push rights to the stats repository publishes them:

    ```bash
    pacto ci --stats-file pacto-run.json --stats-context repository,run-url,ref
    pacto stats publish pacto-run.*.json
    ```

    `pacto fleet repositories --stats-read-registry <repository>` then shows
    each plan's verdict, ref and time; without run records a plan reads
    `unknown`.
4. Opt in to badges: an owner adds `team:<name>`, `dri:<name>` or
   `service:<name>` to `dashboard.badges` in the installation's settings
   block and a person publishes it:
   `pacto block plan settings --registry <registry> --values settings.yaml`,
   then `pacto block publish settings`. The operator applies the signed
   declaration from OCI and restarts the dashboard with it. Removing the
   entry turns them off. A local `pacto dashboard --badges` takes the same
   list.
5. Copy the snippet from the repository's page in the dashboard into your
   README.

## What a badge says

A badge says `checked`, `blocked` or `unknown`, and `unknown` is never green:

- `ci-plan` follows the newest run on a branch or tag, never a pull request,
  that names the repository a verified CI publish attests. It reads unsigned
  run records, so anyone who can push to the stats repository can change it:
  scope its write access per team.
- `match` compares the service's declared dependencies with the calls
  observed; `completeness` shows how much of its contract is described.
- A badge answers from the reader's view. A public README shows it only when
  the dashboard admits anonymous readers (`PACTO_DASHBOARD_ALLOW_ANONYMOUS`);
  a local dashboard answers callers on the same machine only. A service that
  is missing, hidden or not opted in gets the same `404`.
