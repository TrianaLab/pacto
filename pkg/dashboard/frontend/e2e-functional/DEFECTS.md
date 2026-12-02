# Open product defects found by the M12b checks (#600)

Found on feat/600-dashboard at 07ce30f63 (the rich WASM demo, `make -C examples/demo build`). The checks run them as
expected failures: journeys through `known('<id>', ...)` in `journeys/lib.ts`, the crawler through
`known-defects.yaml`. Fixing a defect turns its check green with a "fixed" note; then delete its row here, its
`known-defects.yaml` entry and the `known()` wrapper. Ids are never reused.

| id | area | defect | found by |
|----|------|--------|----------|
| D-01 | offerings | The offering request form's "For service" field suggests nothing for a prefix. The mockup's combobox lists matching services (`pa` gives payments-*). | crawl offering-create `input[name=svc]`; UC-OFFER-REQUEST happy |
| D-02 | offerings | The offering's parameter values are `disabled` on the request form, so they cannot be edited. A value out of range cannot be refused at its field. The mockup edits `sz.<env>` and `backupRetentionDays.<env>`. | crawl offering-create (fields missing); UC-OFFER-REQUEST happy and edge |
| D-03 | offerings | Request steps 2 to 6 (contract change, impact, publish) show "arrives with the platform builder's plan" (510-S10). The request has no plan preview. | UC-OFFER-REQUEST happy |
| D-04 | offerings | The offering's ⋯ menu > Delete offering (and Retire offering) does nothing: no confirm, no impact, no toast. | UC-OFFER-AUTHOR edge |
| D-08 | services | Restart, Scale and Rotate secret have no delivery operation type, so their dialogs ask for their fields (replicas, revert time, reason, restarting consumers) but plan nothing; break-glass is the CLI-only override. Pause, Resume and Restore plan and propose on the Stage. New operation types need the operator to execute them, and this plan makes no Go change in integrations/kubernetes. Scale's replicas range is not read: a contract declares no scaling range and Pacto reads no namespace quota, so the Replicas hint differs from the mockup's. An inferred service's consumers are not counted (the demo's legacy-billing has no dependents and no incoming relationships), so Rotate secret reads "Restart the consumers". | crawl service, service-inferred, service-declare; UC-DAY2-OP edge |
| D-24 | declare | The plan proposes owner.team (team label or catalog) and service.domain (catalog) with their own Accept toggles, and the engine, CLI and MCP accept them. What still fails is the crawler key: names() reads every link in the document, and on the mockup the hidden Home view's `#/?group=team` and `#/?group=domain` links turn `Accept owner.team` into `Accept *.*` and `Accept service.domain` into `Accept service.*`. The build does not keep Home in the DOM, so both read `Accept *`. Clearing it needs names() scoped to the visible view and mock-controls.json recorded again. | crawl service-declare |
| D-13 | contracts | The contract page has no section pagers ("‹ keys", "keys ›", "‹ environments", "environments ›"). | UC-CONTRACT edge |
| D-14 | repositories | `#/repositories/<repo>` is an "arrives with the repository catalog" stub for every repository, known or not (508-S9 is not ported). There are no badges, no "Turn badges off" and no not-found answer. | UC-REPO-BADGE happy and edge |
| D-15 | security | `#/vulnerabilities/<id>` is an "arrives with the security lens" stub for every advisory (515-S15 is not ported). There is no "Who does it affect", no "Plan the upgrade" and no not-found answer. | UC-SECURITY-LENS happy and edge |
| D-16 | build | Build > Environments cannot be edited. "Move earlier/later" are disabled. The environment dialogs, "Add an environment to <ladder>", "Group targets by", "Services that follow it" and the new-environment fields (Name, Runs on, Value) are missing. | crawl build-envs; UC-ENVIRONMENTS edge |
| D-17 | build | Build > Registry: "Remove imported catalog" cannot be clicked or opens nothing. | UC-SHARE-CATALOG edge |
| D-18 | welcome | First run has no "Use Production gate" choice. | UC-WELCOME edge |
| D-20 | settings | Settings is an "arrives with the declarative platform update" stub. There is no guided form, no "Find a setting" and no agent-access form (Agent identity, Scope, Level, For, Reason). | crawl settings; UC-SETTINGS happy |
| D-25 | glossary | `#/glossary` says "This page is not on the new dashboard yet". | UC-GLOSSARY happy |
| D-26 | build | `#/build?mode=code` shows no YAML ("Blocks arrive with the platform builder"). The mockup has an editable "Platform map declarations, YAML". | crawl build-code; UC-ENVIRONMENTS happy |
| D-30 | contracts | `?compare=a..b` on the contract page is ignored: the page draws the current revision without a "What changed from a to b" section. | UC-CONTRACT happy |
| D-31 | detail pages | Problem marks (the ▲ ? ✕ "explain cause" glyphs in the focus diagram, the strip4 dimensions and the headline) do nothing. On the mockup they open the drill or the explanation. Seen on service, contract, revision, compare, cluster, external, golden-path, offering, owner, source and stage. | crawl |
| D-32 | search | The top search box (`#q`) suggests nothing for a prefix on Home, every Home variant, Me and the Fleet map. The mockup lists matches. | crawl |
| D-33 | contracts | The revision pickers (`input[name=a]`, `input[name=b]`) on contract and revision, and "Service or service@version" on Changes, suggest nothing. | crawl |
| D-34 | home | Svelte `each_key_duplicate` page error on Home, its variants (team, cluster, security, externals, drill), Me and the Fleet map. | crawl (route:pageerror) |
| D-35 | home | With a drill open (`#/?drill=...`), the Home controls (Showing, group and lens toggles, Only problems, the map's Groups/Services/Names/Details, the Waiting-for-you actions) sit under the fixed top bar and cannot be clicked, even scrolled to the centre. The same controls are clickable on the mockup with its drill open. | crawl home-drill |
| D-36 | home | A click on the centre of the fleet map canvas selects nothing. On the mockup the same click selects the node under it, which suggests the map draws less than the mockup. | crawl (canvas) |
| D-37 | lists | On Audit log and Run records, a pointer click on the pager's "Next page" never lands (Playwright's actionability wait never settles). The page responds to a dispatched click. | UC-AUDIT edge, UC-METRICS edge (annotation) |
| D-38 | contracts | The version-history filters (Signed by, the range slider, "j" jump and "Only breaking and …") are missing on contract, revision and compare. | crawl |
| D-40 | domains | The domain page links to `#/domains/Domain%20unknown`, which is not found. | crawl (link target) |
| D-41 | sources | The source page links to `#/services/k8s-production-mesh` (a source id used as a service name), which is not found. | crawl (link target) |
| D-42 | offerings | On `#/offerings/<inferred>?accept=1` the page header's Agent prompt and the "What a consumer may set" fold cannot be clicked: the header covers them. The mockup's accept view keeps them reachable. | crawl offering-accept |
