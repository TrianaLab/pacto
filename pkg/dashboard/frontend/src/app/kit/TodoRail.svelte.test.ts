// The queue beside the map draws the attention model. It highlights its most important Fix item once, on arrival; when
// that item leaves the list (the scope resolved after the first answer) the new top item is highlighted, so the map never
// keeps a stale highlight.
import { asRows } from '../data/facts.testkit.ts';
import { servedAll } from '../../test-served.ts';
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import TodoRail from './TodoRail.svelte';
import { attentionOf, draftsOf, att, type AttInput } from '../data/attention.svelte.ts';
import { draftHref } from '../data/api/drafts.ts';

const finding = (svc: string) => ({ fixKey: `checks:${svc}:contract`, code: 'X', category: 'invalid', severity: 'error', service: svc, summary: 'invalid', entity: { key: `service:${svc}`, label: svc } }) as never;
const input = (svcs: string[], over: Partial<AttInput> = {}): AttInput => servedAll({ agent: false, label: 'the payments team', findings: svcs.map(finding), waits: [], decisions: [], drafts: [], ciGap: null, ...over });

describe('TodoRail', () => {
  // round 3 W11: a decision a newer version replaced offers nothing to decide: no Review, and it counts nothing
  it('offers no Review on a replaced decision', () => {
    const d = (ver: string) => ({ key: `d${ver}`, svc: 'pay', ver, env: 'prod', title: `pay ${ver}`, why: '', href: '#/', acts: [['approve:x', 'Approve'], ['hold:x', 'Reject']] as [string, string][], type: '' });
    // the served todo.decide keeps the newer one only (pkg/facts TestTodoDecideReplaced)
    const model = attentionOf(input([], { decisions: [d('1.0.0'), d('1.1.0')] as never, decideRows: asRows('d1.1.0 pay 1.1.0 prod') }));
    const app = mount(TodoRail, { target: document.body, props: { model, decide: { items: model!.decide, ask: {} as never } } });
    flushSync();
    expect([...document.querySelectorAll('[data-mq-review]')].map((e) => (e as HTMLElement).dataset.mqReview)).toEqual(['d1.1.0']);
    // R12: the figure is the served todo.decide (pkg/facts), drawn by FactFig: … while it is read, never a client count
    expect(document.querySelector('[data-decide-n]')!.textContent).toMatch(/^… /);
    unmount(app); document.body.innerHTML = '';
  });
  it('is busy and counts nothing while the list is unread, then counts what it read', () => {
    const props = $state({ probs: [], model: null as ReturnType<typeof attentionOf> });
    const app = mount(TodoRail, { target: document.body, props });
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('true');
    // R6-07, R6-08: an unread list says what it waits for, with no bare headings, counts or "nothing" lines
    expect(document.querySelector('[data-todo-reading]')!.textContent).toMatch(/Reading what needs doing/);
    expect(document.querySelector('#mq-fix')).toBeNull();
    props.model = attentionOf(input(['catalog']));
    flushSync();
    expect(document.querySelector('#me-queue')!.getAttribute('aria-busy')).toBe('false');
    expect(document.querySelector('#mq-fix')!.textContent).toBe('Fix …');
    expect(document.querySelectorAll('#mq-fix ~ ol .mq-i').length, 'the row is drawn while its figure is read').toBe(1);
    unmount(app);
  });

  it('re-highlights the top item when the highlighted one leaves the list, and not on a refresh that keeps it', () => {
    const calls: (string | null)[] = [];
    const props = $state({ probs: [], model: attentionOf(input(['catalog', 'orders'])), onhi: (pk: string | null) => calls.push(pk) });
    const app = mount(TodoRail, { target: document.body, props });
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['catalog', 'orders', 'ledger']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['payments', 'orders']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract', 'checks:payments:contract']);
    unmount(app);
  });

  it('lists the agent drafts waiting for a person under Review, linked to the page that owns them, with the sum shown', () => {
    const drafts = draftsOf({ drafts: [{ id: 'd-1', kind: 'settings', name: 'pacto-settings', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }], hidden: 0, asOf: '2026-12-07T10:00:00Z' } as never, draftHref);
    const app = mount(TodoRail, { target: document.body, props: { probs: [], model: attentionOf(input([], { drafts })) } });
    flushSync();
    const li = document.querySelector('[data-mqdraft="draft:d-1"]')!;
    expect(li.querySelector('a')!.getAttribute('href')).toBe('#/settings');
    expect(li.querySelector('.mq-t')!.textContent).toBe("Review claude@acme's draft: settings pacto-settings");
    expect([...li.querySelectorAll('button')].map((b) => b.dataset.act)).toEqual(['draft-publish:d-1']);
    expect(document.querySelector('#mq-review')!.textContent).toBe('Review …');
    // parts still read say … as their headings do, and the line is busy until they land, never unknown
    expect(document.querySelector('#mq-sum')!.textContent).toBe('To decide … + … things you can fix + Review … = … for the payments team');
    expect(document.querySelector('#mq-sum')!.getAttribute('aria-busy')).toBe('true');
    unmount(app);
  });

  // #600 M16 phase 6: each item leads with its action and offers one small button (direction A: a decision its verb, since
  // its row already opens it, and only the first row's is primary); a Fix says which release
  // it keeps waiting, in text and never only in a tooltip; the first three of Fix show and the rest fold under Show all
  it('leads each item with its action, offers one small button, the first row\'s primary, and folds Fix after three', () => {
    const svcs = ['a', 'b', 'c', 'd', 'e'];
    const findings = svcs.map((s) => ({ fixKey: `checks:${s}:readiness`, code: 'READINESS_BELOW_MINIMUM', category: 'readiness', severity: 'warning', service: s, summary: 'Readiness is below its minimum', reason: 'readiness scores 50, below its minimum of 80', score: 50, minScore: 80, entity: { key: `service:${s}`, label: s, owner: 'payments' } })) as never;
    const waits = [{ svc: 'e', ver: '1.3.0', env: 'prod', dim: 'readiness', why: 'Readiness 50, minimum 80: Problem', href: '#/stages/e/prod' }];
    const decisions = [{ key: 'prod/op', svc: 'pay', ver: '2.2.0', env: 'prod', type: 'delivery.pacto.trianalab.io/promote', title: 'Approve pay 2.2.0 to prod', why: 'every caller accepts it', href: '#/delivery/decisions/op', acts: [['approve:prod/op', 'Approve'], ['hold:prod/op', 'Reject']] as [string, string][] }];
    const app = mount(TodoRail, { target: document.body, props: { probs: [], model: attentionOf(input([], { findings, waits, decisions })) } });
    flushSync();
    const fix = [...document.querySelectorAll('#mq-fix ~ ol .mq-i')] as HTMLElement[];
    expect(fix.length).toBe(3);
    // the one that keeps a release waiting comes first, saying so in text
    expect(fix[0].querySelector('.mq-t')!.textContent).toBe('e: raise readiness from 50 to 80');
    // text diet (2026-12-29): where a Fix keeps a release waiting is its chip, the sentence its title; one that keeps none says nothing
    expect(fix[0].querySelector('.mq-keeps')!.textContent).toBe('holds prod');
    expect(fix[0].querySelector('.mq-keeps')!.getAttribute('title')).toBe('Keeps e 1.3.0 waiting at prod');
    expect(fix[1].querySelector('.mq-keeps')).toBeNull();
    // a readiness score is no contract line the dashboard changes, so it offers no Fix it cannot carry out
    expect([...fix[0].querySelectorAll('.mq-acts > a, .mq-acts > button')].map((b) => b.textContent)).toEqual(['Why?']);
    expect(fix[0].querySelector('a.mq-main')!.getAttribute('href')).toMatch(/drill=checks%3Ae%3Areadiness/);
    // Why? names the finding it is about, so the drill opens that one (cold test minor 2)
    expect(fix[0].querySelector('[data-why]')!.getAttribute('href')).toMatch(/dk=READINESS_BELOW_MINIMUM/);
    // text diet (2026-12-29, supersedes "no text lives only in a tooltip"): a row's detail (its full why, where it keeps a
    // release waiting) is on hover, never shown by default; every tooltip says something
    for (const el of document.querySelectorAll('#me-queue [title]:not(.fact)')) expect(el.getAttribute('title')!.trim()).not.toBe('');
    const dec = document.querySelector('#mq-decide ~ ol .mq-i')!;
    // a decision is made on its own page (flow audit C2, D7): the rail's button is Review, a link to it, never Approve
    expect([...dec.querySelectorAll('.mq-acts > a, .mq-acts > button')].map((b) => b.textContent)).toEqual(['Review']);
    expect(dec.querySelector('[data-mq-review]')!.getAttribute('href')).toBe('#/delivery/decisions/op');
    expect(dec.querySelector('[data-act]'), 'no Approve dialog opens over the rail').toBeNull();
    expect(dec.querySelector('.mq-acts .btn')!.classList.contains('primary'), 'the first row\'s button is the primary').toBe(true);
    expect(dec.querySelector('a.mq-main')!.getAttribute('href'), 'the row opens the decision a Why? would have opened').toBe('#/delivery/decisions/op');
    (document.querySelector('#mq-fix ~ .mq-more button') as HTMLButtonElement).click();
    flushSync();
    expect(document.querySelectorAll('#mq-fix ~ ol .mq-i').length).toBe(5);
    unmount(app);
  });

  // #600 M16 phase 13d: an entity page's to do is its slice of the same answer, in the same rail and the same words
  it('draws an entity slice counted as Home counts it, severities from its own items, one calm line when empty', () => {
    const findings = [{ fixKey: 'checks:pay:readiness', code: 'READINESS_BELOW_MINIMUM', category: 'readiness', severity: 'warning', service: 'pay', summary: 'Readiness is below its minimum', entity: { key: 'service:pay', label: 'pay' } }, finding('orders')] as never;
    const model = attentionOf(input([], { findings }));
    // the slice reads against the reader's own work, the badge's figure (W12 RC12: '1 of your 2', never another scope's total)
    att.own = input([], { findings });
    let app = mount(TodoRail, { target: document.body, props: { model, of: { name: 'pay', keep: (x: { svc: string }) => x.svc === 'pay' } } });
    flushSync();
    expect(document.querySelector('#me-queue')).toBeNull();
    expect(document.querySelector('#todo-rail #mq-h')!.textContent).toBe('To do');
    expect([...document.querySelectorAll('#todo-rail .mq-i .mq-t b')].map((b) => b.textContent)).toEqual(['pay']);
    expect(document.querySelector('#todo-rail .mq-i')!.classList.contains('mq-warn')).toBe(true);
    // parts still read say … as their headings do, and the line is busy until they land, never unknown
    expect(document.querySelector('#mq-sum')!.textContent).toBe('To decide … + … things you can fix + Review … = … for the payments team');
    expect(document.querySelector('#mq-sum')!.getAttribute('aria-busy')).toBe('true');
    att.own = null;
    unmount(app);
    app = mount(TodoRail, { target: document.body, props: { model, of: { name: 'ledger', keep: (x: { svc: string }) => x.svc === 'ledger' } } });
    flushSync();
    // R12: an empty slice whose served figure is unread says no calm "nothing" (unknown is never none) and draws no row
    expect(document.querySelector('[data-todo-none]')).toBeNull();
    expect(document.querySelectorAll('#todo-rail .mq-i').length).toBe(0);
    unmount(app);
  });

  it('lays a drawing beside the rail', () => {
    const drawing = createRawSnippet(() => ({ render: () => '<figure class="d">drawing</figure>' }));
    const app = mount(TodoRail, { target: document.body, props: { model: attentionOf(input(['pay'])), of: { name: 'pay', keep: () => true }, drawing } });
    flushSync();
    const w = document.querySelector('.todo-wrap')!;
    expect([...w.children].map((c) => c.id || c.className)).toEqual(['todo-rail', 'todo-draw']);
    expect(w.querySelector('.todo-draw figure.d')).not.toBeNull();
    unmount(app);
  });

  // the guard: every to do list is this component; a view that hand-rolls to do rows or attention cards fails here,
  // the way kit/MenuButton.test.ts forbids summary.btn
  it('no view renders to do rows or attention cards outside the rail', () => {
    const bad = SOURCES.filter(([p, text]) => !p.endsWith('kit/TodoRail.svelte') && RULE.some((r) => r.test(text))).map(([p]) => p);
    expect(bad.map((p) => relative(SRC, p))).toEqual([]);
  });
  it('the guard fails a hand-rolled to do list', () => {
    expect(RULE.some((r) => r.test('{#snippet todoRow(x)}<li class="mq-i mq-err">'))).toBe(true);
    expect(RULE.some((r) => r.test('const todo = $derived(todoOf(A, m.name));{#each todo as x}'))).toBe(true);
    expect(RULE.some((r) => r.test('{#each A.fix as x (x.key)}<li>'))).toBe(true);
    expect(RULE.some((r) => r.test('<TodoRail of={{ name, keep }} />'))).toBe(false);
  });
});

