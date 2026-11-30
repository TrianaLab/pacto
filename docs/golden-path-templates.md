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

## Sensitive files

A file that changes CI (`.github/workflows/`, `.gitlab-ci.yml` and other CI
configuration), `CODEOWNERS`, a `Dockerfile` or a secret reference is
sensitive. `pacto init --from` lists them under Sensitive and writes them only
once you confirm at the prompt or pass `--confirm-sensitive`; without it the
creation is refused with `TemplateFileSensitive` and nothing is written. An
agent's `pacto_create` never confirms one, and a golden-path plan holds them
for a person. Every path a golden path writes is relative, with no `..`.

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
lines, a sensitive file and a dependency or configuration the new revision
drops while the service still holds it are listed as `OriginUpgradeConflict`
and left as they are. `pacto block publish` writes the result into the
working tree; Pacto never pushes it.
