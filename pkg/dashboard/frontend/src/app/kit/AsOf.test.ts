// cold test 17 C2: "as of" is the newest record the page shows: never older than a time written beside it (localStamp),
// never moved by a time ahead of the clock (an expiry), and a new page starts over.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import AsOf from './AsOf.svelte';
import { localStamp } from './kit.ts';
import { resetLive } from '../../lib/live.svelte.ts';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; resetLive(); location.hash = ''; });

it('follows the newest record time the page writes, not an expiry ahead of the clock', async () => {
  location.hash = '#/services/pay';
  app = mount(AsOf, { target: document.body, props: { asOf: '2026-11-09T13:00:00Z' } }); flushSync();
  const read = () => document.querySelector('.asof-t')?.textContent;
  expect(read()).toBe(localStamp('2026-11-09T13:00:00Z'));
  localStamp('2026-11-09T13:13:00Z'); // a restore request written on the page
  localStamp('2999-01-01T00:00:00Z'); // an expiry
  await Promise.resolve(); await tick();
  expect(read()).toBe(localStamp('2026-11-09T13:13:00Z'));
  // another page starts over
  location.hash = '#/services/other';
  localStamp('2026-11-09T12:00:00Z');
  await Promise.resolve(); await tick();
  expect(read()).toBe(localStamp('2026-11-09T13:00:00Z'));
});
