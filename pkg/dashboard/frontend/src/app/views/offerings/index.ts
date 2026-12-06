// The catalog area's chunk (#600, phase M7): its page and the read that fills it before it renders.
import type { Route } from '../../router.ts';
import { auditOf, catalog, catalogWithFacts, withEntries, catalogObjects, goldenPath, goldenPathPage, offering, offeringPage } from '../../data/api/offerings.ts';

export { default } from './Area.svelte';

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [seg0, n = '', sub = ''] = r.seg;
  if (seg0 === 'golden-paths') return { gp: await (sub === 'create' ? goldenPath(n) : goldenPathPage(n)) };
  if (!n) { const c = await catalogWithFacts(); return { catalog: c, audit: await auditOf(catalogObjects(c)) }; }
  if (sub === 'create') {
    // only step 0 lists the catalog to pick from; a later step reads its one offering
    const pick = !(+(r.query.get('step') ?? '') > 0);
    const [c, off] = await Promise.all([pick ? catalog() : null, offering(n).then(withEntries)]);
    return { catalog: c, off };
  }
  return { page: await offeringPage(n) };
}
