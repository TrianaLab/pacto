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

describe('pending has one definition', () => {
  const SRC = join(__dirname, '..', '..');
  const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$|testkit|fixtures/.test(e.name) ? [join(dir, e.name)] : []));
  const files = walk(SRC).filter((f) => !f.endsWith(join('kit', 'validation.ts')));
  it('no source compares a refusal with ParameterRequired: it asks isPending', () => {
    const bad = files.filter((f) => /(===|!==)\s*'ParameterRequired'|'ParameterRequired'\s*(===|!==)|Set\(\[\s*'ParameterRequired'/.test(readFileSync(f, 'utf8'))).map((f) => relative(SRC, f));
    expect(bad).toEqual([]);
  });
  it("a hold read from a plan's refusals leaves a pending value out", () => {
    // <name>Held = $derived(... .errs ...): the reason an action waits, read from a plan's refusals
    const bad = files.flatMap((f) => readFileSync(f, 'utf8').split('\n').filter((l) => /\b\w*Held\s*=\s*\$derived\(.*\b(errs|planRs)\b/.test(l) && !/isPending|holding\(/.test(l)).map((l) => `${relative(SRC, f)}: ${l.trim().slice(0, 100)}`));
    expect(bad).toEqual([]);
  });
});
