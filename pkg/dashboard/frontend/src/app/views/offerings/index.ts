// The catalog area's chunk (#600, phase M7): its page and the read that fills it before it renders.
import type { Route } from '../../router.ts';
import { auditOf, catalog, withEntries, catalogObjects, goldenPath, goldenPathPage, offering, offeringPage } from '../../data/api/offerings.ts';

export { default } from './Area.svelte';

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [seg0, n = '', sub = ''] = r.seg;
  if (seg0 === 'golden-paths') return { gp: await (sub === 'create' ? goldenPath(n) : goldenPathPage(n)) };
  if (!n) { const c = await catalog(); return { catalog: c, audit: await auditOf(catalogObjects(c)) }; }
  if (sub === 'create') {
    const c = await catalog();
    return { catalog: c, off: await withEntries(c.offerings.find((o) => o.n === n && o.prov === 'declared') ?? (await offering(n))) };
  }
  return { page: await offeringPage(n) };
}
