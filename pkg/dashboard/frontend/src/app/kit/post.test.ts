// The page post-processors and acting safely: a themed popup for every select, problem marks that
// are a way in, a prompt beside every unwired action, and a data-act button that confirms with the server's plan.
import { describe, it, expect, afterEach, vi } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import { enhanceSelects, enhanceDatalists, markProblems, problemFor, problems, isoEnts, eqActions, installPost, focusField } from './post.ts';
import { actions, openAct, toastAct, undoAct, installActing } from './acting.ts';
import { ui, closeDialog } from '../ui.svelte.ts';
import Frame from '../Frame.svelte';
import ToastAct from './ToastAct.svelte';

const $ = <T extends Element = HTMLElement>(s: string) => document.querySelector<T>(s)!;
const key = (el: Element, k: string) => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
afterEach(() => { document.body.innerHTML = ''; history.replaceState(null, '', '#/'); });

describe('enhanceSelects', () => {
  it('lets a link inside the select\'s label follow (connect "Not listed? Add a cluster", path coverage root cause 6)', () => {
    document.body.innerHTML = '<label>Member cluster<select id="s"><option>a</option></select><small>Not listed? <a href="#/sources/add-cluster">Add a cluster</a></small></label>';
    enhanceSelects();
    const link = new MouseEvent('click', { bubbles: true, cancelable: true });
    $('a').dispatchEvent(link);
    expect(link.defaultPrevented).toBe(false);
    const text = new MouseEvent('click', { bubbles: true, cancelable: true });
    $('small').dispatchEvent(text);
    expect(text.defaultPrevented, 'the label text still focuses the combobox').toBe(true);
  });
  it('hands any focus of the hidden select to its combobox, before and after it is drawn over (dead "Check another pair")', () => {
    document.body.innerHTML = '<label>From<select id="a"><option>1</option></select></label><label>To<select id="b"><option>2</option></select></label>';
    $<HTMLSelectElement>('#b').focus();
    enhanceSelects();
    expect(document.activeElement, 'a select focused before the enhancer ran').toBe($('#b').nextElementSibling!.querySelector('.dd-btn'));
    $<HTMLSelectElement>('#a').focus();
    expect(document.activeElement, 'a caller focusing the select reaches what the person sees').toBe($('#a').nextElementSibling!.querySelector('.dd-btn'));
  });
  it('puts a themed combobox beside the native select, which keeps the value and fires change', () => {
    document.body.innerHTML = '<label for="s">Environment <small>hint</small><select id="s"><option value="a">Alpha</option><option value="b">B&lt;eta</option></select></label>';
    const sel = $<HTMLSelectElement>('#s'); let changed = 0; sel.addEventListener('change', () => changed++);
    enhanceSelects(); enhanceSelects(); // twice: once per select
    expect(document.querySelectorAll('.dd').length).toBe(1);
    const cb = $('.dd-for-s .dd-btn');
    expect(cb.getAttribute('aria-label')).toBe('Environment');
    expect(sel.getAttribute('aria-hidden')).toBe('true');
    expect(cb.textContent).toBe('Alpha');
    cb.click();
    const lb = $(`#${cb.getAttribute('aria-controls')}`);
    expect(lb.hidden).toBe(false);
    expect(lb.parentElement).toBe(document.body);
    expect([...lb.querySelectorAll('.dd-o')].map((o) => o.textContent)).toEqual(['Alpha', 'B<eta']);
    key(cb, 'ArrowDown'); key(cb, 'Enter');
    expect(sel.value).toBe('b'); expect(changed).toBe(1); expect(lb.hidden).toBe(true); expect(cb.textContent).toBe('B<eta');
    sel.value = 'a'; expect(cb.textContent).toBe('Alpha');
  });

  it('cold test 12 B2: the trigger always shows the selected option, whatever changed it', async () => {
    document.body.innerHTML = '<fieldset><label>Backup <select id="s"><option value="">reading its backups…</option></select></label></fieldset>';
    const sel = $<HTMLSelectElement>('#s');
    enhanceSelects();
    const cb = $('.dd-for-s .dd-btn');
    expect(cb.textContent).toBe('reading its backups…');
    // the list finishes loading: the page replaces the options and selects one in code, as a bound value does
    sel.replaceChildren(new Option('today 13:02 (backup a)', 'a'), new Option('yesterday 06:00 (backup b)', 'b'));
    await Promise.resolve();
    expect(cb.textContent).toBe('today 13:02 (backup a)');
    sel.options[1].selected = true;
    expect(cb.textContent).toBe('yesterday 06:00 (backup b)');
    sel.selectedIndex = 0;
    expect(cb.textContent).toBe('today 13:02 (backup a)');
    // a person picks one: the trigger names it
    cb.click(); key(cb, 'ArrowDown'); key(cb, 'Enter');
    expect(sel.value).toBe('b'); expect(cb.textContent).toBe('yesterday 06:00 (backup b)');
    // cold test 12 M14: an option's data-more says what it is, under its name in the list
    sel.options[0].dataset.more = 'the newest backup';
    cb.click();
    expect(document.querySelector(`#${cb.getAttribute('aria-controls')} .dd-o .more`)!.textContent).toBe('the newest backup');
    key(cb, 'Escape');
    // a disabled field reads disabled, and enabled again once it is not
    sel.closest('fieldset')!.disabled = true; await Promise.resolve();
    expect(cb.getAttribute('aria-disabled')).toBe('true');
    sel.closest('fieldset')!.disabled = false; await Promise.resolve();
    expect(cb.hasAttribute('aria-disabled')).toBe(false);
  });

  it('gives a text field with suggestions the same popup, filtering as you type', () => {
    document.body.innerHTML = '<input id="i" list="l" aria-label="Team"><datalist id="l"><option value="pay">Payments</option><option value="bill"></option></datalist>';
    enhanceDatalists();
    const inp = $<HTMLInputElement>('#i');
    expect(inp.getAttribute('role')).toBe('combobox'); expect(inp.hasAttribute('list')).toBe(false);
    inp.dispatchEvent(new FocusEvent('focus'));
    const lb = $(`#${inp.getAttribute('aria-controls')}`);
    expect([...lb.querySelectorAll('.dd-o')].map((o) => o.textContent)).toEqual(['pay Payments', 'bill']);
    key(inp, 'ArrowDown'); key(inp, 'Enter');
    expect(inp.value).toBe('pay');
    // R5-12: Enter with nothing marked keeps what was typed and closes the list, so it never covers the next action
    inp.dispatchEvent(new FocusEvent('focus'));
    expect(lb.hidden).toBe(false);
    inp.value = 'payments-team'; key(inp, 'Enter');
    expect(lb.hidden).toBe(true);
    expect(inp.value).toBe('payments-team');
  });
});

