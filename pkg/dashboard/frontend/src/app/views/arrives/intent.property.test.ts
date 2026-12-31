// R14-01 (RC85 consumer) class detector: every start door is offered and every door intent either applies, waits for the
// permission answer or is said with a retry, for every permission state a person can be in. A new intent or start door
// is covered by iterating the registries (addItem INTENTS, START_DOORS), and the builder may read no other gate.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { INTENTS, START_DOORS, intentStep } from './addItem.ts';
import { mayOf } from '../../kit/acting.ts';

const STATES = {
  loading: mayOf(null, { owner: 'payments', verb: 'edit', what: 'payments-worker' }),
  unknown: mayOf('unknown', { owner: 'payments', verb: 'edit', what: 'payments-worker' }),
  'view-only': mayOf({ allowed: false, ask: 'access-request', who: 'payments', why: 'view', na: '' }, { owner: 'payments', verb: 'edit', what: 'payments-worker' }),
  able: mayOf({ allowed: true, ask: '', who: 'payments', why: 'change', na: '' }, { owner: 'payments', verb: 'edit', what: 'payments-worker' }),
};
const src = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8');

it('lists the five start doors, each once', () => {
  expect(START_DOORS.map((d) => d[0])).toEqual(['golden-path', 'scratch', 'workload', 'repo', 'external']);
});

it('never drops a door intent: for every intent and permission state it waits, applies or says why with a retry', () => {
  for (const k of INTENTS) for (const [name, m] of Object.entries(STATES)) {
    const s = intentStep(m, 'payments-worker');
    // an unknown answer is loading (kit/acting mayOf, R14-01 lane facts): the intent waits for it, never refused
    if (name === 'loading' || name === 'unknown') expect(s, `${k} ${name}`).toEqual({ k: 'wait' });
    else if (name === 'able') expect(s, `${k} ${name}`).toEqual({ k: 'go' });
    else { expect(s.k, `${k} ${name}`).toBe('refused'); if (s.k === 'refused') { expect(s.retry).toBe(true); expect(s.why).not.toBe(''); expect(s.why).not.toMatch(/still reading/); } }
  }
});

it('offers every start door whatever the permission state: the picker never gates its starts on the permission', () => {
  // the starts snippet renders START_DOORS (the golden paths, then the rest) and the picker draws it with no `can` guard
  expect(src).toMatch(/const STARTS = START_DOORS\.filter/);
  expect(src).not.toMatch(/startFirst = !adding && can/);
  expect(src).not.toMatch(/\{#if can && !startFirst\}/);
  expect(src).toMatch(/\{:else\}<li><a class="cb-pi" data-cb-start="golden-path"/);
});

it('reads every door intent through intentStep, never a bare `!can` that consumes it while the permission loads', () => {
  for (const k of ["const a = qp.get('add')", "qp.get('declare') !== '1'"]) {
    const at = src.indexOf(k);
    expect(at, k).toBeGreaterThan(0);
    const body = src.slice(at, at + 900);
    expect(body, k).toMatch(/intentStep\(drawMay/);
    expect(body, k).not.toMatch(/!can\b/);
  }
});

it('asks a new service of the person\'s own team by reference, never of an owner of \'\'', () => {
  expect(src).not.toMatch(/as \{ owner: string \}\)\.owner/);
  expect(src).toMatch(/svcTeam \? \{ owner: svcTeam, verb: 'edit'[^}]*\} : ownWant\('create'/);
});

// R14-08 (RC46): a kept draft is the person's own: Discard draft shows for it whatever the permission state (after a reload
// the permission is still loading), never only while `can`
it('offers Discard draft for every kept draft, never behind the permission', () => {
  const at = src.indexOf('data-cb-discard-draft="1"');
  expect(src.slice(at - 200, at)).not.toMatch(/\{#if can\}/);
});

// path-graph (alike, the adopted legacy-billing): svcV is the selected block's form, so a permission that read it followed
// the selection: placing api-gateway asked team platform-foundations for Try in a temporary environment, placing another
// service asked its own team. Every permission the builder asks (a Want, may, mayDraft, mayNew, canAct) is of the drawn
// service's team (svcTeam, drawnTeam from its own block), never of whichever block is selected
it('asks every permission of the drawn service\'s team, never of the selected block\'s form', () => {
  const stmts = src.split(/\n/).filter((l) => /\b(Want\b|may\(|mayDraft\(|mayNew\(|canAct\(|svcTeam\b|drawnTeam\b)/.test(l) && /\$derived|=>|const /.test(l) && !/^\s*\/\//.test(l));
  expect(stmts.length).toBeGreaterThan(3);
  expect(stmts.filter((l) => /\bsvcV\b/.test(l) && !/ownerLossWords/.test(l))).toEqual([]);
  expect(src).toMatch(/const svcTeam = \$derived\(model \? model\.team : drawnTeam \|\| mineTeam\(\)\)/);
  // a new service's owner left empty (a person on two teams picks one) stays empty: never a fleet service's of the same name
  expect(src).toMatch(/const teamOf = \(n\?: CNode\) => \(n \? n\.owner \?\? n\.base\?\.owner \?\? owners\[n\.name\] \?\? '' : ''\)/);
});

// path-graph 34: the live check planned the changes alone while the Review's flow also planned the later ones (a new
// service's blocks), so lgtm's missing values.database on a golden-path service held nothing and Review answered "A
// required field is empty" after the click. Every flow the builder plans with takes the one plan (planWith)
it('plans the live check and the Review with the one plan, the later changes too', () => {
  const flows = [...src.matchAll(/createBlockFlow\(([^\n]*)/g)].map((m) => m[1]);
  expect(flows.length).toBeGreaterThan(1);
  for (const f of flows) expect(f, f.slice(0, 80)).toMatch(/^changes, (planWith\)|\{ \.\.\.planWith,)/);
  expect(src).toMatch(/const planWith: [^=]+= \{ named: true, then: /);
});

// path-graph 34: the Connections list selected a drawn line by its own id, and a block's line to the shared gateway it
// names (via:) is no connection of the draft, so its click selected nothing. Every place that selects a connection goes
// through the one selectEdge, which selects that block for such a line
it('selects every connection through the one selectEdge, the drawing\'s rule for a line to a shared gateway', () => {
  const direct = src.split('\n').filter((l) => /selE\(\)/.test(l) && !/const selE = |const selectEdge = /.test(l));
  expect(direct).toEqual([]);
  expect(src).toMatch(/const selectEdge = \(eid: string\) => \{ if \(eid\.startsWith\('via:'\)\) sel = eid\.slice\(4\);/);
  expect(src).toMatch(/data-cb-conn=\{x\.text\} onclick=\{\(\) => selectEdge\(x\.id\)\}/);
});
