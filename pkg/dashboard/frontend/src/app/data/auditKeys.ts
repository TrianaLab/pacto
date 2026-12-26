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
