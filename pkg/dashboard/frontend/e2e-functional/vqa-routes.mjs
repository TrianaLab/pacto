import { REAL } from './env.mjs';
import { real } from './names.mjs';
// MOCK_ROUTES: the routes as the jobs write them. REAL_ROUTES: the same routes with demo names (names.mjs), minus the
// ?variant= explorations and the ?demo= ?load= ?org= fixture switches, which only the demo engine reads. Every
// route-map.yaml route is one of them, so its `dashboard:` hash is in REAL_ROUTES too. ROUTES is the set the run uses.
export const MOCK_ROUTES = `#/
#/?show=all
#/audit
#/audit?act=promoted&range=7d
#/audit?range=custom&from=2026-11-18T00:00&to=2026-11-19T23:59
#/audit?reg=harbor.labs.acme.io
#/audit?focus=ev:e3
#/build/path/sources?focus=src:argocd
#/build/path/sources?focus=src:oci
#/build/path/sources?focus=src:core
#/build/path/sources?focus=src:crossplane
#/build/path/sources?focus=src:opencost
#/build/path?focus=env:production
#/build/path/sources/connect?kind=argocd&step=2&scope=hub/platform-system
#/?full=1
#/build
#/build
#/build/path
#/build/path?focus=new:env
#/build/path?focus=ins:test%3Eprod:1
#/build/path?focus=ladder:test%3Eprod
#/build/offer
#/build/golden-paths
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
#/services/legacy-billing?drafts=1
#/services/invoices/contract
#/services/shipping-quote-3/contract?compare=3.3.16..4.0.0
#/services/shipping-quote-3/v/4.0.0
#/externals/stripe
#/externals/github-2
#/repositories/github.com/acme/analytics-batch
#/targets/hub/team-billing/Deployment/invoices
#/?group=team
#/?group=team&fold=list
#/teams/payments-edge
#/people/sven.T
#/?group=env
#/build/advanced
#/settings/chart
#/offerings/postgresql/create?step=2
#/clusters/eu-prod
#/domains/shipping
#/offerings
#/offerings?tab=golden-paths
#/offerings/postgresql
#/offerings/kafka-topic?accept=1
#/offerings/postgresql/create?step=1
#/golden-paths/go-http-postgres
#/delivery?ladder=regulated #/services/invoices/changes #/services/invoices/changes?compare=0.3.0..1.0.0 #/externals/stripe/changes #/offerings/dns-record #/offerings/dns-record/create?step=1 #/services?ctx=cl%3Aeu-prod
#/delivery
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
#/build/path/sources
#/build/path/sources?connect=1
#/build/path/sources?approve=ap-dev
#/build/path/sources/k8s-production
#/clusters/us-west
#/settings
#/settings?view=reader
#/settings?via=argocd
#/settings?xto=oci&xscope=eu-prod
#/settings?xerr=unreachable
#/settings?xerr=person&view=reader
#/audit?act=exported
#/audit?act=exported&view=chain
#/build/new?goal=offer&step=1
#/build/new?goal=offer&step=2
#/build/new?goal=offer&step=3
#/build/new?goal=offer&step=4
#/build/new?goal=golden-path&step=1
#/build/new?goal=golden-path&step=2
#/build/new?goal=golden-path&step=3
#/build/new?goal=golden-path&step=4
#/build/new?goal=agent&step=1
#/build/new?goal=agent&step=2
#/build/new?goal=agent&step=3
#/build/new?goal=agent&step=4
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
#/build/path/sources?focus=src:ci
#/audit?act=SBOM%20attached,scan%20attached,VEX%20recorded,exception%20approved
#/build/path?focus=gb:vuln
#/services/payments-worker
#/build/path/safety?open=security
#/build/path?focus=env:prod/gate:test>prod:test>prod
#/delivery?focus=env:production
#/build/path/sources?focus=src:core
#/stages/payments-api/production
#/stages/invoices/prod
#/services/payments-api/contract
#/metrics?lens=cost&window=30
#/offerings?view=reader
#/audit?env=production`.split(/\s+/).filter((r, i, a) => r && a.indexOf(r) === i); // one route per token, deduplicated
export const MOCK_ONLY = /[?&](variant|demo|load|org)=/;
export const REAL_ROUTES = MOCK_ROUTES.filter((r) => !MOCK_ONLY.test(r)).map(real).filter((r, i, a) => a.indexOf(r) === i);
export const ROUTES = REAL ? REAL_ROUTES : MOCK_ROUTES;
// overlays opened by script on a base route
export const MOCK_OVERLAYS = [
  ['#/build/path', 'station-panel', "document.querySelector('.mt-map [data-mst]').click()"],
  ['#/services/invoices', 'del-dialog', "delDialog('claim:invoices:postgresql')"],
  ['#/delivery', 'token-panel', "document.querySelector('#lm-host [data-tok]').click()"],
  ['#/delivery', 'env-panel', "document.querySelector('#lm-host .lm-nb').click()"],
  ['#/settings', 'settings-open', "document.querySelectorAll('.set-g').forEach((g) => (g.open = true))"],
  ['#/settings', 'settings-preview', "sessionStorage.setItem('pacto-settings-pending', JSON.stringify({ 'mcp.requestsPerMinute': 80, profile: 'govern', 'delivery.automaticStaging': true, 'approvals.defaultApprovers': ['platform-core', 'preprod'] })); location.hash = '#/settings?step=preview'"],
  ['#/settings', 'settings-code', "openCode(0)"],
  ['#/services/invoices', 'code-drawer', 'openCode(0)'],
  ['#/settings', 'code-drawer', 'openCode(0)'],
  ['#/build/new?goal=offer&step=3', 'code-drawer', 'openCode(0)'],
  ['#/offerings/postgresql', 'code-drawer', 'openCode(0)'],
  ['#/services/invoices', 'palette-pay', "(async () => { openSearch(); let i; for (let n = 0; n < 100 && !(i = document.querySelector('#sq')); n++) await new Promise((r) => setTimeout(r, 30)); i.value = 'pay'; i.dispatchEvent(new Event('input')); })()"],
  ['#/services/invoices', 'palette-create', "(async () => { openSearch(); let i; for (let n = 0; n < 100 && !(i = document.querySelector('#sq')); n++) await new Promise((r) => setTimeout(r, 30)); i.value = 'create'; i.dispatchEvent(new Event('input')); })()"],
  ['#/services/invoices', 'palette-empty', "(async () => { openSearch(); let i; for (let n = 0; n < 100 && !(i = document.querySelector('#sq')); n++) await new Promise((r) => setTimeout(r, 30)); i.value = 'zzqx'; i.dispatchEvent(new Event('input')); })()"],
  ['#/services/invoices', 'palette-version', "(async () => { openSearch(); let i; for (let n = 0; n < 100 && !(i = document.querySelector('#sq')); n++) await new Promise((r) => setTimeout(r, 30)); i.value = 'invoices@0'; i.dispatchEvent(new Event('input')); })()"],
  ['#/services/invoices', 'palette', 'openSearch()'],
  ['#/services/invoices', 'keys', 'showHelp()'],
  ['#/services/invoices', 'agents', 'openAgents()'],
  ['#/services/invoices', 'connect', 'openConnect()'],
  ['#/services/invoices', 'prompt-drawer', "document.querySelector('#todo-rail [data-ap-prev], .prob-row [data-ap-prev]')?.click()"],
  ['#/build/new?goal=offer&step=3', 'code', 'openCode(0)'],
  ['#/delivery', 'vuln-gate', "[...document.querySelectorAll('[data-gate]')].find((b) => b.dataset.gate.includes('|vuln|'))?.click()"],
  ['#/vulnerabilities/CVE-2026-48213', 'code-drawer', 'openCode(0)'],
  ['#/services/invoices', 'palette-cve', "(async () => { openSearch(); let i; for (let n = 0; n < 100 && !(i = document.querySelector('#sq')); n++) await new Promise((r) => setTimeout(r, 30)); i.value = 'CVE-2026'; i.dispatchEvent(new Event('input')); })()"],
  ['#/services/invoices', 'undo-toast', "toastAct('Approved promote invoices to production. Signing in 10 s.', 'x1')"],
];
// an overlay opens on its demo-named route
export const OVERLAYS = REAL ? MOCK_OVERLAYS.map(([r, ...x]) => [real(r), ...x]) : MOCK_OVERLAYS;
// representative routes: the first route of each distinct path (query variants dropped) — the per-area sample for the costly checks
export const REPS = ROUTES.filter((r, i, a) => a.findIndex((x) => x.split('?')[0] === r.split('?')[0]) === i);
