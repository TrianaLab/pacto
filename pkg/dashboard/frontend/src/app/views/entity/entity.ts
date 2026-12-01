// The entity area (#600, phase M5): one chunk for every entity page. load() resolves the mockup address to its data;
// EntityPage renders the ported page for it. Addresses another phase ports (a list, Change analysis) show the not-yet
// state until that phase lands.
import type { Route } from '../../router.ts';
import { legacyHref } from '../../router.ts';
import { loadService, loadContract, loadTarget, loadExternal, loadOwner, loadPerson, loadDomain, loadCluster, loadOwners, loadDomains } from '../../data/api/entity.ts';
export { default } from './EntityPage.svelte';

const NOUN: Record<string, string> = { services: 'service', externals: 'external system', owners: 'owner', people: 'person', domains: 'domain', clusters: 'cluster', targets: 'target' };

// routeCode is the mockup's registry of routes whose header carries Code: every entity page does.
export const routeCode = (seg: string[]) => !!NOUN[seg[0]] && seg.length > 1;

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [area, name = '', sub, ver] = r.seg;
  const base = { noun: NOUN[area] ?? 'entity', name };
  const notyet = { ...base, notyet: legacyHref(r.path) };
  if (!name && area === 'owners') return { ...base, ...(await loadOwners()) };
  if (!name && area === 'domains') return { ...base, ...(await loadDomains()) };
  if (!name || sub === 'changes' || sub === 'upgrade-origin') return notyet;
  switch (area) {
    case 'services': return { ...base, ...(sub === 'contract' ? await loadContract(name) : sub === 'v' && ver ? await loadContract(name, ver) : sub ? notyet : await loadService(name)) };
    case 'targets': return { ...base, name: r.seg.slice(1).join('/'), ...(await loadTarget(r.seg.slice(1))) };
    case 'externals': return { ...base, ...(sub ? notyet : await loadExternal(name)) };
    case 'owners': return { ...base, ...(await loadOwner(name)) };
    case 'people': return { ...base, ...(await loadPerson(name)) };
    case 'domains': return { ...base, ...(await loadDomain(name)) };
    case 'clusters': return { ...base, ...(await loadCluster(name)) };
  }
  return notyet;
}
