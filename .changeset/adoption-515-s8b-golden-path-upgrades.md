---
"@pacto/core": minor
---

Golden paths declare template variables in `template/variables.schema.json`, a closed schema whose every variable names the fields it renders into (`x-pacto-renders: [<file>#<JSON pointer>]`). `pacto init --from --variables <file>` and `pacto_create` with `variables` check the values first (`ParameterOutOfRange`, `ParameterNotDeclared`, `ParameterRequired`) and render them into the new service's files. `pacto block test` fails a variable that changes no file, and a variable removed or narrowed between two revisions grades as breaking.

A golden path file that changes CI, `CODEOWNERS`, a `Dockerfile` or a secret reference is sensitive: `pacto init --from` lists it apart and writes it only after a confirmation or `--confirm-sensitive`, an agent's `pacto_create` is refused, and a golden-path plan holds it for a person. The refusal catalog gains `TemplateFileSensitive`.

`pacto block plan golden-path --upgrade-origin` (or `--start upgrade-origin:<ref>`) moves a service to a newer revision of its golden path: the path's change since the revision `service.origin` records is three-way merged over the service's files and contract, and `pacto block publish` writes the result into the working tree. A file both changed in the same lines, a sensitive file and a dependency the new revision drops are listed as `OriginUpgradeConflict`, a new refusal code, and left as they are. A service's fleet detail and `pacto ci` row say when it is behind its golden path, and a golden path's detail counts its services per revision.
