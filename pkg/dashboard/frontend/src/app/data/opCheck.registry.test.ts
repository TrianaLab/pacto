// R9 M-F2 (RC50 RC02 RC51): the one operation registry holds every operation, and every operation keeps the invariants.
// A new write operation, Stage operation or confirm dialog that is not registered fails here, and so does a write that
// skips the one write path, a count that moves before the change is written, or a denied action that names nobody.
import { teamOwnerKey } from '../../lib/team.ts';
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { OPS, ACTS, OP_VERB, actOf, confirmSaid } from './opCheck.ts';
import { WRITE, READ_ONLY } from './write.ts';
import { DAY2 } from './stageOps.ts';
import { canAct, wantOf, may, when, type May } from '../kit/acting.ts';
// the answer read through when (RC85): allowed, and a refusal's ask ('' while allowed or loading)
const askOf = (m: May) => when(m, { loading: '', allowed: '', refused: (r) => r.ask });
const ok = (m: May) => when(m, { loading: false, allowed: true, refused: false });

import { session } from '../../lib/session.svelte.ts';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const SRC = files(APP).map((f) => [relative(APP, f), readFileSync(f, 'utf8')] as const);

describe('every operation is registered once (M-F2)', () => {
  it('the registry is exactly the write operations and the Stage operations', () => {
    const want = [...Object.keys(WRITE), ...DAY2.map(([id]) => id)].sort();
    expect(Object.keys(OPS).sort()).toEqual(want);
  });
  it('the permission rule is the registry\'s verb (canAct reads OP_VERB from it)', () => {
    for (const [id, s] of Object.entries(OPS)) expect(OP_VERB[id], id).toBe(s.verb);
  });
  it('every confirm dialog a data layer plans is registered by its prefix', () => {
    // the prefixes each actions.plan provider answers (startsWith('x:') or const P = 'x:'), and the ids pages open
    const planned = new Set<string>();
    for (const [, s] of SRC) if (/actions\.plan = /.test(s)) for (const m of s.matchAll(/startsWith\('([a-z-]+:)'\)|const (?:P|DISCARD) = '([a-z-]+:)'/g)) planned.add(m[1] ?? m[2]);
    for (const p of ['approve:', 'hold:', 'accept:', 'withdraw:', 'raise:']) planned.add(p);
    const known = Object.keys(ACTS);
    expect([...planned].filter((p) => !known.includes(p) && !['act:', 'inst:', 'search:', 'range:'].includes(p))).toEqual([]);
    for (const p of known) expect(actOf(`${p}x/y`), p).not.toBeNull();
  });
  it('every operation says what it does to its object in words, never its raw id', () => {
    for (const [id, s] of [...Object.entries(OPS), ...Object.entries(ACTS)]) {
      const t = confirmSaid(s, 'orders');
      expect(t, id).toContain('orders');
      expect(t, id).not.toMatch(/[a-z][A-Z]|:$/);
    }
  });
});

