import { describe, it, expect } from 'vitest';
// U06 (RC06): what runs in an environment reads one word on the header and the ladder's box
import { runWord } from './delivery.ts';
describe('runWord', () => {
  it('reads a reported compliance, else whether the Stage verified it, never verified for nothing reported as compliant', () => {
    expect(runWord({ comp: 'NonCompliant', stageTone: 'ok' })).toBe('not compliant');
    expect(runWord({ comp: 'Unknown', stageTone: 'ok' })).toBe('verified by its Stage');
    expect(runWord({ comp: 'Unknown', stageTone: 'warn' })).toBe('unknown');
  });
});

// RC10 (R11-03): the Delivery board's held chips are the server's held steps (GET /api/delivery/steps?held=true), from the
// demo server's own answers: one chip per held Stage, saying the step's next sentence, and no Stage drawn twice
import { modelOf } from './delivery.ts';
import { readFileSync } from 'node:fs';
describe('the board draws the server\'s held steps', () => {
  const FX = JSON.parse(readFileSync('src/app/data/testdata/demo-steps.json', 'utf8'));
  const M = modelOf(FX.board, FX.inbox, { held: FX.held.steps, blocked: FX.blocked.steps });
  it('one chip per held step, in the step\'s words', () => {
    expect(FX.held.steps.length).toBeGreaterThan(0);
    for (const s of FX.held.steps) {
      const on = M.toks.filter((t) => t.ns === s.namespace && t.name === s.stage && t.st === 'held');
      expect(on.map((t) => t.why), `${s.service} ${s.environment}`).toEqual([s.next]);
    }
  });
  it('no Stage carries two held chips', () => {
    const keys = M.toks.filter((t) => t.st === 'held').map((t) => `${t.ns}/${t.name}`);
    expect(keys.length).toBe(new Set(keys).size);
  });
  it('a target of a held Stage says the same words as its chip', () => {
    // a place holding several Stages shows its worst one: its words are one of the held steps' of that environment
    const said = new Set(FX.held.steps.map((s: { next: string }) => s.next));
    const heldEnvs = new Set(FX.held.steps.map((s: { environment: string }) => s.environment));
    const targets = M.rungs.filter((r) => heldEnvs.has(r.id)).flatMap((r) => r.envs.filter((e) => e.st === 'held' && e.why !== 'its last change failed'));
    expect(targets.length).toBeGreaterThan(0);
    for (const e of targets) expect(said.has(e.why), e.why).toBe(true);
  });
});
