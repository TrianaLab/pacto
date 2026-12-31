// The pristine rule over a plan's refusals (kit/validation pristine and press, r5 C18, owner decision 2026-12-30): a
// required value not given yet (ParameterRequired) is a hint until the action that uses it is pressed; it never holds that
// action; pressing it with one left starts nothing and moves it into the alert. One rule for every form:
// - pristine and press hold it over generated refusal sets;
// - ChangeFlow's Review (every form's Review) presses through it;
// - no source names the pending code itself: pending is isPending, and a hold read from a plan's refusals leaves it out.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { pristine, press, isPending, holding } from './validation.ts';
import ChangeFlow from './ChangeFlow.svelte';
import { createBlockFlow } from '../data/blockFlow.svelte.ts';

const CODES = ['ParameterRequired', 'HostNotAllowed', 'SchemaInvalid', 'ParameterRequired'];
// a small deterministic generator: every subset of a few refusals, paths and codes mixed
const sets = () => { const all = CODES.flatMap((code, i) => [0, 1].map((p) => ({ code, path: `values.f${p}`, message: `m${i}${p}` }))); const out: (typeof all)[] = [];
  for (let mask = 0; mask < 1 << all.length; mask += 7) out.push(all.filter((_, i) => mask & (1 << i))); return out; };

describe('pristine: a pending value is a hint until the action is pressed', () => {
  it('splits every refusal into exactly one of alert and hint, and a pending one never holds', () => {
    for (const rs of sets()) {
      const p = pristine(rs, new Set());
      expect([...p.alert, ...p.hint].length).toBe(rs.length);
      for (const r of rs) expect(p.alert.includes(r) !== p.hint.includes(r)).toBe(true);
      expect(p.hint.every(isPending), 'only a pending value is a hint').toBe(true);
      expect(p.holds.some(isPending), 'a pending value holds nothing').toBe(false);
      expect(holding(rs), 'the words an action waits on are a holding refusal').toBe(p.holds[0]?.message ?? '');
    }
  });
  it('press with a pending value left starts nothing and moves those values into the alert; with none it runs the action', () => {
    for (const rs of sets()) {
      const act = vi.fn();
      const t = press(rs, new Set(), act);
      if (rs.some(isPending)) {
        expect(act, 'no drawer, no preview').not.toHaveBeenCalled();
        expect(pristine(rs, t).hint, 'every pending value is the alert now').toEqual([]);
        const later = { code: 'ParameterRequired', path: 'values.new', message: 'added after the press' };
        expect(pristine([...rs, later], t).hint, 'a value that appears after the press starts as a hint').toEqual([later]);
      } else { expect(act).toHaveBeenCalledOnce(); expect(t.size).toBe(0); }
    }
  });
});

describe("every form's Review presses through the rule (kit/ChangeFlow)", () => {
  const apps: ReturnType<typeof mount>[] = [];
  afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
  const put = (pending: { code: string; path?: string; message: string }[]) => {
    const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { 'service.owner.team': 'billing' } }]);
    const run = vi.spyOn(flow, 'preview').mockResolvedValue(undefined as never);
    const d = document.createElement('div'); document.body.append(d);
    apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'service', name: 'pay', home: '#/services/pay', sentences: [{ text: 'pay changes owner' }], edit: createRawSnippet(() => ({ render: () => '<p>form</p>' })), pending } }));
    flushSync(); return { d, run };
  };
  it('a pending value leaves Review enabled, and pressing it opens nothing', () => {
    const { d, run } = put([{ code: 'ParameterRequired', path: 'values.host', message: 'host is required' }]);
    const b = d.querySelector<HTMLButtonElement>('[data-cf-review]')!;
    expect(b.disabled, 'a pending value never disables Review').toBe(false);
    b.click(); flushSync();
    expect(run).not.toHaveBeenCalled();
  });
  // the did-nothing rule over the press (path-graph 25 and 34): a press that holds is answered in the flow itself, the
  // value a hint beside Review before it and the alert after it, whatever the host draws or hides elsewhere
  it('a press that holds says its value beside Review: the hint before, the alert after', () => {
    const pend = { code: 'ParameterRequired', path: 'values.host', message: 'host is required' };
    const { d } = put([pend, { code: 'HostNotAllowed', path: 'values.x', message: 'x is not allowed' }]);
    const said = (sel: string) => [...d.querySelectorAll(sel)].map((e) => e.textContent?.trim());
    expect(said('[role=status][data-pending]'), 'the value not given yet is a hint before the press').toEqual(['host is required']);
    expect(said('[role=alert]')).toEqual([]);
    d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); flushSync();
    expect(said('[role=alert]'), 'the press moves it into the alert, the same words').toEqual(['host is required']);
    expect(said('[data-pending]')).toEqual([]);
  });
  // in a flex bar (styles/views.css .bk-bar) the alert takes a row of its own as the hint does, else it shrinks to nothing
  it('the bar gives the alert the row it gives the hint', () => {
    const css = readFileSync(join(__dirname, '..', 'styles', 'views.css'), 'utf8');
    const rule = css.split('\n').find((l) => l.includes(".bk-bar > [role='status']")) ?? '';
    expect(rule, 'one rule sets both').toContain(".bk-bar > [role='alert']");
    expect(rule).toContain('flex-basis: 100%');
  });
  it('with nothing pending Review opens the review', () => {
    const { d, run } = put([]);
    d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); flushSync();
    expect(run).toHaveBeenCalledOnce();
  });
});

