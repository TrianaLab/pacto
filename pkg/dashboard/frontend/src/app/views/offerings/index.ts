// The catalog area's chunk (#600, phase M7): its page and the read that fills it before it renders.
import type { Route } from '../../router.ts';
import { pageParam } from '../../kit/kit.ts';
import { readInterfaces, readCanonical } from '../../data/api/canonical.ts';
import { readMap } from '../../data/api/arrives.ts';
import { filteredOfferings, auditOf, catalogWithFacts, pickPage, withEntries, catalogObjects, goldenPath, goldenPathPage, offering, offeringPage } from '../../data/api/offerings.ts';

export { default } from './Area.svelte';

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [seg0, n = '', sub = ''] = r.seg;
  if (seg0 === 'interfaces' || seg0 === 'adapters') return { canon: await readCanonical(seg0 === 'interfaces' ? 'interface' : 'adapter', n) };
  if (seg0 === 'golden-paths') { const [gp, map] = await Promise.all([sub === 'create' ? goldenPath(n) : goldenPathPage(n), readMap()]); return { gp, map }; }
  // past one page of declared offerings the Offerings tab pages them by the server's offsets (?pk=), as the picker does
  if (!n) {
    const pk = pageParam('pk', Infinity, r.query);
    // an interface category or family (?cat=, ?fam=) is the server's filter over every page
    const cat = r.query.get('cat') ?? '', fam = r.query.get('fam') ?? '';
    const [c, pg, ifaces, f] = await Promise.all([catalogWithFacts(), pk > 1 && !cat && !fam ? pickPage(pk) : null, readInterfaces(), cat || fam ? filteredOfferings(cat, fam) : null]);
    const offs = f ? { offerings: f.offerings, offTotal: f.total } : pg ? { offerings: pg.offerings } : {};
    return { catalog: { ...c, ...offs, ifaces }, audit: await auditOf(catalogObjects(c)) };
  }
  if (sub === 'create') {
    // only step 0 lists the catalog to pick from; a later step reads its one offering
    const pick = !(+(r.query.get('step') ?? '') > 0);
    const [picker, off] = await Promise.all([pick ? pickPage(pageParam('pk', Infinity, r.query)) : null, offering(n).then(withEntries)]);
    return { picker, off };
  }
  return { page: await offeringPage(n) };
}
