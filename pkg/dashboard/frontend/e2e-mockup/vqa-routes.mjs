import { REAL } from './env.mjs';
import { real } from './names.mjs';
// MOCK_ROUTES: the mockup's routes. REAL_ROUTES: the same routes with demo names (names.mjs), minus the mockup-only ones
// (the about page, ?variant= explorations and the ?demo= ?load= ?org= fixture switches, which only the demo engine reads).
// Every parity-map.yaml route is one of them, so its `dashboard:` hash is in REAL_ROUTES too. ROUTES is the set the run uses.
export const MOCK_ROUTES = `#/
#/audit
#/audit?act=promoted&range=7d
#/audit?range=custom&from=2026-11-18T00:00&to=2026-11-19T23:59
#/audit?reg=harbor.labs.acme.io
#/audit?focus=ev:e3
#/sources?focus=src:argocd
#/sources?focus=src:oci
#/sources?focus=src:core
#/sources?focus=src:crossplane
#/sources?focus=src:opencost
#/build?focus=env:production
#/sources/connect?kind=argocd&step=2&scope=hub/platform-system
#/graph
#/me
#/me?demo=clear
#/me?variant=d&demo=one
#/me?variant=d&load=big
#/me?variant=a
#/me?variant=b&load=big
#/me?variant=c
#/build
#/welcome
#/build/new?step=1
#/build/new?from=found&step=1
#/build/new?from=found&step=2
#/build/new?from=found&step=3
#/build/new?from=found&step=4
#/build/new?from=found&step=2&wrap=postgres-legacy
#/build/new?from=found&wrap=postgres-legacy&step=3
#/build/new?from=found&wrap=postgres-legacy&step=6
#/build/new?from=found&wrap=reports-api&step=4
#/build/new?from=starter&step=1
#/build/new?from=starter&step=2
#/build/new?from=starter&step=3
#/build/new?from=starter&step=4
#/build/new?from=scratch&step=1
#/build/new?from=scratch&step=2&kind=offering
#/build/new?from=scratch&kind=offering&step=3
#/build/new?from=scratch&step=4
#/build/new?from=scratch&step=5
#/build/new?from=scratch&kind=offering&step=6
#/build/new?from=scratch&step=2&kind=golden-path
#/build/new?from=scratch&kind=golden-path&step=3
#/build/new?from=scratch&step=2&kind=environment
#/build/new?from=scratch&step=2&kind=gate
#/build/new?from=scratch&step=2&kind=agent
#/build/new?from=scratch&step=2&kind=integration
#/build/new?block=vcluster&step=1
#/build/new?block=vcluster&step=2
#/build/new?block=kafka-topic&step=3
#/build/new?block=prod-gate&step=4
#/build/new?block=kafka-topic&step=done
#/build/registry
#/build/registry?repo=contracts
#/build/registry?repo=contracts&ver=0.3.2
#/build/registry?repo=offerings/postgresql&ver=16.1.0
#/?group=domain
#/?fold=repos
#/?fold=repos&rf=gap
#/?fold=externals
#/?group=team&lens=problems
#/?drill=range
#/?drill=checks%3Apayments-reconciler-2%3Aruntime
#/services/invoices
#/services/payments-reconciler-2
#/services/legacy-billing
#/services/legacy-billing?declare=1&drafts=1
#/services/invoices/contract
#/services/shipping-quote-3/contract?compare=3.3.16..4.0.0
#/services/shipping-quote-3/v/4.0.0
#/externals/stripe
#/externals/github-2
#/repositories/github.com/acme/analytics-batch
#/targets/hub/team-billing/Deployment/invoices
#/?group=team
#/?group=team&fold=list
#/owners/payments-edge
#/people/sven.T
#/?group=cluster
#/build?mode=code
#/build/new?from=scratch&kind=offering&step=3&code=1
#/build/new?from=found&block=certificate&step=2&code=1
#/build/new?from=found&wrap=postgres-legacy&step=3&code=1
#/build/environments?step=2&code=1
#/settings?code=1
#/offerings/postgresql/create?step=2
#/clusters/eu-prod
#/domains/shipping
#/offerings
#/offerings?tab=golden-paths
#/offerings/postgresql
#/offerings/kafka-topic?accept=1
#/offerings/postgresql/create?step=1
#/golden-paths/go-http-postgres
#/golden-paths/go-http-postgres/create
#/changes
#/changes?svc=checkout-cache-2
#/changes?external=stripe
#/feed #/delivery?ladder=regulated #/build/environments?step=3 #/build/environments?step=4 #/build/new?block=ladder&step=2 #/changes #/services/invoices/changes #/services/invoices/changes?compare=0.3.0..1.0.0 #/externals/stripe/changes #/offerings/dns-record #/offerings/dns-record/create?step=1 #/build/new?block=dns-record&step=2 #/build/new?block=certificate&step=2 #/build/new?block=oidc-auth&step=2 #/build/new?from=starter&step=1 #/services?ctx=cl%3Aeu-prod
#/delivery
#/build/environments
#/delivery/stages
#/delivery/autonomy
#/delivery/history
#/delivery/published
#/delivery/decisions/promote-billing
#/delivery/decisions/raise-payments
#/delivery/decisions/held
#/delivery/decisions/ladder-perf
#/delivery/history?env=production
#/stages/invoices/production
#/metrics
#/metrics/runs?week=0&verdict=clear
#/metrics/runs?svc=invoices&run=run-285-0
#/sources
#/sources?connect=1
#/sources?approve=ap-dev
#/sources/k8s-production
#/clusters/us-west
#/settings
#/settings?as=viewer
#/settings?via=argocd
#/settings?xto=oci&xscope=eu-prod
#/settings?xerr=unreachable
#/settings?xerr=person&as=viewer
#/audit?act=exported
#/audit?act=exported&view=chain
#/glossary
#/build/new?goal=offer&step=1
#/build/new?goal=offer&step=2
#/build/new?goal=offer&step=3
#/build/new?goal=offer&step=4
#/build/new?goal=environment&step=1
#/build/new?goal=environment&step=2
#/build/new?goal=environment&step=3
#/build/new?goal=environment&step=4
#/build/new?goal=gate&step=1
#/build/new?goal=gate&step=2
#/build/new?goal=gate&step=3
#/build/new?goal=gate&step=4
#/build/new?goal=golden-path&step=1
#/build/new?goal=golden-path&step=2
#/build/new?goal=golden-path&step=3
#/build/new?goal=golden-path&step=4
#/build/new?goal=agent&step=1
#/build/new?goal=agent&step=2
#/build/new?goal=agent&step=3
#/build/new?goal=agent&step=4
#/build/new?goal=source&step=1
#/build/new?goal=source&step=2
#/build/new?goal=source&step=3
#/build/new?goal=source&step=4
#/build/new?goal=offer&use=backup&step=2
#/build/new?goal=offer&use=backup&step=4
#/build/new?goal=offer&use=run:postgres-legacy&step=4
#/build/new?goal=offer&use=opensearch&step=3
#/?show=all&lens=security
#/vulnerabilities/CVE-2026-48213
#/vulnerabilities/CVE-2026-48213?focus=svc:invoices
#/vulnerabilities/CVE-2026-48213?focus=svc:billing-worker
#/vulnerabilities/CVE-2026-48213?focus=svc:legacy-billing
#/vulnerabilities/CVE-2026-48213?focus=pkg
#/vulnerabilities/CVE-2026-48213?focus=edge:payments-api
#/vulnerabilities/CVE-2026-48213?focus=dep%3Aplatform-profile%3Einvoices
#/vulnerabilities/CVE-2026-48213?do=plan
#/vulnerabilities/CVE-2026-48213?do=vex
#/vulnerabilities/CVE-2026-48213?do=exception
#/vulnerabilities/CVE-2026-39120
#/vulnerabilities/CVE-2099-00001
#/sources?focus=src:ci
#/audit?act=SBOM%20attached,scan%20attached,VEX%20recorded,exception%20approved
#/build?focus=gb:no-critical-vulns
#/services/payments-worker
#/settings?open=security
#/build?focus=env:production/gate:regulated:audit>production
#/delivery?focus=env:production
#/sources?focus=src:core
#/stages/payments-api/production
#/services/payments-api/contract
#/metrics?lens=cost&window=30
#/offerings?as=viewer
#/audit?env=production
#/about-mockup`.split(/\s+/).filter((r, i, a) => r && a.indexOf(r) === i); // one route per token, deduplicated
export const MOCK_ONLY = /^#\/about-mockup|[?&](variant|demo|load|org)=/;
export const REAL_ROUTES = MOCK_ROUTES.filter((r) => !MOCK_ONLY.test(r)).map(real).filter((r, i, a) => a.indexOf(r) === i);
export const ROUTES = REAL ? REAL_ROUTES : MOCK_ROUTES;
// overlays opened by script on a base route
export const MOCK_OVERLAYS = [
  ['#/build', 'station-menu', "document.querySelector('.mt-st .ovm').open = true"],
  ['#/services/invoices', 'del-dialog', "delDialog('claim:invoices:postgresql')"],
  ['#/delivery', 'token-panel', "document.querySelector('#lm-host [data-tok]').click()"],
  ['#/delivery', 'env-panel', "document.querySelector('#lm-host .lm-nb').click()"],
  ['#/settings', 'settings-open', "document.querySelectorAll('.set-g').forEach((g) => (g.open = true))"],
  ['#/settings', 'settings-preview', "sessionStorage.setItem('pacto-settings-pending', JSON.stringify({ 'mcp.requestsPerMinute': 80, profile: 'govern', 'delivery.automaticStaging': true, 'approvals.defaultApprovers': ['platform-core', 'preprod'] })); location.hash = '#/settings?step=preview'"],
  ['#/settings', 'settings-code', "openCode(0)"],
  ['#/services/invoices', 'code-drawer', 'openCode(0)'],
  ['#/settings', 'code-drawer', 'openCode(0)'],
  ['#/build/new?from=scratch&kind=offering&step=3', 'code-drawer', 'openCode(0)'],
  ['#/offerings/postgresql', 'code-drawer', 'openCode(0)'],
  ['#/build/environments', 'code-drawer', 'openCode(0)'],
  ['#/services/invoices', 'palette-pay', "openSearch(); const i = document.querySelector('#sq'); i.value = 'pay'; i.dispatchEvent(new Event('input'))"],
  ['#/services/invoices', 'palette-create', "openSearch(); const i = document.querySelector('#sq'); i.value = 'create'; i.dispatchEvent(new Event('input'))"],
  ['#/services/invoices', 'palette-empty', "openSearch(); const i = document.querySelector('#sq'); i.value = 'zzqx'; i.dispatchEvent(new Event('input'))"],
  ['#/services/invoices', 'palette-version', "openSearch(); const i = document.querySelector('#sq'); i.value = 'invoices@0'; i.dispatchEvent(new Event('input'))"],
  ['#/services/invoices', 'palette', 'openSearch()'],
  ['#/services/invoices', 'keys', 'showHelp()'],
  ['#/services/invoices', 'agents', 'openAgents()'],
  ['#/services/invoices', 'connect', 'openConnect()'],
  ['#/services/invoices', 'prompt-drawer', "document.querySelector('.prob-row [data-ap-prev]')?.click()"],
  ['#/build/new?from=scratch&kind=offering&step=3', 'code', 'openCode(0)'],
  ['#/delivery', 'vuln-gate', "[...document.querySelectorAll('[data-gate]')].find((b) => b.dataset.gate.includes('|vuln|'))?.click()"],
  ['#/vulnerabilities/CVE-2026-48213', 'code-drawer', 'openCode(0)'],
  ['#/services/invoices', 'palette-cve', "openSearch(); const i = document.querySelector('#sq'); i.value = 'CVE-2026'; i.dispatchEvent(new Event('input'))"],
  ['#/services/invoices', 'undo-toast', "toastAct('Approved promote invoices to production. Signing in 10 s.', 'x1')"],
];
// against the real build an overlay opens on its demo-named route; its script still calls mockup globals until its area is ported
export const OVERLAYS = REAL ? MOCK_OVERLAYS.map(([r, ...x]) => [real(r), ...x]) : MOCK_OVERLAYS;
// representative routes: the first route of each distinct path (query variants dropped) — the per-area sample for the costly checks
export const REPS = ROUTES.filter((r, i, a) => a.findIndex((x) => x.split('?')[0] === r.split('?')[0]) === i);
