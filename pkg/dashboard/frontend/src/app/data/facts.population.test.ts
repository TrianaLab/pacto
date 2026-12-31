// Three populations never read as one (R16): todo.fix counts what the reader may fix, problems.open every open problem (a
// view-only reader's Fix list) and services.problem the services that have one. The server counts the first two in
// problems and the third in services, so a bare "Fix 15" beside "Problems 11" read as two counts of one thing. Every
// figure and sentence of such a key says its population's words (data/facts.says.ts): FactFig draws them bare or not,
// factSaid says them whatever word its sentence asked for, and a page that draws the number of one of these keys anywhere
// else (a heading, a sum, a fold, a button) without the words right after it fails here, by the rendered text.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import FactFig from '../kit/FactFig.svelte';
import TodoRail from '../kit/TodoRail.svelte';
import LensBanner from '../kit/LensBanner.svelte';
import HomeLead from '../views/home/HomeLead.svelte';
import { SAYS } from './facts.says.ts';
import { REGISTRY, type FactDef } from './facts.registry.ts';
import { fromWire, factSaid } from './fact.svelte.ts';
import { plural } from '../../lib/format.ts';
import { att, attentionOf, type AttInput } from './attention.svelte.ts';
import { serveFacts, settle } from './facts.testkit.ts';
import { resetCore } from './core.ts';
import { servedAll } from '../../test-served.ts';

type Key = keyof typeof SAYS;
const KEYS = Object.keys(SAYS) as Key[];
const words = (k: Key, n: number) => plural(n, SAYS[k][0], SAYS[k][1]);
const known = (key: string, total: number) => fromWire({ key, total, known: true, rows: [], unit: key === 'services.problem' ? 'service' : 'problem', scope: {}, asOf: '' } as never);

// unworded: each place the rendered text draws the number a key was served at without that key's words right after it
export function unworded(text: string, served: Partial<Record<Key, number>>): string[] {
  const t = text.replace(/\s+/g, ' ');
  const bad: string[] = [];
  for (const [k, n] of Object.entries(served) as [Key, number][]) {
    for (const m of t.matchAll(new RegExp(String.raw`(?<![\d,.])${n}(?![\d,.])`, 'g'))) {
      if (!t.startsWith(words(k, n), m.index)) bad.push(`${k} ${n}: …${t.slice(Math.max(0, m.index - 30), m.index + 40)}…`);
    }
  }
  return bad;
}

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { att.input = null; apps.splice(0).forEach((a) => unmount(a)); vi.restoreAllMocks(); resetCore(); document.body.innerHTML = ''; });
const put = (C: never, props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(C, { target: d, props: props as never })); flushSync(); return d; };

describe('a figure of a population key names its population', () => {
  it('the rule itself: a bare number of a population key fails, its words beside it pass', () => {
    expect(unworded('Fix 15 Problems 11', { 'todo.fix': 15, 'services.problem': 11 })).toHaveLength(2);
    expect(unworded('Fix 15 things you can fix · 11 services with problems', { 'todo.fix': 15, 'services.problem': 11 })).toEqual([]);
    expect(unworded('1 open problem', { 'problems.open': 1 })).toEqual([]);
  });

  it('every population key is the registry\'s, with its words', () => {
    for (const k of KEYS) expect((REGISTRY as Record<string, FactDef>)[k]?.says, k).toEqual(SAYS[k]);
  });

  it('FactFig draws the words, bare or not, and factSaid says them whatever word it was asked for', () => {
    for (const k of KEYS) for (const n of [1, 37]) {
      const f = known(k, n);
      for (const bare of [false, true]) expect(put(FactFig as never, { f, bare }).textContent, `${k} ${n} bare=${bare}`).toBe(words(k, n));
      expect(factSaid(f), k).toBe(words(k, n));
      expect(factSaid(f, 'callers', 'caller'), k).toBe(words(k, n));
    }
  });

  it('the Problems lens names the population its figures count', () => {
    expect(put(LensBanner as never, { lens: 'problems' }).textContent).toContain(`Showing ${SAYS['services.problem'][1]}`);
  });

  // #706 C8: a problem is no decision, so To decide draws no Fix figure; the Home headline of a view-only reader names the
  // open problems their owners fix in that population's words
  it('the Home headline names the open problems for a view-only reader, and To decide no Fix figure', async () => {
    const svcs = Array.from({ length: 8 }, (_, i) => `svc-${i}`);
    const findings = svcs.map((s) => ({ fixKey: `checks:${s}:readiness`, code: 'X', category: 'readiness', severity: 'error', service: s, summary: 'low', entity: { key: `service:${s}`, kind: 'service', label: s, owner: 'payments' } }));
    const i: AttInput = servedAll({ agent: false, label: 'the payments team', findings: findings as never, waits: [], decisions: [], drafts: [] });
    const fixRows = findings.map((f) => f.fixKey);
    serveFacts({ 'todo.fix': { total: 0, known: true, rows: [], unit: 'problem' }, 'problems.open': { total: 23, known: true, rows: fixRows, unit: 'problem' }, 'todo.decide': { total: 0, known: true, rows: [], unit: 'decision' }, 'todo.drafts': { total: 0, known: true, rows: [], unit: 'draft' }, 'todo.view': { total: 0, known: true, rows: [], unit: 'to-do' } });
    const d = put(TodoRail as never, { model: attentionOf({ ...i, viewOnly: true }) });
    await settle();
    expect(d.querySelector('#mq-fix')).toBeNull();
    att.input = { ...i, viewOnly: true };
    const h = put(HomeLead as never, {});
    await settle();
    expect(h.textContent).toContain(words('problems.open', 23));
    expect(unworded(h.textContent ?? '', { 'problems.open': 23 })).toEqual([]);
  });
});
