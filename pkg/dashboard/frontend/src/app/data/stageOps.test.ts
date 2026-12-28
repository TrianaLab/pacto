// round 3 W21 (RC11) property test: every Stage state, every surface that offers a day-2 operation agrees with stageOps
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { DAY2, ON_BOX, stageOps, stageRelease, opApplies, stageStateOf, type StageState } from './stageOps.ts';
import { svcCommands } from '../palette.ts';

const B = [false, true];
const STATES: StageState[] = B.flatMap((stage) => ([true, false, null] as const).flatMap((frozen) => B.flatMap((paused) => B.flatMap((undo) => B.map((promote) => ({ stage, frozen, paused, undo, promote }))))));
const ids = (s: StageState | null) => stageOps(s).map(([id]) => id);

describe('stageOps: the one Stage operation list (W21 RC11)', () => {
  it.each(STATES.map((s) => [JSON.stringify(s), s] as const))('%s', (_, s) => {
    const l = ids(s);
    if (!s.stage) expect(l, 'no Stage, no operation').toEqual([]);
    expect(l.includes('pause') && l.includes('resume'), 'never Freeze and Unfreeze together').toBe(false);
    expect(l.includes('pause')).toBe(s.stage && s.frozen === false);
    expect(l.includes('resume')).toBe(s.stage && s.frozen === true);
    expect(l.includes('rollback')).toBe(s.stage && !!s.undo);
    expect(l.includes('promote'), 'a paused Stage applies nothing, so nothing promotes').toBe(s.stage && !!s.promote && !s.paused && s.frozen !== true); // R14-05: nor while frozen
    for (const b of ON_BOX) expect(l).not.toContain(b);
    // every id it lists exists, and opApplies (the ?op= gate) agrees with it
    for (const [id] of DAY2) expect(opApplies(id, s), id).toBe(ON_BOX.includes(id) || l.includes(id));
    // a hold names its release, and a release that is an operation is one stageOps lists
    const r = stageRelease(s);
    if (s.stage && (s.paused || s.frozen === true)) expect(r, 'a held Stage names what releases it').not.toBeNull();
    if (r?.op) expect(l).toContain(r.op);
    if (s.stage && s.paused) expect(r?.label).toMatch(/^Resume/);
    // the palette offers exactly the operations stageOps lists among the ones it carries
    const pal = svcCommands('svc', true, { ...s, env: 'prod' }).filter((x) => /\?op=/.test(x.h)).map((x) => new URLSearchParams(x.h.split('?')[1]).get('op'));
    expect(pal, 'R8-10: every operation stageOps lists').toEqual(l);
    // and each opens on the Stage page, the one page that operates it (a service page has no operations to open)
    for (const x of svcCommands('svc', true, { ...s, env: 'prod' }).filter((y) => /\?op=/.test(y.h))) expect(x.h).toMatch(/^#\/stages\/svc\/prod\?op=/);
    // with the environment unknown there is no page to open one on, so none is offered
    expect(svcCommands('svc', true, s).some((x) => /\?op=/.test(x.h))).toBe(false);
  });
  it('offers nothing for a Stage it has not read, and reads a board row', () => {
    expect(ids(null)).toEqual([]);
    expect(svcCommands('svc', true).some((x) => /\?op=/.test(x.h))).toBe(false);
    expect(stageStateOf({ environment: 'prod' }, null), 'no step read: the freeze is unknown').toMatchObject({ frozen: null, env: 'prod' });
    expect(stageStateOf(null, null)).toBeNull();
  });
  // RC10: the freeze and the pause come from the server's step, on the demo server's own answers (the held read)
  it('reads the freeze and the pause from the server\'s step', () => {
    const FX = JSON.parse(readFileSync('src/app/data/testdata/demo-steps.json', 'utf8'));
    const rows = FX.board.environments as { cluster?: string; namespace: string; stage: string; environment: string }[];
    for (const step of FX.held.steps) {
      const row = rows.find((r) => r.namespace === step.namespace && r.stage === step.stage && (r.cluster ?? '') === (step.cluster ?? ''));
      const st = stageStateOf(row ?? { environment: step.environment }, step)!;
      const got = stageOps(st).map(([id]) => id);
      expect(st.frozen, step.stage).toBe(step.frozen);
      expect(got.includes('resume'), `${step.stage}: Unfreeze`).toBe(step.frozen);
      expect(got.includes('pause'), `${step.stage}: Freeze`).toBe(!step.frozen);
      if (step.paused) expect(got, `${step.stage}: no Promote while paused`).not.toContain('promote');
    }
    expect(FX.held.steps.some((s: { frozen: boolean }) => s.frozen) && FX.held.steps.some((s: { paused: boolean }) => s.paused)).toBe(true);
  });
  // class detector: an address that opens an operation (?op=) is built from stageOps, a release or a data box's page only
  it('no surface hard-codes a list of day-2 operations', () => {
    const root = join(__dirname, '..');
    const files: string[] = [];
    const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (/\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f)) files.push(p); } };
    walk(root);
    const bad = files.filter((f) => /\[\s*\[\s*'restart',\s*'Restart'\s*\]/.test(readFileSync(f, 'utf8')));
    expect(bad.map((f) => f.slice(root.length))).toEqual([]);
  });
});

// R5-33 (RC11): the sentence listing a Stage's operations promises no operation the one rule may withhold without saying when
import { STAGE_OPS_SAID } from './api/ops.ts';
import { stageOps as ops2 } from './stageOps.ts';
import { it as itD, expect as exD } from 'vitest';
itD('names every always-offered operation plainly and each conditional one with its condition', () => {
  const bare = ops2({ stage: true, frozen: false }).map(([id]) => id);
  exD(bare).not.toContain('rollback');
  exD(STAGE_OPS_SAID).toMatch(/roll back once a change it can undo ran/);
  exD(STAGE_OPS_SAID).toMatch(/promote when a candidate waits/);
  exD(STAGE_OPS_SAID).toMatch(/restart, scale, rotate secret/);
  exD(STAGE_OPS_SAID, "no serial comma (the lexicon lint)").not.toMatch(/, (or|and) /);
});

// R14-05 (RC10): a frozen Stage offers no Promote (Unfreeze first), on every surface that reads the one operation list
it('a frozen Stage offers Unfreeze and never Promote, even with a candidate', () => {
  const ids = (s: Parameters<typeof stageOps>[0]) => stageOps(s).map(([id]) => id);
  expect(ids({ stage: true, frozen: true, promote: true })).not.toContain('promote');
  expect(ids({ stage: true, frozen: true, promote: true })).toContain('resume');
  expect(ids({ stage: true, frozen: false, promote: true })).toContain('promote');
  expect(opApplies('promote', { stage: true, frozen: true, promote: true })).toBe(false);
});
