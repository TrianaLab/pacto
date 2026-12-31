// To decide (#706 4.1, C8), the one list of decisions, drawn on Home: two lanes, Decide and Agent drafts; no Fix list; a
// promotion a newer version replaces is no row, its newer one says how many it replaces in one collapsed line; each row
// opens its page and offers one button, the list's next step the primary.
import { asRows } from '../data/facts.testkit.ts';
import { servedAll } from '../../test-served.ts';
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import TodoRail from './TodoRail.svelte';
import { attentionOf, draftsOf, type AttInput } from '../data/attention.svelte.ts';
import { draftHref } from '../data/api/drafts.ts';

const finding = (svc: string) => ({ fixKey: `checks:${svc}:contract`, code: 'X', category: 'invalid', severity: 'error', service: svc, summary: 'invalid', entity: { key: `service:${svc}`, label: svc } }) as never;
const input = (svcs: string[], over: Partial<AttInput> = {}): AttInput => servedAll({ agent: false, label: 'the payments team', findings: svcs.map(finding), waits: [], decisions: [], drafts: [], ...over });
const PROMOTE = 'delivery.pacto.trianalab.io/promote';

describe('TodoRail', () => {
  it('is busy and counts nothing while the list is unread, then draws its two lanes and no Fix list', () => {
    const props = $state({ model: null as ReturnType<typeof attentionOf> });
    const app = mount(TodoRail, { target: document.body, props });
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('true');
    expect(document.querySelector('[data-todo-reading]')!.textContent).toMatch(/Reading what waits for you/);
    props.model = attentionOf(input(['catalog']));
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('false');
    expect([...document.querySelectorAll('#me-queue h3')].map((h) => h.id)).toEqual(['mq-decide', 'mq-drafts']);
    expect(document.querySelector('#mq-fix'), 'a problem is no decision').toBeNull();
    expect(document.querySelectorAll('.mq-i').length).toBe(0);
    unmount(app);
  });

  it('collapses the versions a newer one replaces into one line under it, with the only Review', () => {
    const d = (ver: string, name: string) => ({ key: `prod/${name}`, svc: 'pay', ver, env: 'prod', type: PROMOTE, title: `Approve pay ${ver} to prod`, why: '', href: `#/delivery/decisions/${name}`, acts: [[`approve:prod/${name}`, 'Approve']] as [string, string][] });
    const decisions = [d('1.0.0', 'a'), d('1.1.0', 'b'), d('1.2.0', 'c')];
    const model = attentionOf({ ...input([], { decisions }), served: { decide: asRows('prod/c pay 1.2.0 prod 2'), fix: [], drafts: [] } });
    const app = mount(TodoRail, { target: document.body, props: { model } });
    flushSync();
    expect([...document.querySelectorAll('[data-mq-review]')].map((e) => (e as HTMLElement).dataset.mqReview)).toEqual(['prod/c']);
    expect(document.querySelector('[data-replaced]')!.textContent).toBe('2 older versions replaced by 1.2.0');
    expect(document.querySelectorAll('#mq-decide ~ ol .mq-i').length).toBe(1);
    unmount(app);
  });

  it('collapses 1000 superseded promotions of many services into one line each', () => {
    const decisions = Array.from({ length: 50 }, (_, i) => ({ key: `prod/s${i}`, svc: `svc-${i}-${'x'.repeat(60)}`, ver: '2.0.0', env: 'prod', type: PROMOTE, title: `Approve svc-${i} 2.0.0`, why: '', href: '#/', acts: [[`approve:prod/s${i}`, 'Approve']] as [string, string][] }));
    const rows = decisions.map((x) => `${x.key} ${x.svc} 2.0.0 prod 20`);
    const model = attentionOf({ ...input([], { decisions }), served: { decide: asRows(...rows), fix: [], drafts: [] } });
    const app = mount(TodoRail, { target: document.body, props: { model } });
    flushSync();
    (document.querySelector('.mq-more button') as HTMLButtonElement)?.click();
    flushSync();
    const lines = [...document.querySelectorAll('[data-replaced]')];
    expect(lines.length).toBe(document.querySelectorAll('#mq-decide ~ ol .mq-i').length);
    expect(lines.every((l) => l.textContent === '20 older versions replaced by 2.0.0')).toBe(true);
    unmount(app);
  });

  it('lists an agent draft in its own lane, linked to the page that owns it, with the sum shown', () => {
    const drafts = draftsOf({ drafts: [{ id: 'd-1', kind: 'settings', name: 'pacto-settings', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }], hidden: 0, asOf: '2026-12-07T10:00:00Z' } as never, draftHref);
    const app = mount(TodoRail, { target: document.body, props: { model: attentionOf(input([], { drafts })) } });
    flushSync();
    const li = document.querySelector('section[aria-labelledby="mq-drafts"] [data-mqdraft="draft:d-1"]')!;
    expect(li.querySelector('a')!.getAttribute('href')).toBe('#/settings');
    expect(li.querySelector('.mq-t')!.textContent).toBe("Review claude@acme's draft: settings pacto-settings");
    expect([...li.querySelectorAll('button')].map((b) => b.dataset.act)).toEqual(['draft-publish:d-1']);
    expect(document.querySelector('#mq-drafts')!.textContent).toBe('Agent drafts …');
    expect(document.querySelector('#mq-sum')!.textContent).toBe('Decisions … + drafts … = … for the payments team');
    expect(document.querySelector('#mq-sum')!.getAttribute('aria-busy')).toBe('true');
    unmount(app);
  });

  it('opens a decision on its own page: the row\'s one button is Review, the first the primary, one chip per row', () => {
    const decisions = [{ key: 'prod/op', svc: 'pay', ver: '2.2.0', env: 'prod', type: PROMOTE, title: 'Approve pay 2.2.0 to prod', why: 'every caller accepts it', href: '#/delivery/decisions/op', acts: [['approve:prod/op', 'Approve'], ['hold:prod/op', 'Reject']] as [string, string][] }];
    const app = mount(TodoRail, { target: document.body, props: { model: attentionOf(input([], { decisions })) } });
    flushSync();
    const dec = document.querySelector('#mq-decide ~ ol .mq-i')!;
    expect([...dec.querySelectorAll('.mq-acts > a, .mq-acts > button')].map((b) => b.textContent)).toEqual(['Review']);
    expect(dec.querySelector('[data-mq-review]')!.getAttribute('href')).toBe('#/delivery/decisions/op');
    expect(dec.querySelector('[data-act]'), 'no Approve dialog opens over the rail').toBeNull();
    expect(dec.querySelector('.mq-acts .btn')!.classList.contains('primary')).toBe(true);
    expect(dec.querySelectorAll('.chip').length).toBe(1);
    unmount(app);
  });

  // the guard: every list of decisions is this component; a view that hand-rolls to do rows fails here
  it('no view renders to do rows outside the rail', () => {
    const bad = SOURCES.filter(([p, text]) => !p.endsWith('kit/TodoRail.svelte') && RULE.some((r) => r.test(text))).map(([p]) => p);
    expect(bad.map((p) => relative(SRC, p))).toEqual([]);
  });
  it('the guard fails a hand-rolled to do list', () => {
    expect(RULE.some((r) => r.test('{#snippet todoRow(x)}<li class="mq-i mq-err">'))).toBe(true);
    expect(RULE.some((r) => r.test('const todo = $derived(todoOf(A, m.name));{#each todo as x}'))).toBe(true);
    expect(RULE.some((r) => r.test('{#each A.drafts as x (x.key)}<li>'))).toBe(true);
  });
});

