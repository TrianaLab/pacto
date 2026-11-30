// The catalog area's chunk (#600, phase M7): its page and the read that fills it before it renders.
import type { Route } from '../../router.ts';
import { catalog, goldenPath, offering } from '../../data/api/offerings.ts';

export { default } from './Area.svelte';

export async function load(r: Route): Promise<Record<string, unknown>> {
  const [seg0, n = '', sub = ''] = r.seg;
  if (seg0 === 'golden-paths') return sub === 'create' ? { gp: await goldenPath(n) } : {};
  if (!n) return { catalog: await catalog() };
  if (sub === 'create') {
    const c = await catalog();
    return { catalog: c, off: c.offerings.find((o) => o.n === n && o.prov === 'declared') ?? (await offering(n)) };
  }
  return {};
}
