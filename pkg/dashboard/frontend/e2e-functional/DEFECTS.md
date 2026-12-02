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
| D-08.2 | services | Day-2 dialogs have no impact line naming what happens to the consumers. | gaps UC-DAY2-OP happy x5 |
| D-08.3 | services | Day-2 dialogs do not say who may run the operation (operation policy) and at which level. | gaps UC-DAY2-OP happy x5 |
| D-08.4 | services | Day-2 dialogs say "does not run this operation yet": Request approval does not plan the operation. No write path. | gaps UC-DAY2-OP happy x5; UC-DAY2-OP edge |
| D-08.5 | services | Scale has no Replicas field bounded by the contract's replica range. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.6 | services | Scale has no "Reverts after" select (1h, 4h, 24h). | crawl service*; gaps UC-DAY2-OP edge |
| D-08.7 | services | Scale has no Reason field. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.8 | services | Rotate secret has no "Restart the N consumers that read it" toggle. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.9 | services | Restore has no "Restore from" choice (a snapshot, a point in time). | crawl service*; gaps UC-DAY2-OP edge |
| D-08.10 | services | Restore has no Snapshot select. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.11 | services | Restore has no point-in-time field bounded by the claim's backupRetentionDays. | crawl service*; gaps UC-DAY2-OP edge |
| D-08.13 | services | Break-glass has no "For" duration select (15 min, 1 hour, 4 hours). | crawl service*; gaps UC-BREAK-GLASS edge |
| D-08.14 | services | Break-glass has no Reason field. | crawl service*; gaps UC-BREAK-GLASS edge; UC-BREAK-GLASS happy |
| D-08.15 | services | Break-glass does not point at breakGlass.enabled in Settings. | gaps UC-BREAK-GLASS edge |
| D-10.3 | services | The Delete claim confirm cannot be cancelled (no confirm). | UC-SERVICE-LIFECYCLE edge; gaps |
| D-11.2 | owners | "Message owner" is a `mailto:` link; the mockup's opens the owning team's page. | UC-ASK-OWNER edge; gaps |
| D-13.1 | contracts | The contract page's "keys ›" pager is not shown (its fold is closed and opening it does not show it), or links nowhere. | UC-CONTRACT edge; gaps UC-VERSION-HISTORY edge |
| D-13.2 | contracts | The contract page has no "‹ keys" pager. | gaps UC-VERSION-HISTORY edge |
| D-13.3 | contracts | The contract page has no "environments ›" pager. | gaps UC-VERSION-HISTORY edge |
| D-13.4 | contracts | The contract page has no "‹ environments" pager. | gaps UC-VERSION-HISTORY edge |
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
| D-23 | contracts | `#/services/<inferred>/contract` answers "Service not found / No service named legacy-billing" for an inferred service that exists. It should say that the service has no contract yet. | UC-AUTHOR edge |
| D-24.1 | declare | An inferred service has no "Declare it" action on its page. | UC-DECLARE happy; gaps |
| D-24.5 | declare | The declare panel has no per-field "Accept service.*" toggles. | crawl service-declare; gaps |
| D-24.6 | declare | The declare panel has no per-field "Accept <section>.<field>" toggles beyond service. | crawl service-declare; gaps |
| D-27.1 | api | The demo answers the router "404 page not found" for `GET /api/services` (legacy read the UI source still references). | UC-LEGACY-READS happy |
| D-27.2 | api | The demo answers the router "404 page not found" for `GET /api/services/{name}` instead of a problem document. | UC-LEGACY-READS edge |
| D-28.1 | api | The demo answers "404 page not found" for `POST /api/fleet/accept`. | UC-OFFER-ACCEPT edge |
| D-28.2 | api | The demo answers "404 page not found" for `POST /api/fleet/accept/execute`. | UC-OFFER-ACCEPT edge |
| D-29 | golden paths | Creating a service from a golden path with a taken name (`payments-service`) is planned as a draft instead of refused with `ServiceExists`. | UC-GP-CREATE edge |
| D-30.3 | contracts | Revision and compare have no "<a>: pick <x> for <y>" picker button, and "Compare" scrolls instead of opening the compare. | asym compare, revision |
| D-31.1 | detail pages | The problem marks (▲ ? ✕ "explain cause") on service are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.2 | detail pages | The problem marks (▲ ? ✕ "explain cause") on contract are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.3 | detail pages | The problem marks (▲ ? ✕ "explain cause") on revision are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.4 | detail pages | The problem marks (▲ ? ✕ "explain cause") on compare are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.5 | detail pages | The problem marks (▲ ? ✕ "explain cause") on cluster are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.6 | detail pages | The problem marks (▲ ? ✕ "explain cause") on external are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.7 | detail pages | The problem marks (▲ ? ✕ "explain cause") on golden-path are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.8 | detail pages | The problem marks (▲ ? ✕ "explain cause") on offering are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.9 | detail pages | The problem marks (▲ ? ✕ "explain cause") on owner are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.10 | detail pages | The problem marks (▲ ? ✕ "explain cause") on domain are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.11 | detail pages | The problem marks (▲ ? ✕ "explain cause") on person are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.12 | detail pages | The problem marks (▲ ? ✕ "explain cause") on target are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.13 | detail pages | The problem marks (▲ ? ✕ "explain cause") on repository are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.14 | detail pages | The problem marks (▲ ? ✕ "explain cause") on an inferred service are missing or open neither the drill nor the explanation. | crawl; gaps UC-EXPLAIN-CAUSE |
| D-31.15 | delivery | The Delivery map (Delivery, Stages, Autonomy) draws no problem marks on its environments. | asym delivery* |
| D-32.1 | search | The top search box (`#q`) suggests nothing for a prefix (Home, every Home variant, Me, the Fleet map). | crawl; gaps UC-SEARCH-SUGGEST |
| D-32.2 | search | The top search box does not say when a prefix matches nothing. | gaps UC-SEARCH-SUGGEST edge |
| D-33.1 | contracts | The revision picker `input[name=a]` suggests only for a version prefix (`1.` works); for a name prefix it lists nothing, where the mockup lists the versions. | crawl contract, revision |
| D-33.2 | contracts | The revision picker `input[name=b]` suggests only for a version prefix; for a name prefix it lists nothing, where the mockup lists the versions. | crawl contract, revision |
| D-33.3 | changes | "Service or service@version" on Changes suggests nothing. | crawl; gaps |
| D-34 | home | Svelte `each_key_duplicate` page error on Home, its variants (team, cluster, security, externals, drill), Me and the Fleet map. | crawl (route:pageerror) |
| D-35 | home | With a drill open (`#/?drill=...`), the Home controls (Showing, group and lens toggles, Only problems, the map's Groups/Services/Names/Details, the Waiting-for-you actions) sit under the fixed top bar and cannot be clicked, even scrolled to the centre. The same controls are clickable on the mockup with its drill open. | crawl home-drill |
| D-36 | home | A click on the centre of the fleet map canvas selects nothing. On the mockup the same click selects the node under it, which suggests the map draws less than the mockup. | crawl (canvas) |
| D-37 | lists | On Audit log and Run records, a pointer click on the pager's "Next page" never lands (Playwright's actionability wait never settles). The page responds to a dispatched click. | UC-AUDIT edge, UC-METRICS edge (annotation) |
| D-38.1 | contracts | Version history has no "Signed by" filter (contract, revision, compare). | crawl; gaps UC-VERSION-HISTORY |
| D-38.2 | contracts | Version history has no range slider ("Start of the range"). | crawl; gaps UC-VERSION-HISTORY |
| D-38.3 | contracts | Version history has no "j" jump field. | crawl; gaps UC-VERSION-HISTORY |
| D-38.4 | contracts | Version history has no "Only breaking and …" toggle. | crawl; gaps UC-VERSION-HISTORY |
| D-38.5 | contracts | Version history has no quick ranges "First version", "Last breaking", "Running now", "Since my last visit". | asym contract, revision, compare |
| D-38.6 | contracts | Version history has no "From" / "to" range fields. | asym contract, revision, compare |
| D-38.7 | contracts | Version history has no "End of the range" slider. | asym contract, revision, compare |
| D-39 | golden paths | The golden-path create page has no "Language" select. | crawl golden-path-create |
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
| D-44 | home | The Repositories fold on Home, every Home variant and Me is an "arrive with 508-S9" stub; the mockup's "Repositories N publish contracts; CI status" and its "Connect them so every push is checked before it merges" link are missing. | asym home* |
| D-45 | home | Home has no "Done today N" fold. | asym home* |
| D-46 | home | Home has no scope buttons "Whole fleet" and "<team> the whole fleet". | asym home* |
| D-47 | home | Waiting for you has no inline "Approve" (button on Home and its variants, link on the security lens). | asym home* |
| D-48 | map | The fleet map canvas is named "Fleet map. Plus and minus zoom, arrow keys pan…" instead of the mockup's "Fleet map grouped by <group>. The section under the map…": it does not say how it is grouped (Home, variants, Me, Fleet map). | asym home*, graph |
| D-49 | map | The map's detail level starts on a different choice: the mockup starts on Names (Groups on the externals fold), the demo on Services. | asym home* |
| D-50 | home | Home has an extra "Open the findings for this operational target" link that the mockup does not have. | asym home* (extra) |
| D-51 | home | With a drill open (`#/?drill=...`) the page behind stays in the accessibility tree and tab order: every Home control is listed behind the drill. The mockup makes it inert. | asym home-drill (extra) |
| D-52 | home | The drill lists no finding links ("CONFIG_KEY_UNKNOWN in staging", "IMAGE_DIGEST_MISMATCH in production") and no problem marks. | asym home-drill |
| D-53 | home | The security lens's lists differ from the mockup: missing Create▾, More details, Approve, Compare revisions, Open Inbox, Review, Show everything, What if it changes?; extra Open, Open Offerings, See what Pacto found in your clusters, "· clear"; and "What contracts declare and what runs" is the pressed choice where the mockup navigates. | asym home-security |
| D-54 | home | The externals fold (`#/?fold=externals`) has no "Search / table view". | asym home-externals |
| D-55 | contracts | The contract section summaries are thinner than the mockup's: "Accepted ranges and breaks" has no breaks count, "Configuration and policies" no keys count, "Validation and checks" no checks count, "Provenance, signature and software inventory" says unknown where the mockup says verified, and "Field provenance" says "unknown for this revision" (contract, revision, compare). | asym contract, revision, compare |
| D-56 | contracts | Contract, revision and compare have no "What Pacto cannot see N limitations" and no "Workload, state and capabilities" folds. | asym contract, revision, compare |
| D-57 | contracts | Contract, revision and compare have no "Copy <bundle reference>" (and revision no "Copy: not published"). | asym contract, revision, compare |
| D-58 | contracts | The contract figure's legend links differ: extra domain, owner, runtime; missing workload. | asym contract, revision, compare |
| D-59 | contracts | The compare page has actions the mockup does not (Deprecate service, Retire version, agent prompts) and lacks its "More actions" menu. | asym compare |
| D-63 | detail pages | Stage and source pages draw problem marks the mockup does not have there. | asym stage, source (extra) |
| D-64 | clusters | The cluster page's "Coverage by kind of evidence" fold summary is cut ("Coverage by kind of *") without "workloads, edges, traces…". | asym cluster |
| D-65 | detail pages | Entity pages draw no clickable record rows (the digest-labelled audit and run rows that open the record) on cluster, golden-path, golden-paths, offering, offerings, repository, settings, metrics runs and source. | asym (missing <data rows>) |
| D-66 | lists | The filtered lists (cluster, audit chain) have no "subject hidden by the filters: it exists; clear a filter" row. | asym cluster, audit-chain |
| D-67 | owners | The owner page's folds differ: "Delivery N held" without the Stages count, "Repositories unknown" instead of "Repositories N repositories", and an extra "Offerings it uses" fold. | asym owner |
| D-68 | owners | The owner page has no inline decisions ("Approve: <x> promotes on its own…", "Confirm placement: apply to …"). | asym owner |
| D-69 | owners | The owner page's service list has no pager (Next page / Previous page). | asym owner |
| D-70 | owners | The owner page has no "Details" and "Docs" links. | asym owner |
| D-71 | services | The service page has no "Observed runtime" fold. | asym service |
| D-72 | services | The service page has no "Recent runs" fold. | asym service |
| D-73 | services | The service page's Security fold says "Unknown: no SBOM" where the mockup summarises the SBOM (SPDX, packages, critical). | asym service |
| D-74 | glossary | The glossary term buttons ("claim", "claims", "digest") are missing on service, inferred, declare and settings pages. | asym service*, settings |
| D-75 | cost | Service and offering pages have no "Cloud costs" link. | asym service, offering |
| D-76 | services | The service page has no links "Production Stage history: what ran when", "Runtime details live in your observability tool" and "Staging". | asym service |
| D-77 | declare | The declare panel shows a control reading "the demo has no …": demo placeholder copy is a control. | asym service-declare (extra) |
| D-78 | declare | The inferred service has no evidence links to its Backstage system and its observed workload. | asym service-inferred, service-declare |
| D-79 | targets | The target page's "Observed runtime" summary has no replica count, and it has an extra "{ } Code" the mockup does not. | asym target |
| D-80 | stages | The Stage page has extra "Request promotion" and "Values: no values file read" controls and lacks "<x>, same artifact verified". | asym stage |
| D-81 | delivery | Delivery (and its tabs) and Metrics have no "Showing: <team> (your team) ▾" scope; the Delivery scope reads "<x> itself · N Stages" without the hub and production. | asym delivery*, metrics |
| D-82 | delivery | The ladders carry fewer gate types than the mockup: no readiness minimum, soak, vulnerabilities, waves or budget markers on Delivery or Build > Environments (demo data or gate support). | asym delivery*, build-envs |
| D-83 | delivery | Delivery and the decision page have no "Confirm placement" action. | asym delivery*, delivery-decision |
| D-84 | delivery | Delivery has no "Who breaks" link. | asym delivery* |
| D-85 | delivery | Delivery's environment chips are not links, and the narrow layout has no "<env> N changes · N targets" rows (Delivery, History). | asym delivery*, delivery-history |
| D-86 | delivery | History and Published have no "Copy oci://…" and no pager. | asym delivery-history, delivery-published |
| D-87 | metrics | The run records have no "Copy https://…" evidence links. | asym metrics-runs |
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