// round 10 (dlv-act): the rows of Decide in every state a decision passes through: idle, inside its Undo window (Sending…
// with its Undo), sending after the window, refused (back to idle) and written (gone)
describe('Decide: the rows it draws in every state of every decision', () => {
  it('in every state of every decision', async () => {
    const { ui } = await import('../ui.svelte.ts');
    const d = (k: string) => ({ key: `ns/${k}`, svc: k, ver: '1.0.0', env: 'prod', title: `${k} 1.0.0`, why: '', href: '#/', acts: [[`approve:ns/${k}`, 'Approve']] as [string, string][], type: '' });
    const base = input([], { decisions: [d('a'), d('b'), d('c')] as never });
    const STATES = ['idle', 'window', 'sending', 'failed', 'written'] as const;
    const model = (st: readonly (typeof STATES)[number][]) => {
      const keys = ['ns/a', 'ns/b', 'ns/c'];
      const sending = Object.fromEntries(keys.flatMap((k, i) => (st[i] === 'window' || st[i] === 'sending' ? [[k, 'approve']] : [])));
      return attentionOf({ ...base, acted: new Set(keys.filter((_, i) => st[i] === 'written')), sending })!;
    };
    const props = $state({ model: model(['idle', 'idle', 'idle']) });
    const app = mount(TodoRail, { target: document.body, props });
    for (const a of STATES) for (const b of STATES) for (const c of STATES) {
      const st = [a, b, c], m = model(st), w = st.indexOf('window');
      ui.act = w >= 0 ? { msg: 'Approve', id: `approve:ns/${'abc'[w]}` } : null;
      props.model = m;
      flushSync();
      expect(document.querySelectorAll('#mq-decide ~ ol .mq-i').length, st.join(',')).toBe(st.filter((x) => x !== 'written').length);
      expect(document.querySelectorAll('[data-sending]').length, st.join(',')).toBe(st.filter((x) => x === 'window' || x === 'sending').length);
      expect(document.querySelectorAll('[data-sending] button').length, `${st.join(',')}: the Undo shows inside the window only`).toBe(w >= 0 ? 1 : 0);
    }
    ui.act = null; unmount(app); document.body.innerHTML = '';
  });
});

const SRC = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
const SOURCES = files(SRC).map((p) => [p, readFileSync(p, 'utf8')] as const);
// the rail's own row classes, a loop over a slice of the attention answer, and a loop over one of its lanes
const RULE = [/class="[^"]*\bmq-(i|l|main|acts|g)\b/, /\{#each\s+todo\b/, /\{#each\s+\w+\.(decide|fix|drafts)\b/, /\b[A-Z]\.(decide|fix|drafts)\.map\(/];
