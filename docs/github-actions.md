# GitHub Actions Integration

The `trianalab/pacto` action runs Pacto in GitHub Actions. On a pull request
it plans every service of the repository with `pacto ci` and shows the plan
on the pull request; on a push to the default branch it publishes the changed
services. Its `action.yml` sits at the root of the Pacto repository and ships
with each Pacto release: the action at a release commit installs the CLI of
that release.

---

## Quick start

`pacto ci init` writes this caller to `.github/workflows/pacto.yml`:

```yaml
--8<-- "examples/ci/github/pacto.yml"
```

A release of `pacto` writes its own release commit in place of
`<commit-sha>` and its version in the comment, the form Dependabot rewrites
when it bumps the pin. A development build writes the major tag, such as
`trianalab/pacto@v5`, which moves to every release of that major. See
[Put it in your repository](ci.md) for what the plan shows.

## Jobs and permissions

| Job | Runs when | Runs | Permissions |
| --- | --- | --- | --- |
| `plan` | a pull request | `pacto ci`, then the comment, the check run, the job summary and the plan artifact | `contents: read`, `packages: read`, `pull-requests: write`, `checks: write` |
| `publish` | a push to the default branch | `pacto ci --publish` | `contents: read`, `packages: write`, `id-token: write` |
| `scan` | a `schedule` you add ([scheduled scans](#scheduled-scans)) | `pacto ci scan` | `contents: read`, `packages: write`, `id-token: write` |

The workflow grants nothing (`permissions: {}`) and each job takes only its
own map. An action cannot split permissions between its steps, so the caller
splits them between jobs: a pull-request run never holds `packages: write` or
`id-token: write`. `pull-requests: write` is for the comment and `checks: write`
for the check run; without them the action writes the job summary and
workflow-command annotations, and the plan still gates the job.

Only `publish` and `scan` hold `id-token: write`. GitHub mints the OIDC token
for those jobs, and the Pacto CLI exchanges it with Sigstore for a short-lived
certificate. The certificate names your own workflow, so a Stage trusts the
publisher rule `pacto` derives for your repository.

A pull request from a fork gets a read-only token: the action writes the job
summary and annotations only, and posts no comment.

## Inputs

| Input | Default | Meaning |
| --- | --- | --- |
| `command` | `auto` | `auto` plans on pull requests, publishes on a push to the default branch and scans on a `schedule`; `plan`, `publish`, `scan` (runs `pacto ci scan`, needs `packages: write` and `id-token: write`) or `setup` to install `pacto` only |
| `path` | `.` | root `pacto ci` walks for `pacto.yaml` files |
| `registry` | empty | registry the services publish to, such as `ghcr.io/acme`; empty resolves it from the repository |
| `pacto-version` | empty | release to install; empty installs the release of the action. `latest` is refused |
| `pacto-artifact` | empty | artifact of the same run holding a `pacto` binary, used instead of the download, with a warning |
| `publish` | `true` | with `auto`, publish on a push to the default branch |
| `comment` | `auto` | `auto` comments when a contract changed or something needs a look; `always` or `off` |
| `fail-on` | `blocked` | `blocked` fails the job on exit `1`; `unverified` also on exit `2` |
| `dashboard-url` | empty | dashboard the comment links to; with `scan`, the fleet snapshot that names the versions running anywhere |
| `scan` | `auto` | `auto` installs pinned syft and grype, checked by sha256, when the runner lacks them; `off` installs none. Each contract still decides with `publish.artifacts[].scan` |
| `artifact-name` | `pacto-plan` | artifact that holds the plan JSON |
| `registry-username`, `registry-password` | empty | login for a registry other than GHCR |
| `sign-key`, `sign-key-password` | empty | cosign key to sign with instead of keyless; pass them from secrets |
| `transparency-log` | `true` | with `sign-key`, record the signatures in the transparency log |
| `github-token` | `github.token` | token for the API calls and GHCR |
| `cache` | `true` | keep the OCI bundle cache across runs |

Every download is checked against the release's `checksums.txt`, and
`checksums.txt` against the SLSA provenance the Pacto release workflow
attests (`gh attestation verify`). The action runs on Linux and macOS runners.

Keyless signing records the repository, workflow and commit in the public
Rekor log. A private repository that must not appear there passes a
`sign-key`, or declares `publish.sign` with a private log.

The action outputs `version`, `gate` (`clear`, `blocked` or `unverified`),
`exit-code` (`0`, `1` or `2`) and `plan`, the path of the plan JSON.

## The pull request comment

The action keeps one comment on the pull request and edits it on every push.
It leads with the verdict, then who the change affects, an impact diagram,
what changed in each contract, readiness and compliance, refusals with their
code and next step, and one prompt to fix it with an agent on each service
with something to fix. Compliance reads
`compliant`, `warning`, `noncompliant`, `invalid` or `unknown`, and
`not running` when the fleet knows the changed service and runs it nowhere; a consumer Pacto cannot
verify is marked `?` in the table and the diagram. Each changed service also
names the [vulnerability verdict](vulnerabilities.md) of the published version
it replaces: affected with its open vulnerabilities, not affected as of its
last scan, or unknown with the reason. The links line adds the
dashboard's Audit log once the dashboard serves one. When a fix is
known, an inline suggestion lands on the `pacto.yaml` line. A check run named
Pacto carries the verdict and one annotation per suggestion and refusal.
`pacto ci comment` renders the same comment from the plan JSON, so an agent
reads the facts a person reads.

The comment stays quiet: with no contract change it posts nothing, and a safe
change with nothing to fix shrinks it to one line.

## Commands for your own jobs

`command: setup` installs `pacto` and puts it on `PATH`, verified the same
way. A service that builds with ko, Jib or buildpacks runs `command: setup`,
its build and `command: publish` in a job of its own.

## Scheduled scans

New vulnerabilities appear after a release, so the scans of what runs age. A
scheduled job keeps them younger than a Stage's
[vulnerability gate](vulnerabilities.md#the-stage-gate) allows. It runs
`pacto ci scan` with the publish permissions, rescans the newest and running
versions from their signed SBOMs and attaches the checkout's VEX documents.
`pacto ci init` does not write it; add it beside the caller:

```yaml
on:
  schedule:
    - cron: '17 4 * * *'
permissions: {}
jobs:
  scan:
    runs-on: ubuntu-latest
    permissions: {contents: read, packages: write, id-token: write}
    steps:
      - uses: trianalab/pacto@<commit-sha> # vX.Y.Z
        with:
          command: scan
          dashboard-url: https://pacto.acme.internal
```

`dashboard-url` names the fleet snapshot that lists the versions running
anywhere; without it the job rescans the newest versions only.

## Move from pacto-actions

`TrianaLab/pacto-actions` is archived and gets no new release; use
`trianalab/pacto@v5` on GitHub and the [GitLab template](ci.md#gitlab-cicd)
on GitLab. Its old releases keep working.

| pacto-actions | `trianalab/pacto` |
| --- | --- |
| `uses: TrianaLab/pacto-actions/.github/workflows/ci.yml@<sha>` | the caller `pacto ci init` writes |
| reusable-workflow inputs `path`, `registry`, `pacto-version`, `pacto-artifact`, `publish`, `fail-on`, `transparency-log` | action inputs of the same name |
| `comment: true` | `comment: auto`, the default |
| secrets `registry-username`, `registry-password`, `sign-key`, `sign-key-password` | action inputs of the same name, set from secrets |
| composite `command: ci` or `publish` | `command: plan` or `publish` |
| composite `command: validate`, `diff`, `doc` or `impact` | `command: setup`, then `pacto validate`, `pacto diff`, `pacto doc` or `pacto impact` in a `run:` step |
| `version: latest` | a release version; `latest` is refused |
