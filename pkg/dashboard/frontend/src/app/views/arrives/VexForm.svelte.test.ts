// R6-19 (RC05): the VEX form's one validation result drives the owner's reason message and Download; a one-character
// reason is refused where it is typed, in the one wording every reason input reads (kit/validation.ts reasonWhy)
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import VexForm from './VexForm.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const item = { service: 'pay', serviceKey: 'pay', revision: { key: 'pay@1.0.0', version: '1.0.0' }, targets: [] } as never;

it('R6-19: a reason too short keeps Download off and says why at the field', async () => {
  app = mount(VexForm, { target: document.body, props: { id: 'CVE-1', items: [item] } as never });
  flushSync(); await tick();
  const dl = () => document.querySelector<HTMLButtonElement>('[data-vexdl]')!;
  const why = document.querySelector<HTMLTextAreaElement>('[data-vexwhy]')!;
  why.value = 'x'; why.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await tick(); await Promise.resolve();
  expect(dl().disabled).toBe(true);
  expect(document.querySelector('#vex-why-e')!.textContent).toBe("Write the owner's reason in a few words: at least 10 characters, this has 1.");
  why.value = 'the parser path never runs'; why.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await tick(); await Promise.resolve();
  expect(dl().disabled).toBe(false);
});
