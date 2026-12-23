// Declare (#600 M15l services P3): one dialog for every inferred kind: the proposed fields, the server's plan, then the
// write the host allows (sign after a fresh login, or a draft).
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import Declare from './Declare.svelte';
import { ui } from '../ui.svelte.ts';
import { api } from '../../lib/api.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 6; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const set = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };
const draftHost = { write: { available: true }, signing: { mode: 'draft', reason: 'no signing login' } };

it('plans with the owner you choose, shows the plan, then saves a draft where the host cannot sign', async () => {
  const plan = vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ ...draftHost, plan: { service: 'stripe', version: '0.1.0', bundleRepo: 'oci://r/stripe', owner: 'billing', intentDigest: 'sha256:i', notes: ['claims stripe'] } } as never);
  const acc = vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ draft: true, tag: 'draft-1' } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'external:stripe', name: 'stripe', kind: 'external system', label: 'Take ownership' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-declare="external:stripe"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  expect(q('[data-declf="version"]'), 'an external system takes no version').toBeNull();
  set(q<HTMLInputElement>('[data-declf="owner"]')!, 'billing'); flushSync();
  q<HTMLButtonElement>('[data-declare-plan]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ serviceKey: 'external:stripe', owner: 'billing' });
  expect(q('.rows')!.textContent).toContain('Publish stripe 0.1.0 to oci://r/stripe, owned by billing');
  const go = q<HTMLButtonElement>('[data-declare-go]')!;
  expect(go.textContent).toBe('Save draft');
  go.click(); await settle();
  expect(acc).toHaveBeenCalledWith({ serviceKey: 'external:stripe', owner: 'billing', intentDigest: 'sha256:i', mode: 'draft' });
  expect(q('[role=status]')!.textContent).toContain('Saved draft-1');
});

it('accepts an inferred offering with its version and owner', async () => {
  const plan = vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ ...draftHost, refusal: { code: 'OfferingInvalid', message: 'no such offering' } } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'offering:s3', name: 's3', kind: 'offering', auto: true } }));
  await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  set(q<HTMLInputElement>('[data-declf="owner"]')!, 'data'); flushSync();
  q<HTMLButtonElement>('[data-declare-plan]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ serviceKey: 'offering:s3', offeringAcceptance: { version: '1.0.0', owner: 'data' } });
  // the refusal in words with its next step, never its code, which stays on data-code for tools (flow audit B6)
  expect(q('[role=alert]')!.textContent).toContain('No such offering.');
  expect(q('[role=alert]')!.textContent).not.toContain('OfferingInvalid');
  expect(q('[role=alert]')!.getAttribute('data-code')).toBe('OfferingInvalid');
});

it('where you may sign, still saves a draft for the owner instead, and withdraws the draft it supersedes', async () => {
  vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ write: { available: true }, signing: { mode: 'fresh-login' }, plan: { service: 'legacy-billing', version: '0.1.0', bundleRepo: 'oci://r/lb', intentDigest: 'sha256:i' } } as never);
  const acc = vi.spyOn(api, 'fleetDeclareAccept').mockImplementation(async (b) => ((b as { mode: string }).mode === 'draft' ? { draft: true, tag: 'draft-4' } : {}) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: 0, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'k8s:lb', name: 'legacy-billing', kind: 'service', accept: ['service.owner'], supersedes: { tag: 'draft-3', digest: 'sha256:d' }, auto: true } }));
  await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  // a service takes its fields on its page, so the dialog plans as it opens
  expect(q('[data-declf]')).toBeNull();
  expect(q('[data-declare-go]')!.textContent).toBe('Declare and sign');
  q<HTMLButtonElement>('[data-declare-draft]')!.click(); await settle();
  expect(acc.mock.calls.map((c) => c[0])).toEqual([
    { serviceKey: 'k8s:lb', accept: ['service.owner'], intentDigest: 'sha256:i', mode: 'draft' },
    { serviceKey: 'k8s:lb', intentDigest: 'sha256:i', mode: 'withdraw', fromDraft: { tag: 'draft-3', digest: 'sha256:d' } },
  ]);
  expect(q('[role=status]')!.textContent).toContain('Saved draft-4');
  expect(q('[role=status]')!.textContent).toContain('It supersedes draft-3, now withdrawn.');
});

// U31 (RC03), the class check: every publish outside ChangeFlow (a signed write) reviews in the drawer and ends on one
// result with its links, never a centred modal or a raw digest
import fs from 'fs';
import path from 'path';
describe('every publish reviews in the drawer', () => {
  it('a signed write opens a slide panel and links its result', () => {
    const app = path.join(__dirname, '..');
    const files = fs.readdirSync(app, { recursive: true }).map(String).filter((f) => /\.(svelte|ts)$/.test(f) && !/\.test\./.test(f));
    for (const f of files) {
      const src = fs.readFileSync(path.join(app, f), 'utf8');
      if (!src.includes('runSignedWrite(')) continue;
      expect(src, `${f}: the drawer`).toMatch(/openDialog\(\{[^}]*slide: true/);
      expect(src, `${f}: the result links the Audit log`).toContain('data-cf-audit');
    }
  }, 30_000);
});
