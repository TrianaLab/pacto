import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { guardLeave, leaveAsk, route, pageKey, samePage, viewKey, appHref, AREAS, REDIRECTS, type Area } from './router.ts';
import { navKey } from './ui.svelte.ts';

const PORTED = { ...AREAS };

describe('the port router', () => {
  afterEach(() => { for (const k of Object.keys(AREAS)) delete AREAS[k]; Object.assign(AREAS, PORTED); });

  it('canonicalises an empty or broken address to Home', () => {
    for (const h of ['', '#', '#/undefined', '#null']) expect(route(h)).toEqual({ kind: 'redirect', to: '#/' });
  });

  it('lands the superseded #/fleet scheme on the dashboard addresses', () => {
    expect(route('#/fleet/services/payments-service')).toEqual({ kind: 'redirect', to: '#/services/payments-service' });
    expect(route('#/fleet/graph')).toEqual({ kind: 'redirect', to: '#/' });
    expect(route('#/fleet')).toEqual({ kind: 'redirect', to: '#/' });
    // a bare catalog kind lands on Build's catalog door, where what no offering uses is edited (maintainer, 2026-12-17)
    // a bare catalog kind lands on Build's Offer something, where what no offering uses is edited (#600 M16 phase 10)
    expect(route('#/interfaces')).toEqual({ kind: 'redirect', to: '#/build/catalog' });
    expect(route('#/adapters/')).toEqual({ kind: 'redirect', to: '#/build/catalog' });
    expect(route('#/fleet/services/a?tab=b')).toEqual({ kind: 'redirect', to: '#/services/a?tab=b' });
    expect(route('#/vulnerabilities?show=x&q=1')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security&q=1' });
    expect(route('#/fleet/vulnerabilities')).toEqual({ kind: 'redirect', to: '#/?show=all&lens=security' });
  });

  it('opens the part of the page an anchor after the address names (build-29)', () => {
    expect(route('#/settings#breakglass')).toEqual({ kind: 'redirect', to: '#/settings?open=breakglass' });
  });

  it('lands the old ?scope= links on the Showing filter', () => {
    expect(route('#/?group=team&only=1&scope=fleet')).toEqual({ kind: 'redirect', to: '#/?group=team&only=1&show=all' });
    expect(route('#/?scope=me&show=all')).toEqual({ kind: 'redirect', to: '#/' });
    expect(route('#/metrics?scope=team')).toEqual({ kind: 'redirect', to: '#/metrics' });
    expect(route('#/?scope=other').kind).not.toBe('redirect');
  });

  it('opens Connect a data source from the old ?connect=1 address (flow audit C2)', () => {
    expect(route('#/sources?connect=1')).toEqual({ kind: 'redirect', to: '#/build/path/sources/connect?step=1' });
  });
  it('says nothing is at an address no area serves', () => {
    const r = route('#/nowhere/acme?tab=x');
    expect(r.kind).toBe('missing');
    if (r.kind === 'missing') {
      expect(r.route.seg).toEqual(['nowhere', 'acme']);
      expect(r.route.query.get('tab')).toBe('x');
    }
  });

  it('lands every old #/fleet address on the page that serves it now', () => {
    for (const [from, to] of [['#/fleet/targets/t1', '#/targets/t1'], ['#/fleet/people/alice', '#/people/alice'], ['#/fleet/clusters/eu', '#/clusters/eu'],
      ['#/fleet/repositories/r', '#/repositories/r'], ['#/fleet/feed', '#/audit'], ['#/fleet/owners/payments', '#/teams/payments'], ['#/fleet/impact?old=a', '#/'], ['#/fleet/impact?svc=pay&old=a', '#/services/pay/changes?old=a'], ['#/fleet/revisions/x', '#/'], ['#/fleet/environments/e', '#/']])
      expect(route(from), from).toEqual({ kind: 'redirect', to });
  });

  it('resolves a ported area to its chunk, keyed by page', () => {
    const load = async (): Promise<Area> => ({ pages: [] });
    AREAS.delivery = load;
    const r = route('#/delivery/history?q=a');
    expect(r).toMatchObject({ kind: 'area', key: '/delivery', load });
  });

  it('resolves a sub-page of another area\'s entity to its own area first', () => {
    const own = async (): Promise<Area> => ({ pages: [] });
    const svc = async (): Promise<Area> => ({ pages: [] });
    AREAS.services = svc;
    AREAS['services/*/changes'] = own;
    expect(route('#/services/a/changes')).toMatchObject({ kind: 'area', load: own });
    expect(route('#/services/a/contract')).toMatchObject({ kind: 'area', load: svc });
    expect(route('#/services/a')).toMatchObject({ kind: 'area', load: svc });
  });

  it('routes the catalog to its area and lands a golden paths list on the Offerings tab', () => {
    expect(route('#/offerings?tab=start')).toMatchObject({ kind: 'area', key: '/offerings' });
    expect(route('#/offerings/postgresql/request')).toEqual({ kind: 'redirect', to: '#/build/service?add=postgresql&from=offerings' });
    expect(route('#/offerings/requests/payments-service.postgresql')).toMatchObject({ kind: 'area' });
    // a golden path's create page is Build a service with it picked (D2), the address's own query kept
    expect(route('#/golden-paths/http-service/create')).toEqual({ kind: 'redirect', to: '#/build/service?gp=http-service' });
    expect(route('#/golden-paths/http-service/create?env=test&gp=x')).toEqual({ kind: 'redirect', to: '#/build/service?gp=http-service&env=test' });
    expect(route('#/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=start' });
    expect(route('#/fleet/golden-paths')).toEqual({ kind: 'redirect', to: '#/offerings?tab=start' });
    expect(route('#/fleet/golden-paths/http-service/create?x=1')).toEqual({ kind: 'redirect', to: '#/build/service?gp=http-service&x=1' });
    // Declare this service is the builder's adopt door (D3), its other keys kept; the drafts stay on the service's page
    expect(route('#/services/legacy-billing?declare=1')).toEqual({ kind: 'redirect', to: '#/build/service?adopt=legacy-billing&declare=1&from=service%3Alegacy-billing' });
    expect(route('#/services/legacy%20billing?env=test&declare=1')).toEqual({ kind: 'redirect', to: '#/build/service?adopt=legacy+billing&env=test&declare=1&from=service%3Alegacy+billing' });
    expect(route('#/services/legacy-billing?declare=1&drafts=1'), 'R8-09: declare is never dropped').toEqual({ kind: 'redirect', to: '#/build/service?adopt=legacy-billing&declare=1&from=service%3Alegacy-billing' });
    expect(route('#/fleet/services/gifts?declare=1')).toEqual({ kind: 'redirect', to: '#/build/service?adopt=gifts&declare=1&from=service%3Agifts' });
    expect(route('#/build?focus=env:prod')).toEqual({ kind: 'redirect', to: '#/build/path?focus=env%3Aprod' });
    expect(route('#/build?mode=code')).toEqual({ kind: 'redirect', to: '#/build/advanced' });
  });

  // D-168: a link never points at the page it is on; a tab's own path (a service's /history) is that page too, so every
  // "is this the page I am on" reads samePage, never a hand comparison of two addresses (the audit row of a service's
  // History tab linked to the service page it was on)
  it('reads the tabs of one page as that page, and no source compares two addresses by hand', () => {
    expect(samePage('#/services/a', '#/services/a/history?x=1')).toBe(true);
    expect(samePage('#/services/a?tab=history', '#/services/a/cost')).toBe(true);
    expect(samePage('#/services/a', '#/services/b')).toBe(false);
    const files: string[] = []; const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f)) files.push(p); } }; walk(join(__dirname, '..'));
    const hand = /split\('\?'\)\[0\]\s*[!=]==?\s*location\.hash\.split\('\?'\)\[0\]|location\.hash\.split\('\?'\)\[0\]\s*[!=]==?\s*\w+\.split\('\?'\)\[0\]/;
    expect(files.filter((f) => hand.test(readFileSync(f, 'utf8'))).map((f) => f.slice(f.indexOf('src/')))).toEqual([]);
  });

  it('keys a page without its drill', () => {
    expect(pageKey('/delivery/stages/')).toBe('/delivery');
    expect(viewKey('#/services/a?drill=x&tab=c')).toBe('/services/a?tab=c');
  });

  it('turns every server entity href into the app address, one way for every caller (frontend-09)', () => {
    for (const [from, to] of [
      ['/fleet/services/payments', '#/services/payments'], ['/fleet/externals/stripe', '#/externals/stripe'], ['/fleet/owners/team-a', '#/teams/team-a'],
      ['/fleet/domains/pay', '#/domains/pay'], ['/fleet/offerings/pg', '#/offerings/pg'], ['/fleet/sources/k8s-1', '#/build/path/sources/k8s-1'],
      ['/fleet/targets/eu%2Fpay%2Fapi', '#/targets/eu%2Fpay%2Fapi'], ['/fleet/repositories/r', '#/repositories/r'], ['/fleet/changes/pay?old=a', '#/changes/pay?old=a'],
      ['/fleet/revisions/x', '#/'], ['/fleet/environments/e', '#/'], ['/fleet/externals', '#/?fold=externals'], ['/fleet/attention', '#/'],
      ['#/services/a', '#/services/a'], ['/services/a', '#/services/a'], ['', ''], [undefined, ''],
    ] as [string | undefined, string][]) expect(appHref(from), String(from)).toBe(to);
    expect(appHref('/fleet/revisions/x', { parentService: 'payments' })).toBe('#/services/payments');
    expect(route('#/fleet/externals/stripe')).toEqual({ kind: 'redirect', to: '#/externals/stripe' });
  });
});

