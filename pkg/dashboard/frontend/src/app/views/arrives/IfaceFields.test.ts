// Audit r3 W22 (RC26): the interface level has its own editable view. Add a field names the field, its type and the
// default a team that sets nothing gets, says the change in one sentence and plans the interface's core.properties edit,
// the path pacto block plan interface/<name> --set takes; nothing is planned until the field reads right.
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import { api } from '../../../lib/api.ts';
import IfaceFields from './IfaceFields.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const checked = async () => { await new Promise((ok) => setTimeout(ok, 300)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const type = (sel: string, v: string) => { const el = document.querySelector<HTMLInputElement>(`[data-iff="${sel}"]`)!; el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };

// R15-forms: the field's name and default are judged by the interface's own check (the plan of edit.core.properties.<field>),
// answered here as the server answers
it('adds a field teams fill, in place, as one sentence of the interface\'s next revision (W22)', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockImplementation((async (c: { edit: Record<string, unknown> }) => { const key = Object.keys(c.edit)[0]; return { kind: 'interface', declarations: 'x', intentDigest: 'sha256:i', refusals: /\s/.test(key) ? [{ code: 'ArgumentInvalid', path: `edit.${key}`, message: `"${key.slice('core.properties.'.length)}" is no field name: start with a letter, then letters or digits, at most 63 characters` }] : [] }; }) as never);
  app = mount(IfaceFields, { target: document.body, props: { name: 'postgresql', asks: 'size, storage' } }); flushSync();
  expect(document.querySelector('[data-iface-fields="postgresql"] h2')?.textContent).toBe('What teams fill in postgresql');
  expect(document.querySelector('[data-cf-review]')?.textContent, 'nothing to publish before the field is named').toBe('Nothing to publish');
  type('name', 'retention days'); type('default', '7'); await checked();
  expect(plan).toHaveBeenCalled();
  expect(document.querySelector('#iff-bad')?.textContent).toMatch(/is no field name: start with a letter/);
  type('name', 'retentionDays'); await checked();
  expect(document.querySelector('#iff-bad')).toBeNull();
  expect(document.querySelector('[data-cf-review]')?.textContent).toBe('Review and publish (1)');
  type('default', '');
  expect(document.querySelector('[data-cf-review]')?.textContent, 'a field with no default plans nothing').toBe('Nothing to publish');
});
