// R10-12 (RC82): a signer-trust decision confirmed as a promotion ("Approve: audit-log to prod", 6 gates, "audit-log moves
// into prod"). Every operation type of pkg/delivery/types.go has its own record, and for each one the decision page and
// its confirm step render the same action, the same subject and the same gate list.
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { mount, unmount, flushSync, tick } from 'svelte';
import { KIND_OF_TYPE, decisionRecord, kindOf, OP_TYPE, whoDecides } from './decisionKind.ts';
import { decisionOf } from '../api/decision.ts';
import { decisionPlan, modelOf, setHeld } from '../api/delivery.ts';
import DlvDecision from '../../views/delivery/DlvDecision.svelte';
import ActionConfirm from '../../kit/ActionConfirm.svelte';
import { ui } from '../../ui.svelte.ts';

// every Type* id the Go enum declares
const GO_TYPES = [...readFileSync(join(__dirname, '../../../../../../delivery/types.go'), 'utf8').matchAll(/^\s*Type\w+\s*=\s*"delivery\.pacto\.trianalab\.io\/([\w-]+)"/gm)].map((m) => m[1]);

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { for (const a of apps) unmount(a); apps = []; document.body.innerHTML = ''; });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const put = (C: any, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props } as never)); return d; };
const STEP = [{ type: 'check', state: 'clear', rule: 'The contract check passes', stages: 1 }, { type: 'person', state: 'holding', rule: 'A person from team payments approves', stages: 1 }];
const ENV = { asOf: '2026-12-18T10:00:00Z', completeness: 'complete', moving: [],
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [{ from: 'test', to: 'prod', stages: 1, gates: STEP }] }],
  environments: [{ environment: 'test', namespace: 'test', service: 'audit-log', stage: 'audit-log', version: '1.1.0' }, { environment: 'prod', namespace: 'prod', service: 'audit-log', stage: 'audit-log', version: '1.0.0', held: 1 }] } as never;
const SIGNER = { issuer: 'https://token.actions.githubusercontent.com', subject: 'https://github.com/acme/audit-log/.github/workflows/release.yml@refs/heads/main', repository: 'acme/audit-log', ci: true };
const opOf = (t: string) => ({ operation: { metadata: { namespace: 'prod', name: `audit-log-${t}` }, spec: { type: OP_TYPE + t, stage: 'audit-log', actor: { user: 'system:serviceaccount:pacto:pacto-operator-delivery' }, params: { to: 'sha256:aa', publisher: SIGNER } },
  status: { phase: 'Held', actorClass: 'controller', plan: { toVersion: '1.1.0', verdicts: [{ gate: 'pacto.contract', result: 'Pass' }] } } }, actions: ['approve', 'reject'], environment: 'prod' }) as never;
const gates = (d: Element) => [...d.querySelectorAll('[data-check]')].map((li) => li.getAttribute('data-check'));

describe('R10-12: one record per decision kind, read by the page and its confirm step', () => {
  it('R10-36: one team decides in the singular', () => {
    expect(whoDecides(['payments-leads'])).toBe('One person in team payments-leads decides');
    expect(whoDecides(['a', 'b'])).toBe('One person in each of these teams decides: a, b');
  });
  it('every operation type of the Go enum has a kind', () => {
    expect(GO_TYPES.length).toBeGreaterThan(15);
    expect(GO_TYPES.filter((t) => !(t in KIND_OF_TYPE)), 'add the type to KIND_OF_TYPE (data/flows/decisionKind.ts)').toEqual([]);
  });
  it('a trust decision names the signer first and moves nothing, on the page and in the confirm step', () => {
    const r = decisionRecord({ type: OP_TYPE + 'trust', svc: 'audit-log', ver: '1.1.0', env: 'prod', signer: SIGNER });
    expect(r.title).toBe('Trust acme/audit-log to publish audit-log in prod');
    expect(r.subject?.[1]).toMatch(/^acme\/audit-log/);
    expect(r.moves).toBe(false);
    expect(kindOf('delivery.pacto.trianalab.io/some-newer-type'), 'an unknown type is a one-off, never a promotion').toBe('day2');
  });
  for (const t of GO_TYPES) {
    it(`${t}: the page and the confirm step say the same action, subject and gates`, async () => {
      const A = opOf(t);
      const M = modelOf(ENV, null);
      const D = decisionOf(A, M, ENV, null);
      const page = put(DlvDecision, { D, id: `audit-log-${t}` });
      setHeld([{ namespace: 'prod', name: `audit-log-${t}`, service: 'audit-log', stage: 'audit-log', toVersion: '1.1.0', to: 'sha256:aa', type: OP_TYPE + t }]);
      const sp = await decisionPlan(`approve:prod/audit-log-${t}`, async () => A);
      ui.dialog = { kind: 'x' } as never;
      const dialog = put(ActionConfirm, { id: `approve:prod/audit-log-${t}`, plan: sp!, action: 'local' });
      await settle();
      const r = decisionRecord({ type: OP_TYPE + t, svc: 'audit-log', ver: '1.1.0', env: 'prod', signer: SIGNER });
      if (kindOf(t) === 'raise') return; // a raise keeps its own confirm (the readiness gate it leaves in place)
      expect(page.querySelector('h1, h2')?.textContent ?? D.title).toContain(r.title.slice(0, 12));
      expect(D.title).toBe(r.title);
      expect(sp!.title).toBe(`Approve: ${r.action}`);
      expect(gates(dialog), 'the confirm step lists the gates the page lists').toEqual(gates(page));
      if (!r.moves) {
        expect(gates(page)).toEqual([]);
        expect(sp!.plan.join(' ')).not.toMatch(/moves into/);
      }
      if (r.subject) {
        expect(D.facts[0]).toEqual(r.subject);
        expect(sp!.facts?.[0]).toEqual(r.subject);
      }
    });
  }
});