// The route inventory (#600 M16 phase 3): every page sits under a visible nav item, every link the code writes lands on
// a page, and every deleted address lands on the live page that answers it now.
const ROOT = join(process.cwd(), 'src/app');
const sidebar = [...readFileSync(join(ROOT, 'Frame.svelte'), 'utf8').matchAll(/<a [^>]*href="#\/[^"]*" data-route="([a-z-]+)"/g)].map((m) => m[1]);
// where an address finally lands: a page of an area, or 'missing'
const land = (h: string): string => {
  let r = route(h);
  for (let i = 0; r.kind === 'redirect' && i < 8; i++) r = route(r.to);
  return r.kind === 'area' ? 'area' : r.kind;
};

// The deleted addresses and the live page each lands on now.
const DELETED: [from: string, to: string][] = [
  ['#/graph', '#/'], ['#/graph?group=team', '#/?group=team'], ['#/feed', '#/audit'], ['#/welcome', '#/'], ['#/me', '#/'], ['#/glossary', '#/?glossary=1'],
  ['#/changes', '#/'], ['#/changes?svc=payments', '#/services/payments/changes'], ['#/changes?service=payments', '#/services/payments/changes'],
  ['#/services/payments/versions/2.2.0', '#/services/payments/v/2.2.0'], ['#/services/payments/diff?from=1.0.0&to=2.0.0', '#/services/payments/changes?compare=1.0.0..2.0.0'],
  ['#/diff?service=payments&from=1.0.0&to=2.0.0', '#/services/payments/changes?compare=1.0.0..2.0.0'], ['#/diff', '#/'],
  ['#/services', '#/?group=domain'], ['#/domains', '#/?group=domain'], ['#/owners', '#/?group=team'], ['#/teams', '#/?group=team'], ['#/owners/payments', '#/teams/payments'],
  ['#/externals', '#/?fold=externals'], ['#/repositories', '#/build/path/sources/repositories'], ['#/clusters', '#/build/path/clusters'], ['#/registry', '#/build/path/sources'], ['#/vulnerabilities', '#/?show=all&lens=security'],
  ['#/golden-paths', '#/offerings?tab=start'], ['#/interfaces', '#/build/catalog'], ['#/adapters', '#/build/catalog'], ['#/connect', '#/build/path/agents'],
  ['#/offerings?tab=golden-paths', '#/offerings?tab=start'], ['#/offerings?tab=interfaces', '#/build/catalog'], ['#/offerings?tab=offerings', '#/offerings'],
  ['#/offerings/postgresql/create?step=1&svc=gifts', '#/services/gifts?edit=1&add=postgresql'],
  // Request is the service builder with the offering added (cold test 1, R3)
  ['#/offerings/postgresql/request?for=gifts', '#/services/gifts?edit=1&add=postgresql'], ['#/offerings/postgresql/request', '#/build/service?add=postgresql&from=offerings'], ['#/offerings/-/create?step=0', '#/offerings?tab=add&step=0'],
  // Build builds, Offerings consumes (#600 M16 phase 13b-2): an old address that changed an offering lands on its Build page
  // cold test 5 M14: the editor of a service has one address, its page in Edit; Create a service is the builder's one
  // chooser (r4 C15)
  ['#/build/service/payments?env=test', '#/services/payments?edit=1&env=test'], ['#/build/new?goal=service', bh({}, 'build')], ['#/build?goal=service', bh({}, 'build')], ['#/build?goal=environment', '#/build/path?focus=new:env'], ['#/build?goal=source', '#/build/path/sources/connect?step=1'],
  ['#/offerings/s3-bucket?accept=1', '#/build/offer/s3-bucket?accept=1'], ['#/offerings/postgresql?bind=prod', '#/build/offer/postgresql?bind=prod&tab=built'],
  // Build has three doors (maintainer, 2026-12-17): Offer something and Golden paths are The catalog, their query kept
  ['#/build/offer', '#/build/catalog'], ['#/build/offer?import=adapter', '#/build/catalog?import=adapter'], ['#/build/golden-paths', '#/build/catalog?open=golden'],
  ['#/build/new?goal=interface', '#/build/catalog?import=interface'], ['#/build/new?goal=producer', '#/build/path/clusters/add'],
];
// The addresses the plan retargets once the page that answers them is rebuilt, with the phase that rebuilds it. Until
// then each still draws its own live page; the phase that lands the new page moves its row into DELETED.
const LATER: [from: string, phase: number][] = [
  ['#/services/payments/contract', 7], ['#/externals/stripe/changes', 7], ['#/targets/eu/payments/web', 7], ['#/delivery/published', 8], ['#/delivery/stages', 8],
  ['#/delivery/autonomy', 8], ['#/build/environments', 9], ['#/build/new?goal=environment', 9], ['#/build/new?goal=gate', 9], ['#/build/new?goal=offer', 9], ['#/build/registry', 9],
  ['#/metrics/runs', 11], ['#/sources/add-cluster', 11],
];

// Every '#/...' address the views write, as written in their source (a ${...} part read as a name).
function written(): [file: string, href: string][] {
  const out: [string, string][] = [];
  const walk = (d: string) => {
    for (const f of readdirSync(d)) {
      const p = join(d, f);
      if (statSync(p).isDirectory()) { if (f !== 'testdata' && f !== '__snapshots__') walk(p); continue; }
      if (!/\.(svelte|ts)$/.test(f) || /\.test\.ts$|\.fixtures?\./.test(f)) continue;
      for (const m of readFileSync(p, 'utf8').matchAll(/["'`](#\/[^"'`\s<>{}]*(?:\$\{[^}]*\}[^"'`\s<>{}]*)*)["'`]/g)) out.push([p.slice(ROOT.length + 1), m[1].replace(/\$\{[^}]*\}/g, 'x')]);
    }
  };
  walk(ROOT);
  return out;
}

