// The one scope store (#600 M2; flow audit B2): Me, My teams or Everything, kept in the address as ?show= on the pages
// that scope (Home, Delivery, Metrics, the Audit log, Me). Which teams are "mine" is the data layer's answer (the session's teams from
// /api/me); with none, the scope is the whole fleet.
// The rules every lane follows:
//   - every query reads the scope through data/api/home.ts scopeQuery(), never ?show= directly;
//   - every outbound in-app link goes through scoped(href) (drill() already does), so the scope survives a click;
//   - switching person drops ?show=, so the page reads as that person's team (resetScope, on pacto:identity);
//   - the scope changes the data, never the layout: a view may not branch its structure on SCOPE.get().
import { nav, toast } from '../ui.svelte.ts';
import { scope, afterTeams, runPending } from './scopeState.svelte.ts';
import { teamRef } from './acting.ts';
import { isOwnerKey, sameTeam } from '../../lib/team.ts';
import { EVERY_TEAM, type PageScope, type ViewScope } from '../data/fact.svelte.ts';
import { saysOf } from '../data/facts.says.ts';
export { scope };
// ownerKey is the owner key a team label in ?show= names: one of the reader's own is the key /api/me paired it with (a
// DRI's dri: included), a label that is already a key stays as it is, and any other team is named through the one team
// normaliser (teamRef). RC38: the server matches a team key in every spelling (contract.SameOwnerKey), so team:commerce
// reads the fleet's team:commerce-team
export const ownerKey = (label: string): string => scope.mine.find((t) => sameTeam(t.label, label))?.key ?? (isOwnerKey(label) ? label : teamRef(label) ?? '');

