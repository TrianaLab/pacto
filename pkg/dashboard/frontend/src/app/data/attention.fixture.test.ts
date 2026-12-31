// RC02 (real fixture): the To do a person reads is the served To do, on the server's real rows. examples/demo
// TestTodoFixture writes, for the demo fleet (the fleet and two teams) and its scale fixture (whose fleet holds more
// findings than the attention read's 500), what the model reads for a scope (the attention list's items, the blocked
// Stages) and that scope's served todo.fix and todo.review rows, read as a local dashboard whose one person may act on
// everything. Through the real model, each list is exactly its part's served rows, every row the reads hold is dressed
// in their words, and no row the server writes is left out or read under another key.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { attentionOf, waitsOf, type AttInput } from './attention.svelte.ts';
import { todoKeyOfRow } from './factRows.ts';
import { asRows } from './facts.testkit.ts';

type Scope = { team: string; attention: AttInput['findings'] | null; blocked: Parameters<typeof waitsOf>[0] | null; served: Record<'todo.fix' | 'todo.review', string[]> };
const fx = JSON.parse(readFileSync(join(__dirname, 'testdata', 'todo-demo.json'), 'utf8')) as Record<'demo' | 'scale', Scope[]>;

describe('the To do lists the real served rows through the real model (RC02)', () => {
  it('holds the demo and the scale fixture, a fleet past the attention read included', () => {
    expect(fx.demo.length).toBeGreaterThan(1);
    expect(fx.scale[0].served['todo.fix'].length).toBeGreaterThan(fx.demo[0].served['todo.fix'].length);
  });
  for (const name of ['demo', 'scale'] as const) for (const s of fx[name]) it(`${name} ${s.team || 'fleet'}: each list is its served rows, dressed by the reads`, () => {
    const findings = s.attention ?? [];
    const input = { agent: false, label: s.team || 'all teams', findings, waits: waitsOf(s.blocked ?? []), decisions: [], drafts: [], ciGap: null,
      served: { decide: asRows(), fix: asRows(...s.served['todo.fix']), review: asRows(...s.served['todo.review']) } } as AttInput;
    const A = attentionOf(input)!;
    const fixKeys = s.served['todo.fix'].map((r) => todoKeyOfRow('fix', r as never));
    // the list is the served fact: the same keys, as many as it counts, none another key
    expect(A.fix.map((x) => x.key).sort(), 'the Fix list').toEqual([...fixKeys].sort());
    expect(A.review.map((x) => x.key).sort(), 'the Review list').toEqual(s.served['todo.review'].map((r) => todoKeyOfRow('review', r as never)).sort());
    // every row an item of the read names is drawn in that item's words (its finding), never as an undressed row
    const read = new Set(findings.filter((it) => it.severity !== 'info').map((it) => `fix:${(it as { fixKey: string }).fixKey}`));
    for (const x of A.fix) if (read.has(x.key)) expect(x.finding, `${x.key} is in the read and drawn undressed`).toBeTruthy();
    for (const x of A.fix) expect(x.title, x.key).not.toMatch(/\b(?:checks|range|ent):/);
  });
});
