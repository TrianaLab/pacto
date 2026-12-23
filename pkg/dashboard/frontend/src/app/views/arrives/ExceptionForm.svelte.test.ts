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

// R5-04 (RC50): the Result names the service and the revision the change planned, even after the page reads again and the
// service the form would pick next is another; one record covering two revisions is one row of Exceptions in force
it('R5-04: the result names the planned service after the list changes, and one record is one row', async () => {
  await import('../../data/freshSignIn.ts');
  const { api } = await import('../../../lib/api.ts');
  const { vi } = await import('vitest');
  const { tick } = await import('svelte');
  const settle = async () => { await new Promise((ok) => setTimeout(ok)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
  const rev = (service: string, v: string, exc = false) => ({ service, serviceKey: service, revision: { key: `${service}@${v}`, version: v }, targets: [], ...(exc ? { exception: { id: 'CVE-1', until: '2026-12-15', signer: 'ana', reason: 'r' } } : {}) }) as never;
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay@sha256:ab', draft: false } as never);
  vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'pay', exception: { id: 'CVE-1', until: '2026-12-15' } }] } as never);
  const props = $state({ id: 'CVE-1', items: [rev('pay', '1.2.0'), rev('pay', '1.1.0'), rev('orders', '1.0.0')], asOf: '2026-12-01T00:00:00Z' });
  app = mount(ExceptionForm, { target: document.body, props });
  flushSync();
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'not reachable'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  document.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  document.querySelector<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
  // the page reads again: pay is covered now, so the next open service is orders
  props.items = [rev('pay', '1.2.0', true), rev('pay', '1.1.0', true), rev('orders', '1.0.0')];
  await settle();
  expect(pub).toHaveBeenCalledTimes(1);
  expect(pub.mock.calls[0][0]).toMatchObject({ kind: 'service', name: 'pay' });
  const res = document.querySelector('[data-cf-result]')!.textContent!;
  expect(res).toContain('on pay');
  expect(res).not.toContain('orders');
  expect(document.querySelectorAll('[data-excrow]')).toHaveLength(1);
  expect(document.querySelector('[data-excrow]')!.textContent).toContain('pay 1.2.0, 1.1.0');
});

// R6-19 (RC05): a one-character reason is refused where it is typed, with the one wording every reason input reads; the
// review names every revision the record covers (R6-12)
it('R6-19: a reason too short to say why keeps Review off and says so at the field', () => {
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay'), { ...(item('pay') as object), revision: { key: 'pay@1.1.0', version: '1.1.0' } } as never], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  const rev = () => document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  reason.value = 'x'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(rev().disabled).toBe(true);
  expect(document.querySelector('#exc-reason-e')!.textContent).toBe('Say why the vulnerability is accepted in a few words: at least 10 characters, this has 1.');
  reason.value = 'not reachable from the API'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(rev().disabled).toBe(false);
});
