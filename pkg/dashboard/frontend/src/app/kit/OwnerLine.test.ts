// The two-owners warning names each team as a link to its page (flow audit M10), in the same words as before.
// cold test 10 C24: the ask button says what it asks, from the asks themselves, never a general "Ask for this change"
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import OwnerLine from './OwnerLine.svelte';
import { session } from '../../lib/session.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

it('links every team that claims it, and names a non-team claim as written', () => {
  app = mount(OwnerLine, { target: document.body, props: { owner: 'platform', claims: ['platform', 'data', 'alice@example.com'], what: 'this offering' } });
  flushSync();
  const w = document.body.querySelector('[data-owner-conflict]')!;
  expect(w.textContent).toBe('Three owners say they own this offering: platform, data and alice@example.com. Ask them to agree. Until they do, team platform decides its changes: its published contract names that team as owner.');
  expect([...w.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['#/teams/platform', '#/teams/data']);
});

const put = (asks: { label: string; change: object }[]) => { session.data = { mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never; app = mount(OwnerLine, { target: document.body, props: { owner: 'platform', asks: asks as never } }); flushSync(); return document.querySelector('[data-ask]')!.textContent!.trim(); };

describe('the ask names its changes', () => {
  it('one ask names its change, several name their verbs', () => {
    expect(put([{ label: 'Retire version 1.2.0 go-http', change: {} }])).toBe('Ask to retire version 1.2.0 go-http');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    expect(put([{ label: 'Retire version 1.2.0 go-http', change: {} }, { label: 'Delete golden path go-http', change: {} }])).toBe('Ask to retire or delete');
    unmount(app!); app = undefined; document.body.innerHTML = '';
    expect(put([{ label: 'Retire version 1.2.0 x', change: {} }, { label: 'Deprecate service x', change: {} }, { label: 'Remove request db of x', change: {} }])).toBe('Ask to retire, deprecate or remove');
  });
});

// R7-15 (RC38): the owner line names the team by its one name, whatever spelling the contract wrote, and links its page
it('names the owner by one name under every spelling, as a link to its page', () => {
  session.data = { mode: 'shared', signedIn: true, user: 'bob@example.com', groups: ['team-payments'] } as never;
  const said: string[] = [];
  for (const owner of ['commerce', 'commerce-team', 'team/commerce', 'Team Commerce']) {
    app = mount(OwnerLine, { target: document.body, props: { owner } }); flushSync();
    const a = document.querySelector('[data-owner-link]')!;
    said.push(a.textContent!);
    expect(a.getAttribute('href'), owner).toMatch(/^#\/teams\//);
    unmount(app); app = undefined; document.body.innerHTML = '';
  }
  expect(new Set(said)).toEqual(new Set(['commerce']));
});
