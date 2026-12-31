// R6-19, R15-forms (RC05): the VEX form's one validation result drives the owner's reason message and Download; the reason
// is judged by the server's one reason rule (POST /api/field-check) where it is typed, and its refusal shows at the field
import { it, expect, afterEach, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { mount, unmount, flushSync, tick } from 'svelte';
import VexForm from './VexForm.svelte';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const checked = async () => { await checksIdle(); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const item = { service: 'pay', serviceKey: 'pay', revision: { key: 'pay@1.0.0', version: '1.0.0' }, targets: [] } as never;

it('R6-19: a reason the rule refuses keeps Download off and says why at the field', async () => {
  const REFUSED = "say the owner's reason: the record keeps it";
  const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value.trim() === 'x' ? [{ code: 'ReasonRequired', path: 'why', message: REFUSED }] : [] }) as never);
  app = mount(VexForm, { target: document.body, props: { id: 'CVE-1', items: [item] } as never });
  flushSync(); await tick();
  const dl = () => document.querySelector<HTMLButtonElement>('[data-vexdl]')!;
  const why = document.querySelector<HTMLTextAreaElement>('[data-vexwhy]')!;
  why.value = 'x'; why.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(check).toHaveBeenLastCalledWith({ rule: 'reason', what: "the owner's reason", value: 'x', path: 'why' });
  expect(dl().disabled).toBe(true);
  expect(document.querySelector('#vex-why-e')!.textContent).toBe(REFUSED);
  why.value = 'the parser path never runs'; why.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(dl().disabled).toBe(false);
});