describe('problem marks', () => {
  it('makes a mark focusable and labelled, and leaves a mark inside a link alone', () => {
    document.body.innerHTML = '<span class="g g-err" data-drill="checks:a:runtime" data-reason="runtime: 2 fail" aria-hidden="true">✕</span><a href="#"><span class="g g-warn" data-drill="x">▲</span></a><div data-ent="svc:b"><span class="g g-warn">▲</span></div>';
    markProblems();
    const m = $('[data-drill="checks:a:runtime"]');
    expect([m.getAttribute('role'), m.getAttribute('tabindex'), m.getAttribute('aria-label'), m.hasAttribute('aria-hidden')]).toEqual(['button', '0', '✕ runtime: 2 fail: explain cause', false]);
    expect($('a .g').classList.contains('pmark-in')).toBe(true);
    expect($('[data-ent] .g').getAttribute('aria-label')).toBe('▲ b: explain cause');
  });
  it('makes the badge of an isometric model a mark for the entity the model draws', () => {
    document.body.innerHTML = '<svg><g class="iso-n s-breaking" id="g"><use href="#iso-m-service" /><g class="bdg"><circle r="6.5" /><text y="3.2">✕</text></g></g><g class="iso-n s-unknown" id="h"><g class="bdg"><text>?</text></g></g></svg>';
    isoEnts.set($('#g'), { ent: 'svc:payments' }); isoEnts.set($('#h'), { ent: 'team:pay' });
    markProblems();
    const b = $('#g .bdg');
    expect([b.getAttribute('role'), b.getAttribute('aria-label'), problemFor(b as HTMLElement)]).toEqual(['button', '✕ payments: explain cause', 'checks:payments']);
    expect($('#h .bdg').hasAttribute('role')).toBe(false); // a model whose entity has no cause to open stays a plain badge
    isoEnts.set($('#h'), { ent: 'team:pay', pk: 'held:pay' }); markProblems();
    expect(problemFor($('#h .bdg') as HTMLElement)).toBe('held:pay'); // a model's own problem key, as a 2D node's mark has
  });
  it('opens its drill on click or Enter, on top of the link it sits in, and leaves a mark with no cause alone', async () => {
    history.replaceState(null, '', '#/services/a/contract');
    document.body.innerHTML = '<span class="g g-err" id="m" data-drill="checks:a:runtime">✕</span><a id="l" href="#/x"><span class="g g-warn" id="n" data-drill="gap:a">▲</span></a><div data-ent="team:b"><span class="g g-warn" id="o">▲</span></div>';
    markProblems(); const off = installPost();
    $('#m').click(); expect(location.hash).toBe('#/services/a/contract?drill=checks%3Aa%3Aruntime');
    history.replaceState(null, '', '#/services/a/contract'); key($('#m'), 'Enter'); expect(location.hash).toContain('drill=checks');
    history.replaceState(null, '', '#/services/a/contract'); $('#n').click(); expect(location.hash).toBe('#/services/a/contract?drill=gap%3Aa');
    history.replaceState(null, '', '#/services/a/contract'); $('#o').click(); expect(location.hash).toBe('#/services/a/contract');
    off(); await new Promise((r) => setTimeout(r, 0)); // the hashchange events land here, not in a later test
  });
  it('opens the drill the data layer answers for the entity, and none when it does not know', () => {
    document.body.innerHTML = '<div data-ent="svc:b"><span class="g g-warn" id="m">▲</span></div><div data-ent="team:t"><span class="g g-warn" id="t">▲</span></div>';
    expect(problemFor($('#m'))).toBe('checks:b'); // a service's mark opens its findings
    expect(problemFor($('#t'))).toBeNull();
    // a figure's glyph is drawn beside the node it marks, so that node's entity answers for it
    document.body.insertAdjacentHTML('beforeend', '<svg><a class="fn" data-ent="svc:c" href="#/services/c"><rect/></a><g class="fn-g fn-gp" id="g"><text>✕</text></g></svg>');
    expect(problemFor($('#g'))).toBe('checks:c');
    const of = problems.of;
    problems.of = (e) => (e === 'svc:b' ? 'range:b:c' : null);
    expect(problemFor($('#m'))).toBe('range:b:c');
    problems.of = of;
  });
  it('opens the drill for its cause when a mark is clicked, over the page it is on', async () => {
    history.replaceState(null, '', '#/owners/t?tq=a');
    document.body.innerHTML = '<span class="g g-err" data-drill="checks:a:runtime">✕</span>';
    const off = installPost();
    $('.g').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    off();
    expect(location.hash).toBe('#/owners/t?tq=a&drill=checks%3Aa%3Aruntime');
    await new Promise((r) => setTimeout(r, 0)); // let its hashchange pass before the next test
  });
  it('keeps a mark that zooms to its own cause (a drill finding) a labelled control', () => {
    document.body.innerHTML = '<div class="drill"><svg><g class="fn-g fn-gp" id="z" data-zoom="" role="button"><text>✕</text></g></svg></div>';
    markProblems();
    expect([$('#z').getAttribute('role'), $('#z').getAttribute('aria-label')]).toEqual(['button', '✕ explain cause']);
  });
  it('leaves a glyph with no cause to open as a plain glyph, never a dead control', () => {
    document.body.innerHTML = '<div data-ent="team:t"><span class="g g-warn" id="t">▲</span></div><span class="fn-gp" id="f">?</span>';
    markProblems();
    expect($('#t').getAttribute('role')).toBeNull();
    expect($('#f').classList.contains('pmark')).toBe(false);
  });
  // UC-EXPLAIN-CAUSE owner: a card whose state turned ok redraws its glyph's class (pmark gone) and drops its data-drill;
  // the role and label the earlier pass wrote stayed, an "explain cause" button that opened nothing. The class rule: after
  // any redraw, every element labelled "explain cause" opens a cause (problemFor) or zooms to one
  it('draws no explain-cause control that cannot open its cause, whatever a component redrew since the last pass', async () => {
    const of = problems.of;
    problems.of = () => null; // the data layer knows no cause for any entity: only a data-drill opens one
    const states: [string, string | undefined][] = [['g g-err', 'gap:a'], ['g g-ok', undefined], ['g g-warn', 'gap:a'], ['g g-err pmark', undefined], ['g', undefined]];
    for (const [c0, d0] of states) for (const [c1, d1] of states) {
      document.body.innerHTML = `<div data-ent="svc:a"><span id="g" class="${c0}"${d0 ? ` data-drill="${d0}"` : ''}>✕</span></div>`;
      markProblems();
      const g = $('#g'); g.className = c1; if (d1) g.dataset.drill = d1; else delete g.dataset.drill; // the component's redraw
      markProblems();
      for (const m of document.querySelectorAll<HTMLElement>('[aria-label$="explain cause"], [role=button].pmark')) expect(problemFor(m) || m.hasAttribute('data-zoom') ? 'opens' : `dead: ${c0}/${d0} -> ${c1}/${d1}`).toBe('opens');
    }
    // the page's own observer runs the pass when only the data-drill changed (no node moved)
    document.body.innerHTML = '<div data-ent="svc:a"><span id="g" class="g g-err" data-drill="gap:a">✕</span></div>';
    const off = installPost();
    expect($('#g').getAttribute('role')).toBe('button');
    $('#g').className = 'g g-ok'; delete $('#g').dataset.drill;
    await new Promise((r) => setTimeout(r, 50));
    expect($('#g').getAttribute('role'), 'the redrawn glyph is plain').toBeNull();
    off(); problems.of = of;
  });
});

