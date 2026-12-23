// One rule for an action that cannot run (cold test 4 B6 and C18, cold test 5 e): disabled, with its reason beside it.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Act from './Act.svelte';
import { offWhy } from './kit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });
const label = createRawSnippet(() => ({ render: () => '<span>Undo</span>' }));
const act = (props: Record<string, unknown>) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(Act, { target: d, props: { children: label, action: 'local', ...props } as never })); flushSync(); return d; };

describe('offWhy', () => {
  it('is the first reason that holds, or empty when the action can run', () => {
    expect(offWhy([false, 'Pick a service first'], [true, 'Add or change something first'], [true, 'later'])).toBe('Add or change something first');
    expect(offWhy([0, 'a'], ['', 'b'], [null, 'c'])).toBe('');
    expect(offWhy()).toBe('');
  });
});

describe('kit Act', () => {
  it('runs when nothing blocks it, with no reason shown', () => {
    let n = 0;
    const d = act({ why: '', onclick: () => n++, 'data-x': '1' });
    const b = d.querySelector<HTMLButtonElement>('button[data-x]')!;
    expect(b.disabled).toBe(false);
    expect(b.hasAttribute('aria-describedby')).toBe(false);
    b.click();
    expect(n).toBe(1);
    expect(d.querySelector('[data-act-why]')).toBeNull();
  });
  it('is disabled with its reason beside it, named by aria-describedby', () => {
    const d = act({ why: 'Nothing to undo yet' });
    const b = d.querySelector('button')!;
    expect(b.disabled).toBe(true);
    const why = d.querySelector(`[id="${b.getAttribute('aria-describedby')}"]`)!;
    expect(why.textContent).toBe('Nothing to undo yet');
    expect(why.hasAttribute('data-act-why')).toBe(true);
  });
  it('points at a reason another control already shows, without repeating it', () => {
    const d = act({ why: 'Waits until it runs', whyId: 'shared', whyShared: true });
    expect(d.querySelector('button')!.getAttribute('aria-describedby')).toBe('shared');
    expect(d.querySelector('[data-act-why]')).toBeNull();
    expect(act({ why: 'Waits until it runs', whyId: 'shared' }).querySelector('[data-act-why]')!.id, 'the one that shows it gives it the id').toBe('shared');
  });
  it('is busy without a reason: it reads disabled and keeps a click for when it is free (R4-13, first click acts)', () => {
    const b = act({ busy: true }).querySelector('button')!;
    expect(b.getAttribute('aria-disabled')).toBe('true');
    expect(b.getAttribute('aria-busy')).toBe('true');
  });
  it('as a link, stays put while blocked and says why', () => {
    let n = 0;
    const d = act({ href: '#/next', why: 'Fix this before you continue: pick a member cluster.', onclick: () => n++ });
    const a = d.querySelector('a')!;
    expect(a.getAttribute('aria-disabled')).toBe('true');
    const ev = new MouseEvent('click', { bubbles: true, cancelable: true });
    a.dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    expect(n).toBe(0);
    expect(d.querySelector(`[id="${a.getAttribute('aria-describedby')}"]`)!.textContent).toMatch(/^Fix this/);
  });
});
