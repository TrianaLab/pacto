// A destructive control (Delete, Remove, Retire, Deprecate: verb remove) is offered only to a person the one permission
// rule (person.may) allows. Refused, it is not drawn at all, so the owner line asks instead (shell.spec: as alice, no
// removal on any platform route). Every Act with verb remove draws through kit/acting mayOf, so this holds for all of them.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Act from './Act.svelte';
import { may, VERBS } from './acting.ts';
import { session } from '../../lib/session.svelte.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; session.data = null; });
const label = createRawSnippet(() => ({ render: () => '<span>Remove</span>' }));
const as = (teams: string[]) => { session.data = { self: { agent: false, teams }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: teams.map((t) => `team-${t}`) } as never; session.loaded = true; };
const draw = (verb: string) => { const d = document.createElement('div'); document.body.append(d); apps.push(mount(Act, { target: d, props: { children: label, action: { owner: 'platform', verb, what: 'the ladder main' } } as never })); flushSync(); return d.querySelector('button'); };

describe('destructive controls', () => {
  it('a removal person.may refuses is not drawn; one it allows is', () => {
    as(['payments']);
    expect(draw('remove'), 'refused: no control').toBeNull();
    as(['platform']);
    expect(draw('remove'), 'allowed: drawn and enabled').not.toBeNull();
  });
  it('every other refused verb stays drawn, disabled with its reason (only removals hide)', () => {
    as(['payments']);
    for (const v of VERBS.filter((x) => !['remove', 'local', 'withdraw', 'decide', 'operate', 'request'].includes(x))) {
      expect(may({ owner: 'platform', verb: v, what: 'it' }), v).toMatchObject({ may: 'refused' });
      expect(may({ owner: 'platform', verb: v, what: 'it' }), v).not.toHaveProperty('hidden');
    }
    expect(may({ owner: 'platform', verb: 'remove', what: 'it' })).toMatchObject({ may: 'refused', hidden: true });
  });
});
