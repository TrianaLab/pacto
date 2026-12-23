// round 3 W04 (RC05): the exception form's one validation result drives each field's message and Review; the service
// picker shows the service the exception is for; a date past the 30-day ceiling is refused as it is typed
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import ExceptionForm from './ExceptionForm.svelte';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const item = (service: string) => ({ service, serviceKey: service, revision: { key: `${service}@1.0.0`, version: '1.0.0' }, targets: [] }) as never;

it('W04: the picker shows its value, and a date past 30 days blocks Review beside it', () => {
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay'), item('orders')], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  expect(document.querySelector<HTMLSelectElement>('[data-excsvc]')!.value).toBe('pay');
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'not reachable'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  const rev = () => document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  expect(rev().disabled).toBe(false);
  const until = document.querySelector<HTMLInputElement>('[data-excuntil]')!;
  until.value = '2027-02-01'; until.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(rev().disabled).toBe(true);
  expect(document.getElementById(rev().getAttribute('aria-describedby')!)!.textContent).toBe('Choose a date at most 30 days ahead, by 2026-12-31.');
  expect(document.querySelector('#exc-until-e')!.textContent).toBe('Choose a date at most 30 days ahead, by 2026-12-31.');
});
