// The one scope store (#600 M2; flow audit B2): Me, My teams or Everything, kept in the address as ?show= on the pages
// that scope (Home, Delivery, Metrics, the Audit log, Me). Which teams are "mine" is the data layer's answer (the session's teams from
// /api/me); with none, the scope is the whole fleet. keys are the same teams as canonical owner keys, which the API reads.
// The rules every lane follows:
//   - every query reads the scope through data/api/home.ts scopeQuery(), never ?show= directly;
//   - every outbound in-app link goes through scoped(href) (drill() and kit/Num already do), so the scope survives a click;
//   - switching person drops ?show=, so the page reads as that person's team (resetScope, on pacto:identity);
//   - the scope changes the data, never the layout: a view may not branch its structure on SCOPE.get().
import { nav } from '../ui.svelte.ts';
import { scope } from './scopeState.svelte.ts';
export { scope };
// ownerKey is the owner key a team label in ?show= names: a label that is already a key stays as it is
export const ownerKey = (label: string) => (scope.keys.find((k) => k.slice(k.indexOf(':') + 1) === label) ?? (/^(team|dri):/.test(label) ? label : `team:${label}`));

// the Audit log reads Showing as every other page does (unified audit round 1, U37: one scope selector)
const SHOW_PAGES = ['', 'delivery', 'metrics', 'audit', 'me'];
// Home's map lens shares ?show= (both, expected, observed); a lens value is never a team, so it never scopes the page
// ownTeam: the reader's own team as an owner key, the one team "your" means on every surface: Home's badge and Your work
// (data/api/home.ts ownScope), the services an offering counts as yours and My requests (data/api/offerings.ts myServices);
// '' with none
export const ownTeam = () => (scope.teams.length ? ownerKey(scope.teams[0]) : '');
export const LENS_SHOW = new Set(['both', 'expected', 'observed']);
export const showParam = () => { void nav.hash; const v = new URLSearchParams(location.hash.split('?')[1] || '').get('show') || ''; return LENS_SHOW.has(v) ? '' : v; };
// the page at the address scopes by Showing (Home, Delivery, Metrics, Me)
const pageOf = (hash: string) => hash.split('?')[0].replace(/^#\/?/, '').split('/')[0] || '';
export const onShowPage = () => { void nav.hash; return SHOW_PAGES.includes(pageOf(location.hash)); };
export const SCOPE = {
  get: (): 'fleet' | 'team' | 'me' => {
    if (!onShowPage()) return 'fleet';
    const sh = showParam(); if (sh === 'all' || sh.split(',').every((v) => v.startsWith('inst:'))) return 'fleet'; if (sh && !(sh === scope.teams[0])) return 'team'; /* R5-18: ?show=<your team> is the default scope */
    return scope.teams.length ? 'me' : 'fleet';
  },
};
const meTeams = () => scope.teams.slice(0, 1);
export function inScope(v: { team?: string }) { const s = SCOPE.get(); if (s === 'fleet') return true; const ts = s === 'me' ? meTeams() : showParam() ? showParam().split(',').filter((x) => !x.startsWith('inst:')) : scope.teams; return ts.includes(v.team ?? ''); }
// R5-18: ?show=<your team> reads as the default does, "payments (your team)"
export function showCur() { const sh = showParam(); const mine = scope.teams; const L = sh.split(',').filter(Boolean).map((v) => v.replace(/^inst:/, '')).map((v) => (v === mine[0] ? `${v} (your team)` : v)); return sh === 'all' || (!sh && !mine.length) ? 'Everything' : L.length ? (L.length <= 2 ? L.join(', ') : `${L.length} selected`) : `${mine[0]} (your team)`; }
// the teams Showing names, as its label says: the teams picked, else your team, else none (everything)
export const showTeams = () => { const sh = showParam(); return sh === 'all' ? [] : sh ? sh.split(',').filter((v) => v && !v.startsWith('inst:')) : scope.teams.slice(0, 1); };
export const scopeLabel = () => { const s = SCOPE.get(); return s === 'fleet' ? 'Showing everything' : s === 'me' ? `Showing ${meTeams()[0] || 'your team'}` : `Showing ${showCur()}`; };

// Home's layout choice (?group=) as the reader last left it, so a way back to Home (the breadcrumb, scoped('#/')) lands
// on the same grouping. ponytail: one module variable, no storage; a reload starts from the default grouping.
let homeGroup = '';
const remember = () => { if (pageOf(location.hash) === '') homeGroup = new URLSearchParams(location.hash.split('?')[1] || '').get('group') ?? ''; };
remember();
addEventListener('hashchange', remember);

// scoped(href) is the address an in-app link opens, carrying the scope: a page that scopes gets the ?show= the reader
// has now (unless href names its own), and Home also gets the grouping the reader left it with. Any other address, and
// any link outside the app, is returned as it is.
export function scoped(href: string): string {
  if (!href.startsWith('#/') || !SHOW_PAGES.includes(pageOf(href))) return href;
  const [base, qs = ''] = href.split('?');
  const p = new URLSearchParams(qs);
  const sh = onShowPage() ? showParam() : '';
  if (sh && !p.has('show')) p.set('show', sh);
  if (pageOf(href) === '' && homeGroup && !p.has('group')) p.set('group', homeGroup);
  const s = p.toString();
  return s ? `${base}?${s}` : base;
}

// resetScope: a switch of person drops the address's ?show=, so every scoped page reads as the new person's team.
export function resetScope() {
  const [base, qs = ''] = location.hash.split('?');
  const p = new URLSearchParams(qs);
  if (!p.has('show') || LENS_SHOW.has(p.get('show')!)) return;
  p.delete('show');
  history.replaceState(null, '', location.pathname + location.search + (base || '#/') + (p.size ? '?' + p : ''));
  nav.hash = location.hash;
}
addEventListener('pacto:identity', resetScope);

// R6-20 (RC32): the one door to a Home lens, which every door uses (the Home lens links, the palette, a Home card's link),
// so each lands on the same page state. A lens narrows what Showing shows and never changes it, except the lenses whose
// objects belong to no team (found running, no owner, not described), which read the whole fleet. On Home the page's
// other state (grouping, fold, filters) stays; from another page the scope and the grouping the reader left come along
// (scoped). lens '' leaves the lens.
export const FLEET_LENSES: ReadonlySet<string> = new Set(['inferred', 'unowned', 'linked']);
export function lensHref(lens: string, extra: Record<string, string> = {}): string {
  void nav.hash;
  const home = pageOf(location.hash) === '';
  const p = new URLSearchParams(home ? location.hash.split('?')[1] || '' : '');
  if (lens) p.set('lens', lens); else p.delete('lens');
  if (FLEET_LENSES.has(lens)) p.set('show', 'all');
  for (const [k, v] of Object.entries(extra)) if (v) p.set(k, v); else p.delete(k);
  const s = p.toString();
  return home ? `#/${s ? '?' + s : ''}` : scoped(`#/${s ? '?' + s : ''}`);
}
// doorHref: where an in-app door opens: a Home lens through lensHref, any other address with the reader's scope (scoped)
export function doorHref(href: string): string {
  const m = href.match(/^#\/\?(.*)$/);
  const p = new URLSearchParams(m?.[1] ?? '');
  const l = p.get('lens');
  if (!m || !l || !(l in LENSES)) return scoped(href);
  // a link that names one object in the lens (?exc=, an exception of one service) keeps the scope it names
  if (p.has('exc') && p.has('show')) return href;
  p.delete('lens'); p.delete('show');
  return lensHref(l, Object.fromEntries(p));
}
// the lenses of Home's one lens banner (kit/LensBanner.svelte): each lens's name and what it narrows
export const LENSES: Record<string, [name: string, what: string]> = {
  security: ['Security', 'services with open vulnerabilities'], unowned: ['No owner', 'services with no owner'], problems: ['Problems', 'services with a problem'],
  inferred: ['Found running', 'services found running with no contract'], linked: ['Not described', 'what runs with no Pacto object'],
};
