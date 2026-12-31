// The entity area (#600, phase M5): one chunk for every entity page. load() resolves the address to its data;
// EntityPage renders the ported page for it. An address no entity view draws shows the not-yet state.
import { page, canonicalOf, type Route } from '../../router.ts';
import { compareOf, loadHistory } from '../../data/shell/entity.ts';
import { loadService, loadContract, loadTarget, loadExternal, loadOwner, loadPerson, loadDomain, loadCluster } from '../../data/shell/entity.ts';
import EntityPage from './EntityPage.svelte';
import { detailHref } from '../../kit/kit.ts';
import { teamKey } from '../../data/shell/identity.ts';


const NOUN: Record<string, string> = { services: 'service', externals: 'external system', teams: 'team', people: 'person', domains: 'domain', clusters: 'cluster', targets: 'target' };

// routeCode is the registry of routes whose header carries Code: every entity page does.
export const routeCode = (seg: string[]) => !!NOUN[seg[0]] && seg.length > 1;

async function load(r: Route) {
  const [area, name = '', sub, ver] = r.seg;
  const base = { noun: NOUN[area] ?? 'entity', name };
  const missing = { ...base, missing: true };
    // the #/clusters is viewCluster with no name: the cluster page, here the hub's, and like every address
  // outside the routeCode registry it has no Code button
  if (!name && area === 'clusters') { const c = await loadCluster(''); return 'model' in c && c.model ? { ...base, name: c.model.name, model: { ...c.model, code: null } } : { ...base, ...c }; }
  if (!name || sub === 'changes' || sub === 'upgrade-origin') return missing;
  switch (area) {
    case 'services': {
      if (sub !== 'contract' && !(sub === 'v' && ver)) return { ...base, ...(sub && sub !== 'history' && sub !== 'cost' ? missing : await loadService(name)) };
      // diffFor: ?compare=a..b opens What changed from a to b at the top of the contract page
      const [a, b] = (r.query.get('compare') ?? '').split('..');
      // historySection: the whole history read for the address (window, filters, jump), beside the contract
      // R7-06 (RC56): a compare describes the revisions in its address: its status, map and offers read the compare's to
      // revision, never the newest whatever the address says. B may be a word (latest, running in prod, last breaking):
      // the compare resolves it, so the contract read waits for the compare's own B; a compare that fails keeps the newest
      const cmpP = a && b ? compareOf(name, a, b).catch((e: unknown) => ({ err: e instanceof Error ? e.message : String(e) })) : Promise.resolve(null);
      const atB = sub === 'v' ? ver : a && b ? cmpP.then((x) => (x && !('err' in x) ? x.b?.version || b : undefined)) : undefined;
      const [c, hread] = await Promise.all([Promise.resolve(atB).then((v) => loadContract(name, v)), loadHistory(name, r.query).catch(() => null)]);
      // a version the service never had is a missing version of a service that exists, not a missing service
      if (!c.model && 'version' in c && c.version) return { ...base, noun: 'contract version', name: `${name} ${c.version}` };
      return { ...base, ...(c.model ? { ...c, model: { ...c.model, hread } } : c) };
    }
    case 'targets': return { ...base, name: r.seg.slice(1).join('/'), ...(await loadTarget(r.seg.slice(1))) };
    case 'externals': return { ...base, ...(sub ? missing : await loadExternal(name)) };
    case 'teams': return { ...base, ...(await loadOwner(name)) };
    case 'people': return { ...base, ...(await loadPerson(name)) };
    case 'domains': return { ...base, ...(await loadDomain(name)) };
    case 'clusters': return { ...base, ...(await loadCluster(name)) };
  }
  return missing;
}

// the object check (W30, RC24): an entity no read found is the one NotFound, a version of a service back on that service
const missing = (p: { noun: string; name: string; model?: unknown; missing?: boolean; candidates?: unknown[] }, r: Route) =>
  p.model || p.missing || p.candidates?.length ? null : { kind: p.noun[0].toUpperCase() + p.noun.slice(1), name: p.name, back: (r.seg[0] === 'services' && r.seg[2] === 'v' ? [r.seg[1], '#/services/' + encodeURIComponent(r.seg[1])] : ['Home', '#/']) as [string, string] };
// R4-17 (RC52): a compare the address names that is no pair of revisions is said, never silently dropped
const refuse = (_: unknown, r: Route): [string, string][] => { const c = r.query.get('compare'); return c && !/^[^.]+\S*\.\.\S+$/.test(c) ? [['compare', 'it takes two revisions as from..to, so the page compares nothing']] : []; };
// R8-09 (RC52): a team or a cluster answers on one URL, its own name; another spelling (team:payments, a cluster's uid)
// is replaced by it once the object resolved
// RC84: a contract that stands for an outside system answers on the system's own address (#/externals/<identity>)
const canonical = (p: { name?: string; model?: { kind?: string; name?: string } }, r: Route): string | null =>
  p.model?.kind === 'external' && r.seg[0] === 'services' ? detailHref('ext', p.model.name ?? '') + (r.query.size ? '?' + r.query : '')
  : p.model?.kind === 'external' && r.seg[0] === 'externals' ? canonicalOf(r, 'externals', p.model.name ?? '')
  // R18-10 (RC52): a service reached by its key answers on its own name once that name names it alone (loadService)
  : r.seg[0] === 'services' && r.seg.length === 2 && p.model && p.name ? canonicalOf(r, 'services', p.name)
  // a team answers on teamHref's one form (storage for team-storage), the address every team link writes (#681)
  : p.model?.kind === 'owner' ? canonicalOf(r, 'teams', teamKey(p.model.name ?? '')) : p.model?.kind === 'cluster' ? canonicalOf(r, 'clusters', p.model.name ?? '') : null;
export const pages = [page({ match: () => true, load, view: EntityPage, missing, refuse, canonical })];
