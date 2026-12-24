// round 3 W06 (RC06) property tests: the resolved status of a revision per environment. Each part comes from its own fact
// only (changing any other fact never moves it), the words read from the parts, and the view-models that state these
// facts (the Stage's targets, the offering's environments, the palette's state) agree with the resolver. A ratchet fails a
// new raw read of a Stage's or a target's fields that would derive a state outside the resolver.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { worksIn } from './api/offerings.ts';
import { paletteItem } from './api/home.ts';
import { stageOf } from './api/decision.ts';

// the resolved status is the server's record (pkg/delivery TestRunStatusOf holds its parts and words); the Stage page says
// the record's sentence for every row, never one it builds from the row's fields
describe('the resolved status is the server\'s record (RC06)', () => {
  it('the Stage page says StageRow.runStatus.said', () => {
    const row = { service: 'pay', environment: 'prod', namespace: 'p', stage: 'pay-prod', version: '1.2.0', verified: false, runStatus: { delivered: 'ok', observed: 'unknown', said: '1.2.0 is delivered to prod, and no target reports it yet' } };
    const S = stageOf('pay', 'prod', { environments: [row] } as never, null);
    expect(S.said).toBe(row.runStatus.said);
    expect(stageOf('pay', 'test', { environments: [row] } as never, null).said).toBe('');
  });
});

describe('the view-models agree with the resolver', () => {
  it('an offering names every environment whose adapter fails or whose conformance is unknown', () => {
    for (const failing of [[], ['test'], ['test', 'prod']]) for (const unknown of [[], ['prod'], ['']]) for (const envs of [[], ['test']]) {
      const w = worksIn({ envs, bound: { every: true, envs: ['test', 'prod'], failing, unknown } });
      for (const e of failing) expect(w, JSON.stringify({ failing, unknown, envs })).toContain(e);
      if (unknown.length && !unknown.every((u) => failing.includes(u))) expect(w).toMatch(/conformance (is )?unknown/);
      // resources seen where the test failed: both facts are said
      for (const e of failing) if (envs.includes(e)) expect(w).toContain(`${e} failed its conformance test, though resources run there`);
    }
  });
  it('the palette never says a service is undelivered from the fleet\'s target count', () => {
    const it0 = paletteItem({ kind: 'service', key: 'pay-agent', label: 'pay-agent', owner: 'payments' } as never);
    expect(it0.state).toBe('no target reports where it runs yet');
    expect(it0.state).not.toMatch(/not delivered|runs nowhere/);
  });
});

// ratchet: the raw reads of a Stage's verified flag or an adapter's conformance state, per file. A new file, or one more
// read in a file, fails: derive the state through data/status.ts instead (and lower the number when one moves there).
const RATCHET: Record<string, number> = {
  'data/api/canonical.ts': 1, 'data/api/decision.ts': 3, 'data/api/delivery.ts': 4, 'data/api/offerings.ts': 3, 'data/status.ts': 2, 'iso/scenes.ts': 1, 'views/delivery/DlvNow.svelte': 2,
};
it('no new raw read derives a revision\'s state outside the resolver', () => {
  const root = join(__dirname, '..');
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f)) files.push(p); } };
  walk(root);
  const got: Record<string, number> = {};
  for (const f of files) { const n = (readFileSync(f, 'utf8').match(/\.verified\b|conformance\??\.state/g) ?? []).length; if (n) got[f.slice(root.length + 1)] = n; }
  for (const [f, n] of Object.entries(got)) expect(n, `${f} reads a Stage's or target's raw state ${n} times (allowed ${RATCHET[f] ?? 0})`).toBeLessThanOrEqual(RATCHET[f] ?? 0);
});

// R9-04 (RC06): the shell's views read these words here, never infer them (facts.allow.shell.ts is empty)
import { knownTone, previewSaid, fieldState, cannotSignWhy } from './status.ts';
it('says a rung, a preview, a field and a signing in one set of words', () => {
  expect([knownTone(true), knownTone(false), knownTone(null)]).toEqual(['ok', 'unknown', 'unknown']);
  expect([previewSaid({ ready: null }), previewSaid({ ready: true }), previewSaid({ ready: false }), previewSaid({ ready: true, phase: { word: 'publishing' } })]).toEqual(['state unknown', 'ready', 'starting', 'publishing']);
  expect([fieldState(true).word, fieldState(false).word]).toEqual(['proposed', 'kept unknown']);
  expect([cannotSignWhy({ mode: 'fresh-login', reason: 'x' }), cannotSignWhy({ mode: 'token', reason: 'no key' }), cannotSignWhy(null)]).toEqual(['', 'no key', '']);
});

// R9-04 (RC06): the status a write may advance, for every write the one write path registers
import { ADVANCES, REPORTED } from './status.ts';
import { WRITE } from './write.ts';
it('classifies every registered write, and only a decision approves and no write delivers, observes or conforms', () => {
  expect(Object.keys(ADVANCES).sort()).toEqual(Object.keys(WRITE).sort());
  for (const [op, parts] of Object.entries(ADVANCES)) {
    expect(parts.filter((p) => REPORTED.includes(p)), `${op} advances a reported part`).toEqual([]);
    if (parts.includes('approved')) expect(op, 'only a decision approves').toBe('deliveryDecide');
    // a temporary environment, a draft, a proposal or a cluster approval changes no revision's state, and no decision
    if (/Preview|Draft(Ask|Withdraw)|Propose|Cancel|Ladder|Cluster/.test(op)) expect(parts, op).toEqual([]);
  }
});

import { claimPhaseTone } from './status.ts';
describe('claimPhaseTone', () => {
  it('reads every reported phase and says Can\'t tell for an unreported one', () => {
    expect(claimPhaseTone('ready')).toEqual(['ok', 'OK']);
    expect(claimPhaseTone('failed')).toEqual(['err', 'Problem']);
    expect(claimPhaseTone('requested')).toEqual(['warn', 'Creating']);
    expect(claimPhaseTone('unknown')).toEqual(['unknown', "Can't tell"]);
  });
});