// the Audit log reads Showing as every other page does (unified audit round 1, U37: one scope selector)
const SHOW_PAGES = ['', 'delivery', 'metrics', 'audit', 'me'];
// Home's map lens shares ?show= (both, expected, observed); a lens value is never a team, so it never scopes the page
// ownTeam: the reader's own team as an owner key, the one team "your" means on every surface: Home's badge and Your work
// (data/api/home.ts ownScope), the services an offering counts as yours and My requests (data/api/offerings.ts myServices);
// '' with none
export const ownTeam = () => (scope.teams.length ? ownerKey(scope.teams[0]) : '');
export const LENS_SHOW = new Set(['both', 'expected', 'observed']);
// hereHash: the address a reader judges, the window's own while there is one; a figure drawn after its window is gone
// (a test's teardown) reads the last address nav saw, never a missing global
const hereHash = () => globalThis.location?.hash ?? nav.hash;
export const showParam = () => { void nav.hash; const v = new URLSearchParams(hereHash().split('?')[1] || '').get('show') || ''; return LENS_SHOW.has(v) ? '' : v; };
// the page at the address scopes by Showing (Home, Delivery, Metrics, Me)
const pageOf = (hash: string) => hash.split('?')[0].replace(/^#\/?/, '').split('/')[0] || '';
export const onShowPage = () => { void nav.hash; return SHOW_PAGES.includes(pageOf(hereHash())); };
export const SCOPE = {
  get: (): 'fleet' | 'team' | 'me' => {
    if (!onShowPage()) return 'fleet';
    // R16 (rule 6): a fleet lens (its objects belong to no team) looks across everything, as its banner says (lensScope), so
    // the page's figures are the fleet's whatever ?show= still names
    if (pageOf(hereHash()) === '' && FLEET_LENSES.has(lensOf(new URLSearchParams(hereHash().split('?')[1] || '')))) return 'fleet';
    const sh = showParam(); if (sh === 'all' || sh.split(',').every((v) => v.startsWith('inst:'))) return 'fleet'; if (sh && !sameTeam(sh, scope.teams[0])) return 'team'; /* R5-18: ?show=<your team> is the default scope */
    return scope.teams.length ? 'me' : 'fleet';
  },
};
const meTeams = () => scope.teams.slice(0, 1);
export function inScope(v: { team?: string }) { const s = SCOPE.get(); if (s === 'fleet') return true; const ts = s === 'me' ? meTeams() : showParam() ? showParam().split(',').filter((x) => !x.startsWith('inst:')) : scope.teams; return ts.some((t) => sameTeam(t, v.team)); }
// R5-18: ?show=<your team> reads as the default does, "payments (your team)"
export function showCur() { const sh = showParam(); const mine = scope.teams; const L = sh.split(',').filter(Boolean).map((v) => v.replace(/^inst:/, '')).map((v) => (sameTeam(v, mine[0]) ? `${v} (your team)` : v)); return sh === 'all' || (!sh && !mine.length) ? 'Everything' : L.length ? (L.length <= 2 ? L.join(', ') : `${L.slice(0, 2).join(', ')} and more`) : `${mine[0]} (your team)`; }
// the teams Showing names, as its label says: the teams picked, else your team, else none (everything)
export const showTeams = () => { const sh = showParam(); return sh === 'all' ? [] : sh ? sh.split(',').filter((v) => v && !v.startsWith('inst:')) : scope.teams.slice(0, 1); };
export const scopeLabel = () => { const s = SCOPE.get(); return s === 'fleet' ? 'Showing everything' : s === 'me' ? `Showing ${meTeams()[0] || 'your team'}` : `Showing ${showCur()}`; };

// The scope a read asks for, always as owner keys: the reader's team (the "me" is the first of their teams, not
// the API's me, which keeps only the services naming the person), the teams they chose, or everything (fleet).
export function scopeQuery(): { scope?: 'me' | 'teams' | 'fleet'; teams?: string } {
  const s = SCOPE.get();
  if (s === 'fleet') return {};
  if (s === 'me') return { scope: 'teams', teams: ownTeam() };
  const teams = showParam().split(',').filter((t) => t && !t.startsWith('inst:'));
  return teams.length ? { scope: 'teams', teams: teams.map(ownerKey).join(',') } : scope.teams.length ? { scope: 'teams' } : {};
}

// homeScope: the address's Showing as a fact's scope (data/fact.svelte.ts), the same teams scopeQuery reads
// (RC32, rule 6) the one mint of a PageScope: every view fact takes it (data/fact.svelte.ts ScopeArg)
export const homeScope = (): PageScope => factScopeOf(scopeQuery());
// factScopeOf: a scope query (scopeQuery, attScope) as a fact's scope
export function factScopeOf(q: ReturnType<typeof scopeQuery>): PageScope {
  return (q.teams ? { team: q.teams } : q.scope === 'teams' ? { team: scope.teams.map(ownerKey).join(',') } : {}) as PageScope;
}
export { EVERY_TEAM };
// ownFactScope: the reader's own teams as a fact's scope, whatever the page shows (the To do badge), every team with none
export const ownFactScope = (): ViewScope => (scope.teams.length ? { team: scope.teams.map(ownerKey).join(',') } : EVERY_TEAM);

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
// R13-18 (RC32): a switch of person never moves the scope silently: once the new person's teams are read, the scope the
// page now shows is said in the live region (the toast), naming why it widened to everything when the person has no team
export function scopeSwitchSaid(teams: readonly string[], dropped: string): string {
  const now = teams.length ? `${teams[0]} (your team)` : 'everything';
  return `Now showing ${now}${dropped ? ` instead of ${dropped}` : ''}${teams.length ? '' : ': this person belongs to no team'}.`;
}
addEventListener('pacto:identity', () => {
  const was = onShowPage() ? showParam() : '';
  resetScope();
  if (!onShowPage()) return;
  afterTeams(() => toast(scopeSwitchSaid(scope.teams, was && was !== 'all' ? was.split(',').filter((v) => !v.startsWith('inst:')).join(', ') : '')));
  setTimeout(runPending, 2500);
});

// R6-20 (RC32): the one door to a Home lens, which every door uses (the Home lens links, the palette, a Home card's link),
// so each lands on the same page state. A lens narrows what Showing shows and never changes it, except the lenses whose
// objects belong to no team (found running, no owner, not described), which read the whole fleet. On Home the page's
// other state (grouping, fold, filters) stays; from another page the scope and the grouping the reader left come along
// (scoped). lens '' leaves the lens.
export const FLEET_LENSES: ReadonlySet<string> = new Set(['inferred', 'unowned', 'linked']);
export function lensHref(lens: string, extra: Record<string, string> = {}): string {
  void nav.hash;
  const home = pageOf(location.hash) === '';
  // R7-01: on Home the lens changes the one page state (homeHref drops what the old lens kept); from another page it
  // arrives with the scope and grouping the reader left
  const change: Record<string, string> = { lens, ...(FLEET_LENSES.has(lens) ? { show: 'all' } : {}), ...extra };
  if (home) return homeHref(change);
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(change)) if (v) p.set(k, v);
  const s = p.toString();
  return scoped('#/' + (s ? `?${s}` : ''));
}
// doorHref: where an in-app door opens: a Home lens through lensHref, any other address with the reader's scope (scoped)
export function doorHref(href: string): string {
  const m = href.match(/^#\/\?(.*)$/);
  const p = new URLSearchParams(m?.[1] ?? '');
  const l = p.get('lens');
  if (!m || !l || !(l in LENSES)) return scoped(href);
  // R9-11 (RC32): on Home a link that keeps the lens the page has is no door into it but a change of the one page state
  // (homeHref wrote it whole: back to your team, a grouping, a fold), so it opens as written; re-reading it as a lens door
  // put the old scope back and the exit went nowhere
  if (pageOf(location.hash) === '' && new URLSearchParams(location.hash.split('?')[1] ?? '').get('lens') === l) return href;
  // a link that names one object in the lens (?exc=, an exception of one service) keeps the scope it names
  if (p.has('exc') && p.has('show')) return href;
  p.delete('lens'); p.delete('show');
  return lensHref(l, Object.fromEntries(p));
}
// lensOf (R13-18, RC32): the lens the page has. Narrowing to problems has ONE control, the Problems lens: the map's old
// Only problems (?only=1) reads as it, so an old link still narrows and the lens shows pressed, and no second control
// writes it (scope.narrow.test.ts enumerates Home's controls in normal and full-screen modes)
export const lensOf = (p: URLSearchParams): string => p.get('lens') || (p.get('only') === '1' ? 'problems' : '');
// R8-17 (RC32): the drawing level a lens draws its objects at, part of the one page state: the Security and Problems lenses
// mark services (a red carrier), which the Groups level does not draw, so a door into either opens the map at Services
export const LENS_LEVEL: Readonly<Record<string, number>> = { security: 1, problems: 1 };
// fitLevel: the level every fit of the drawing lands on (its first fit, a regroup on a new scope or grouping): the level
// kept or held, never below the lens's (LENS_LEVEL), so a fit that lands after the lens asked for its level (a new scope
// while the glide still ran) keeps the red carriers drawn. null: nothing kept and no lens level, the whole fit
export const fitLevel = (lvl: number | null, lens: string): number | null => { const f = LENS_LEVEL[lens] ?? 0; return lvl == null ? (f || null) : Math.max(lvl, f); };
// lensScope: where a lens looks, in the banner's words, from the page state's scope (a fleet lens always looks everywhere)
export const lensScope = (lens: string): string => (FLEET_LENSES.has(lens) || SCOPE.get() === 'fleet' ? 'across everything' : `in ${showCur()}`);
// the lenses of Home's one lens banner (kit/LensBanner.svelte): each lens's name and what it narrows (the Problems lens its
// key's population words, FactDef.says, the words its figures say)
export const LENSES: Record<string, [name: string, what: string]> = {
  security: ['Security', 'services with open vulnerabilities'], unowned: ['No owner', 'services with no owner'], problems: ['Problems', saysOf('services.problem')![1]],
  inferred: ['Found running', 'services found running with no contract'], linked: ['Not described', 'what runs with no Pacto object'],
};

// R7-01 (RC32): Home's one page state. Every key the page reads belongs to one category; a door changes the page through
// homeHref, which drops the keys a change of category leaves behind (a scope or a lens change drops the picked group, the
// search and the table page, so no filter of the old view survives unseen into the new one), and a fleet lens (no owner,
// found running, not described) leaves when the scope narrows to a team, since its objects belong to no team.
// scope.state.test.ts walks every key and category.
export type Cat = 'scope' | 'lens' | 'group' | 'layer' | 'fold' | 'search' | 'table' | 'drill';
export const HOME_KEYS: Readonly<Record<string, Cat>> = {
  show: 'scope', lens: 'lens', exc: 'lens', group: 'group', domain: 'group', team: 'group', layer: 'layer', only: 'layer', inf: 'layer', gap: 'layer',
  fold: 'fold', q: 'search', page: 'table', ctx: 'search', owner: 'search', table: 'table', tq: 'table', tp: 'table', tpage: 'table', drill: 'drill', dp: 'drill', df: 'drill', dk: 'drill',
};
// what a change of one category drops: the categories that no longer apply to the new view
export const DROPS: Readonly<Record<Cat, readonly Cat[]>> = { scope: ['search', 'table', 'drill'], lens: ['search', 'table', 'drill'], group: ['search', 'table'], layer: [], fold: [], search: ['table'], table: [], drill: [] };
// the folds Home draws, by the ?fold= value that opens them, and the element each scrolls to
export const HOME_FOLDS: Readonly<Record<string, string>> = { needs: 'ov-needs', externals: 'ov-ext', list: 'ov-list' };
// from: the address it changes; another page's query never comes along to Home
export function homeHref(change: Record<string, string>, from = pageOf(location.hash) === '' ? location.hash : '#/'): string {
  const p = new URLSearchParams(from.split('?')[1] ?? '');
  const cats = new Set(Object.keys(change).map((k) => HOME_KEYS[k]).filter(Boolean));
  const dropped = new Set([...cats].flatMap((c) => DROPS[c]));
  for (const [k, c] of Object.entries(HOME_KEYS)) if (!(k in change) && dropped.has(c)) p.delete(k);

  if ((cats.has('scope') && change.show !== 'all') || 'group' in change) for (const k of ['domain', 'team']) if (!(k in change)) p.delete(k);
  // R8-17: a fleet lens (its objects belong to no team) leaves when the scope narrows, to a team or back to your own ('')
  if (cats.has('scope') && change.show !== 'all' && FLEET_LENSES.has(p.get('lens') ?? '') && !('lens' in change)) p.delete('lens');
  for (const [k, v] of Object.entries(change)) if (v) p.set(k, v); else p.delete(k);
  const s = p.toString();
  return '#/' + (s ? `?${s}` : '');
}
