// round 3 W06 (RC06) property tests: the resolved status of a revision per environment. Each part comes from its own fact
// only (changing any other fact never moves it), the words read from the parts, and the view-models that state these
// facts (the Stage's targets, the offering's environments, the palette's state) agree with the resolver. A ratchet fails a
// new raw read of a Stage's or a target's fields that would derive a state outside the resolver.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { resolvedOf, servedStatus, statusSaid, runsIn, runsSaid, NOT_REPORTED, type Resolved } from './status.ts';
import { worksIn } from './api/offerings.ts';
import { paletteItem } from './api/home.ts';
import { stageOf } from './api/decision.ts';

// the served record (pkg/facts status.perEnv) in every combination of its parts, read and worded here
const T = ['OK', 'Problem', 'Unknown'] as const;
const ROWS = T.flatMap((p) => T.flatMap((d) => T.flatMap((o) => T.map((c) => `prod: published=${p} delivered=${d} observed=${o} conformant=${c}`))));
describe('the served status record (W06 RC06, R12)', () => {
  it(`reads each part from its own field, over ${ROWS.length} records; Unknown is Can't tell, never no`, () => {
    for (const row of ROWS) {
      const r = resolvedOf(row);
      for (const part of ['published', 'delivered', 'observed', 'conformant'] as const) {
        const raw = new RegExp(`${part}=(\\w+)`).exec(row)![1];
        expect(r[part], `${part} ${row}`).toBe(raw === 'Unknown' ? "Can't tell" : raw);
      }
      expect(r.approved, 'approval is no part of the record: never inferred').toBe("Can't tell");
    }
  });
  it('says delivered, never runs, until a target reports the version; and conformance as its own fact', () => {
    for (const row of ROWS) {
      const r = resolvedOf(row), w = statusSaid(r, '1.2.0');
      expect(w.includes('1.2.0 runs in prod')).toBe(r.observed === 'OK');
      if (r.observed !== 'OK' && r.delivered === 'OK') expect(w).toContain('is delivered to prod');
      if (r.conformant === 'Problem') expect(w).toContain('fails its conformance check');
      if (r.conformant === 'OK') expect(w).toContain('it conforms');
    }
  });
  it('says "runs nowhere" only when every environment\'s report was read', () => {
    const rs = (os: string[]): Resolved[] => os.map((o, i) => resolvedOf(`e${i}: published=OK delivered=Unknown observed=${o} conformant=Unknown`));
    expect(runsSaid(rs(['Problem', 'Problem']))).toBe('runs nowhere');
    expect(runsSaid(rs(['Problem', 'Unknown']))).toBe(NOT_REPORTED);
    expect(runsSaid(rs(['OK', 'Unknown']))).toBe('runs in e0; elsewhere unknown');
    expect(runsIn(rs(['OK', 'Problem']))).toEqual({ envs: ['e0'], known: true });
  });
  it('finds one environment\'s record in a served fact, null while it is read', () => {
    const f = { known: true, rows: ['test: published=OK delivered=OK observed=OK conformant=OK', 'prod: published=OK delivered=OK observed=Unknown conformant=Unknown'] };
    expect(servedStatus(f, 'prod')).toMatchObject({ env: 'prod', delivered: 'OK', observed: "Can't tell" });
    expect(servedStatus(null, 'prod')).toBeNull();
    expect(servedStatus({ known: false, rows: [] }, 'prod')).toBeNull();
  });
});

describe('the view-models agree with the resolver', () => {
  it('an offering names every environment whose adapter fails or whose conformance is unknown', () => {
    for (const failing of [[], ['test'], ['test', 'prod']]) for (const unknown of [[], ['prod'], ['']]) for (const envs of [[], ['test']]) {
      const w = worksIn({ envs, bound: { every: true, envs: ['test', 'prod'], failing, unknown } });
      for (const e of failing) expect(w, JSON.stringify({ failing, unknown, envs })).toContain(e);
      if (unknown.length && !unknown.every((u) => failing.includes(u))) expect(w).toMatch(/conformance (is )?unknown/);
      // resources seen where the test failed: both facts are said
      for (const e of failing) if (envs.includes(e)) expect(w).toMatch(new RegExp(`\\b${e} \\(resources still run there\\)|${e} failed its conformance test, though resources run there`));
      // and each environment once (R11-04)
      for (const e of failing) expect(w.split(new RegExp(`(?<!conformance )\\b${e}\\b`)).length - 1, w).toBe(1);
    }
  });
  it('the palette never says a service is undelivered from the fleet\'s target count', () => {
    const it0 = paletteItem({ kind: 'service', key: 'pay-agent', label: 'pay-agent', owner: 'payments' } as never);
    expect(it0.state).toBe(NOT_REPORTED);
    expect(it0.state).not.toMatch(/not delivered|runs nowhere/);
  });
});

// the raw reads of a Stage's verified flag or an adapter's conformance state belong to the data/ selectors (the one place a
// read becomes a word); a view or a drawing outside data/ that reads one fails. There is no per-file allowance.
it('no view or drawing outside data/ reads a revision\'s raw state', () => {
  const root = join(__dirname, '..');
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f)) files.push(p); } };
  walk(root);
  const bad = files.map((f) => f.slice(root.length + 1)).filter((f) => !f.startsWith('data/') && /\.verified\b|conformance\??\.state/.test(readFileSync(join(root, f), 'utf8')));
  expect(bad).toEqual([]);
});

// R9-04 (RC06): the shell's views read these words here, never infer them (no file is excused: facts.arch.test.ts)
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

// R11-04 (RC06): a claim names its provider's version only as the server's range check reads it
import { claimSaid } from './status.ts';
it('claimSaid never states a version outside the range as the claimed one', () => {
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '^16.0.0', range: 'out-of-range' })).toBe('postgresql 17.2.0, outside the ^16.0.0 it accepts');
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '>=16.0.0 <18.0.0', range: 'in-range' })).toBe('postgresql 17.2.0');
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '^16.0.0', range: 'unknown' }), 'the demo\'s fee-calculator: the server could not check it').toBe('postgresql');
  expect(claimSaid({ provider: 'postgresql', compatibility: '^16.0.0' })).toBe('postgresql');
});
