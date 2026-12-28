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
// a field check (the owner's entity rule, the version rule) answers after CHECK_MS, so settling waits it out once
const settle = async () => { await new Promise((r) => setTimeout(r, 260)); for (let i = 0; i < 30; i++) { await new Promise((r) => setTimeout(r)); await tick(); } flushSync(); };
const set = (el: HTMLInputElement, v: string) => { el.value = v; el.dispatchEvent(new Event('input', { bubbles: true })); };
const draftHost = { write: { available: true }, signing: { mode: 'draft', reason: 'no signing login' } };

it('plans with the owner you choose in the one Review and publish, then saves a draft where the host cannot sign', async () => {
  const plan = vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ ...draftHost, plan: { service: 'stripe', version: '0.1.0', bundleRepo: 'oci://r/stripe', owner: 'billing', intentDigest: 'sha256:i', notes: ['claims stripe'], contract: { text: 'service:\n  name: stripe\n' } } } as never);
  // R13-23 (RC50): the owner is picked from the team record
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'owner', key: 'team:billing', label: 'billing', services: 3 }, { kind: 'owner', key: 'team:payments', label: 'payments', services: 2 }] } as never);
  const acc = vi.spyOn(api, 'fleetDeclareAccept').mockResolvedValue({ draft: true, tag: 'draft-1', published: 'oci://r/stripe@sha256:d' } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'external:stripe', name: 'stripe', kind: 'external system', label: 'Take ownership' } }));
  flushSync();
  g.querySelector<HTMLButtonElement>('[data-declare="external:stripe"]')!.click(); await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  expect(q('[data-declf="version"]'), 'an external system takes no version').toBeNull();
  expect(q('header [aria-label="Close"]'), 'the heading carries its close control').not.toBeNull();
  set(q<HTMLInputElement>('[data-declf="owner"]')!, 'billing'); await settle();
  q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ serviceKey: 'external:stripe', owner: 'billing' });
  // the review is ChangeFlow's: the sentence, the plan's notes, Before you publish, Who publishes and the code
  expect(q('.cf-sents')!.textContent).toContain('Take ownership of stripe for team billing');
  expect(q('.cf-sents')!.textContent, 'it names what it publishes').toContain('Pacto publishes stripe 0.1.0');
  expect(q('[data-cf-note]')!.textContent).toContain('claims stripe');
  // R7-15: a claim never changes kind: the review says it stays an external system
  expect(q('.cf-sents')!.textContent).toContain('it stays an external system');
  expect(q('[data-cf-who]')!.textContent).toContain('saves a draft, since no signing login');
  expect(q('[data-cf-yaml]')!.textContent).toContain('name: stripe');
  q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
  expect(acc).toHaveBeenCalledWith({ serviceKey: 'external:stripe', owner: 'billing', intentDigest: 'sha256:i', mode: 'draft' });
  expect(q('[data-cf-result]')!.textContent).toContain('as a draft');
  expect(q('[data-cf-audit]')).not.toBeNull();
});

it('accepts an inferred offering with its version and owner, and words a refusal', async () => {
  const plan = vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ ...draftHost, refusal: { code: 'OfferingInvalid', message: 'no such offering' } } as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [{ kind: 'owner', key: 'team:data', label: 'data', services: 1 }] } as never);
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'offering:s3', name: 's3', kind: 'offering', auto: true } }));
  await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  set(q<HTMLInputElement>('[data-declf="owner"]')!, 'data'); await settle();
  q<HTMLButtonElement>('[data-cf-review]')!.click(); await settle();
  expect(plan).toHaveBeenCalledWith({ serviceKey: 'offering:s3', offeringAcceptance: { version: '1.0.0', owner: 'data' } });
  // the refusal in words with its next step, never its code, which stays on data-code for tools (flow audit B6)
  const li = q('[data-code="OfferingInvalid"]')!;
  expect(li.textContent).toContain('No such offering.');
  expect(li.textContent).not.toContain('OfferingInvalid');
});

it('an edited draft saves a new draft and withdraws the one it supersedes, with one publish button', async () => {
  vi.spyOn(api, 'fleetDeclare').mockResolvedValue({ write: { available: true }, signing: { mode: 'fresh-login' }, plan: { service: 'legacy-billing', version: '0.1.0', bundleRepo: 'oci://r/lb', intentDigest: 'sha256:i' } } as never);
  const acc = vi.spyOn(api, 'fleetDeclareAccept').mockImplementation(async (b) => ((b as { mode: string }).mode === 'draft' ? { draft: true, tag: 'draft-4', published: 'oci://r/lb@sha256:e' } : {}) as never);
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(Declare, { target: g, props: { serviceKey: 'k8s:lb', name: 'legacy-billing', kind: 'service', accept: ['service.owner'], supersedes: { tag: 'draft-3', digest: 'sha256:d' }, auto: true } }));
  await settle();
  const q = <T extends Element>(s: string) => document.querySelector<T>(`[role=dialog] ${s}`);
  // a service takes its fields on its page, so the drawer plans as it opens
  expect(q('[data-declf]')).toBeNull();
  expect(document.querySelectorAll('[role=dialog] [data-cf-publish]')).toHaveLength(1);
  q<HTMLButtonElement>('[data-cf-publish]')!.click(); await settle();
  expect(acc.mock.calls.map((c) => c[0])).toEqual([
    { serviceKey: 'k8s:lb', accept: ['service.owner'], intentDigest: 'sha256:i', mode: 'draft' },
    { serviceKey: 'k8s:lb', intentDigest: 'sha256:i', mode: 'withdraw', fromDraft: { tag: 'draft-3', digest: 'sha256:d' } },
  ]);
  expect(q('[data-cf-result]')!.textContent).toContain('as a draft');
  expect(q('[data-cf-note-result]')!.textContent).toContain('It supersedes draft-3, now withdrawn.');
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
