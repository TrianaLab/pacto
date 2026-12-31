// #681: a link the app draws to an entity opens that entity, never "not found". #/teams/storage (teamHref of team-storage)
// and #/services/payments%2FDeployment%2Fpayments-reconciler (a target's finding sent to the services page) did not. Every
// builder that writes an entity address from a served key (data/factRows.ts entityHref, the one key -> page rule, and the builders over
// it: an attention item's itemHref, a finding row's, a target row's, a team's teamHref) is walked over every kind and every
// key shape the demo serves, through the router to the page's segment and through the one resolver the entity pages read
// (data/api/entity.ts resolve, ranked by matchName). examples/demo TestEveryEntityLinkResolves holds the server
// end: every served entity resolves by each of these forms.
import { it, expect } from 'vitest';
import { route } from './router.ts';
import { matchName } from './data/api/entity.ts';
import { entityHref, itemHref, findingOfRow, targetOfRow } from './data/factRows.ts';
import { teamHref } from './data/shell/identity.ts';

type Ref = { kind: string; key: string; label: string };
const UID = '5b0c6c3e-7f1a-4c55-9d1e-2b8a4e6f0a11';
// the key shapes the demo serves (examples/demo: the story, the org fleet, the inferred workloads)
const SERVED: Ref[] = [
  { kind: 'service', key: 'payments-reconciler', label: 'payments-reconciler' },
  { kind: 'service', key: 'registry.pacto.demo%2Fstory/checkout', label: 'checkout' },
  { kind: 'service', key: `k8s:${UID}%2Fshop%2FDeployment%2Flegacy-billing`, label: 'k8s:5b0c6c3e/shop/Deployment/legacy-billing' },
  { kind: 'service', key: `ghcr.io%2Facme%2Fpacto-inferred%2Fcrossplane-${UID}/s3-bucket`, label: 's3-bucket' },
  { kind: 'target', key: `${UID}/payments/Deployment/payments-reconciler`, label: 'hub-eu-west / payments / payments-reconciler' },
  { kind: 'owner', key: 'team:team-storage', label: 'team-storage' },
  { kind: 'owner', key: 'team:messaging-team', label: 'messaging-team' },
  { kind: 'owner', key: 'team:team/commerce', label: 'team/commerce' },
  { kind: 'owner', key: 'dri:partner-integrations', label: 'partner-integrations' },
  { kind: 'domain', key: 'payments', label: 'payments' },
  { kind: 'external', key: 'stripe', label: 'Stripe' },
  { kind: 'external', key: 'host/api.example.io', label: 'api.example.io' },
];
const PAGE: Record<string, string> = { service: 'services', revision: 'services', target: 'targets', owner: 'teams', domain: 'domains', external: 'externals' };

// opens: the entity the address resolves to on its page, as the entity area's load reads it (views/entity/entity.ts)
function opens(href: string, e: Ref): string {
  let r = route(href);
  for (let i = 0; i < 6 && r.kind === 'redirect'; i++) r = route(r.to);
  if (r.kind !== 'area') return `${href}: no page`;
  const [area, ...rest] = r.route.seg;
  if (area !== PAGE[e.kind === 'revision' ? 'service' : e.kind]) return `${href}: the ${area} page, not the ${e.kind}'s`;
  if (e.kind === 'target') return rest.join('/') === e.key ? '' : `${href}: names target ${rest.join('/')}`;
  const seg = rest[0] ?? '';
  const hit = matchName(seg, [e] as never);
  return hit.length === 1 ? '' : `${href}: ${seg} resolves to nothing`;
}

it('every entity link built from a served key opens that entity (#681)', () => {
  const bad: string[] = [];
  for (const e of SERVED) {
    const hrefs = [entityHref(e.kind, e.key), itemHref({ entity: { kind: e.kind, key: e.key, label: e.label } } as never), findingOfRow(`${e.kind}:${e.key} CODE why`).href];
    if (e.kind === 'service') hrefs.push(itemHref({ service: e.key } as never), entityHref('revision', `${e.key}@sha256:${'a'.repeat(64)}`));
    if (e.kind === 'target') hrefs.push(targetOfRow(e.key).href);
    if (e.kind === 'owner') hrefs.push(teamHref(e.label));
    for (const h of hrefs) { const why = opens(h, e); if (why) bad.push(why); }
  }
  expect(bad).toEqual([]);
});

it('catches a link that names what its page cannot resolve', () => {
  const t = SERVED.find((e) => e.kind === 'target')!, o = SERVED.find((e) => e.key === 'team:team-storage')!;
  expect(opens('#/services/payments%2FDeployment%2Fpayments-reconciler', t)).toMatch(/not the target's/);
  expect(opens('#/teams/stor', o)).toMatch(/resolves to nothing/);
});
