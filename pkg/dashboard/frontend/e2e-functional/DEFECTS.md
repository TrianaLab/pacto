# Open product defects found by the M12b checks (#600)

Found on feat/600-dashboard at 07ce30f63, re-run and split per assertion on 2026-12-02 after merging feat/600-dashboard at 480e98297 (the rich WASM demo, `make -C examples/demo build`). The checks run them as
expected failures: journeys through `known('<id>', ...)` in `journeys/lib.ts`, the crawler through
`known-defects.yaml` (`crawler:` for crawler failures, `asymmetry:` for the controls `asym.mjs` finds the mockup and the real build do not share; its list is `.out/asymmetry.txt`). Fixing a defect turns its check green with a "fixed" note; then delete its row here, its
`known-defects.yaml` entry and the `known()` wrapper. Ids are never reused. A row is one missing control or behaviour; a coarse finding is split into `D-nn.k` rows, one per check, so a partial fix turns exactly its own checks green. `gate.mjs` fails on a known() or known-defects.yaml id with no row here, and on a row nothing checks.

| id | area | defect | found by |
|----|------|--------|----------|
| D-02.3 | offerings | A parameter value out of its range is not refused at its field with a code. | UC-OFFER-REQUEST edge |
| D-04.1 | offerings | The offering's ⋯ menu > Delete offering opens no confirm. | UC-OFFER-AUTHOR edge |
| D-04.2 | offerings | Delete offering shows no impact (consumers, refusal) before it acts. | UC-OFFER-AUTHOR edge |
| D-08.2 | services | Scale, Restore and break-glass dialogs have no impact line naming what happens to the consumers. | gaps UC-DAY2-OP happy x5 |
| D-08.3 | services | Day-2 dialogs do not say who may run the operation (operation policy) and at which level. | gaps UC-DAY2-OP happy x5 |
| D-08.4 | services | Day-2 dialogs say "does not run this operation yet": Request approval does not plan the operation. No write path. | gaps UC-DAY2-OP happy x5; UC-DAY2-OP edge |
| D-08.5 | services | Scale has no Replicas field bounded by the contract's replica range. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.6 | services | Scale has no "Reverts after" select (1h, 4h, 24h). | crawl service*; gaps UC-DAY2-OP edge |
| D-08.10 | services | Restore has no Snapshot select. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.13 | services | Break-glass has no "For" duration select (15 min, 1 hour, 4 hours). | crawl service*; gaps UC-BREAK-GLASS edge |
| D-10.3 | services | The Delete claim confirm cannot be cancelled (no confirm). | UC-SERVICE-LIFECYCLE edge; gaps |
| D-14.1 | repositories | `#/repositories/<repo>` is an "arrives with the repository catalog" stub (508-S9 not ported). | UC-REPO-BADGE happy; gaps |
| D-14.2 | repositories | The repository page has no "CI connection" fold with the workflow snippet. | gaps UC-REPO-BADGE happy |
| D-14.3 | repositories | The repository page has no "Publish and CI runs" list with its pager. | gaps UC-REPO-BADGE happy |
| D-14.4 | repositories | The repository page has no Badges fold with "Turn badges off/on". | UC-REPO-BADGE happy; gaps |
| D-14.5 | repositories | The repository page has no "Copy <url>" control. | gaps UC-REPO-BADGE happy |
| D-14.6 | repositories | An unknown repository draws the stub instead of a not-found answer. | UC-REPO-BADGE edge; gaps |
| D-15.2 | security | The security lens has no "N critical advisory affects N services" link to the advisory. | gaps UC-SECURITY-LENS happy |
| D-15.3 | security | `#/vulnerabilities/<id>` is an "arrives with the security lens" stub (515-S15 not ported). | UC-SECURITY-LENS happy; gaps |
| D-15.4 | security | The advisory page does not list the affected services with their verdicts (VulnerabilityBlocksPromotion, SbomMissing). | UC-SECURITY-LENS happy; gaps |
| D-15.5 | security | The advisory page has no "Plan the upgrade" link. | UC-SECURITY-LENS happy; gaps |
| D-15.6 | security | The advisory page has no "Record a VEX statement" link. | gaps UC-SECURITY-LENS happy |
| D-15.7 | security | The advisory page has no "Add an exception" link. | gaps UC-SECURITY-LENS happy |
| D-15.8 | security | The advisory page has no "Notify N owners" action. | gaps UC-SECURITY-LENS happy |
| D-15.9 | security | An unknown advisory draws the stub instead of a not-found answer. | UC-SECURITY-LENS edge; gaps |
| D-15.10 | security | The advisory page has no "Search / table view" of the affected services. | asym vulnerability |
| D-16.4 | build | Build > Environments: no "Add an environment to <ladder>" select. | crawl build-envs; gaps |
| D-16.6 | build | Build > Environments: the new environment has no "Runs on" selector field. | crawl build-envs; gaps |
| D-16.7 | build | Build > Environments: no "Services that follow it" rule select per ladder. | crawl build-envs; gaps |
| D-16.8 | build | Build > Environments: no rule Value field (domain/team/label =). | crawl build-envs; gaps |
| D-16.9 | build | Build > Environments: no "Group targets by the cluster label" select. | crawl build-envs; gaps |
| D-16.11 | build | Build > Environments: "Delete ladder" is missing or not refused with LadderInUse while services follow it. | crawl build-envs; gaps |
| D-16.12 | build | Build > Environments: the "Gate into <env>: <gate>" markers are missing or open nothing. | crawl build-envs; gaps |
| D-16.13 | build | Build > Environments: "Why <env>?" opens no drawer with "Find a target or environment in <env>". | crawl build-envs; gaps |
| D-16.15 | build | Build > Environments has no proposed-ladder link ("perf: proposed", the open ladder decision). | asym build-envs |
| D-16.16 | build | Build > Environments: "{ } Code" navigates away instead of opening the Code dialog the other pages open. | asym build-envs (mockup dom+focus, real nav) |
| D-17.1 | build | Build > Registry: "Remove imported catalog" cannot be clicked or opens nothing. | UC-SHARE-CATALOG edge; gaps |
| D-17.2 | build | Remove imported catalog does not list the blocks from it in use. | gaps UC-SHARE-CATALOG edge |
| D-17.3 | build | Remove imported catalog is not refused with CatalogInUse while its blocks are in use. | gaps UC-SHARE-CATALOG edge |
| D-20.1 | settings | Settings has no "Find a setting" filter. | crawl settings; UC-SETTINGS happy; gaps |
| D-20.2 | settings | Settings does not group its settings ("N settings in N groups"). | gaps UC-SETTINGS happy |
| D-20.3 | settings | Settings has no editable Level setting. | crawl settings; gaps |
| D-20.4 | settings | Settings has no editable Scope setting. | crawl settings; gaps |
| D-20.5 | settings | Settings has no Form / Code / Schema switch. | crawl settings; gaps |
| D-20.6 | settings | Settings has no History overlay ("version N is current"). | crawl settings; gaps |
| D-20.7 | settings | "Reset overrides to default" opens no confirm. | crawl settings; gaps |
| D-20.8 | settings | "Expose the dashboard" opens no overlay about the login it needs. | crawl settings; gaps |
| D-20.9 | settings | Export as chart: "Download the chart" downloads nothing. | crawl settings; gaps |
| D-20.10 | settings | Agent access: "Revoke <scope>" opens no confirm. | crawl settings; gaps |
| D-20.11 | settings | Agent access: "+ New agent access" goes nowhere. | crawl settings; gaps |
| D-20.12 | settings | Break-glass in Settings: no "Agent identity" select. | crawl settings; gaps |
| D-20.13 | settings | Break-glass in Settings: no "For" duration select. | crawl settings; gaps |
| D-20.14 | settings | Break-glass in Settings: no Reason field. | crawl settings; gaps |
| D-20.15 | settings | Break-glass in Settings: no "Request break-glass" button. | crawl settings; gaps |
| D-20.16 | settings | Settings lists no open break-glass grants. | gaps UC-SETTINGS edge |
| D-20.17 | settings | Settings has no audit log of the installation settings. | gaps UC-SETTINGS edge |
| D-20.18 | settings | Settings header links are missing: "Reference" (schema docs), "See the page as a reader", "With Argo CD". | asym settings |
| D-20.19 | settings | Settings has no "{ } Code" view. | asym settings |
| D-20.20 | settings | Export as chart has no target choice (Download a folder / Push to an OCI repository). | asym settings toggle:xp-to |
| D-31.5 | detail pages | The problem marks (▲ ? ✕ "explain cause") on cluster are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.6 | detail pages | The problem marks (▲ ? ✕ "explain cause") on external are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.7 | detail pages | The problem marks (▲ ? ✕ "explain cause") on golden-path are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.8 | detail pages | The problem marks (▲ ? ✕ "explain cause") on offering are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.10 | detail pages | The problem marks (▲ ? ✕ "explain cause") on domain are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.11 | detail pages | The problem marks (▲ ? ✕ "explain cause") on person are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.12 | detail pages | The target page draws no problem mark on the demo: its payments-service target is compliant with no finding. A target that is not compliant marks its state word, which opens its service's findings in the drill; the demo needs a target with a finding. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.13 | detail pages | The problem marks (▲ ? ✕ "explain cause") on repository are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.14 | detail pages | The inferred page draws no problem mark on the demo: legacy-billing has no range kept unknown. A range kept unknown is a mark that opens the gap drill; the demo needs an inferred service with an unproposed range. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.15 | delivery | The Delivery map (Delivery, Stages, Autonomy) draws no problem marks on its environments. | asym delivery* |
| D-40 | domains | The domain page links to `#/domains/Domain%20unknown`, which is not found. | crawl (link target) |
| D-41 | sources | The source page links to `#/services/k8s-production-mesh` (a source id used as a service name), which is not found. | crawl (link target) |
| D-42 | offerings | On `#/offerings/<inferred>?accept=1` the page header's Agent prompt and the "What a consumer may set" fold cannot be clicked: the header covers them. The mockup's accept view keeps them reachable. | crawl offering-accept |
| D-43.1 | build | The Build map: dragging a gate from the Gates palette onto a line attaches nothing. | gaps UC-BUILD-WRITE happy |
| D-43.2 | build | The Build map: a selected line offers no "+ Add gate" (the keyboard path for the drag). | gaps UC-BUILD-WRITE happy |
| D-43.3 | build | Create an offering (`#/build/new?goal=offer`) never calls /api/block/plan or reaches an enabled Publish. | gaps UC-BUILD-WRITE edge |
| D-43.4 | build | Create a golden path (`goal=gp`) never calls /api/block/plan or reaches an enabled Publish. | gaps UC-BUILD-WRITE edge |
| D-43.5 | build | Create an environment (`goal=env`) never calls /api/block/plan or reaches an enabled Publish. | gaps UC-BUILD-WRITE edge |
| D-43.6 | build | Create a ladder (`goal=ladder`) never calls /api/block/plan or reaches an enabled Publish. | gaps UC-BUILD-WRITE edge |
| D-43.7 | build | Create a gate (`goal=gate`) never calls /api/block/plan or reaches an enabled Publish. | gaps UC-BUILD-WRITE edge |
| D-44 | home | The Repositories fold on Home, every Home variant and Me is an "arrive with 508-S9" stub; the mockup's "Repositories N publish contracts; CI status" and its "Connect them so every push is checked before it merges" link are missing. Waits on 508-S9 (the repository kind), which M10c step 1 merges into feat/600-dashboard; this branch has no repository read to fill it from. | asym home* |
| D-82.1 | delivery | No ladder gate names its readiness minimum (the mockup's "readiness 70"): the minimum is each contract's readiness.minScore, and the environments read (delivery_ladders.go stageGates) does not read the contracts of a step's Stages, so the gate says only "readiness". Needs that server read. | asym delivery*, build-envs |
| D-82.2 | delivery | No vulnerabilities gate on the ladders: waits on 515-S15 (the vulnerability gate and the scans it reads). | asym delivery*, build-envs |
| D-82.3 | delivery | No waves gate on the ladders: the promoter has no wave gate type (a step's gates are check, impact, readiness, person, verify and soak) and no story designs one. | asym delivery*, build-envs |
| D-82.4 | delivery | No error-budget marker on the ladders: a budget gate needs an applier that splits traffic and an observability source for the budget; no story designs either. | asym delivery*, build-envs |
| D-64 | clusters | Blocked on demo data: the "Coverage by kind of evidence" fold now names the kinds of evidence the cluster's sources report (workloads, edges, traces, egress, evidence, catalog), but the demo's cluster is reported by a target snapshot only, so it reads "evidence" where the mockup's lists six. | asym cluster |
| D-65 | detail pages | The repository page (508-S9 stub), Settings (main chain) and the metrics run records (their "Copy <digest>" rows) draw no clickable record rows. The entity Audit log sections (cluster, golden path, golden paths, offering, offerings, source) draw their newest object's chain. | asym (missing <data rows>) |
| D-66 | clusters | Blocked on demo data: the Audit log chain draws a "subject hidden by the filters: it exists; clear a filter" ghost (the Audit log Chain view shows it under an action filter), but no referrer in the demo cluster's newest chain has its subject outside the read. | asym cluster |
| D-67 | owners | The owner page's Repositories fold says "unknown" where the mockup counts the team's repositories (the repository kind arrives with 508-S9), and its "Offerings it uses" summary names the demo's offerings where the mockup names its own. | asym owner |
| D-68 | owners | The owner page shows no inline decision on the demo: no held change waits on payments-team (a waiting change shows Approve or Confirm placement with Details, unit-tested). | asym owner |
| D-70 | owners | The owner page has no "Details" link on the demo (it comes with a waiting decision, D-68) and no "Docs" link: the demo team declares no docs contact. | asym owner |
| D-73 | services | The service page's Security fold says "Unknown: no SBOM" where the mockup summarises the SBOM: the demo's payments-service revision carries no SBOM (the fold summarises one when the revision has it). | asym service |
| D-74 | glossary | The glossary terms differ on the demo: payments-service has one claim (the term reads "claim", the mockup's service "claims"); "digest" needs the per-target revision match the service detail does not carry; the inferred and declare pages' "claim" sits in the day-2 facts (D-08); settings is the main chain's. | asym service*, settings |
| D-76 | services | The service page has no Stage history links for payments-service: the demo delivers it through no Stage (a service with Stages links each one). Its observability link comes from the contract's observability readiness claim. | asym service |
| D-78 | declare | The inferred service's figure names the demo's sources (cluster detection) where the mockup names a Backstage system and a workload: the demo reads no Backstage entity for legacy-billing. | asym service-inferred, service-declare |
| D-80 | stages | The Stage page's Values fold says "no values file read" and lacks "<file>, same artifact <stage> verified": the demo's Stages report no applier values file. | asym stage |
| D-88.1 | build | The Build map's environment nodes count targets ("N target · N ladders") where the mockup counts offerings, and show no ✕ refusal marks. | asym build |
| D-88.2 | build | The Build map has no "+ New ladder" button. | asym build |
| D-88.3 | build | Build (map, code, environments) and the security lens have no "Create▾" menu. | asym build*, home-security |
| D-88.4 | build | The Build map has no "More for <env>" menus. | asym build |
| D-88.5 | build | The Build map has no placement rows ("<ladder>: <x> · would hold N"). | asym build |
| D-88.6 | build | The Build map and code view have chips the mockup does not (gate chips check, person, readiness, impact; offering chips redis, messaging, "provided by …"; per-ladder gate lists). | asym build, build-code (extra) |
| D-88.7 | build | The Build map's ladder rows act in place where the mockup opens the ladder. | asym build |
| D-88.8 | build | Recipe tiles say "N slots" without "filled". | asym build, build-code |
| D-89 | build | The Build "New …" links lose their space ("Newgolden path", "Newladder", "Newoffering") and there are extra "New environment" and "New gate" links. | asym build |
| D-90 | build | Build has controls the mockup does not: "everything Pacto found" link and "Check the draft". | asym build, build-code (extra) |
| D-91 | build | Create an offering > Found in your clusters lists none of the mockup's candidates (Crossplane PostgreSQL with backups, bucket, queue, replication group, Helm releases, Kubernetes objects; "Publish with defaults" per candidate). | asym build-goal-offer |
| D-92 | build | The registry view has an extra "every one, in the Audit log" link. | asym build-registry (extra) |
| D-93 | golden paths | The golden-path create page has Namespace and Owner fields the mockup does not. | asym golden-path-create (extra) |
| D-94 | offerings | The request form has no "Environments: <env> ▾" picker. | asym offering-create |
| D-95 | welcome | First run has no "Why?" explainer. | asym welcome |
| D-96 | audit | The audit log has an extra "Copy digest" button per row. | asym audit (extra) |
| D-99 | sources | Data sources: OpenCost is an "arrives with OpenCost" row; the mockup's "OpenCost · on N of N clusters" is missing. | asym sources, sources-connect |
| D-100 | contracts | Contract, revision and compare differ from the mockup after the fix lines merged: the "Accepted ranges and breaks" summary counts breaks without the number, there is no "Copy https://" evidence button and no "Last breaking" link, the dependency list adds "objectstore" and "redis" satisfied rows, and "Signed by" redraws the page where the mockup filters in place. | asym contract, revision, compare (M10c) |
| D-101 | home | Home and its groupings have no "Use an offering in one of your services" link, and the map's level buttons (Names, Services, Groups) and a click on the canvas do something other than the mockup (they scroll or navigate where the mockup redraws in place). | asym home*, me (M10c) |
| D-102 | owners | The owner page adds team relation links ("receipts", "payments") and a "Confirm placement" decision for receipts' held raise (the wave-8 demo data) that the mockup does not draw. | asym owner (M10c) |
| D-103 | detail pages | Some lists page or draw record rows where the mockup does not: the service page's Previous/Next page buttons and its record rows, the domain page's record rows and the Build code view's record rows. | asym service, domain, build-code (M10c) |
| D-104 | golden paths | The golden-path create page's Language select is disabled on the demo (one language offered) where the mockup lets a person pick one. | asym golden-path-create (M10c) |
