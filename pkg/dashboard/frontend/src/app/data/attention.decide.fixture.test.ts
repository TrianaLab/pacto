// RC02 (real fixture, To decide): the decisions a person reads are the served todo.decide rows, each in the words the
// model gives the decision its reads name. examples/demo TestDecideFixture writes, for every demo fixture (the default
// fleet, its long and large scale fixtures, the large organization, the observed cluster, the small fleet) and the fleet's and team
// payments' scopes, the inbox's held changes and the changes in flight the model words decisions from (decisionsOf) and
// the served todo.decide and decisions.waiting rows. Through the real row reader and the real model, every served row
// names a decision of the reads by the one decision key, and To decide lists exactly the served rows, dressed.
import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { attentionOf, decisionsOf, type AttInput } from './attention.svelte.ts';
import { decisionOfRow, todoKeyOfRow } from './factRows.ts';
import { asRows } from './facts.testkit.ts';

type Reads = Parameters<typeof decisionsOf>;
type Scope = { team: string; held: NonNullable<Reads[1]>['held'] | null; inflight: NonNullable<Reads[0]>['decisions'] | null; served: Record<'todo.decide' | 'decisions.waiting', string[]> };
const fx = JSON.parse(readFileSync(join(__dirname, 'testdata', 'decide-demo.json'), 'utf8')) as Record<string, Scope[]>;

describe('To decide lists the real served rows through the real model (RC02)', () => {
  it('holds every demo fixture, the scale fixtures included, and their decisions', () => {
    expect(Object.keys(fx).sort()).toEqual(['cluster-observe', 'default', 'fleet-small', 'large', 'long', 'org-large']);
    expect(Object.values(fx).flat().reduce((n, s) => n + s.served['todo.decide'].length, 0)).toBeGreaterThan(0);
  });
  for (const [name, scopes] of Object.entries(fx)) for (const s of scopes) it(`${name} ${s.team || 'fleet'}: every decision row is a decision of the reads, listed in its words`, () => {
    const decisions = decisionsOf(s.inflight ? { decisions: s.inflight } : null, s.held ? { held: s.held } : null);
    const byKey = new Map(decisions.map((d) => [d.key, d]));
    const rows = s.served['todo.decide'];
    // the row reader and the model name one decision by one key: a row whose key no decision of the reads has is a drift
    for (const r of rows) {
      expect(byKey.has(todoKeyOfRow('decide', r as never)), `${r}: no decision of the reads is keyed ${todoKeyOfRow('decide', r as never)}`).toBe(true);
      const d = decisionOfRow(r as never), m = byKey.get(d.key)!;
      expect([d.svc, d.ver], r).toEqual([m.svc, m.ver]);
    }
    const input = { agent: false, label: s.team || 'all teams', findings: [], waits: [], decisions, drafts: [], ciGap: null,
      served: { decide: asRows(...rows), fix: asRows(), review: asRows() }, decideRows: s.served['decisions.waiting'] } as unknown as AttInput;
    const A = attentionOf(input)!;
    // the list is the served fact, each row in the words of its decision (never the undressed row's)
    expect(A.decide.filter((x) => !x.newer).map((x) => x.key).sort(), 'To decide').toEqual(rows.map((r) => todoKeyOfRow('decide', r as never)).sort());
    for (const x of A.decide) expect(x.title, x.key).toBe(byKey.get(x.key)?.title);
  });
});
