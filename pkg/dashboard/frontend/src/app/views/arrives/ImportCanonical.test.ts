// Import an interface or an adapter plans the copy by digest through the kernel and publishes the plan you reviewed by
// its intent digest; a refusal shows its code and publishes nothing (#600 M15b).
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import ImportCanonical from './ImportCanonical.svelte';
import '../../data/freshSignIn.ts'; // loaded already, as after the first publish
import { ui } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const set = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); flushSync(); };
// the reference is judged by the server's ociRef rule (POST /api/field-check) after CHECK_MS
const checked = async () => { await checksIdle(); await settle(); };
const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`)!;
const mountIt = () => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(ImportCanonical, { target: g, props: { kind: 'adapter', iface: 'postgresql' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-icopen]')!.click();
};

it('plans the import by reference and publishes the reviewed plan by its intent digest', async () => {
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'adapter', declarations: 'service:\n  name: aws-rds\n', intentDigest: 'sha256:i', refusals: [] } as never);
  const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'r/aws-rds:1.0.0', draft: false } as never);
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'aws-rds', ref: 'r/aws-rds:1.0.0' }] } as never); // the list reads it back
  mountIt(); await settle();
  expect(q<HTMLButtonElement>('[data-cf-review]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-icref]'), 'ghcr.io/acme/adapters/postgresql/aws-rds@sha256:bb');
  set(q<HTMLInputElement>('[data-icname]'), 'aws-rds'); await checked();
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(plan).toHaveBeenCalledWith({ kind: 'adapter', name: 'aws-rds', start: { import: 'ghcr.io/acme/adapters/postgresql/aws-rds@sha256:bb' } });
  expect(q('[data-cf-yaml]').textContent).toContain('name: aws-rds');
  expect(q('[data-cf-publish]').textContent).toBe('Publish adapter aws-rds');
  q<HTMLButtonElement>('[data-cf-publish]').click(); await settle();
  await vi.waitFor(() => expect(pub).toHaveBeenCalled());
  expect(pub).toHaveBeenCalledWith({ kind: 'adapter', name: 'aws-rds', start: { import: 'ghcr.io/acme/adapters/postgresql/aws-rds@sha256:bb' }, intentDigest: 'sha256:i' });
  // the one write path (data/write.ts) reads the publish back before the page says it
  await vi.waitFor(() => expect(q('[data-cf-result]').textContent).toContain('aws-rds is imported into your registry.'));
});

it('shows a refusal with its code and offers nothing to publish', async () => {
  vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'adapter', refusals: [{ code: 'BlockSignatureUnverified', message: 'nobody you trust signed it', path: 'start' }] } as never);
  mountIt(); await settle();
  set(q<HTMLInputElement>('[data-icref]'), 'ghcr.io/x/y@sha256:cc'); await checked();
  q<HTMLButtonElement>('[data-cf-review]').click(); await settle();
  expect(q('[data-tri="Problem"]').getAttribute('data-code')).toBe('BlockSignatureUnverified');
  expect(q('[data-tri="Problem"]').textContent, 'in words, never the code (flow audit B6)').not.toContain('BlockSignatureUnverified');
  expect(q('[data-tri="Problem"]').textContent).toMatch(/nobody you trust signed it/i);
  expect(q<HTMLButtonElement>('[data-cf-publish]').disabled).toBe(true);
});

it('says beside the field that a value names no OCI reference, and plans nothing (R15-forms: the server\'s ociRef rule)', async () => {
  const plan = vi.spyOn(api, 'blockPlan');
  const check = vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.rule === 'ociRef' && !b.value.includes('/') ? [{ code: 'ArgumentInvalid', path: b.path ?? 'value', message: `an OCI reference of the adapter names its registry and repository, such as ghcr.io/acme/adapters/postgresql@sha256:…, not "${b.value}"` }] : [] }) as never);
  mountIt(); await settle();
  set(q<HTMLInputElement>('[data-icref]'), 'walk-x'); await checked();
  expect(check).toHaveBeenLastCalledWith(expect.objectContaining({ rule: 'ociRef', what: 'the adapter', value: 'walk-x', path: 'ref' }));
  expect(q('[data-icref-err]').textContent).toContain('registry and repository');
  expect(q('[data-icref-err]').getAttribute('data-code')).toBe('ArgumentInvalid');
  expect(q<HTMLButtonElement>('[data-cf-review]').disabled).toBe(true);
  set(q<HTMLInputElement>('[data-icref]'), 'localhost:5000/adapters/x:1.0.0'); await checked();
  expect(document.querySelector('[role=dialog] [data-icref-err]')).toBeNull();
  expect(q<HTMLButtonElement>('[data-cf-review]').disabled).toBe(false);
  expect(plan).not.toHaveBeenCalled();
});