describe('acting safely', () => {
  it('confirms with the server plan, writes, then offers Undo that calls the data layer', async () => {
    const app = mount(Frame, { target: document.body });
    const off = installActing();
    const done: string[] = [];
    actions.plan = async (id) => ({ title: `Approve: ${id}`, plan: ['Step <one>'], impact: 'None', why: 'You may', signed: true, done: 'Approved' });
    actions.confirm = async (id) => { done.push(id); return { undo: async () => { done.push('undo:' + id); }, receipt: 'Signed · record op-1' }; };
    document.body.insertAdjacentHTML('beforeend', '<button data-act="approve:x" id="b">Approve</button>');
    $('#b').click();
    await vi.waitFor(() => { flushSync(); expect($('#dlg-root h2')).toBeTruthy(); }); // the dialog is a lazy chunk
    expect($('#dlg-root h2').textContent).toBe('Approve: approve:x');
    expect($('#dlg-root .rows').textContent).toBe('Step <one>');
    $<HTMLButtonElement>('[data-confirm="approve:x"]').click();
    await new Promise((r) => setTimeout(r, 0)); flushSync();
    expect(done).toEqual(['approve:x']);
    expect($('#toast').hidden).toBe(false);
    // R4-19: inside the window the toast says what will happen, never that it happened
    expect($('#toast').textContent).toContain('Approve approve:x: in 10 s, even if you leave. Nothing is signed until then.');
    expect($('#toast').textContent).not.toContain('Approved');
    $<HTMLButtonElement>('[data-undo="approve:x"]').click();
    await new Promise((r) => setTimeout(r, 0)); flushSync();
    expect(done).toEqual(['approve:x', 'undo:approve:x']);
    expect($('#toast').textContent).toBe('Undone: nothing was signed');
    off(); unmount(app);
  });
  it('cold test 10 C14: every held action says when it sends, counting down, and that leaving sends it', async () => {
    vi.useFakeTimers();
    try {
      const t = document.createElement('div');
      document.body.appendChild(t);
      const c = mount(ToastAct, { target: t, props: { msg: 'Approve orders 1.2.0 to prod', id: 'x' } });
      flushSync();
      expect(t.textContent).toContain('Approve orders 1.2.0 to prod: in 10 s, even if you leave. Nothing is signed until then.');
      await vi.advanceTimersByTimeAsync(3000); flushSync();
      expect(t.textContent).toContain('in 7 s, even if you leave.');
      await vi.advanceTimersByTimeAsync(8000); flushSync();
      expect(t.textContent).toContain('Approve orders 1.2.0 to prod: sending it now.');
      unmount(c); t.remove();
    } finally { vi.useRealTimers(); }
  });
  it('says so when a write fails, and does nothing client-side when there is no plan', async () => {
    actions.plan = async () => null;
    actions.confirm = async () => { throw new Error('refused: GATE_HELD'); };
    await openAct('apply:x');
    expect(ui.dialog).toMatchObject({ kind: 'act', plan: { title: 'Pacto has no plan for this action', plan: [], signed: false } });
    closeDialog();
    toastAct('Done', 'a'); expect(ui.act).toEqual({ msg: 'Done', id: 'a' });
    await undoAct(); expect(ui.act).toBeNull();
  });
});

