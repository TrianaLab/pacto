// round 3 W13 (RC21) property test: every finding code Pacto can raise (pkg/finding's registry and the fleet's attention
// codes) and every attention category resolves to one cause: a family and its title, who is asked to fix it, and a next
// step into a control that exists (a route the app draws, a Stage the operation runs on), never a link back to the page.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';
import { causeOf } from './cause.ts';
import { FAMILY, FAMILY_TITLE } from '../../data/api/findings.ts';
import { nextStepOf } from '../../data/fix.ts';
import { askedToFix } from '../../kit/kit.ts';
import { route } from '../../router.ts';
import openapi from '../../../lib/generated/openapi.json';

const repo = join(__dirname, '../../../../../../..');
const findingCodes = [...readFileSync(join(repo, 'pkg/finding/codes.go'), 'utf8').matchAll(/^\s+Code[A-Za-z0-9]+\s+(?:Code\s+)?=\s+"([A-Za-z_0-9]+)"/gm)].map((m) => m[1]);
const fleetDir = join(repo, 'pkg/fleet');
const attentionCodes = [...new Set(readdirSync(fleetDir).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).flatMap((f) => [...readFileSync(join(fleetDir, f), 'utf8').matchAll(/Code:\s*"([A-Z][A-Z_0-9]+)"/g)].map((m) => m[1])))];
const schemas = (openapi as unknown as { components: { schemas: Record<string, { properties?: Record<string, { enum?: string[] }> }> } }).components.schemas;
const categories = schemas.ProductAttentionItem.properties!.category.enum!;
const verbs = [undefined, ...schemas['Fleet.NextAction'].properties!.verb.enum!];

describe('every finding has one cause, owner and next step (W13 RC21)', () => {
  it('reads the codes it iterates', () => {
    expect(findingCodes.length).toBeGreaterThan(100);
    expect(attentionCodes.length).toBeGreaterThan(10);
    expect(categories.length).toBeGreaterThan(10);
  });
  it('maps every attention category to a family with a title', () => {
    for (const c of categories) { expect(FAMILY[c as keyof typeof FAMILY], c).toBeTruthy(); expect(FAMILY_TITLE[FAMILY[c as keyof typeof FAMILY]], c).toBeTruthy(); }
  });
  for (const code of [...findingCodes, ...attentionCodes]) {
    it(code, () => {
      for (const category of categories) for (const verb of verbs) {
        const it0 = { code, category, severity: 'error', label: 'orders', service: 'orders', summary: 's', reason: 'r', owner: 'shop', entity: { label: 'orders', environment: 'prod', kind: 'target' }, ...(verb ? { nextAction: { verb, cli: 'pacto ci' } } : {}) } as never;
        const c = causeOf(it0);
        expect(c.title, `${code} ${category}`).toBeTruthy();
        expect(askedToFix('shop')).toMatch(/shop/);
        for (const here of ['#/', '#/services/orders', '#/stages/orders/prod']) {
          const n = nextStepOf(it0, here);
          const r = route(n.href);
          expect(r.kind, `${code} ${category} ${verb}: ${n.href}`).toBe('area');
          expect(n.label, `${code} ${category} ${verb}`).toBeTruthy();
          // never back to the page the drill stands on
          expect(n.href.split('?')[0] === here && !n.href.includes('?'), `${code} ${category} ${verb} loops on ${here}`).toBe(false);
          if (c.fixTo) expect(c.fixTo.split('?')[0]).toBe(n.href.split('?')[0]);
          // R4-07: an editor step opens on the part to fix, never a bare ?edit=1 with nothing in view
          expect(/\?edit=1$/.test(n.href), `${code} ${category} ${verb}: bare editor ${n.href}`).toBe(false);
          if (n.flow === 'editor') expect(new URLSearchParams(n.href.split('?')[1]).get('focus'), `${code} ${category} ${verb}`).toBeTruthy();
        }
      }
    });
  }
});

// a next step reads as a person's step; the CLI run it ends on is the agent's (W13: "… and run pacto ci")
import { personStep } from './cause.ts';
it('drops the CLI run a next step ends on', () => {
  expect(personStep('Evidence the runbook check in the contract of chargebacks-service and run pacto ci')).toBe('Evidence the runbook check in the contract of chargebacks-service');
  expect(personStep('Widen the range, then run `pacto ci`.')).toBe('Widen the range.');
  expect(personStep('Set service.name in the contract.')).toBe('Set service.name in the contract.');
});
