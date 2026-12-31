// One rule for an action that cannot run (cold test 4 B6 and C18, cold test 5 e): disabled, with its reason beside it.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Act from './Act.svelte';
import { openTags } from '../arch.testkit.ts';
import { offWhy } from './kit.ts';
import { CHECKING } from './fieldCheck.svelte.ts';
import { session } from '../../lib/session.svelte.ts';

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
  // a field check still running (kit/fieldCheck CHECKING) is no refusal: whether a page hands it alone or under its own
  // words (Connect's "Fix this before you continue: ..."), the control reads busy, so a person, a screen reader and the
  // crawler wait for the answer instead of reading a refused control (x-connect-argocd2 at 390 on a loaded runner)
  it('reads a field check still running as busy, never as a refusal beside a disabled control', () => {
    for (const why of [CHECKING, `Fix this before you continue: ${CHECKING}`]) {
      const d = act({ why });
      const b = d.querySelector('button')!;
      expect(b.disabled, why).toBe(false);
      expect(b.getAttribute('aria-busy'), why).toBe('true');
      expect(d.querySelector('[data-act-why]'), why).toBeNull();
      const a = act({ why, href: '#/next' }).querySelector('a')!;
      expect(a.getAttribute('aria-busy'), why).toBe('true');
      expect(a.getAttribute('aria-disabled'), why).toBe('true');
    }
  });
  // a door whose permission is still read is busy for a link as for a button, so nothing waiting on aria-busy reads the
  // page before the answer decides whether a who-can ask is drawn beside it
  it('a link whose permission is still read says it is busy', () => {
    session.loaded = false; session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    const a = act({ action: { op: 'resume', ref: 'service:orders' }, href: '#/next' }).querySelector('a')!;
    expect(a.getAttribute('aria-busy')).toBe('true');
    session.loaded = true; session.data = null;
  });
  // R9-05 (RC02): busy is not disabled: it keeps the click and runs it once free (R4-13, first click acts), so it is never drawn
  // at the disabled opacity while it still acts
  it('is busy without a reason: it reads busy, never disabled, and keeps a click for when it is free (R4-13, R9-05)', () => {
    const b = act({ busy: true }).querySelector('button')!;
    expect(b.getAttribute('aria-disabled')).toBeNull();
    expect(b.disabled).toBe(false);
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

// R7-12: the builder's Try pointed at a shared reason (cf-why) that no control drew, so its aria-describedby dangled
describe('kit Act: a shared reason is never a dangling reference (R7-12)', () => {
  it('points at the shared reason while another control draws it, and says it itself when none does', async () => {
    const lone = act({ why: 'Add or change something first.', whyId: 'cf-why-x', whyShared: true, 'data-x': 'lone' });
    await Promise.resolve(); flushSync();
    const b = lone.querySelector<HTMLButtonElement>('button[data-x]')!;
    const by = b.getAttribute('aria-describedby')!;
    expect(document.getElementById(by)?.textContent, 'the reason it names is drawn').toBe('Add or change something first.');
    const holder = act({ why: 'Add or change something first.', whyId: 'cf-why-y', 'data-x': 'holder' });
    const shared = act({ why: 'Add or change something first.', whyId: 'cf-why-y', whyShared: true, 'data-x': 'sharer' });
    await Promise.resolve(); flushSync();
    expect(shared.querySelector('button')!.getAttribute('aria-describedby')).toBe('cf-why-y');
    expect(shared.querySelector('[data-act-why]'), 'not said twice').toBeNull();
    expect(holder.querySelector('#cf-why-y')).not.toBeNull();
  });
  // fact-divergence rule 7 once (run 52817273358, #/stages/orders-service/prod): the page's notice said the refusal, the
  // first Who approves choice pointed at it, and the second (whyShared on the first's whyId, which the first never drew
  // because it pointed on) said it again: a control that shares a reason nobody draws still looks for the sentence before it
  it('a sharer whose holder points at an earlier sentence points there too, never says it again', async () => {
    const why = 'Only team commerce can operate orders-service. Ask Carol or open the team.';
    const host = document.createElement('main'); host.innerHTML = `<p id="notice">${why}</p>`; document.body.append(host);
    const mk = (props: Record<string, unknown>) => { const d = document.createElement('div'); host.append(d); apps.push(mount(Act, { target: d, props: { children: label, action: 'local', why, whyId: 'wa-why', ...props } as never })); flushSync(); return d; };
    const first = mk({ 'data-x': 'a' }), second = mk({ whyShared: true, 'data-x': 'b' });
    await Promise.resolve(); flushSync(); await new Promise((r) => setTimeout(r, 0)); flushSync();
    expect([...host.querySelectorAll('p, [data-act-why]')].filter((e) => e.textContent?.startsWith('Only team commerce')).length, 'said once').toBe(1);
    for (const d of [first, second]) expect(d.querySelector('button')!.getAttribute('aria-describedby')).toBe('notice');
  });
  // path graph (run 52754829273): a builder Review pointed at the sentence another control said first; that control's
  // reason lifted, its sentence went, and Review stood disabled naming an element no longer there (disabled, says nothing)
  it('says its reason itself once the sentence it pointed at goes, whoever drew it', async () => {
    const why = 'Give every block the values it needs before you review the change.';
    const host = document.createElement('main'); host.innerHTML = `<p id="before">${why}</p>`; document.body.append(host);
    const d = document.createElement('div'); host.append(d);
    apps.push(mount(Act, { target: d, props: { children: label, action: 'local', why, 'data-x': 'r' } as never })); flushSync();
    await Promise.resolve(); flushSync();
    const b = d.querySelector<HTMLButtonElement>('button[data-x]')!;
    const live = () => { const by = b.getAttribute('aria-describedby'); const e = by ? document.getElementById(by) : null; return e && !e.closest('[hidden]') ? e.textContent : null; };
    expect(b.getAttribute('aria-describedby'), 'points at the sentence said before it').toBe('before');
    host.querySelector('#before')!.remove();
    await new Promise((r) => setTimeout(r, 0)); flushSync();
    expect(live(), 'says it itself once that sentence went').toBe(why);
    host.prepend(Object.assign(document.createElement('p'), { id: 'again', textContent: why }));
    const s2 = document.createElement('section'); s2.hidden = true; host.append(s2);
    await new Promise((r) => setTimeout(r, 0)); flushSync();
    expect(live(), 'still said').toBe(why);
  });
  it('no control in the app names a reason id that nothing renders (every whyShared names a whyId)', async () => {
    const { readFileSync, readdirSync, statSync } = await import('node:fs');
    const { join } = await import('node:path');
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : f.endsWith('.svelte') ? [p] : []; });
    const bad = walk(join(__dirname, '..')).flatMap((f) => openTags(readFileSync(f, 'utf8'), 'Act').filter((t) => /\bwhyShared=/.test(t) && !/\bwhyId=/.test(t)).map(() => f));
    expect(bad).toEqual([]);
  });
});
