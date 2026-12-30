// R8-24 (RC69): Use it here between two steps stays on the form, so the move-checks choice is made before the existing
// environment joins the ladder; create offers the edit panel's Runs on (a cluster label) in its one option set
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import EnvCreate from './EnvCreate.svelte';
import { edFrom, mapOf, type EdDraft } from '../../data/api/arrives.ts';

const meta = { asOf: '2026-12-24T10:00:00Z', completeness: 'complete' };
const ENV = { environmentNames: ['test', 'staging', 'prod'], environmentTiers: {}, environments: [], ladders: [{ id: 'main', name: 'main', colour: 0, stations: ['test', 'prod'], services: 1, provenance: 'declared', source: 'stages', segments: [{ from: 'test', to: 'prod', gates: [{ type: 'approval', rule: '', state: 'pass', stages: 1 }] }] }] };
let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
it('Use it here between two steps asks where the checks go before staging joins', () => {
  const map = mapOf({ ...ENV, ...meta } as never, '', { environments: [{ name: 'test' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'] }] });
  let saved: EdDraft | null = null;
  app = mount(EnvCreate, { target: document.body, props: { map, draft: edFrom(map), onedit: (x: EdDraft) => (saved = x), lid: 'main', at: 1 } });
  flushSync();
  expect(document.body.querySelector('[data-envc-sel]'), 'the cluster label option').not.toBeNull();
  const name = document.body.querySelector<HTMLInputElement>('[data-envc-name]')!;
  name.value = 'staging'; name.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  document.body.querySelector<HTMLButtonElement>('[data-envc-use="staging"]')!.click(); flushSync();
  expect(saved, 'nothing joins on the first click').toBeNull();
  expect(document.body.querySelector('[data-envc-mv]'), 'the move-checks choice').not.toBeNull();
  expect(document.body.querySelector('[data-envc-cluster]'), 'no new cluster asked for an environment that exists').toBeNull();
  document.body.querySelector<HTMLButtonElement>('[data-envc-useadd="staging"]')!.click(); flushSync();
  expect((saved as EdDraft | null)?.ladders[0].path.map((p) => p.toString())).toContain('staging');
});

// R13-30 (RC69, RC05): one entry and one option set for both lifetimes. Both state who owns the environment and when it ends
// (a persistent one: the platform map's team, never), and a name clash is an error beside the name field with the review off
// for that reason, never "Nothing to publish".
it('both lifetimes state owner and expiry, and a taken name is a field error, never Nothing to publish', () => {
  const map = mapOf({ ...ENV, ...meta } as never, '', { environments: [{ name: 'test' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'] }] });
  app = mount(EnvCreate, { target: document.body, props: { map, draft: edFrom(map), onedit: () => undefined } });
  flushSync();
  const q = (s: string) => document.body.querySelector<HTMLElement>(s);
  expect(q('[data-envc-owner-fact]')?.textContent, 'persistent: its owner as a fact').toMatch(/^team \S+, which owns the platform map$/);
  expect(q('[data-envc-exp-fact]')?.textContent).toMatch(/^never/);
  q('[data-envc-life="temporary"]')!.click(); flushSync();
  expect(q('[data-envc-owner]'), 'temporary: its owner field').not.toBeNull();
  expect(q('[data-envc-exp]'), 'temporary: its expiry field').not.toBeNull();
  const name = q('[data-envc-name]') as HTMLInputElement;
  name.value = 'prod'; name.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  expect(q('#envc-nh')?.textContent ?? '', 'the clash beside the name').toMatch(/prod/);
  const review = q('[data-cf-review]')!;
  expect(review.textContent).not.toMatch(/Nothing to publish/);
  // off: refused, or busy while the name's plan check runs (kit/Act: a check on its way is a wait, never a refusal)
  expect((review as HTMLButtonElement).disabled || review.getAttribute('aria-disabled') === 'true' || review.getAttribute('aria-busy') === 'true').toBe(true);
});

// R14-28 (RC69): Use it here from + New environment (no place picked yet) stays in the form and asks where inline; the
// primary reads Add to draft in every variant, off with its reason until a place is picked
it('Use it here with no place picked asks where inline, and the primary names the environment it adds (R17-25)', () => {
  const map = mapOf({ ...ENV, ...meta } as never, '', { environments: [{ name: 'test' }, { name: 'staging' }, { name: 'prod' }], ladders: [{ name: 'main', path: ['test', 'prod'] }] });
  let saved: EdDraft | null = null;
  const before = location.hash;
  app = mount(EnvCreate, { target: document.body, props: { map, draft: edFrom(map), onedit: (x: EdDraft) => (saved = x) } });
  flushSync();
  const q = (s: string) => document.body.querySelector<HTMLElement>(s);
  expect(q('[data-envc-add]')?.textContent).toBe('Add the environment');
  // R17-25 (RC69): the mode comes first, and the line above the primary says where the change goes
  expect(q('[data-envc-steps]')?.textContent).toContain('How long it lasts');
  expect(q('[data-envc-goes="persistent"]')?.textContent).toContain('as a platform-map change');
  const name = q('[data-envc-name]') as HTMLInputElement;
  name.value = 'staging'; name.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
  q('[data-envc-use="staging"]')!.click(); flushSync();
  expect(location.hash, 'no jump away').toBe(before);
  const put = q('[data-envc-useadd="staging"]') as HTMLButtonElement;
  expect(put.textContent).toBe('Add staging');
  put.click(); flushSync();
  expect(saved, 'nothing joins before a place is picked').toBeNull();
  const where = q('[data-envc-where]') as HTMLSelectElement;
  where.value = 'main|2'; where.dispatchEvent(new Event('change', { bubbles: true })); flushSync();
  (q('[data-envc-useadd="staging"]') as HTMLButtonElement).click(); flushSync();
  expect((saved as EdDraft | null)?.ladders[0].path.map((p) => p.toString())).toContain('staging');
});
