// round 3 W04, R15-forms (RC05): the exception form's one validation result drives each field's message and Review; the
// service picker shows the service the exception is for; the exception's own check (the plan pacto block plan
// --accept-vulnerability runs) judges the date and the reason as they are typed, and its refusal shows at the field
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import ExceptionForm from './ExceptionForm.svelte';
import { api } from '../../../lib/api.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const checked = async () => { await new Promise((ok) => setTimeout(ok, 300)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
// the plan as the server answers it (internal/app checkException), for the dates and reasons these tests type
const UNTIL = 'The exception ends after today and at most 30 days ahead: 2027-02-01 is outside that.';
const REASON = 'say why the vulnerability is accepted: the record keeps it';
const server = () => vi.spyOn(api, 'blockPlan').mockImplementation((async (c: { name: string; acceptVulnerability: { until?: string; reason: string } }) => ({ kind: 'service', name: c.name, declarations: 'x: 1\n', intentDigest: 'sha256:o',
  refusals: (c.acceptVulnerability.until ?? '') > '2026-12-31' ? [{ code: 'ArgumentInvalid', path: '--until', message: UNTIL }] : !c.acceptVulnerability.reason.trim() ? [{ code: 'ReasonRequired', path: '--reason', message: REASON }] : [] })) as never);
const item = (service: string) => ({ service, serviceKey: service, revision: { key: `${service}@1.0.0`, version: '1.0.0' }, targets: [] }) as never;

it('W04: the picker shows its value, and a date the check refuses blocks Review beside it', async () => {
  server();
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay'), item('orders')], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  expect(document.querySelector<HTMLSelectElement>('[data-excsvc]')!.value).toBe('pay');
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'not reachable'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  const rev = () => document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  expect(rev().disabled).toBe(false);
  const until = document.querySelector<HTMLInputElement>('[data-excuntil]')!;
  until.value = '2027-02-01'; until.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(rev().disabled).toBe(true);
  expect(document.getElementById(rev().getAttribute('aria-describedby')!)!.textContent).toBe(UNTIL);
  expect(document.querySelector('#exc-until-e')!.textContent).toBe(UNTIL);
});

// R5-04 (RC50): the Result names the service and the revision the change planned, even after the page reads again and the
// service the form would pick next is another; one record covering two revisions is one row of Exceptions in force
it('R5-04: the result names the planned service after the list changes, and one record is one row', async () => {
  await import('../../data/freshSignIn.ts');
  const { api } = await import('../../../lib/api.ts');
  const { vi } = await import('vitest');
  const { tick } = await import('svelte');
  const settle = async () => { await new Promise((ok) => setTimeout(ok, 300)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
  const rev = (service: string, v: string, exc = false) => ({ service, serviceKey: service, revision: { key: `${service}@${v}`, version: v }, targets: [], ...(exc ? { exception: { id: 'CVE-1', until: '2026-12-15', signer: 'ana', reason: 'r' } } : {}) }) as never;
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o' } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay@sha256:ab', draft: false } as never);
  vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'pay', exception: { id: 'CVE-1', until: '2026-12-15' } }] } as never);
  const props = $state({ id: 'CVE-1', items: [rev('pay', '1.2.0'), rev('pay', '1.1.0'), rev('orders', '1.0.0')], asOf: '2026-12-01T00:00:00Z' });
  app = mount(ExceptionForm, { target: document.body, props });
  flushSync();
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'not reachable'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await settle();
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

// R6-19, R15-forms (RC05): the reason is judged by the one reason rule the exception's check applies, where it is typed
it('R6-19: a reason the check refuses keeps Review off and says so at the field', async () => {
  const plan = server();
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay'), { ...(item('pay') as object), revision: { key: 'pay@1.1.0', version: '1.1.0' } } as never], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  const rev = () => document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  plan.mockResolvedValue({ kind: 'service', name: 'pay', declarations: '', refusals: [{ code: 'ArgumentInvalid', path: '--reason', message: 'say why the vulnerability is accepted in at most 500 characters' }] } as never);
  reason.value = 'x'.repeat(501); reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(rev().disabled).toBe(true);
  expect(document.querySelector('#exc-reason-e')!.textContent).toBe('say why the vulnerability is accepted in at most 500 characters');
  server();
  reason.value = 'not reachable from the API'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(rev().disabled).toBe(false);
});

// R16-09 (RC64): the review signed "revision 1.2.0" while the record accepted four. The scope the review and the result
// name is the plan's covers (the revisions the record covers), never the rows the page was handed
it('R16-09: the review and the result name the revisions the plan covers', async () => {
  await import('../../data/freshSignIn.ts');
  const settle = async () => { await new Promise((ok) => setTimeout(ok, 300)); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: 'x: 1\n', intentDigest: 'sha256:o', covers: ['1.1.0', '1.2.0'] } as never);
  vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/pay@sha256:ab', draft: false } as never);
  vi.spyOn(api, 'fleetAffected').mockResolvedValue({ items: [{ service: 'pay', exception: { id: 'CVE-1', until: '2026-12-15' } }] } as never);
  const one = { service: 'pay', serviceKey: 'pay', revision: { key: 'pay@1.2.0', version: '1.2.0' }, targets: [] } as never;
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [one], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'not reachable'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await settle();
  document.querySelector<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(document.body.textContent).toContain('Accept CVE-1 on pay (revisions 1.1.0, 1.2.0)');
  expect(document.body.textContent).not.toContain('(revision 1.2.0)');
  document.querySelector<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
  expect(document.querySelector('[data-cf-result]')!.textContent).toContain('on pay (revisions 1.1.0, 1.2.0)');
});

// R11-36: the date's hint says how it is written and what the date does
it('the expiry hint gives the date\'s form and says the production gate refuses the service again after that day', () => {
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay')], asOf: '2026-12-01T00:00:00Z' } });
  flushSync();
  expect(document.querySelector('[data-exc-iso]')!.textContent).toMatch(/^A date from 2026-12-02.*, written year-month-day \(2026-12-15\)\. After that day the production gate refuses pay again\.$/);
});

// R16-14 (RC22): before a reason is typed, the form says the plan check's own words for it (the action's reason), never a
// validator message (expected length >= 1) nor a body key (acceptVulnerability.reason); a refusal named by the body key
// shows at the reason field
it('R16-14: an empty reason reads the plan check\'s words, and a body-key refusal shows at the reason field', async () => {
  server();
  app = mount(ExceptionForm, { target: document.body, props: { id: 'CVE-1', items: [item('pay')], asOf: '2026-12-01T00:00:00Z' } });
  flushSync(); await checked();
  const rev = () => document.querySelector<HTMLButtonElement>('[data-cf-review]')!;
  expect(rev().disabled).toBe(true);
  expect(document.getElementById(rev().getAttribute('aria-describedby')!)!.textContent).toBe(REASON);
  expect(document.body.textContent).not.toMatch(/expected length|acceptVulnerability|accept vulnerability\./);
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', declarations: '', refusals: [{ code: 'ArgumentInvalid', path: 'acceptVulnerability.reason', message: 'say why in at most 500 characters' }] } as never);
  const reason = document.querySelector<HTMLTextAreaElement>('[data-excreason]')!;
  reason.value = 'x'; reason.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); await checked();
  expect(document.querySelector('#exc-reason-e')!.textContent).toBe('say why in at most 500 characters');
  expect(rev().disabled).toBe(true);
});
