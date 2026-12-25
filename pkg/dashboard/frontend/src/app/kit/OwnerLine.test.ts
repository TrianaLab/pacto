// cold test 10 C24: the ask button says what it asks, from the asks themselves, never a general "Ask for this change"
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import OwnerLine from './OwnerLine.svelte';
import { session } from '../../lib/session.svelte.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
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
