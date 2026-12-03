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
| D-31.13 | detail pages | The problem marks (▲ ? ✕ "explain cause") on repository are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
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
| D-67 | owners | The owner page's "Offerings it uses" summary names the demo's offerings where the mockup names its own (its Repositories fold counts and links the team's repositories since 508-S9). | asym owner |
| D-70 | owners | The owner page has no "Docs" link: no contract of the demo's payments team (the story's payments and pay-agent) declares a url contact, and a new story contract version regenerates the story's run records. | asym owner |
| D-73 | services | The service page's Security fold says "Unknown: no SBOM" where the mockup summarises the SBOM: the demo's payments-service revision carries no SBOM (the fold summarises one when the revision has it). | asym service |
| D-74 | glossary | The glossary terms differ on the demo: payments-service has one claim (the term reads "claim", the mockup's service "claims"); "digest" needs the per-target revision match the service detail does not carry; the inferred and declare pages' "claim" sits in the day-2 facts (D-08); settings is the main chain's. | asym service*, settings |
| D-76 | services | The service page has no Stage history links for payments-service: the demo delivers it through no Stage (a service with Stages links each one). Its observability link comes from the contract's observability readiness claim. | asym service |
| D-78 | declare | The inferred service's figure names the demo's sources (cluster detection) where the mockup names a Backstage system and a workload: the demo reads no Backstage entity for legacy-billing. | asym service-inferred, service-declare |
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
| D-102 | owners | The owner page adds team relation links ("receipts", "payments") and a "Confirm placement" decision for receipts' held raise (the wave-8 demo data) that the mockup does not draw; its inline decisions name the demo's seven held changes ("Approve: <digest> on Stage ...") where the mockup names its own ("Approve: X promotes on its own; Y stays gated"). | asym owner (M10c) |
| D-103 | detail pages | Some lists page or draw record rows where the mockup does not: the service page's Previous/Next page buttons and its record rows, the domain page's record rows and the Build code view's record rows. | asym service, domain, build-code (M10c) |
| D-104 | golden paths | The golden-path create page's Language select is disabled on the demo (one language offered) where the mockup lets a person pick one. | asym golden-path-create (M10c) |

## Blind audit 2026-12-03 (M12c)

Rows D-105 onward come from the blind audit of 2026-12-03 (176 findings, 156 of them missed by the M12b checks). Each
row names the audit finding it catches in brackets, and its known-defects.yaml entry carries the same id as `finding:`.
The checks behind them: the copy lint (`copy-lint.mjs`, keyed `lint:<rule>`), the layout checks (`layout:<rule>`), the
console and request errors (`route:console`, `route:requestfailed`, `route:reset`), the stricter click check (a class
change, the crawler's own scroll or a failure toast is no effect), the link-target check over the whole view, the
dialog content diff (`opens-title`, `opens-button`, `opens-heading`), the extra crawl routes (`extra-routes.yaml`) and
the journeys in `journeys/audit.spec.ts`.

| id | area | defect | found by |
|----|------|--------|----------|
| D-105 | build | Create agent access (`goal=agent`) never calls /api/block/plan or reaches an enabled Publish [build-06]. | gaps UC-BUILD-WRITE edge |
| D-106 | home | The command palette lists no actions on an empty query, and typing a command (settings) returns no command that Enter runs [metrics-01]. | audit UC-SEARCH happy |
| D-108 | home | A URL the Agents panel tells a person to paste (`/llms.txt`, `/mcp`) does not answer, and the panel does not say it is unavailable offline [metrics-05]. | audit UC-AGENT happy |
| D-109 | home | j and k do not walk the queue with an "n of N" status line [home-02]. | audit UC-HOME happy |
| D-110 | home | Full screen keeps the sidebar, or Escape does not leave it [home-05]. | audit UC-HOME happy |
| D-111 | home | When /api/me answers late, Home falls back to Showing: Everything instead of your team [home-01]. | audit UC-HOME edge |
| D-113 | offerings | Steps of an offering request are stubs or have no way forward, while the stepper ticks them done [catalog-01]. | audit UC-OFFER-REQUEST happy |
| D-114 | sources | Approving a found cluster (ap-dev) does not end at Joined [catalog-31]. | audit UC-ADD-CLUSTER happy |
| D-115 | sources | Connecting Argo CD stops at a stub; step 3 has no enabled Publish [catalog-20]. | audit UC-CONNECT-SOURCE happy |
| D-116 | sources | An endpoint outside the allowed hosts is not refused at its field with ParameterOutOfRange [catalog-21]. | audit UC-CONNECT-SOURCE edge |
| D-117 | services | Save draft on an inferred service does not add a draft the Drafts count shows [contracts-08]. | audit UC-DECLARE happy |
| D-119 | services | Declare is not enabled for a signed-in person, or does not publish signed [contracts-07]. | audit UC-DECLARE happy |
| D-120 | offerings | "Accept and sign" on an inferred offering does not end signed [catalog-14]. | audit UC-OFFER-ACCEPT happy |
| D-121 | golden paths | Publishing from a golden path does not reach a declared service whose Download zip downloads [catalog-16]. | audit UC-GP-CREATE happy |
| D-122 | golden paths | The created-service result has no `step=done` address and does not survive a reload [catalog-17]. | audit UC-GP-CREATE happy |
| D-123 | contracts | The default Compare (running against latest) draws no diff [contracts-03]. | audit UC-VERSION-HISTORY happy |
| D-124 | delivery | Confirm perf copies a command instead of recording the confirmation [delivery-02]. | audit UC-PROMOTE happy; crawl overlay confirm > end |
| D-126 | delivery | The approve dialog has no Impact, Consumers or Signer row [delivery-12, delivery-04]. | audit UC-APPROVE happy |
| D-127 | delivery | The sidebar's Delivery badge does not equal the page's "N need you" [delivery-20]. | audit UC-PROMOTE edge |
| D-130 | demo data | One team appears under several names (payments, payments-team, team-payments, team/payments) [home-22, delivery-21, metrics-17]. | audit UC-OWNERS edge |
| D-131 | demo data | Published versions show synthetic `@ref-*` references [delivery-26, delivery-28]. | audit UC-PUBLISH edge |
| D-133 | services | Deprecate service opens no dialog with a Deprecate confirm [contracts-16]. | audit UC-SERVICE-LIFECYCLE edge |
| D-134 | services | The remove request opens no dialog with a "Request: remove" confirm [contracts-17]. | audit UC-SERVICE-LIFECYCLE edge |
| D-135 | offerings | Retire offering opens a dialog with Close only, no Retire confirm [catalog-13, catalog-18]. | audit UC-OFFER-AUTHOR edge |
| D-137 | home | Picking a domain from search does not filter the map [home-06]. | audit UC-HOME edge |
| D-139 | offerings | Some offering cards have neither Request nor Review and accept [catalog-07]. | audit UC-OFFER-AUTHOR edge; crawl sibling:link:Request (preview) |
| D-140 | copy | A Copy or Copy prompt button fails without clipboard permission ("Copy failed: open Preview and copy the text"); the mockup copies. [delivery-27] | crawl every Copy button |
| D-141 | copy | Stub copy ("arrives with ...") on a route or in a dialog. [home-12, build-04, build-22, contracts-10, catalog-01, catalog-04, catalog-20, catalog-29, metrics-09] | crawl lint:stub; journey lint (guard in journeys/lib.ts) |
| D-142 | copy | A story id (510-S10, 515-S15, 508-S9) in the copy. [home-12, home-13, build-27, catalog-04, catalog-10, catalog-13, metrics-18] | crawl lint:story-id; journey lint (guard in journeys/lib.ts) |
| D-143 | copy | A raw id as a heading or dialog title (approve:<id>, claim:stripe). [home-03, catalog-33, build-15] | crawl lint:raw-title |
| D-144 | copy | A count of one with a plural noun (1 services, 1 interfaces). [home-09, home-20, home-21, contracts-35, catalog-08, catalog-36] | crawl lint:plural; journey lint (guard in journeys/lib.ts) |
| D-145 | copy | An example host (registry.example, grafana.example) shown as real data. [contracts-15, contracts-29] | crawl lint:example-host; journey lint (guard in journeys/lib.ts) |
| D-146 | copy | A raw UUID in a visible label. [home-15, build-32, catalog-09, catalog-14] | crawl lint:uuid; journey lint (guard in journeys/lib.ts) |
| D-147 | copy | A raw media type (application/vnd.pacto...) in the copy. [catalog-35] | crawl lint:media-type; journey lint (guard in journeys/lib.ts) |
| D-148 | copy | A placeholder (<repository>, <file>) in the copy. [contracts-22] | crawl lint:placeholder; journey lint (guard in journeys/lib.ts) |
| D-149 | copy | A raw enum (NON_BREAKING) in prose. [metrics-14, delivery-12] | crawl lint:enum; journey lint (guard in journeys/lib.ts) |
| D-150 | copy | "unnamed environment" where the environment has a name. [contracts-01] | crawl lint:unnamed-env; journey lint (guard in journeys/lib.ts) |
| D-151 | copy | [object Object] in the copy or in a link; the link opens nothing. [contracts-02] | crawl lint:object; crawl lint:href-broken; crawl link targets; journey lint (guard in journeys/lib.ts) |
| D-152 | copy | "This page is not on the new dashboard yet" or "could not load" where the mockup draws a page. [build-29, catalog-35] | crawl lint:not-on-dashboard |
| D-156 | copy | A repeated word or name (check check, unsigned unsigned). [build-31, home-10, contracts-11, contracts-35, catalog-37] | crawl lint:repeated-word |
| D-159 | copy | A link leaves the new dashboard for a legacy #/fleet address. [catalog-15] | crawl lint:href-legacy; journey lint (guard in journeys/lib.ts) |
| D-160 | layout | The page is wider than the 390 px viewport. [metrics-16] | crawl layout:page-overflow |
| D-162 | layout | Text is drawn under another region (the map over the inspector, cards over cards). [build-11, home-17] | crawl layout:covered |
| D-163 | layout | Text whose colour is fully transparent. [build-16] | crawl layout:invisible-text |
| D-164 | delivery | A decision link names a hashed id that changes on every boot of the engine: opened fresh, the page says "No decision <id>". [home-04, delivery-01] | crawl link targets |
| D-165 | catalog | A link opens a page that says the entity is not found (a domain named after a registry path, "Domain unknown", pacto-dashboard, k8s-production-mesh, a cluster named prod). [catalog-36, build-18] | crawl link targets |
| D-167 | errors | A page error (a Svelte each_key_duplicate) while the route draws. [contracts-34] | crawl route:pageerror |
| D-168 | navigation | A link points at the page it is on where the mockup navigates. [delivery-03, metrics-06] | crawl |
| D-180 | home | Home, its groupings and the map: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [home-10, home-12] | crawl; asym |
| D-181 | home | The security lens on Home: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [home-13] | crawl; asym |
| D-182 | home | Home under a team scope or the inferred lens: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [home-07, home-01] | crawl; asym |
| D-183 | build | The Build map and code view: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-08, build-09, build-14] | crawl; asym |
| D-184 | build | Build > Environments: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-13, build-19] | asym |
| D-185 | build | The Build inspector on an environment (focus=env): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-10] | crawl; asym |
| D-186 | build | The Build inspector on a ladder (focus=ladder): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-13] | crawl; asym |
| D-187 | build | The Build inspector on a gate (focus=gb): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-12, build-15] | crawl; asym |
| D-188 | build | The Build list view (list=1): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-17] | crawl; asym |
| D-189 | build | Create an offering, steps 1 to 4: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-21, build-22] | asym |
| D-190 | build | Create a golden path, steps 2 to 4: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-23, build-25] | asym |
| D-191 | build | Create an environment, a gate or agent access: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [build-04, build-05, build-06] | crawl; asym |
| D-192 | golden paths | The golden-path pages: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-15, catalog-17] | asym |
| D-193 | offerings | The offering pages: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-10, catalog-13, catalog-14] | crawl; asym |
| D-194 | offerings | The offering request, steps 0 to 6: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-01, catalog-04, catalog-05, catalog-06] | crawl; asym |
| D-195 | delivery | Delivery, its tabs and the environment focus: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [delivery-10, delivery-13, delivery-15, delivery-17] | crawl; asym |
| D-196 | delivery | The decision page: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [delivery-04, delivery-05, delivery-24] | asym |
| D-197 | delivery | Delivery history, Published and the Audit log: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [delivery-23, delivery-25, delivery-26] | asym |
| D-198 | contracts | The contract, revision and compare pages (both services): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [contracts-19, contracts-21, contracts-25, contracts-28] | crawl; asym |
| D-199 | services | The service pages (both services): controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [contracts-16, contracts-17, contracts-29, contracts-33] | crawl; asym |
| D-200 | services | The inferred service and its declaration: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [contracts-10, contracts-11] | crawl; asym |
| D-201 | catalog | The cluster, domain, external, owner, person, repository, source and advisory pages: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-34, catalog-35, catalog-36, catalog-37, build-28] | asym |
| D-202 | settings | Settings and the first run: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [metrics-02, build-29, metrics-19] | crawl; asym |
| D-203 | sources | Add a cluster and the clusters list: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-30, catalog-31, catalog-32] | crawl; asym |
| D-204 | sources | Data sources and each connect flow: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-20, catalog-22, catalog-23, catalog-24] | crawl; asym |
| D-205 | sources | The source and cluster inspectors and the touched lens: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [catalog-25, catalog-26, catalog-27, catalog-29] | crawl; asym |
| D-206 | metrics | Metrics, its runs and the cost lens: controls that do nothing where the mockup acts (a class change or the crawler's own scroll no longer counts), fields the mockup edits that are missing, and the mockup's controls, dialog buttons and dialog headings that are missing or differ (.out/asymmetry.txt lists each). [metrics-06, metrics-09, metrics-08] | crawl; asym |
| D-207 | delivery | A change waiting in Needs you (payments-ledger 1.6.0 → test, chargebacks-service 1.6.0 → prod) also shows as shipped in Just now or History [delivery-07]. | invariants UC-FEED edge |
| D-208 | delivery | The History environment filter applies to the current page only: `?env=test` shows "Nothing in this environment yet" although test has rows on later pages [delivery-08]. | invariants UC-FEED edge |
| D-209 | delivery | The History pager range ("1–25 of 58 Stages") does not match the rows on the page (16) and counts Stages, not changes [delivery-09]. | invariants UC-FEED edge |
| D-210 | delivery | The Showing scope is lost on the History and Published tabs [delivery-19]. | invariants UC-FEED happy |
| D-211 | delivery | A waiting chip's preview has no Impact, Readiness or Waiting for, and says "As far as it goes" for a change that waits [delivery-11]. | invariants UC-FEED happy |
| D-212 | delivery | Delivery names its ladder rule as the raw path "the chart value delivery.environments.ladder" [delivery-18]. | invariants UC-FEED edge |
| D-213 | contracts | A version the Audit log names (audit-log@1.4.0) does not open: its revision page says "Service not found" [contracts-05]. | invariants UC-CONTRACT edge |
| D-214 | contracts | The dependency filter counts (in range, out of range, unknown, unresolved) add up to 1 of payments-service's 3 dependencies [contracts-20]. | invariants UC-CONTRACT edge |
| D-215 | contracts | The contract page says "no target observed" where the service page says "Deployment observed" (payments-ledger) [contracts-31]. | invariants UC-CONTRACT edge |
| D-216 | contracts | The version picker's "running in production" option opens no compare [contracts-04]. | invariants UC-CONTRACT happy |
| D-217 | home | The inferred lens (`?lens=inferred`) adds its banner but leaves everything Home lists unchanged [contracts-14]. | invariants UC-HOME edge |
| D-218 | contracts | Retire version on payments-service lists 1 consumer but refuses with VersionInUse for 5 [contracts-18]. | invariants UC-CONTRACT edge |
| D-219 | contracts | An infrastructure claim names no digest it is pinned to and shows "phase unknown" [contracts-30]. | invariants UC-CONTRACT happy |
| D-220 | offerings | An offering's revisions are out of order: postgresql 1.1.0 is the first revision and 1.0.0 is published after 1.2.0 [catalog-11]. | invariants UC-OFFER-AUTHOR edge |
| D-221 | home | The map has two catch-all domain groups, "No domain" and "Domain unknown" [home-14]. | invariants UC-MAP edge |
| D-222 | metrics | "Is the fleet getting easier to check?" says no coverage record while the tiles show match and completeness [metrics-11]. | invariants UC-METRICS edge |
| D-223 | metrics | The table view's weekly rows add up to 114 changes where the chart counts 117 [metrics-15]. | invariants UC-METRICS edge |
| D-224 | build | Review and publish has no "What Pacto writes" and no History, and names no registry ("to your registry") [build-20]. | invariants UC-BUILD-WRITE happy |
| D-225 | build | The Owner hint says an empty owner keeps the one Pacto read, yet Review and publish refuses it with OwnerRequired [build-24]. | invariants UC-BUILD-WRITE happy |
| D-226 | delivery | Next step up opens "Ask: pay-agent goes to auto-nonbreaking": the title names the raw autonomy level, and Ask stays enabled although the plan says proposing it is refused [delivery-06]. | audit UC-AUTONOMY edge |
| D-227 | delivery | Each ladder chip is captioned with its whole Needs you question after a leading comma (", payments-ledger 1.6.0 changes the refunds API ... Promote it to test?") [delivery-14]. | audit UC-FEED edge |
| D-228 | catalog | The inferred golden path springboot-service, listed under Golden paths, opens "No golden path named springboot-service", whose copy runs "see it.Back to golden paths" [catalog-19]. | audit UC-GP-ACCEPT edge |
| D-229 | metrics | The Showing filter on Metrics sits on its own row under the page title instead of in the header row [metrics-13]. | audit UC-METRICS edge |
| D-230 | metrics | "How long from publish to promotion?" draws dots and lines with no hours axis [metrics-12]. | audit UC-METRICS edge |
| D-231 | delivery | The delivery Code dialog names environments.yaml and "Published as delivery/environments" but no OCI reference to pull it from [delivery-22]. | audit UC-FEED edge |
| D-232 | sources | The Pacto installations inspector says "No Pacto installations is connected", the Cloud inventory inspector leaks the chart value "controller.cloudInventory", and the sidebar's "18 of 20" counts other units than the page's "8 of 12 kinds connected" [catalog-28]. | audit UC-CONNECT-SOURCE edge |
| D-233 | home | Home's Agent prompts share one label per problem ("Agent prompt: Resolve: Its range excludes the provider's successor") instead of naming their service [catalog-38]. | audit UC-AGENT edge |
| D-234 | home | The cause drill has no Owner or Provider column, says "2 findings fail" over 3 failing rows and runs "DEPENDENCY_UNDECLARED inprod" [home-08]. | audit UC-EXPLAIN-CAUSE edge |
| D-235 | home | Home under a team scope heads two blocks "Waiting for you" with different counts (3 and 13) [home-11]. | audit UC-HOME edge |
| D-236 | service | legacy-billing's header shows two buttons that both read "Agent prompt", and its CLI hint `pacto block publish service ... --intent` names MCP `pacto_fleet_explain`, a tool that does not publish [contracts-12]. | audit UC-DECLARE edge |
| D-237 | service | The proposal drawing on legacy-billing wraps "dependencies.loyalty-service: unknown" into "dependencies.loyalty-service:unknown", dropping the space after the key [contracts-13]. | audit UC-DECLARE edge |
| D-238 | changes | payments · Changes draws the raw JSON path "openapi.paths[/payments/{id}].methods[GET]..." as a label that spills out of the card to the left [contracts-23]. | audit UC-CHECK-CHANGE edge |
| D-239 | changes | payments · Changes shows the consumer chip "production / checkout" next to a bare "orders" with no cluster [contracts-24]. | audit UC-CHECK-CHANGE edge |
| D-240 | contracts | The history strip disagrees with the history: its range grip ends on 2026-11-20 while the window and the newest revision (payments-service 2.1.2) end on 2026-11-26 [contracts-06]. | audit UC-VERSION-HISTORY edge |
| D-241 | contracts | "Jump to a version, digest, signer or date" offers no suggestion on an empty focus [contracts-26]. | audit UC-VERSION-HISTORY edge |
| D-242 | home | On the Names level some service dots are drawn with no name beside, above or under them [home-16]. | audit UC-MAP edge |
| D-243 | home | Group by Team keeps the map on the Names level of the highlighted item instead of returning to Groups [home-18]. | audit UC-MAP edge |
| D-244 | home | Grouped by Team and fitted, some team bubbles draw only a count, with their title missing or cut [home-18]. | audit UC-MAP edge |
| D-245 | metrics | A deep link to Metrics opens on another scope than a click on Metrics when the sign-in answers late [metrics-10]. | audit UC-METRICS edge |
| D-246 | build | An engine that fails to load on Build leaves the page with no message and no retry [build-33]. | audit UC-BUILD-WRITE edge |
| D-247 | metrics | Contract completeness reads 75% over "39 of 111 fully described" (35%) [metrics-07]. | audit UC-METRICS edge |

## Audit findings whose check passes on this demo

Blind-audit findings (2026-12-03) whose journey check runs green against the current demo: the behaviour is right
now, and the check keeps it so. They are not defects, so they have no row and no `known()` wrapper. `gate.mjs` fails on
a finding a journey title names that is neither in a row nor here.

- [contracts-09] Accept on a draft declares signed with the simulated person sign-in: audit `[UC-DECLARE] happy: save a draft, accept it and declare signed`.
- [contracts-27] Enter keeps the typed versions in `?compare=`: audit `[UC-VERSION-HISTORY] edge: Enter keeps the typed versions`.
- [home-19] A chunk that fails to load on Delivery says so with a retry: audit `[UC-HOME] edge: a chunk that fails to load`.
- [catalog-39] A chunk that fails to load on an offering says so with a retry: audit `[UC-OFFER-AUTHOR] edge: a chunk that fails to load on an offering`.
- [metrics-04] The top bar Agents panel names pacto tools on every page: audit `[UC-AGENT] happy: the top bar Agents panel lists pacto tools`.
