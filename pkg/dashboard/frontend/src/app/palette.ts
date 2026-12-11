// The redesigned command palette (paletteIndex filtering, ranking and grouping, palMark), without the DOM.
import type { PaletteItem } from './ui.svelte.ts';
import { NEW_LADDER } from './kit/vocab.ts';

export const PAL_G: [string, string[]][] = [['Services', ['Service', 'Inferred service', 'Contract', 'External system']], ['Actions', ['Action']], ['Teams', ['Owner', 'Person']], ['Domains', ['Domain']], ['Offerings', ['Offering']], ['Golden paths', ['Golden path']], ['Interfaces and adapters', ['Interface', 'Adapter']], ['Clusters and environments', ['Cluster', 'Environment', 'Ladder']], ['Stages', ['Stage']], ['Repositories', ['Repository']], ['Advisories', ['Advisory']]];
export type Group = { g: string; list: PaletteItem[]; n: number };

// paletteIndex() commands: navigation, the frame's own commands (theme, shortcuts, agents, prompts) and the
// Showing scope. s holds the words a command also answers to; they are matched, never shown. The decisions waiting for
// the person join them from the Delivery inbox (data layer).
const A = (t: string, h: string, s = '', pin = 0): PaletteItem => ({ k: 'Action', t, h, ...(s ? { s } : {}), ...(pin ? { pin } : {}) });
export const PAL_ACTIONS: PaletteItem[] = [
  A('Create in Build: offering, golden path, environment, gate (a block)', '#/build/new?step=1', 'new environment, offering, golden path, gate, agent access, integration, interface, adapter, producer or catalog', 1),
  A('Create a service', '#/offerings?tab=golden-paths', 'new service golden path template start'), A('Create an offering', '#/build/new?goal=offer&step=1'), A('Create a golden path', '#/build/new?goal=golden-path&step=1'), A('Create a gate', '#/build/new?goal=gate&step=1'),
  A('Create an environment', '#/build/new?goal=environment&step=1', 'new environment staging namespace cluster'), A('New ladder', NEW_LADDER, 'create a ladder promotion order'),
  A('Connect a data source', '#/sources/connect?step=1', 'connect integration tool argo flux backstage crossplane registry ci'), A('Add a cluster', '#/sources/add-cluster', 'join member cluster fleet'),
  A('New agent access', '#/build/new?goal=agent&step=1', 'agent access mcp read only propose changes'),
  // the import or install of every other catalog kind, each opening its one flow in Build (#600 M15l D3, D15)
  A('Import an interface', '#/build/new?goal=interface&step=1', 'add interface canonical'), A('Import an adapter', '#/build/new?goal=adapter&step=1', 'add adapter implementation'),
  A('Install a producer', '#/sources?focus=src:crossplane&install=1', 'add producer crossplane provider package'), A('Import a catalog', '#/build/new?goal=catalog&step=1', 'add remote signed catalog starter'),
  A('Request an offering for a service', '#/offerings/-/create?step=0', 'use offering claim request infrastructure database', 1),
  A('Home grouped by domain', '#/?group=domain', 'services domains map list', 1), A('Home grouped by team', '#/?group=team', 'owners teams who owns what', 1), A('Home grouped by environment', '#/?group=env', 'environments clusters hub members', 1),
  A('Open settings', '#/settings', 'installation parameters, chart values, Helm, OIDC, agents'), A('Go to Home', '#/', 'home my work overview start page', 1),
  A('Home: everything', '#/?show=all', 'overview fleet map platform'), A('Check impact', '#/changes', 'check a change who would a change break? impact compare revisions'),
  A('Go to the change feed', '#/feed'), A('Go to Needs you', '#/delivery', 'inbox approve decisions waiting confirm promote'), A('Go to Metrics', '#/metrics', 'stats verdicts lead time cost run records'),
  A('Open the audit log', '#/audit', 'registry artifacts signatures history'), A('Open the data sources', '#/sources', 'connect clusters providers coverage'), A('Open the glossary', '#/glossary'),
  A('Show everything on Home', 'scope:fleet'), A('Show my team on Home', 'scope:me', 'my work what needs you queue decide fix review'),
  A('Switch theme', 'theme', 'dark light mode'), A('Show keyboard shortcuts', 'help', 'keys'),
  A('Copy agent prompt for this page', 'ap:page'), A('Agents: what an agent can do here, and connect one', 'ap:agents', 'mcp connect tools'),
];

const norm = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();

export function paletteGroups(input: string, items: PaletteItem[], recent: string[], versions: (name: string, major: string) => PaletteItem[]): { groups: Group[]; words: string[] } {
  const all = items.map((r) => (r.k === 'Action' ? { ...r, kw: r.s || '', s: '' } : r)); // keywords match, they are never shown
  let s = norm(input);
  let ver: string | null = null;
  const m = s.match(/^(.+?)@(\d+)(\.\d+)?$/);
  if (m) { s = m[1]; ver = m[2]; }
  const words = s ? s.split(' ') : [];
  if (!s) {
    const rec = recent.map((h) => all.find((r) => r.h === h)).filter((r): r is PaletteItem => !!r).slice(0, 5);
    return { words, groups: [{ g: 'Recent', list: rec, n: rec.length }, { g: 'Actions', list: all.filter((r) => r.k === 'Action').slice(0, 6), n: 6 }, { g: 'Services', list: all.filter((r) => r.mine && r.k === 'Service').slice(0, 6), n: 6 }] };
  }
  let res = all.filter((r) => words.every((w) => norm(r.t).includes(w) || norm(r.s || '').includes(w) || norm(r.kw || '').includes(w)));
  if (ver) res = res.filter((r) => r.k === 'Contract' || r.k === 'Service').flatMap((r) => versions(r.t.split('@')[0], ver).map((x) => ({ ...x, mine: r.mine })));
  res.sort((a, b) => (b.pin || 0) - (a.pin || 0) || (b.mine ? 1 : 0) - (a.mine ? 1 : 0) || (norm(a.t).startsWith(words[0]) ? 0 : 1) - (norm(b.t).startsWith(words[0]) ? 0 : 1) || a.t.length - b.t.length);
  const seen = new Set<string>();
  res = res.filter((r) => !seen.has(r.h) && !!seen.add(r.h));
  const groups = PAL_G.map(([g, ks]) => { const list = res.filter((r) => ks.includes(r.k)); return { g, list, n: list.length }; }).filter((x) => x.list.length);
  const pinned = res.find((r) => r.pin);
  if (pinned) groups.sort((a, b) => (b.list.includes(pinned) ? 1 : 0) - (a.list.includes(pinned) ? 1 : 0));
  return { groups, words };
}

// palMark: the first occurrence of each typed word, marked; text segments only, so nothing is parsed as markup.
export function marks(t: string, words: string[]): { t: string; mark?: boolean }[] {
  const ranges: [number, number][] = [];
  for (const w of words.filter((x) => x.length > 1)) {
    const i = t.toLowerCase().indexOf(w.toLowerCase());
    if (i >= 0 && !ranges.some(([a, b]) => i < b && i + w.length > a)) ranges.push([i, i + w.length]);
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const out: { t: string; mark?: boolean }[] = [];
  let at = 0;
  for (const [a, b] of ranges) {
    if (a > at) out.push({ t: t.slice(at, a) });
    out.push({ t: t.slice(a, b), mark: true });
    at = b;
  }
  if (at < t.length) out.push({ t: t.slice(at) });
  return out;
}