describe('the route inventory (#600 M16 phase 3)', () => {
  it('puts every area under a visible nav item: the sidebar has three groups and seven items (W5 P2: Data sources is a part of Build > The platform)', () => {
    expect(sidebar).toEqual(['home', 'delivery', 'offerings', 'build', 'metrics', 'audit', 'settings']);
    for (const k of Object.keys(AREAS)) expect(sidebar, `#/${k} lights a nav item`).toContain(navKey('/' + k.replace(/\*/g, 'x') + (k ? '/x' : '')));
  });

  it('lands every deleted address on the live page that answers it, in one step', () => {
    for (const [from, to] of DELETED) {
      expect(route(from), from).toEqual({ kind: 'redirect', to });
      expect(land(to), to).toBe('area');
    }
  });

  it('keeps every address a later phase retargets on a live page until then', () => {
    for (const [from] of LATER) expect(land(from), from).toBe('area');
  });

  it('resolves every address the views write: no link leads to Page not found', () => {
    // an address whose first segment is a name (#/${page}/...) is the caller's, checked where it is built
    const bad = written().filter(([, h]) => !h.startsWith('#/x') && land(h) !== 'area');
    expect(bad).toEqual([]);
  }, 30000); // it reads every view's source: slow on a loaded runner

  it('says Page not found only for an address nothing answers', () => {
    expect(land('#/nowhere')).toBe('missing');
    expect(land('#/teams/payments')).toBe('area');
    expect(land('#/people/alice@example.com')).toBe('area');
  });
});

