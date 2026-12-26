// R14-01 (RC85, unified audit round 14, lane facts): property. An unknown or loading permission is loading on every
// operation and every surface that reads it: may(), canAct(), actMay(), mayDraft(), decision(), accessNow() and
// isViewOnly(). Never a refusal, never view-only, never "nothing is offered". Iterates over every registered operation
// (OP_VERB, ACTS) and every verb, so a new one cannot skip the rule.
import { describe, it, expect, afterEach } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { may, canAct, actMay, mayDraft, decision, accessNow, isViewOnly, VERBS, OP_VERB, MINE, PLATFORM_REF, objRef, type ObjRef } from './acting.ts';
import { ACTS } from '../data/flows/ops.ts';

const g = globalThis as { __pactoTestMay?: (o: string, v: string, obj: string) => string | null | undefined };
afterEach(() => { delete g.__pactoTestMay; });
const REFUSED = /view-only|cannot tell|nothing is offered|Only team|has not read which team|No team owns/;
const REFS: (ObjRef | null)[] = [MINE, PLATFORM_REF, objRef('service', 'orders'), null];

for (const [state, row] of [['loading', null], ['unknown', undefined]] as const) {
  describe(`a ${state} permission reads as loading on every surface (R14-01)`, () => {
    it('every verb through may(), decision() and mayDraft()', () => {
      g.__pactoTestMay = () => row;
      for (const verb of VERBS.filter((v) => v !== 'local')) for (const ref of REFS) {
        const m = may(ref ? { ref, verb, what: 'x' } : { owner: '', verb, what: 'x' });
        expect([m.allowed, m.loading], `${verb} ${ref}`).toEqual([false, true]);
        expect(m.why, `${verb} ${ref}`).not.toMatch(REFUSED);
      }
      for (const o of ['payments', '', null]) {
        expect(decision(o, 'x').why).not.toMatch(REFUSED);
        expect(mayDraft(o, 'x').loading).toBe(true);
      }
    });
    it('every registered operation through canAct()', () => {
      g.__pactoTestMay = () => row;
      for (const op of Object.keys(OP_VERB)) for (const ref of REFS) {
        const m = canAct(ref, op, 'x');
        expect([m.allowed, m.loading, m.hidden ?? false], `${op} ${ref}`).toEqual([false, true, false]);
        expect(m.why, `${op} ${ref}`).not.toMatch(REFUSED);
      }
    });
    it('every registered confirm action through actMay()', () => {
      g.__pactoTestMay = () => row;
      for (const p of Object.keys(ACTS)) for (const ref of REFS.filter((r) => r)) {
        const m = actMay(`${p}ns/x`, ref);
        expect([m.allowed, m.loading], `${p} ${ref}`).toEqual([false, true]);
        expect(m.why).not.toMatch(REFUSED);
      }
    });
    it('nobody reads as view-only, and WhoCan asks nothing of a loading person', () => {
      g.__pactoTestMay = () => row;
      expect(isViewOnly()).toBe(false);
      expect(accessNow('payments').why).not.toMatch(REFUSED);
    });
  });
}

// R14-01 part 2 (RC85): a door's intent (Offerings' Request: ?add=cache) waits while who may act still loads and applies
// once it lands, never consumed against a loading answer (the cache was silently not added in 4 of 7 runs). Detector:
// every builder effect that consumes a once-only intent and refuses by the permission answer first waits for it to load.
describe('a door intent waits for the permission answer (R14-01)', () => {
  it('ServiceBuilder consumes add= only once drawMay has landed', () => {
    const src = readFileSync(join(__dirname, '../views/arrives/ServiceBuilder.svelte'), 'utf8');
    for (const m of src.matchAll(/const a = qp\.get\('(\w+)'\);[^\n]*once\.has\([^\n]*\n[\s\S]{0,600}?if \(!can\)/g)) expect(m[0], `the ${m[1]}= intent`).toMatch(/drawMay\.loading\) return;/);
    expect(src).toMatch(/once\.has\('add:' \+ a\) \|\| drawMay\.loading\) return;/);
  });
});