describe('side-by-side cards', () => {
  it('gives the action rows of one card row the tallest one\'s height, so they line up', () => {
    document.body.innerHTML = '<div id="app"><div class="cards offcards"><article class="dcard"><div class="actions" data-h="40"></div></article><article class="dcard"><div class="actions" data-h="80"></div></article></div></div>';
    for (const a of document.querySelectorAll<HTMLElement>('.actions')) Object.defineProperty(a, 'offsetHeight', { value: +a.dataset.h! });
    eqActions();
    expect([...document.querySelectorAll<HTMLElement>('.actions')].map((a) => a.style.minBlockSize)).toEqual(['80px', '80px']);
  });
});

// cold test 15 C6: a deep link focuses its field: a folded field opens, a dropdown is reached through its combobox, and a
// field drawn later is waited for
describe('focusField', () => {
  afterEach(() => { document.body.innerHTML = ''; });
  it('opens the fold and focuses the dropdown a select is drawn as', async () => {
    document.body.innerHTML = '<details><summary>More</summary><label>Bucket <select name="p.b"><option>Not set</option></select></label></details>';
    enhanceSelects(document.body);
    const got = await focusField(() => document.querySelector<HTMLElement>('[name="p.b"]'));
    expect(document.querySelector('details')!.open).toBe(true);
    expect(got).toBe(document.activeElement);
    expect(got!.matches('.dd-btn')).toBe(true);
  });
  it('waits for a field drawn later, and gives up on one never drawn', async () => {
    vi.useFakeTimers();
    try {
      const p = focusField(() => document.querySelector<HTMLElement>('input[name=late]'));
      vi.advanceTimersByTime(200);
      document.body.innerHTML = '<input name="late">';
      vi.advanceTimersByTime(100);
      expect(await p).toBe(document.querySelector('input[name=late]'));
      const none = focusField(() => null, 2);
      vi.advanceTimersByTime(300);
      expect(await none).toBeNull();
    } finally { vi.useRealTimers(); }
  });
});
