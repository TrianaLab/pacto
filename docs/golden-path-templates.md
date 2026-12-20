# Golden path variables, sensitive files and upgrades

A golden path can declare the values a new service chooses, names the files
only a person approves and lets the services created from it follow its new
revisions. The [golden paths reference](golden-paths-reference.md) covers
classification, discovery and the creation checklist.

## Template variables

A golden path declares the values a new service chooses in
`template/variables.schema.json`: a closed JSON Schema whose every variable
carries a tier, bounds or an enum, and `x-pacto-renders`, the fields it sets
as `<file>#<JSON pointer>` of a YAML or JSON file of the path:

```json
{"type": "object", "additionalProperties": false, "properties": {
  "replicas": {"type": "integer", "minimum": 1, "maximum": 5, "default": 2,
    "x-pacto-tier": "tunable", "x-pacto-renders": ["deploy/values.yaml#/replicas"]}}}
```

`pacto init --from --variables <file>` and `pacto_create` with `variables`
check the values against it before anything is read: a value outside a
variable is `ParameterOutOfRange`, an unknown one `ParameterNotDeclared` and a
missing required one `ParameterRequired`. A variable with no value takes its
default; one with neither leaves its fields as the path wrote them. The schema
file is not copied into the new service. `pacto block test` renders each
variable at its minimum, default and maximum and fails one that changes no
file. Between two revisions of a path, a variable removed or narrowed, or a
new required one with no default, grades as breaking.

A variable never chooses a language or an offering: one named `language`,
`skeleton`, `offering` or after a configuration the path bundles, or whose
values name a skeleton or a bundled offering, fails `pacto block test` with
`ContractInvalid`. The language is a skeleton and the offering a bundle.

## Languages

A golden path offers the languages a service may start from in
`service.template.skeletons` (pactoVersion `"2.6"`). Each skeleton has an
`id`, a `name` and a `ref`: a folder of the bundle (`skeletons/<id>`), an
`oci://` reference pinned by digest or an `https://` git repository pinned by
a full commit. A tag or a branch is refused.

```yaml
service:
  template:
    ladder: data
    skeletons:
      - {id: go, name: Go, ref: skeletons/go}
      - {id: python, name: Python, ref: skeletons/python}
```

`pacto init --from <ref> --language <id>`,
`pacto block plan golden-path --start golden-path:<ref> --language <id>` and
`pacto_create` with `language` copy that skeleton's files to the service root and leave the other skeletons
out. A path with one skeleton needs no `--language`; a path with several
refuses a create without one and lists the ids. `service.origin.skeleton`
records the pick, and an upgrade merges the same skeleton of the new
revision.

A platform can keep a skeleton outside the golden path: an `oci://`
bundle pinned by digest, or an `https://` git repository pinned by a full
commit (`#<40 hex>`). A create or an upgrade fetches it only from a trusted
publisher. An `oci://` skeleton must be signed by a `role: template` key of
the trust config for its repository. A git commit carries no signature
Pacto reads, so a `role: template` key whose `streams` name the repository
stands behind it. Anything less is refused with
`BlockSignatureUnverified` and nothing is written. A tag, a branch or a
short commit is refused with `ArgumentInvalid`, and so is a path that also
ships `skeletons/<id>` for the same skeleton.

## The ladder its services follow

`service.template.ladder` names the ladder the services created from the
path follow. The platform map stores the assignment as an origin rule, so a
created service's contract never names its ladder. Every environment of the
ladder must offer each offering the path bundles: a create from the path is
refused with `OfferingNotAccepted` at `environments.<env>` for an environment
that does not, and with `NotFound` at `service.template.ladder`, naming the
map's ladders, when the map holds no ladder of that name: a person adds the
ladder to the map, or publishes the path naming one of its ladders. While no
platform map is read, the plan notes `AVAILABILITY_UNCHECKED`, which is
unknown, never a pass.

## Retire and delete

Retiring a golden path is always allowed: the services created from it keep
running. Deleting one is refused with `GoldenPathInUse` while any service's
`service.origin` names a revision of it, and when what uses it could not be
read.

## Sensitive files

A file that changes CI (`.github/workflows/`, `.gitlab-ci.yml`,
`.forgejo/workflows/`, `.gitea/workflows/` and other CI configuration, also
under a skeleton's `skeletons/<id>/` folder), a file a tool runs on clone, open or commit (`.devcontainer/`,
`.vscode/`, `.husky/`, `.envrc`, `.pre-commit-config.yaml`, `.gitmodules`,
`.npmrc`, `.yarnrc` and `.yarnrc.yml`), `CODEOWNERS`, a `Dockerfile` or a
secret reference is sensitive. `pacto init --from` lists them under Sensitive.
When a template key of the trust config verified the golden path's signature
(the starter catalog's publisher or your organization's), the path's own files
are written with no prompt: its trusted publisher reviewed them. Otherwise,
and for a file a plugin returns, they are written only once you confirm at the
prompt or pass `--confirm-sensitive`; without it the creation is refused with
`TemplateFileSensitive` and nothing is written. An
agent's `pacto_create` never confirms one, and a golden-path plan holds them
for a person. The Create service page lists them first, ahead of any other
file. Every path a golden path writes is relative, with no `..`.

## Upgrade to a newer revision

The detail of a service created from an older revision than the newest one
in the view carries `origin.behind`: the version it came from, the newest and
the command that plans the upgrade. It is information, never a compliance
failure. A golden path's detail counts its services per revision in
`byRevision`, and `pacto ci` adds `behind` to the row of a service whose path
has a newer version on the registry.

`pacto block plan golden-path --upgrade-origin --dir <checkout>`, or
`--start upgrade-origin:<ref>` for a given revision, merges the path's change
since the revision `service.origin` records over the service's files and contract and
moves `service.origin` to the new digest. A file both changed in the same
lines, a sensitive file, a file under `.git` and a dependency or
configuration the new revision drops while the service still holds it are
listed as `OriginUpgradeConflict` and left as they are. `pacto block publish` writes the result into the
working tree; Pacto never pushes it.
