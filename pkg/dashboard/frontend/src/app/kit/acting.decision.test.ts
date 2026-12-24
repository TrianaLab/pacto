// R11-16 (RC02): one decision rule. Reject is offered only beside the right to approve now (a paused Stage takes no
// decision, so neither), and the "already waits on their Home" sentence is said only for a change the server's inbox
// rule puts in To decide; every Approvers that links a decision passes that answer, so no surface claims it from the
// approver list alone.
import { describe, it, expect } from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import { decisionActs, onHomes } from './acting.ts';

describe('decisionActs: no Reject without the right to approve', () => {
  const all = ['approve', 'accept-unknown', 'reject', 'cancel'];
  // every subset of the server's decision actions
  const subsets = Array.from({ length: 1 << all.length }, (_, m) => all.filter((_, i) => m & (1 << i)));
  it.each(subsets.map((s) => [s.join(',') || '(none)', s] as const))('%s', (_, s) => {
    const acts = decisionActs('ns/n', new Set(s), true).map(([id]) => id.split(':')[0]);
    if (acts.includes('hold')) expect(acts.some((a) => a === 'approve' || a === 'accept')).toBe(true);
    expect(acts.includes('approve')).toBe(s.includes('approve'));
    expect(decisionActs('ns/n', new Set(s), false)).toEqual([]);
  });
});

describe('onHomes: the inbox rule', () => {
  it('a paused Stage puts the change on nobody\'s Home; a frozen one keeps it there', () => {
    expect(onHomes({ waiting: true })).toBe(true);
    expect(onHomes({ waiting: true, hold: { kind: 'paused' } })).toBe(false);
    expect(onHomes({ waiting: true, hold: { kind: 'frozen' } })).toBe(true);
    expect(onHomes({ waiting: true, hold: { kind: 'paused' }, cluster: 'member-1' })).toBe(true);
    expect(onHomes({ waiting: false })).toBe(false);
  });
  it('every Approvers that links a decision passes onHome', () => {
    const root = path.resolve(__dirname, '..');
    const files = (fs.readdirSync(root, { recursive: true }) as string[]).filter((f) => f.endsWith('.svelte'));
    const bad: string[] = [];
    for (const f of files) for (const m of fs.readFileSync(path.join(root, f), 'utf8').matchAll(/<Approvers\b[^>]*>/g)) if (/\bhref=/.test(m[0]) && !/\bonHome=/.test(m[0])) bad.push(`${f}: ${m[0]}`);
    expect(bad).toEqual([]);
  });
});
