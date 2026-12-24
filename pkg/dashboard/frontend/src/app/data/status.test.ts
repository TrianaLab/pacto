// round 3 W06 (RC06) property tests: the resolved status of a revision per environment. Each part comes from its own fact
// only (changing any other fact never moves it), the words read from the parts, and the view-models that state these
// facts (the Stage's targets, the offering's environments, the palette's state) agree with the resolver. A ratchet fails a
// new raw read of a Stage's or a target's fields that would derive a state outside the resolver.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { resolvedStatus, statusSaid, runsIn, runsSaid, factsOfRow, STATUS_PARTS, type EnvFacts } from './status.ts';
import { worksIn } from './api/offerings.ts';
import { paletteItem } from './api/home.ts';

const B = [true, false, null] as const;
const V = ['1.2.0', '2.0.0', '', null] as const;
const ALL: EnvFacts[] = B.flatMap((published) => B.flatMap((approved) => V.flatMap((delivered) => V.flatMap((observed) => B.map((conformant) => ({ env: 'prod', published, approved, delivered, observed, conformant }))))));
const FACT: Record<(typeof STATUS_PARTS)[number], keyof EnvFacts> = { published: 'published', approved: 'approved', delivered: 'delivered', observed: 'observed', conformant: 'conformant' };

describe('resolvedStatus (W06 RC06)', () => {
  it(`never infers one state from another, over ${ALL.length} fact sets x 3 revisions`, () => {
    // each fact set is resolved once per revision (the pairwise check below read 3.3 million resolutions and timed out on CI)
    for (const ver of ['1.2.0', '2.0.0', '']) {
      const R = ALL.map((f) => resolvedStatus(f, ver));
      for (const part of STATUS_PARTS) {
        // moving every other fact leaves this part where it is: one answer per value of its own fact
        const by = new Map<unknown, unknown>();
        ALL.forEach((f, i) => {
          // an unread fact is Can't tell, never a no
          if (f[FACT[part]] == null) expect(R[i][part], `${part} ${JSON.stringify(f)}`).toBe("Can't tell");
          const k = f[FACT[part]];
          if (!by.has(k)) by.set(k, R[i][part]);
          else expect(R[i][part], `${part} ${JSON.stringify(f)}`).toBe(by.get(k));
        });
      }
    }
  });
  it('says delivered, never runs, until a target reports the version; and conformance as its own fact', () => {
    for (const ver of ['1.2.0', '2.0.0']) for (const f of ALL) {
      const r = resolvedStatus(f, ver), w = statusSaid(r, ver);
      expect(w.includes(`${ver} runs in prod`)).toBe(r.observed === 'OK');
      if (r.observed !== 'OK' && r.delivered === 'OK') expect(w).toContain('is delivered to prod');
      if (r.conformant === 'Problem') expect(w).toContain('fails its conformance check');
      if (r.conformant === 'OK') expect(w).toContain('it conforms');
    }
  });
  it('says "runs nowhere" only when every environment\'s report was read', () => {
    const rs = (os: (string | null)[]) => os.map((o, i) => resolvedStatus({ env: `e${i}`, observed: o }));
    expect(runsSaid(rs(['', '']))).toBe('runs nowhere');
    expect(runsSaid(rs(['', null]))).toBe('no target reports where it runs yet');
    expect(runsSaid(rs(['1.0.0', null]))).toBe('runs in e0; elsewhere unknown');
    expect(runsIn(rs(['1.0.0', '']))).toEqual({ envs: ['e0'], known: true });
  });
  it('reads a delivery row: an unverified version is delivered, its report unknown', () => {
    expect(resolvedStatus(factsOfRow({ environment: 'prod', version: '1.2.0', verified: false }), '1.2.0')).toMatchObject({ delivered: 'OK', observed: "Can't tell" });
    expect(resolvedStatus(factsOfRow({ environment: 'prod', version: '1.2.0', verified: true }), '1.2.0')).toMatchObject({ delivered: 'OK', observed: 'OK' });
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
    expect(it0.state).toBe(runsSaid([resolvedStatus({ env: '', observed: null })]));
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

// R11-04 (RC06): a claim names its provider's version only as the server's range check reads it
import { claimSaid } from './status.ts';
it('claimSaid never states a version outside the range as the claimed one', () => {
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '^16.0.0', range: 'out-of-range' })).toBe('postgresql 17.2.0, outside the ^16.0.0 it accepts');
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '>=16.0.0 <18.0.0', range: 'in-range' })).toBe('postgresql 17.2.0');
  expect(claimSaid({ provider: 'postgresql', version: '17.2.0', compatibility: '^16.0.0', range: 'unknown' }), 'the demo\'s fee-calculator: the server could not check it').toBe('postgresql');
  expect(claimSaid({ provider: 'postgresql', compatibility: '^16.0.0' })).toBe('postgresql');
});
