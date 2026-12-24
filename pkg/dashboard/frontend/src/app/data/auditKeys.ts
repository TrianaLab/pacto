// auditKeys: the keys the one write path files a pending change under (data/write.ts Obj.keys) for an Audit section's
// object reference as the CLI names it (service/orders, offering/pg-small, data/orders/db, stage/orders/prod), so a
// section shows what waits on exactly its object and nothing else.
export function auditKeys(ref: string): string[] {
  const [kind, ...rest] = ref.split('/');
  if (kind === 'data' && rest.length >= 2) return [`databox:${rest[0]}/${rest.slice(1).join('/')}`];
  if (kind === 'stage' && rest.length >= 2) return [`stage:${rest[1]}/${rest[0]}`];
  const name = rest.join('/').replace(/@.*$/, '');
  return name ? [`${kind}:${name}`] : [];
}

// R11-08 (RC33): the one link from an object's Audit section (and its Timeline) to the Audit log: the section's own filter
// and nothing more (its objects, a digest or name@version when it names one, the environment only when the section itself
// reads one, a group's one scope chip) and every team's events about it (show=all), so the log lists what the section
// lists. auditKeys.test.ts holds it to that; a page passes an environment only when the person chose it (a data box's).
import { hrefFor } from '../router.ts';
import { drill } from '../kit/drill.ts';
export const sectionAuditHref = (objs: readonly string[], o: { match?: string; env?: string; scope?: string } = {}, label = objs[0] ?? '') =>
  drill(hrefFor('/audit', { obj: objs.join(','), q: o.match ?? '', env: o.env ?? '', show: 'all', scope: o.scope ?? '' }), { label });
