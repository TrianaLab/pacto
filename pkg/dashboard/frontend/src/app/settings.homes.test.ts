// W5 P2 (#706 D13): Settings holds the installation's own facts only; every other settings group is edited with its
// platform object on Build > The platform. One table decides it (SETG[].home), and every page reads that table: Settings
// draws only its own groups, each platform part only its own, Find a setting and the palette land on a key's home, and
// every old address of a moved place redirects to its new home (never Page not found, never Home).
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { SETG, SETI, SET_HOME_HREF, homeOfKey, groupOfKey } from './data/api/settings.ts';
import { PAL_SETTINGS } from './palette.ts';
import { route, REDIRECTS } from './router.ts';
import { BUILD_GOALS } from './kit/vocab.ts';
import { handHrefs } from './hrefs.ratchet.test.ts';
import { readdirSync, statSync } from 'node:fs';

const src = (f: string) => readFileSync(join(__dirname, f), 'utf8');

describe('every settings key has one home (D13)', () => {
  it('each key sits in exactly one group, and each group names a home', () => {
    const seen = new Map<string, number>();
    for (const it of SETI) seen.set(it.key, (seen.get(it.key) ?? 0) + 1);
    expect([...seen].filter(([, n]) => n !== 1)).toEqual([]);
    for (const g of SETG) expect(Object.keys(SET_HOME_HREF), g.k).toContain(g.home);
  });
  it('Settings keeps the installation-wide facts; agents, safety rules and the data sources\' read switches move out', () => {
    const home = (k: string) => SETG.find((g) => g.k === k)?.home;
    expect(home('agents')).toBe('platform/agents');
    expect(home('security')).toBe('platform/safety');
    expect(home('integrations')).toBe('platform/sources');
    for (const k of ['identity', 'owners', 'oci', 'emergency', 'profile', 'delivery', 'advanced']) expect(home(k), k).toBe('settings');
    // the emergency-access switch is installation-wide: it stays in Settings, apart from the safety rules
    for (const k of ['delivery.breakGlass.enabled', 'delivery.breakGlass.windowMinutes']) expect(groupOfKey(k)?.home, k).toBe('settings');
    expect(SETG.some((g) => g.t === 'Integrations' || g.t === 'Connections')).toBe(false);
  });
  it('Settings draws only the groups of home settings, and a platform part only its own (the one editor, by home)', () => {
    const s = src('views/arrives/ViewSettings.svelte');
    expect(s).toMatch(/SETG\.filter\(\(g\) => g\.home === home &&/);
    // each settings tab names only groups of home settings
    const tabG = JSON.parse(s.match(/const TAB_G: Record<string, string\[\]> = (\{[^;]+\});/)![1].replace(/'/g, '"').replace(/(\w+):/g, '"$1":')) as Record<string, string[]>;
    expect(Object.values(tabG).flat().sort()).toEqual(SETG.filter((g) => g.home === 'settings').map((g) => g.k).sort());
  });
  it('Find a setting and the palette land on a key\'s home', () => {
    for (const it of SETI) {
      const p = PAL_SETTINGS.find((x) => x.t === it.label && !!x.kw?.includes(it.key))!;
      expect(p.h.split('?')[0], it.key).toBe(homeOfKey(it.key));
    }
    expect(homeOfKey('delivery.argocd.enabled')).toBe('#/build/path/sources');
    expect(homeOfKey('dashboard.mcp.enabled')).toBe('#/build/path/agents');
    expect(homeOfKey('vulnerabilities.severityThreshold')).toBe('#/build/path/safety');
    expect(homeOfKey('registry')).toBe('#/settings');
    // a match whose group lives elsewhere is a link to its home, never a row drawn on this page
    expect(src('views/arrives/ViewSettings.svelte')).toMatch(/withQ\(homeOfKey\(it\.key\), \{ q: it\.label \}\)/);
  });
});

describe('every old address of a moved place lands on its new home (D13)', () => {
  const land = (h: string) => { let r = route(h); for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to); return r; };
  const to = (h: string) => { let r = route(h), at = h; for (let i = 0; i < 6 && r.kind === 'redirect'; i++) { at = r.to; r = route(at); } return at; };
  it.each([
    ['#/sources', '#/build/path/sources'], ['#/sources/clusters', '#/build/path/clusters'], ['#/sources/add-cluster', '#/build/path/clusters/add'],
    ['#/sources/repositories', '#/build/path/sources/repositories'], ['#/sources/touched', '#/build/path/sources/touched'], ['#/sources/mesh-a', '#/build/path/sources/mesh-a'],
    ['#/sources/connect?kind=mesh&step=2', '#/build/path/sources/connect?kind=mesh&step=2'], ['#/sources?connect=1', '#/build/path/sources/connect?step=1'],
    ['#/clusters', '#/build/path/clusters'], ['#/repositories', '#/build/path/sources/repositories'], ['#/registry', '#/build/path/sources'],
    ['#/settings/agents', '#/build/path/agents'], ['#/connect', '#/build/path/agents'], ['#/delivery/autonomy', '#/build/path/agents'],
    ['#/settings/safety', '#/build/path/safety'], ['#/settings/connections', '#/settings/registry'], ['#/settings/advanced', '#/settings/chart'],
    ['#/settings?open=set-agents', '#/build/path/agents?open=set-agents'], ['#/settings?open=set-security', '#/build/path/safety?open=set-security'], ['#/settings?open=integrations', '#/build/path/sources?open=integrations'],
  ])('%s → %s', (from, want) => {
    expect(to(from)).toBe(want);
    expect(land(from).kind, `${from} draws a page`).toBe('area');
  });
  it('every Settings tab and every platform part is a page', () => {
    for (const h of ['#/settings/people', '#/settings/registry', '#/settings/emergency', '#/settings/chart', '#/build/path/sources', '#/build/path/clusters', '#/build/path/clusters/add', '#/build/path/agents', '#/build/path/safety']) expect(route(h).kind, h).toBe('area');
  });
});

// No link depends on a redirect: every address the app writes by hand and every Build goal is its final address, never a
// REDIRECTS source (so a moved place's home is written once, where it lives)
describe('no in-app address is a redirect source', () => {
  const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
  const redirected = (h: string) => { const p = h.slice(1).split('?')[0].split('#')[0]; return REDIRECTS.some(([rx]) => rx.test(p)); };
  // the old addresses W5 P2 moved: no source writes them again
  const MOVED = /^\/(sources|clusters$|repositories$|registry$|connect$|settings\/(agents|safety|connections|advanced)|delivery\/autonomy)/;
  it('no hand-written address names a moved place, and no Build goal is a redirect source', () => {
    const bad = files(__dirname).flatMap((f) => handHrefs(readFileSync(f, 'utf8')).filter((h) => MOVED.test(h.slice(1).split('?')[0])).map((h) => `${f.slice(__dirname.length + 1)}: ${h}`));
    expect(bad).toEqual([]);
    expect(Object.entries(BUILD_GOALS).filter(([, [, h]]) => redirected(h)).map(([g]) => g)).toEqual([]);
  });
  it('finds a moved address (seeded)', () => {
    expect(handHrefs("const a = '#/sources/clusters';").filter((h) => MOVED.test(h.slice(1).split('?')[0]))).toEqual(['#/sources/clusters']);
    expect(redirected('#/settings/agents')).toBe(true);
  });
});
