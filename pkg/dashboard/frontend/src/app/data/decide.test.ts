// P4 (R4-04, RC02): one decision per person, object and change, decided before a flow starts. For every registered write
// operation's object kind x every persona x owner: the one decision (kit/acting decision), the action registry's may(), Review's Who
// publishes, the publish verb and the flow's proposal (Send to team X, never Publish) all agree.
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { session, ownerOfKind, PLATFORM } from '../../lib/session.svelte.ts';
import { may, when, type May } from '../kit/acting.ts';
// the answer read through when (RC85): allowed, and a refusal's ask ('' while allowed or loading)
const ok = (m: May) => when(m, { loading: false, allowed: true, refused: false });
const askOf = (m: May) => when(m, { loading: '', allowed: '', refused: (r) => r.ask });

// the kind owners the server's session serves (pkg/dashboard TestSessionKindOwners writes the fixture from it)
const { kindOwners } = JSON.parse(readFileSync(join(__dirname, '../../../../testdata/kind-owners.json'), 'utf8')) as { kindOwners: Record<string, string> };
import { whoPublishes, verbOf, VIEW_ONLY_WHY } from './changeFlow.ts';
import { proposeVerb } from '../kit/propose.ts';
import { createBlockFlow } from './blockFlow.svelte.ts';
import { WRITE, type WriteOp } from './write.ts';

const PERSONAS = {
  alice: { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
  val: { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  member: { self: { agent: false, teams: ['billing'] }, mode: 'shared', signedIn: true, user: 'lena@example.com', groups: ['team-billing'] },
  platform: { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] },
  agent: { self: { agent: true, teams: [] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:claude', groups: [] },
} as const;
// the objects a change writes: a service of each team (the builder passes its owner) and every platform kind
const OBJECTS: { kind: string; owner: string }[] = [
  { kind: 'service', owner: 'payments' }, { kind: 'service', owner: 'billing' },
  ...['offering', 'golden-path', 'ladder', 'gate', 'settings', 'agent-access', 'source', 'interface', 'adapter'].map((kind) => ({ kind, owner: '' })),
];
afterEach(() => { session.data = null; session.loaded = false; });

describe('P4: every surface renders from the one decision', () => {
  it('every registered write operation names an object whose owner the decision can read', () => {
    // a write of a kind with no owner rule publishes as the server decides; the registry's platform kinds all have one
    for (const op of Object.keys(WRITE) as WriteOp[]) expect(typeof WRITE[op].obj).toBe('function');
    session.data = { ...PERSONAS.alice, kindOwners } as never;
    for (const k of ['offering', 'golden-path', 'ladder', 'environment', 'gate', 'settings', 'catalog', 'agent-access']) expect(ownerOfKind(k)).toBe(PLATFORM);
    expect(ownerOfKind('service')).toBe('');
  });

  for (const [who, p] of Object.entries(PERSONAS)) for (const o of OBJECTS) {
    it(`${who} changing ${o.kind}${o.owner ? ` of team ${o.owner}` : ''}`, () => {
      session.data = { ...p, kindOwners } as never; session.loaded = true;
      const owner = ownerOfKind(o.kind, o.owner);
      // the one answer (RC85: a union, never a boolean): published by the person, a draft to the owning team, or refused
      const d = may({ owner, verb: 'publish' });
      expect(when(d, { loading: false, allowed: true, refused: true }), 'the answer has landed').toBe(true);
      const publishes = ok(d), drafts = askOf(d) === 'draft', view = !publishes && !drafts;
      if (view) expect(askOf(d)).toBe('access-request');
      // Review's Who publishes and the verb
      const agent = who === 'agent';
      const said = whoPublishes({ agent, view });
      if (publishes) expect(said.startsWith('You.')).toBe(true);
      if (view) expect(said).toMatch(/^Not you/);
      // the flow proposes exactly when the decision says draft, to the team it names, and its verb says so
      // (proposeTo reads the owner given and the kind of every planned change)
      const planned = createBlockFlow(() => [{ kind: o.kind, name: 'x' }], { owner: () => owner });
      expect(planned.proposeTo || '', `${who} on ${o.kind}: the flow sends a draft to`).toBe(drafts ? d.who : '');
      const verb = planned.proposeTo ? proposeVerb({ team: planned.proposeTo, why: '' }) : verbOf({ agent });
      if (drafts) expect(verb).toBe(`Send to team ${d.who} for review`);
      if (publishes) expect(verb).toBe('Publish');
      if (view) expect(VIEW_ONLY_WHY).toMatch(/view-only/);
    });
  }

  it('the builder Add list reads the availability Offerings reads: an offering you may not request is never offered', async () => {
    const { paletteOf, NOT_YOURS } = await import('../views/arrives/canvas.ts');
    const off = (n: string, requestable: boolean) => ({ n, key: `offering:${n}`, v: '1', prov: 'declared', pub: '', src: '', xrd: false, fixed: [], tune: [], life: 'stable', consumers: 0, hidden: 0, requestable }) as never;
    const p = paletteOf([off('redis', false), off('postgresql', true)], []);
    expect(p.find((x) => x.label === 'redis')?.muted).toBe(NOT_YOURS);
    expect(p.find((x) => x.label === 'postgresql')?.muted).toBeUndefined();
  });

  // r13 UC-GP-CREATE: a golden-path start is planned as kind golden-path but makes the person's own service (madeKind), so
  // it publishes as a new service does; editing the golden path itself stays team platform's
  it('a service a golden path starts publishes as a new service, while a change to the golden path goes to team platform', async () => {
    const { api } = await import('../../lib/api.ts');
    const { vi } = await import('vitest');
    session.data = { ...PERSONAS.alice, kindOwners } as never; session.loaded = true;
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ intentDigest: 'd', refusals: [] } as never);
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ intentDigest: 'd', refusals: [] } as never);
    const start = createBlockFlow(() => [{ kind: 'golden-path', name: 'refunds', owner: 'payments', start: { golden_path: 'oci://reg/http-service@sha256:1' } }] as never);
    await start.preview();
    expect(start.proposeTo).toBe('');
    const edit = createBlockFlow(() => [{ kind: 'golden-path', name: 'http-service', edit: { 'service.summary': 'x' } }] as never);
    await edit.preview();
    expect(edit.proposeTo).toBe('platform');
    vi.restoreAllMocks();
  });

  it('a flow of a platform object proposes to team platform from its planned changes alone, for a person off the team', async () => {
    const { api } = await import('../../lib/api.ts');
    const { vi } = await import('vitest');
    session.data = { ...PERSONAS.alice, kindOwners } as never; session.loaded = true;
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue({ intentDigest: 'd', refusals: [] } as never);
    const f = createBlockFlow(() => [{ kind: 'source', name: 'argo' }]);
    await f.preview();
    expect(f.proposeTo).toBe('platform');
    expect(api.blockDraftAskPlan).toHaveBeenCalled();
    vi.restoreAllMocks();
  });
});
