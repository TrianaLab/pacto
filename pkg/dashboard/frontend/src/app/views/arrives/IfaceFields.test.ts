// Audit r3 W22 (RC26): the interface level has its own editable view. Add a field names the field, its type and the
// default a team that sets nothing gets, says the change in one sentence and plans the interface's core.properties edit,
// the path pacto block plan interface/<name> --set takes; nothing is planned until the field reads right.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import IfaceFields from './IfaceFields.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const type = (sel: string, v: string) => { const el = document.querySelector<HTMLInputElement>(`[data-iff="${sel}"]`)!; el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

it('adds a field teams fill, in place, as one sentence of the interface\'s next revision (W22)', () => {
  app = mount(IfaceFields, { target: document.body, props: { name: 'postgresql', asks: 'size, storage' } }); flushSync();
  expect(document.querySelector('[data-iface-fields="postgresql"] h2')?.textContent).toBe('What teams fill in postgresql');
  expect(document.querySelector('[data-cf-review]')?.textContent, 'nothing to publish before the field is named').toBe('Nothing to publish');
  type('name', 'retention days');
  expect(document.querySelector('#iff-bad')?.textContent).toMatch(/starts with a letter/);
  type('name', 'retentionDays'); type('default', '7');
  expect(document.querySelector('[data-cf-review]')?.textContent).toBe('Review and publish (1)');
  type('default', '');
  expect(document.querySelector('[data-cf-review]')?.textContent, 'a field with no default plans nothing').toBe('Nothing to publish');
});
