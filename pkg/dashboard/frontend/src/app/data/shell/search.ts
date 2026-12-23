// The one search index (unified audit round 7, R7-11, RC15): every search box (the palette, the map's find box) asks the
// fleet for the same kinds with the same words and drops the same rows, so a name one box finds the other finds too
// ("external/stripe Team · 0 services" sat in the map search only). The words are the palette's one rule (searchWords: no
// verb, no kind word, no environment word). search.property.test.ts asserts every box reads this.
import { api, type ProductEntityList } from '../../../lib/api.ts';

export type IndexHit = NonNullable<ProductEntityList['entities']>[number];
// the kinds every search box indexes: what a person names when they look for something (repositories included, R7-11)
export const INDEX_KINDS = ['service', 'external', 'owner', 'domain', 'offering', 'interface', 'adapter', 'repository'] as const;
// a row no box shows: an external system's subject (external/stripe) is the external system, never a team of that name
export const indexKeeps = (e: Pick<IndexHit, 'kind' | 'label'>): boolean => !(e.kind === 'owner' && /^external\//i.test(e.label.trim()));
// words: what searchWords left of the typed text (the caller reduces it, so both boxes send the same words)
export async function searchIndex(words: string, limit = 40): Promise<{ entities: IndexHit[]; total: number }> {
  const r = await api.fleetEntities({ text: words, kinds: [...INDEX_KINDS], limit });
  const entities = (r.entities ?? []).filter(indexKeeps);
  return { entities, total: Math.max(0, (r.total ?? 0) - ((r.entities ?? []).length - entities.length)) };
}
// what a hit is, in the palette's words, and the page it opens: one table for every box
import { detailHref } from '../../kit/kit.ts';
import { appHref } from '../../router.ts';
const KIND: Record<string, string> = { service: 'Service', external: 'External system', owner: 'Team', domain: 'Domain', offering: 'Offering', interface: 'Interface', adapter: 'Adapter', repository: 'Repository' };
const PAGE: Record<string, string> = { 'Golden path': 'gp', Interface: 'iface', Adapter: 'adp' };
export const hitKind = (e: Pick<IndexHit, 'kind' | 'template' | 'declaration'>): string => (e.kind === 'service' && e.template ? 'Golden path' : e.kind === 'service' && e.declaration === 'inferred' ? 'Inferred service' : KIND[e.kind] ?? 'Service');
export const hitHref = (e: Pick<IndexHit, 'kind' | 'template' | 'declaration' | 'label' | 'href'>): string => { const k = hitKind(e); return PAGE[k] ? detailHref(PAGE[k], e.label) : appHref(e.href); };