// The sidebar and the breadcrumb name the same section for a page (cold test minor 3): an interface or adapter page is
// Build's, as its breadcrumb says, and a page whose breadcrumb starts at no section starts at the sidebar's.
describe('the section of a page', () => {
  it('is the same in the sidebar and the breadcrumb', async () => {
    const { navKey } = await import('./ui.svelte.ts');
    expect([navKey('/interfaces/backup'), navKey('/adapters/cnpg'), navKey('/services/a'), navKey('/golden-paths/x'), navKey('/clusters/c')]).toEqual(['build', 'build', 'home', 'offerings', 'build']);
    const { mount, unmount, flushSync } = await import('svelte');
    const { default: Crumb } = await import('./kit/Crumb.svelte');
    location.hash = '#/clusters/c1';
    const app = mount(Crumb, { target: document.body, props: { parts: [['c1']] } });
    flushSync();
    expect([...document.querySelectorAll('.crumb a, .crumb [aria-current]')].map((a) => a.textContent)).toEqual(['Build', 'c1']);
    unmount(app); document.body.innerHTML = '';
  });
});

// cold test 5 M14: one in-app leave guard; a page with unpublished work registers what to say, and only its own release
// drops it
describe('guardLeave', () => {
  it('asks what the registered page says about the address, until it lets go', () => {
    expect(leaveAsk('#/delivery')).toBe('');
    const off = guardLeave((to) => (to.startsWith('#/build') ? '' : 'Two changes are not published.'));
    expect(leaveAsk('#/delivery')).toBe('Two changes are not published.');
    expect(leaveAsk('#/build/service')).toBe('');
    const other = guardLeave(() => 'other');
    off();
    expect(leaveAsk('#/delivery'), 'an older release never drops a newer guard').toBe('other');
    other();
    expect(leaveAsk('#/delivery')).toBe('');
  });
});