// every catalog block, attached with each required field of its schema left empty: the plan refuses that field
// ParameterRequired at configurations[i].values.<field> (pkg/validation offeringParams), and the rule says it beside Review
// as a hint, holds Review on the press and never draws it as an alert of the block itself (the builder panel's list reads
// pristine(...).holds): path-graph's dns-record-2 values.name leaf, whatever block is attached
describe('an attached block with a required value left empty', () => {
  const CAT = join(__dirname, '..', '..', '..', '..', '..', '..', 'catalog', 'starter', 'offerings');
  const blocks = readdirSync(CAT).flatMap((o) => readdirSync(join(CAT, o, 'configuration')).filter((f) => f.endsWith('.schema.json')).map((f) => ({ o, required: (JSON.parse(readFileSync(join(CAT, o, 'configuration', f), 'utf8')).required ?? []) as string[] })));
  const cases = blocks.flatMap(({ o, required }) => required.map((f) => ({ o, f, r: { code: 'ParameterRequired', path: `configurations[1].values.${f}`, configuration: `${o}-2`, message: `The contract pay is not valid at configurations[1].values.${f}: configuration ${o}-2: ${f} is required by offering ${o} 1.0.0 and has no value` } })));
  const apps: ReturnType<typeof mount>[] = [];
  afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); });
  it('reads a required field from the catalog', () => expect(cases.some((x) => x.o === 'dns-record' && x.f === 'name')).toBe(true));
  it('is a hint beside Review, never an alert of the block, and the press holds Review and says it', () => {
    const hold = { code: 'HostNotAllowed', path: 'configurations[0].values.x', message: 'x is not allowed' };
    for (const { o, f, r } of cases) {
      const p = pristine([r, hold], new Set());
      expect(p.holds, `${o} ${f}: the block's own alerts leave it out`).toEqual([hold]);
      expect(p.hint, `${o} ${f}`).toEqual([r]);
      const flow = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: { attach: [{ attachable: `${o}-2`, target: '' }] } }]);
      const run = vi.spyOn(flow, 'preview').mockResolvedValue(undefined as never);
      const d = document.createElement('div'); document.body.append(d);
      apps.push(mount(ChangeFlow, { target: d, props: { flow, kind: 'canvas', name: 'pay', home: '#/services/pay', sentences: [{ text: `pay gets ${o}-2` }], edit: createRawSnippet(() => ({ render: () => '<p>form</p>' })), pending: [r] } }));
      flushSync();
      const said = (sel: string) => [...d.querySelectorAll(sel)].map((e) => e.textContent?.trim());
      expect(said('[role=status][data-pending]'), `${o} ${f}: said before Review`).toEqual([r.message]);
      d.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); flushSync();
      expect(run, `${o} ${f}: Review waits for it`).not.toHaveBeenCalled();
      expect(said('[data-cf-pending-alert]'), `${o} ${f}: the press says it`).toEqual([r.message]);
      apps.splice(0).forEach((a) => unmount(a)); d.remove();
    }
  });
});

describe('pending has one definition', () => {
  const SRC = join(__dirname, '..', '..');
  const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$|testkit|fixtures/.test(e.name) ? [join(dir, e.name)] : []));
  const files = walk(SRC).filter((f) => !f.endsWith(join('kit', 'validation.ts')));
  it('no source compares a refusal with ParameterRequired: it asks isPending', () => {
    const bad = files.filter((f) => /(===|!==)\s*'ParameterRequired'|'ParameterRequired'\s*(===|!==)|Set\(\[\s*'ParameterRequired'/.test(readFileSync(f, 'utf8'))).map((f) => relative(SRC, f));
    expect(bad).toEqual([]);
  });
  // a live plan's refusals drawn as an alert before any press (a block's panel) pass through the rule, so a value not
  // given yet is never an alert the moment its block is added (ServiceBuilder's panel drew refusedOf whole)
  it("an alert drawn over a live plan's refusals leaves a pending value out", () => {
    const bad = files.filter((f) => f.endsWith('.svelte')).flatMap((f) => readFileSync(f, 'utf8').split('\n').filter((l) => /\{#each [^}]*\b(refusedOf\(|probe\.errs|planRs)/.test(l) && /role="?alert|callout err/.test(l) && !/pristine\(|isPending|holding\(/.test(l)).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 100)}`));
    expect(bad).toEqual([]);
  });
  it("a hold read from a plan's refusals leaves a pending value out", () => {
    // <name>Held = $derived(... .errs ...): the reason an action waits, read from a plan's refusals
    const bad = files.flatMap((f) => readFileSync(f, 'utf8').split('\n').filter((l) => /\b\w*Held\s*=\s*\$derived\(.*\b(errs|planRs)\b/.test(l) && !/isPending|holding\(/.test(l)).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 100)}`));
    expect(bad).toEqual([]);
  });
});