describe('every operation runs through the one write path (M-F2)', () => {
  it('no file outside data/write.ts calls a write operation of the client', () => {
    const writes = Object.keys(WRITE).filter((k) => !(READ_ONLY as readonly string[]).includes(k));
    const bad = SRC.filter(([f, s]) => f !== 'data/write.ts' && writes.some((w) => new RegExp(String.raw`\bapi\.${w}\(`).test(s))).map(([f]) => f);
    expect(bad).toEqual([]);
  });
  // ponytail: a frozen list of the views that send through write()/send() themselves; each runs inside its own ChangeFlow
  // or Stage dialog. A new one joins only through the registry's via (a ChangeFlow, the confirm, a Stage dialog).
  const SENDERS = ['kit/propose.ts', 'views/arrives/Bundled.svelte', 'views/arrives/ImplEdit.svelte', 'views/arrives/MapReview.svelte', 'views/arrives/ServiceBuilder.svelte', 'views/entity/OpsGroup.svelte', 'views/ops/MemberActs.svelte', 'views/ops/Producers.svelte'];
  it('no new view sends a write of its own', () => {
    const now = SRC.filter(([f, s]) => /^(views|kit)\//.test(f) && /\b(send|write)\('[a-zA-Z]+'/.test(s)).map(([f]) => f).sort();
    expect(now.filter((f) => !SENDERS.includes(f))).toEqual([]);
  });
});

describe('counts change only after the signed outcome (M-F2, R8-08)', () => {
  it('a to-do leaves the counts (markActed) only once its write answered', () => {
    const calls = SRC.flatMap(([f, s]) => [...s.matchAll(/\bmarkActed\(/g)].map((m) => [f, s.slice(Math.max(0, s.lastIndexOf('\n', m.index! - 1) - 400), m.index! + 40)] as const)).filter(([f]) => f !== 'data/attention.svelte.ts');
    expect(calls.length).toBeGreaterThan(0);
    for (const [f, ctx] of calls) expect(/done: \(\) => \{\s*markActed|await write\(|await send\(/.test(ctx), `${f}: markActed before the write answered`).toBe(true);
  });
});

describe('one permission per person, object and operation (M-F2, R8-11)', () => {
  const PEOPLE = {
    platform: { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] },
    payments: { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] },
    viewer: { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] },
  };
  afterEach(() => { session.data = null; session.loaded = false; });
  // withdraw is answered per draft author, not per owning team (R12-10): its own test below
  const ids = [...Object.keys(OPS), ...Object.keys(ACTS).map((p) => `${p}ns/x`)].filter((id) => (OP_VERB[id] ?? actOf(id)?.verb) !== 'withdraw');
  it.each(Object.keys(PEOPLE))('%s: every operation on every owner is decided before the flow opens, and a denied one names who and offers an ask', (who) => {
    session.loaded = true; session.data = PEOPLE[who as keyof typeof PEOPLE] as never;
    for (const owner of ['platform', 'payments']) for (const id of ids) {
      const m = id in OPS ? canAct(teamOwnerKey(owner), id, 'x') : may(wantOf(id, { owner }));
      if (ok(m)) { expect(m.why, `${who} ${id} ${owner}`).toBe(''); continue; }
      expect(m.who, `${who} ${id} ${owner}: who can act`).toBe(owner);
      expect(m.why, `${who} ${id} ${owner}: why`).not.toBe('');
      expect(['draft', 'access-request', 'contact'], `${who} ${id} ${owner}: a working ask`).toContain(askOf(m));
    }
  });
  it('a person acts on what their team owns, whatever the operation', () => {
    session.loaded = true; session.data = PEOPLE.payments as never;
    for (const id of Object.keys(OPS)) if (OP_VERB[id] !== 'withdraw') expect(canAct('team:payments', id, 'x').may, id).toBe('allowed');
  });
  // R12-10 (RC02): every withdraw operation is the draft author's, whichever team owns what the draft changes
  it('every withdraw operation is allowed to the draft\'s author and refused to anyone else, naming them', () => {
    const wids = [...Object.keys(OPS), ...Object.keys(ACTS).map((p) => `${p}ns/x`)].filter((id) => (OP_VERB[id] ?? actOf(id)?.verb) === 'withdraw');
    expect(wids.length).toBeGreaterThan(0);
    session.loaded = true; session.data = PEOPLE.payments as never;
    for (const id of wids) {
      const own = id in OPS ? canAct('service:x', id, 'x', { state: { by: 'alice@example.com' } }) : may(wantOf(id, { owner: 'alice@example.com' }));
      expect(own.may, id).toBe('allowed');
      const other = id in OPS ? canAct('service:x', id, 'x', { state: { by: 'pat@example.com' } }) : may(wantOf(id, { owner: 'pat@example.com' }));
      expect(other.may, id).toBe('refused'); expect(other.why, id).toMatch(/^Only pat@example.com, who proposed it, can withdraw /);
    }
  });
});
