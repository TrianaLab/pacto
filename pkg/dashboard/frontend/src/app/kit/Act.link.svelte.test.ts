import { it, expect } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import Act from './Act.svelte';

  // R18-15 (RC106): a link clicked while its form's check still runs keeps the click and follows it once the check answers,
// never drops it (3 of 3 first clicks were lost on Connect's Review and publish)
it('as a link, keeps a click made while busy and follows it once free', async () => {
  const props = $state({ href: '#/next-step', busy: true });
  const d = document.createElement('div'); document.body.append(d);
  const app = mount(Act, { target: d, props: { action: 'local', get href() { return props.href; }, get busy() { return props.busy; }, children: createRawSnippet(() => ({ render: () => '<span>Go</span>' })) } as never });
  flushSync();
  const a = d.querySelector('a')!;
  const ev = new MouseEvent('click', { bubbles: true, cancelable: true });
  a.dispatchEvent(ev);
  expect(ev.defaultPrevented, 'not followed while busy').toBe(true);
  expect(location.hash).not.toBe('#/next-step');
  props.busy = false; flushSync(); await Promise.resolve();
  expect(location.hash, 'the kept click is followed once free').toBe('#/next-step');
  unmount(app); location.hash = '';
});
