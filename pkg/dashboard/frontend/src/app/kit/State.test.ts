// R12-12 (RC60): the one State renderer. Every state a read or a refusal can be in says why and offers the action that
// fixes it (a dead end fails here), a slow read never reads as a dropped connection, a role refusal is Ask for access,
// and a calm check mark never stands beside an unknown list.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import State, { type ReadState } from './State.svelte';
import Calm from './Calm.svelte';
import { failureOf, DROPPED_TEXT, SLOW_TEXT } from '../data/errors.ts';
import { refusalSaid, roleRefusal } from '../data/refusal.ts';
import { createRawSnippet } from 'svelte';

const PROPS: Record<ReadState, Record<string, unknown>> = {
  loading: { say: 'Reading…', retry: () => {} },
  slow: { f: failureOf(Object.assign(new Error('signal timed out'), { name: 'TimeoutError' })), retry: () => {} },
  partial: { missing: ['the run records'], retry: () => {} },
  empty: { title: 'No database yet', why: 'Nothing was added.', act: { label: 'Add data', href: '#/build' } },
  notFound: { title: 'No service named', name: 'nope', why: 'It may have been removed.', act: null },
  noMatch: { q: 'zzz', where: 'service' },
  refused: { r: { code: 'ScanTooOld', message: '' } },
  error: { error: new Error('boom'), retry: () => {} },
};

describe('the one State', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
  for (const [st, props] of Object.entries(PROPS) as [ReadState, Record<string, unknown>][]) {
    it(`${st}: says why and offers a way forward`, () => {
      app = mount(State, { target: document.body, props: { state: st, ...props } as never });
      flushSync();
      expect(document.body.textContent?.trim().length, st).toBeGreaterThan(5);
      // a loading state offers its way out once past its bound (Waiting.test.ts); every other state at once
      if (st !== 'loading') expect(document.querySelectorAll('button, a, [data-refusal-next]').length, `${st} is a dead end`).toBeGreaterThan(0);
    });
  }
  it('a slow read is never a dropped connection', () => {
    const f = failureOf(Object.assign(new Error('The operation timed out.'), { name: 'TimeoutError' }));
    expect(f.kind).toBe('slow');
    expect(f.text).toBe(SLOW_TEXT);
    expect(f.text).not.toContain('dropped');
    // while the browser engine still starts, a failed request is the engine not answering yet
    (globalThis as { __pactoReady?: unknown }).__pactoReady = Promise.resolve();
    try { expect(failureOf(new TypeError('Failed to fetch')).kind).toBe('slow'); } finally { delete (globalThis as { __pactoReady?: unknown }).__pactoReady; }
    expect(failureOf(new TypeError('Failed to fetch')).text).toBe(DROPPED_TEXT);
  });
  it('every role refusal is Ask for access, the same words on every page', () => {
    // R15-fields: the server says which codes refuse the person's role (GET /api/refusal-words role); a bare 403 too
    for (const code of ['NotYourTeam', 'NotAllowed', 'NoApprovalRights', 'DecisionsNotServed', '403']) {
      expect(roleRefusal(code)).toBe(true);
      expect(refusalSaid({ code, message: '' }).next.text).toBe('Ask for access');
    }
    expect(roleRefusal('ScanTooOld')).toBe(false);
  });
  it('Calm never draws its check mark beside an unknown list', () => {
    const children = createRawSnippet(() => ({ render: () => '<span>Nothing to decide.</span>' }));
    app = mount(Calm, { target: document.body, props: { known: false, children } });
    flushSync();
    expect(document.body.textContent).not.toContain('✓');
    expect(document.body.textContent).toContain('unknown');
    unmount(app);
    app = mount(Calm, { target: document.body, props: { known: true, children } });
    flushSync();
    expect(document.body.textContent).toContain('✓ Nothing to decide.');
  });
});

it('R14-13 (RC60): two failed reads on one page show one Try again, which retries both', async () => {
  const { mount, unmount, flushSync } = await import('svelte');
  const { default: S } = await import('./State.svelte');
  const seen: string[] = [];
  const f = { kind: 'failed', text: 'Pacto could not read this.', act: 'Try again' } as const;
  const a = mount(S, { target: document.body, props: { state: 'error', f, retry: () => seen.push('a') } });
  const b = mount(S, { target: document.body, props: { state: 'slow', f: { ...f, kind: 'slow' }, retry: () => seen.push('b') } });
  flushSync();
  const btns = document.querySelectorAll('[data-load-error-act]');
  expect(btns.length).toBe(1);
  (btns[0] as HTMLButtonElement).click();
  expect(seen).toEqual(['a', 'b']);
  unmount(a); flushSync();
  expect(document.querySelectorAll('[data-load-error-act]').length).toBe(1);
  unmount(b);
  document.body.innerHTML = '';
});
