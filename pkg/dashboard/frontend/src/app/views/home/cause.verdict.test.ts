// R13-16 (RC21): the one cause renderer (cause.ts) over every finding code. A cause reads in words, never as the bare code
// or a vocabulary value; the drill's column groups its rows by verdict, Fail, Warn and Can't tell apart and labelled.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { causeOf, byVerdict } from './cause.ts';
import { wordOf } from '../../data/states.ts';

const repo = join(__dirname, '../../../../../../..');
const findingCodes = [...readFileSync(join(repo, 'pkg/finding/codes.go'), 'utf8').matchAll(/^\s+Code[A-Za-z0-9]+\s+(?:Code\s+)?=\s+"([A-Za-z_0-9]+)"/gm)].map((m) => m[1]);
const RAW = /\b[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+\b|\banswers as other\b/;

describe('every finding code reads as a sentence (R13-16)', () => {
  it('reads the codes', () => expect(findingCodes.length).toBeGreaterThan(100));
  for (const code of findingCodes) it(code, () => {
    // a finding whose reason is only its code, and one with no reason at all, still read in words
    for (const reason of [code, '']) {
      const c = causeOf({ fixKey: 'checks:orders:runtime', code, category: 'non-compliant', severity: 'error', label: '', service: 'orders', reason } as never);
      expect(c.sentence, `${code} reason=${reason}`).toBeTruthy();
      expect(c.sentence, `${code}: ${c.sentence}`).not.toMatch(RAW);
    }
  });
});

describe('the drill column groups by verdict (R13-16)', () => {
  it('puts Fail, then Warn, then Can\'t tell, each labelled, keeping the order inside a group', () => {
    const rows = [{ k: 'w1', c: 'warn' }, { k: 'u1', c: 'unknown' }, { k: 'e1', c: 'err' }, { k: 'w2', c: 'warn' }, { k: 'e2', c: 'err' }] as const;
    const g = byVerdict(rows, (r) => r.c);
    expect(g.map((r) => r.k)).toEqual(['e1', 'e2', 'w1', 'w2', 'u1']);
    expect(g.map((r) => r.grp)).toEqual(['Fail', 'Fail', 'Warn', 'Warn', "Can't tell"]);
    expect(['err', 'warn', 'unknown', 'ok'].map((t) => wordOf('tone.verdict', t))).toEqual(['Fail', 'Warn', "Can't tell", 'Pass']);
  });
  it('labels the column Checks, never Failing checks', () => {
    const src = readFileSync(join(__dirname, 'RenderDrill.svelte'), 'utf8');
    expect(src).not.toMatch(/'Failing checks'/);
    expect(src).toMatch(/right: byVerdict\(/);
  });
});
