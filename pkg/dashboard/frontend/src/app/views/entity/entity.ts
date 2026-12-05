// The entity area (#600, phase M5): one chunk for every entity page. load() resolves the mockup address to its data;
// EntityPage renders the ported page for it. Addresses another phase ports (a list, Change analysis) show the not-yet
// state until that phase lands.
import type { Route } from '../../router.ts';
import { legacyHref } from '../../router.ts';
import { compareOf, loadHistory } from '../../data/api/changes.ts';
import { loadService, loadContract, loadTarget, loadExternal, loadOwner, loadPerson, loadDomain, loadCluster, loadOwners, loadDomains } from '../../data/api/entity.ts';
import { installClaim } from '../../data/api/claim.ts';
export { default } from './EntityPage.svelte';

installClaim();

const NOUN: Record<string, string> = { services: 'service', externals: 'external system', owners: 'owner', people: 'person', domains: 'domain', clusters: 'cluster', targets: 'target' };

// routeCode is the mockup's registry of routes whose header carries Code: every entity page does.
export const routeCode = (seg: string[]) => !!NOUN[seg[0]] && seg.length > 1;

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [area, name = '', sub, ver] = r.seg;
  const base = { noun: NOUN[area] ?? 'entity', name };
  const notyet = { ...base, notyet: legacyHref(r.path) };
  if (!name && area === 'owners') return { ...base, ...(await loadOwners()) };
  if (!name && area === 'domains') return { ...base, ...(await loadDomains()) };
  // the mockup's #/clusters is viewCluster with no name: the cluster page, here the hub's, and like every address
  // outside the routeCode registry it has no Code button
  if (!name && area === 'clusters') { const c = await loadCluster(''); return 'model' in c && c.model ? { ...base, name: c.model.name, model: { ...c.model, code: null } } : { ...base, ...c }; }
  if (!name || sub === 'changes' || sub === 'upgrade-origin') return notyet;
  switch (area) {
    case 'services': {
      if (sub !== 'contract' && !(sub === 'v' && ver)) return { ...base, ...(sub ? notyet : await loadService(name)) };
      // the mockup's diffFor: ?compare=a..b opens What changed from a to b at the top of the contract page
      const [a, b] = (r.query.get('compare') ?? '').split('..');
      // the mockup's historySection: the whole history read for the address (window, filters, jump), beside the contract
      // a compare that does not answer says so, never draws nothing
      const [c, cmp, hread] = await Promise.all([loadContract(name, sub === 'v' ? ver : undefined), a && b ? compareOf(name, a, b).catch((e: unknown) => ({ err: e instanceof Error ? e.message : String(e) })) : null, loadHistory(name, r.query).catch(() => null)]);
      // a version the service never had is a missing version of a service that exists, not a missing service
      if (!('model' in c) && 'version' in c && c.version) return { ...base, noun: 'contract version', name: `${name} ${c.version}` };
      const cmpPart = !cmp ? {} : 'err' in cmp ? { cmpErr: { a, b, why: cmp.err } } : { cmp };
      return { ...base, ...('model' in c ? { ...c, model: { ...c.model, ...cmpPart, hread } } : c) };
    }
    case 'targets': return { ...base, name: r.seg.slice(1).join('/'), ...(await loadTarget(r.seg.slice(1))) };
    case 'externals': return { ...base, ...(sub ? notyet : await loadExternal(name)) };
    case 'owners': return { ...base, ...(await loadOwner(name)) };
    case 'people': return { ...base, ...(await loadPerson(name)) };
    case 'domains': return { ...base, ...(await loadDomain(name)) };
    case 'clusters': return { ...base, ...(await loadCluster(name)) };
  }
  return notyet;
}