// V34: an old tab address lands on the page that answers it now, never a silent Now
import { it as itR, expect as exR } from 'vitest';
itR('V34: Delivery\'s old Stages tab redirects to the platform path, its autonomy tab to where autonomy is changed (R8-09)', () => {
  exR(route('#/delivery/stages')).toEqual({ kind: 'redirect', to: '#/build/path' });
  exR(route('#/delivery/autonomy')).toEqual({ kind: 'redirect', to: '#/build/path/agents' });
});

import { builderHref as bh } from './kit/doors.ts';
// R10-35 (RC74) detector: the sidebar folds only on the person's own toggle. No page, the builder included, folds it on
// its own: the Frame reads only the person's stored choice (navPref) on every route.
describe('the sidebar keeps the shell state', () => {
  it('folds only on the person\'s toggle, on every page', () => {
    const src = readFileSync(join(__dirname, 'Frame.svelte'), 'utf8');
    expect(src).toMatch(/navC = navPref\(\);/);
    expect(src).not.toMatch(/builderFolds\(/);
    expect(src).toMatch(/localStorage\.setItem\('pacto-nav'/);
  });
});

// W29 W30 (RC24): a redirect to another page is said, never silent; a query that only re-reads stays quiet
import { movedTo } from './router.ts';
describe('movedTo', () => {
  it('names where an old address went', () => {
    expect(movedTo('#/delivery/autonomy')).toBe('#/build/path/agents');
    expect(movedTo('#/externals')).toBe('#/?fold=externals');
    expect(movedTo('#/services/x')).toBeNull();
  });
});

// X8 (W29 W30, RC24): every redirect of the table, walked from an address it matches, either lands on the same page or
// names where it went (movedTo, the notice Root draws above the page)
describe('every redirect is said', () => {
  const sample = (re: RegExp) => '#' + re.source.replace(/^\^|\$$/g, '').replace(/\(\?:[^)]*\)\??/g, '').replace(/\(\\\/\.\*\)\?/g, '').replace(/\(([a-z-]+)(?:\|[a-z-]+)*\)/g, '$1')
    .replace(/\(\[\^\/\]\+\)|\(\.\+\)/g, 'x').replace(/\(\.\*\)/g, '').replace(/\\\/\?/g, '').replace(/\\\//g, '/').replace(/\?/g, '');
  it.each(REDIRECTS.map(([re, to]) => [sample(re), to] as const))('%s', async (from) => {
    const { movedTo, pathOf } = await import('./router.ts');
    const r = route(from);
    expect(r.kind, `${from} redirects`).toBe('redirect');
    const to = r.kind === 'redirect' ? r.to : '';
    if (pathOf(to) !== pathOf(from)) expect(movedTo(from), `${from} names where it went`).toBe(to);
  });
});

// R5-34, R16-11 (RC52): every tab of a service has one address form, the path its tab link writes; the ?tab= form lands on it
import { route as rt } from './router.ts';
import { svcTabs } from './views/changes/changes.ts';
it('a service tab has one address, its path, and ?tab= lands on it (R5-34, R16-11)', () => {
  for (const [label, href, , id] of svcTabs('orders', 'overview').items) {
    expect(href, `${label} is a path`).not.toContain('?');
    expect(rt(href).kind, `${label} draws a page`).toBe('area');
    if (id !== 'overview') expect(rt(`#/services/orders?tab=${id}&show=all`), `?tab=${id}`).toEqual({ kind: 'redirect', to: `${href}?show=all` });
  }
});

// R6-09 (RC52) detector: an old address that lands in another area must land on the page that answers the question the
// old one answered (#/delivery/autonomy asked who approves and landed on Path to production, which never says). Every such
// redirect declares its question here and the words its target answers it with, found in the target area's sources; a new
// cross-area redirect without an answer fails, so a stale table cannot send a reader to a page that says nothing about it.
import { readdirSync as rdR, readFileSync as rfR, statSync as stR } from 'node:fs';
import { join as jnR } from 'node:path';
describe('every redirect that leaves its area lands on the page that answers its question (R6-09, RC52)', () => {
  const ANSWERS: Record<string, [question: string, dir: string, words: RegExp]> = {
    '/fleet': ['what the fleet holds', 'views/home', /Showing/], '/fleet/graph': ['how services connect', 'views/home', /Showing/],
    '/fleet/impact': ['what a change breaks', 'views/changes', /break/i], '/fleet/revisions': ['what runs where', 'views/home', /Showing/],
    '/graph': ['how services connect', 'views/home', /Showing/], '/feed': ['what happened', 'views/ops', /Audit log/],
    '/welcome': ['where to start', 'views/home', /Showing/], '/glossary': ['what a word means', '.', /GlossaryDialog/],
    '/vulnerabilities': ['which vulnerabilities affect the fleet', 'views/home', /Security/], '/golden-paths': ['which golden paths can start a service', 'views/offerings', /golden path/i],
    '/interfaces': ['which interfaces the catalog has', 'views/arrives', /interface/i], '/services': ['which services exist', 'views/home', /domain/i],
    '/owners': ['which teams own what', 'views/home', /team/i], '/externals': ['which external systems are used', 'views/home', /External/],
    '/repositories': ['which repositories Pacto reads', 'views/ops', /Repositories/], '/clusters': ['which clusters Pacto reads', 'views/ops', /PLATFORM_PARTS\.clusters/],
    '/registry': ['where contracts are published', 'views/ops', /registry/i], '/connect': ['how agents connect', 'views/arrives', /agent/i],
    // W5 P2 (#706 D13): the platform plane's parts, on Build > The platform
    '/sources': ['where Pacto reads from', 'views/ops', /Where Pacto reads from/], '/sources/clusters': ['which clusters Pacto reads', 'views/ops', /PLATFORM_PARTS\.clusters/],
    '/sources/add-cluster': ['how a cluster joins', 'views/ops', /Add a cluster/], '/settings/agents': ['what each agent may do', 'views/arrives', /what each agent may do/],
    '/settings/safety': ['what admission refuses and which risks are accepted', 'views/arrives', /Accepted risks/],
    '/build/environments': ['which environments exist', 'views/arrives', /Path to production/], '/delivery/environments': ['which environments exist', 'views/arrives', /Path to production/],
    '/delivery/stages': ['which Stages a version moves through', 'views/arrives', /Path to production/],
    '/delivery/autonomy': ['how far each agent goes on its own', 'views/arrives', /what each agent may do/],
    '/golden-paths/x/create': ['how a golden path starts a service', 'views/arrives', /golden path/i],
    '/offerings/-/create': ['how an offering is added', 'views/offerings', /add/i],
    '/fleet/externals': ['which external systems are used', 'views/home', /External/], '/fleet/vulnerabilities': ['which vulnerabilities affect the fleet', 'views/home', /Security/],
    '/owners/x': ['what a team owns', 'views/entity', /Members/], '/build/service/x': ['how a service is edited', 'views/entity', /edit/i],
  };
  const src = (d: string): string => { const p = jnR(__dirname, d); return stR(p).isDirectory() ? rdR(p).filter((f) => /\.(svelte|ts)$/.test(f) && !f.endsWith('.test.ts')).map((f) => rfR(jnR(p, f), 'utf8')).join('\n') : rfR(p, 'utf8'); };
  const head = (p: string) => p.split('/').filter(Boolean)[0] ?? '';
  const sample = (re: RegExp) => re.source.replace(/^\^|\$$/g, '').replace(/\(\\\/\.\*\)\?/g, '').replace(/\(([a-z-]+)(?:\|[a-z-]+)*\)/g, '$1').replace(/\(\[\^\/\]\+\)|\(\.\+\)/g, 'x').replace(/\(\.\*\)/g, '').replace(/\\\/\?/g, '').replace(/\\\//g, '/').replace(/\?/g, '');
  const cross = REDIRECTS.map(([re, to]) => [sample(re), to] as const).filter(([from, to]) => head(from) !== head(to.split('?')[0]) && !(head(from) === 'fleet' && /\$\d/.test(to)));
  it.each(cross)('%s → %s', (from) => {
    const a = ANSWERS[from];
    expect(a, `${from}: declare the question it answered and where its target answers it`).toBeTruthy();
    expect(src(a![1]), `${from} asked ${a![0]}`).toMatch(a![2]);
  });
});

// R8-09 (RC52): one URL per page: a team or a cluster named by another spelling is replaced by its own name
import { canonicalOf } from './router.ts';
it('a team or cluster page answers on one URL (R8-09)', async () => {
  const r = (h: string) => { const x = route(h); if (x.kind !== 'area') throw new Error(h); return x.route; };
  expect(canonicalOf(r('#/teams/team%3Apayments?tab=x'), 'teams', 'payments')).toBe('#/teams/payments?tab=x');
  expect(canonicalOf(r('#/teams/payments'), 'teams', 'payments')).toBeNull();
  expect(canonicalOf(r('#/clusters/uid-123'), 'clusters', 'us-west')).toBe('#/clusters/us-west');
  const { pages } = await import('./views/entity/entity.ts');
  expect(pages[0].canonical?.({ model: { kind: 'owner', name: 'payments' } }, r('#/teams/team%3Apayments'))).toBe('#/teams/payments');
  expect(pages[0].canonical?.({ model: { kind: 'service', name: 'x' } }, r('#/services/y'))).toBeNull();
  // RC84: a contract that stands for an outside system answers on the system's own page
  expect(pages[0].canonical?.({ model: { kind: 'external', name: 'stripe' } }, r('#/services/stripe-api?tab=x'))).toBe('#/externals/stripe?tab=x');
  expect(pages[0].canonical?.({ model: { kind: 'external', name: 'stripe' } }, r('#/externals/stripe'))).toBeNull();
});

// R10-13 (RC52): a breadcrumb opens its resolved parent. For every redirect of the table (and every queryMove a Build goal
// takes), a crumb that holds the old address as its back= never resolves to the page it sits on, so a crumb cannot loop
// (Build > New service once held back=#/build?goal=service, which redirected straight back to New service).
import { parentHref, pathOf as pathR } from './router.ts';
import { BUILD_GOALS } from './kit/vocab.ts';
describe('a crumb never resolves to its own page (R10-13)', () => {
  const sample = (re: RegExp) => '#' + re.source.replace(/^\^|\$$/g, '').replace(/\(\?:[^)]*\)\??/g, '').replace(/\(\\\/\.\*\)\?/g, '').replace(/\(([a-z-]+)(?:\|[a-z-]+)*\)/g, '$1')
    .replace(/\(\[\^\/\]\+\)|\(\.\+\)/g, 'x').replace(/\(\.\*\)/g, '').replace(/\\\/\?/g, '').replace(/\\\//g, '/').replace(/\?/g, '');
  const olds = [...REDIRECTS.map(([re]) => sample(re)), ...Object.keys(BUILD_GOALS).map((g) => `#/build?goal=${g}`), ...Object.keys(BUILD_GOALS).map((g) => `#/build/new?goal=${g}`)];
  it.each(olds.filter((o) => route(o).kind === 'redirect'))('%s held as a back address', (old) => {
    const r = route(old);
    const here = r.kind === 'redirect' ? r.to : old;
    const h = parentHref(old, here);
    if (h) expect(pathR(h), `${old} as a crumb on ${here}`).not.toBe(pathR(here));
  });
  it('the Build crumb of New service opens Build, and an address that does not redirect is kept as written', () => {
    expect(parentHref('#/build?goal=service', '#/build/service?from=build')).toBe('#/build');
    expect(parentHref('#/services/orders', '#/services/orders/history')).toBe('#/services/orders');
    expect(parentHref('#/owners/commerce', '#/')).toBe('#/teams/commerce');
  });
});

// R10-13 (RC52): an unknown sub-route of an area that declares its sub-routes is that area's typed not-found, and every
// declared sub-route opens one of the area's own pages (never its home drawn for a name it does not know)
import { unknownSub, SUBROUTES } from './data/urlParams.ts';
describe('unknown sub-routes are the typed not-found (R10-13)', () => {
  it('names the kind of page and the way back', () => {
    expect(unknownSub('/build/nonexistent')).toEqual({ kind: 'Build page', name: 'nonexistent', back: ['Build', '#/build'] });
    expect(unknownSub('/delivery/nope')).toMatchObject({ kind: 'Delivery page' });
    expect(unknownSub('/build')).toBeNull();
    expect(unknownSub('/services/orders')).toBeNull();
  });
  it.each(Object.entries(SUBROUTES).flatMap(([a, d]) => d.subs.map((s) => [a, s] as const)))('%s/%s is a page of its area, never a not-found', (a, s) => {
    expect(unknownSub(`/${a}/${s}`)).toBeNull();
    expect(route(`#/${a}/${s}/x`).kind).not.toBe('missing');
  });
});

// R11-35 (RC74): the title and trail of a page come from its route record, the same in its error state
import { routeTitle } from './ui.svelte.ts';
describe('the route record titles every state', () => {
  it('names the object an address names, under a sub-route too', () => {
    expect(routeTitle('/delivery/decisions/payments/pay-1-8-0')).toEqual({ title: 'Decision pay-1-8-0', parts: [['Delivery', '/delivery'], ['pay-1-8-0']] });
    expect(routeTitle('/services/legacy-billing').title).toBe('Service legacy-billing');
    expect(routeTitle('/stages/payments-service/prod').title).toBe('Stage payments-service prod');
    expect(routeTitle('/services/subscriptions/data/database'), 'R18-11: a failed data box is titled by the box and its service').toEqual({ title: 'database of subscriptions', parts: [['subscriptions', '/services/subscriptions'], ['database']] });
    expect(routeTitle('/delivery').title).toBe('Delivery');
    expect(routeTitle('/').title).toBe('Home');
    for (const p of ['/delivery/decisions/a/b', '/build/offer/postgresql', '/clusters/eu-prod']) expect(routeTitle(p).title, p).not.toBe(routeTitle(p).parts[0]?.[0]);
  });
});

// One figure, one place: a fact's home is an address a page lands on, never one REDIRECTS sends elsewhere (the detector
// judges a figure where its page landed, so a home that redirects would turn every figure at home into a stray)
describe('fact homes are landing addresses', () => {
  it('no fact home and no scope home is a redirect source', async () => {
    const homes = (await import('./data/testdata/facts-homes.json')).default as Record<string, string>;
    const scoped = JSON.stringify((await import('./data/testdata/facts-scope-homes.json')).default).match(/#\/[^"]*/g) ?? [];
    const redirected = [...Object.values(homes), ...scoped].map((h) => h.slice(1).split('?')[0]).filter((p) => REDIRECTS.some(([rx]) => rx.test(p)));
    expect([...new Set(redirected)]).toEqual([]);
  });
});