// round 10 (dlv-act): the count and the rows of To decide come from the one selector, in every state a decision passes
// through: idle, inside its Undo window (Sending… with its Undo), sending after the window, refused (back to idle) and
// written (gone). Every assignment of those states to three decisions is drawn, and the count always equals the rows.
describe('To decide: the count equals the rows it draws', () => {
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
    const props = $state({ model: model(['idle', 'idle', 'idle']), decide: { items: model(['idle', 'idle', 'idle']).decide, ask: {} as never } });
    const app = mount(TodoRail, { target: document.body, props });
    for (const a of STATES) for (const b of STATES) for (const c of STATES) {
      const st = [a, b, c], m = model(st), w = st.indexOf('window');
      ui.act = w >= 0 ? { msg: 'Approve', id: `approve:ns/${'abc'[w]}` } : null;
      props.model = m; props.decide = { items: m.decide, ask: {} as never };
      flushSync();
      const rows = document.querySelectorAll('#todo-rail .mq-l .mq-i').length;
      // R12: the count is the served todo.decide; while it is read it says … in every state, never the rows' length
      expect(document.querySelector('#mq-n')?.textContent, st.join(',')).toBe('…');
      expect(rows, st.join(',')).toBe(st.filter((x) => x !== 'written').length);
      expect(document.querySelectorAll('[data-sending]').length, st.join(',')).toBe(st.filter((x) => x === 'window' || x === 'sending').length);
      expect(document.querySelectorAll('[data-sending] button').length, `${st.join(',')}: the Undo shows inside the window only`).toBe(w >= 0 ? 1 : 0);
    }
    ui.act = null; unmount(app); document.body.innerHTML = '';
  });
});

const SRC = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
// read once at import, so a loaded runner's file reads never count against one test's timeout
const SOURCES = files(SRC).map((p) => [p, readFileSync(p, 'utf8')] as const);
// the rail's own row classes, a loop over a slice of the attention answer, and a loop over one of its groups
const RULE = [/class="[^"]*\bmq-(i|l|main|acts|g)\b/, /\{#each\s+todo\b/, /\{#each\s+\w+\.(decide|fix|review)\b/, /\b[A-Z]\.(decide|fix|review)\.map\(/];
