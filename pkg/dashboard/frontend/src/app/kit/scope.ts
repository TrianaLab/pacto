// The approved mockup's scope (#600, phase M2): Me, My teams or Everything, kept in the address as ?show= on the pages
// that scope (Home, Delivery, Metrics, Me). Which teams are "mine" is the data layer's answer (the session's teams from
// /api/me); with none, the scope is the whole fleet.
export const scope = { teams: [] as string[] };

const SHOW_PAGES = ['', 'delivery', 'metrics', 'me'];
export const showParam = () => new URLSearchParams(location.hash.split('?')[1] || '').get('show') || '';
export const SCOPE = {
  get: (): 'fleet' | 'team' | 'me' => {
    const pg = location.hash.split('?')[0].replace(/^#\/?/, '').split('/')[0] || ''; if (!SHOW_PAGES.includes(pg)) return 'fleet';
    const sh = showParam(); if (sh === 'all' || sh.split(',').every((v) => v.startsWith('inst:'))) return 'fleet'; if (sh) return 'team';
    return scope.teams.length ? 'me' : 'fleet';
  },
};
const meTeams = () => scope.teams.slice(0, 1);
export function inScope(v: { team?: string }) { const s = SCOPE.get(); if (s === 'fleet') return true; const ts = s === 'me' ? meTeams() : showParam() ? showParam().split(',').filter((x) => !x.startsWith('inst:')) : scope.teams; return ts.includes(v.team ?? ''); }
export function showCur() { const sh = showParam(); const mine = scope.teams; const L = sh.split(',').filter(Boolean).map((v) => v.replace(/^inst:/, '')); return sh === 'all' || (!sh && !mine.length) ? 'Everything' : L.length ? (L.length <= 2 ? L.join(', ') : `${L.length} selected`) : `${mine[0]} (your team)`; }
export const scopeLabel = () => { const s = SCOPE.get(); return s === 'fleet' ? 'Showing everything' : s === 'me' ? `Showing ${meTeams()[0] || 'your team'}` : `Showing ${showCur()}`; };
