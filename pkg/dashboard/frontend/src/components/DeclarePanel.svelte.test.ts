/**
 * The Declare panel (513-S6): asks for the plan only once open; signs through a fresh
 * login whose URL holds only the ticket; back from it shows the whole plan and
 * publishes on a click; without a signing login saves a draft; a draft is accepted
 * only after its own plan is loaded; refusals and the command always show.
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const { planFn, acceptFn, entitiesFn } = vi.hoisted(() => ({ planFn: vi.fn(), acceptFn: vi.fn(), entitiesFn: vi.fn() }));
vi.mock('../lib/api.ts', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/api.ts')>();
  return { ...actual, api: { fleetDeclare: (...a: unknown[]) => planFn(...a), fleetDeclareAccept: (...a: unknown[]) => acceptFn(...a), fleetEntities: (...a: unknown[]) => entitiesFn(...a) } };
});
// @ts-expect-error — Svelte component has no declaration file
import DeclarePanel from './DeclarePanel.svelte';
import { ApiError } from '../lib/api.ts';

const KEY = 'default/k8s:shop/Deployment/cart';
const LONG_ID = 'ana.maria.long-identity-name@a-very-long-identity-provider-domain.example.com';
const COMMAND = 'pacto block plan service --start workload:cart --namespace shop --registry ghcr.io/acme --intent sha256:i1';

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- test fixture
function answer(patch: Record<string, any> = {}, planPatch: Record<string, any> = {}): Record<string, any> {
  return {
    plan: {
      service: 'cart', version: '0.1.0', bundleRepo: 'ghcr.io/acme/cart', state: 'draft', inferredFrom: KEY, deploy: 'none',
      ranges: [{ dependency: 'ledger', compatibility: 'unknown', proposed: '^2.3.0', observed: '2.3.1' }, { dependency: 'audit', compatibility: 'unknown' }],
      signer: { class: 'agent', source: 'none' }, intentDigest: 'sha256:i1',
      contract: { text: 'pactoVersion: "2.5"\nservice:\n  name: cart\n' }, record: { text: 'inferredFrom: cart\n' }, ...planPatch,
    },
    signing: { mode: 'none', reason: 'run the command in your terminal to sign' }, write: { available: true }, command: COMMAND, ...patch,
  };
}
const DRAFTS = [
  { tag: 'draft-2', digest: 'sha256:' + 'd'.repeat(64), state: 'draft', asker: { class: 'agent' }, onBehalfOf: 'ana', requested: ['audit ^1.4.0'], signed: false },
  { tag: 'draft-1', state: 'unreadable', asker: {}, signed: false, reason: 'not a bundle' },
];
const FRESH = { signing: { mode: 'fresh-login', identity: LONG_ID }, signTicket: 'tk1' };

let target: HTMLElement;
let comp: ReturnType<typeof mount> | null = null;
beforeEach(() => { planFn.mockReset(); acceptFn.mockReset(); entitiesFn.mockReset(); entitiesFn.mockResolvedValue({ entities: [] }); sessionStorage.clear(); target = document.createElement('div'); document.body.appendChild(target); });
afterEach(() => { if (comp) { unmount(comp); comp = null; } target.remove(); });

const text = (el: Element | null) => (el?.textContent ?? '').replace(/\s+/g, ' ').trim();
const q = (s: string) => target.querySelector(s);
async function render(props: Record<string, unknown> = {}) {
  comp = mount(DeclarePanel, { target, props: { serviceKey: KEY, open: true, ...props } });
  flushSync();
  await vi.waitFor(() => expect(q('[data-testid="declare"] dl, [role="alert"]')).toBeTruthy());
  flushSync();
}
const button = (label: string) => Array.from(target.querySelectorAll('button')).find((b) => text(b).startsWith(label)) as HTMLButtonElement;

// Publish confirms its plan, then holds the request for the ten-second undo window.
async function publish(version = '0.1.0') {
  vi.useFakeTimers();
  try {
    button(`Publish ${version}`).click();
    flushSync();
    (document.querySelector('[data-testid="confirm-go"]') as HTMLButtonElement).click();
    flushSync();
    vi.advanceTimersByTime(10_000);
  } finally {
    vi.useRealTimers();
  }
}

describe('DeclarePanel', () => {
  it('asks for nothing while closed and plans once opened', async () => {
    planFn.mockResolvedValue(answer());
    const props = $state({ serviceKey: KEY, open: false });
    comp = mount(DeclarePanel, { target, props });
    flushSync();
    expect(planFn).not.toHaveBeenCalled();
    props.open = true;
    flushSync();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledTimes(1));
    expect(planFn).toHaveBeenCalledWith({ serviceKey: KEY, intentDigest: undefined, fromDraft: undefined });
  });

  it('a host that signs in itself keeps the tab and comes back to the panel', async () => {
    const hook = vi.fn();
    (window as unknown as { __pactoSignIn?: unknown }).__pactoSignIn = hook;
    try {
      planFn.mockResolvedValue(answer(FRESH));
      await render();
      const click = new MouseEvent('click', { bubbles: true, cancelable: true });
      q('[data-testid="declare-sign"]')!.dispatchEvent(click);
      expect(click.defaultPrevented).toBe(true);
      expect(hook).toHaveBeenCalledWith('#/fleet/services/default%2Fk8s%3Ashop%2FDeployment%2Fcart?declare=1&signed=sha256%3Ai1', true);
    } finally {
      delete (window as unknown as { __pactoSignIn?: unknown }).__pactoSignIn;
    }
  });

  it('with a signing login shows Sign, whose URL holds the ticket and never an accept list', async () => {
    planFn.mockResolvedValue(answer(FRESH));
    await render();
    const sign = q('[data-testid="declare-sign"]') as HTMLAnchorElement;
    expect(text(sign)).toBe(`Sign as ${LONG_ID}`);
    expect(sign.querySelector('bdi')?.textContent).toBe(LONG_ID);
    const href = sign.getAttribute('href') ?? '';
    expect(href).toContain('ticket=tk1');
    expect(href).not.toContain('accept');
    expect(decodeURIComponent(decodeURIComponent(href))).toContain('signed=sha256:i1');
    expect(text(q('[data-testid="declare-signer"]'))).toContain(`You, ${LONG_ID}, after you sign in again`);
  });

  it('back from the signing login re-renders the whole plan from the answer and publishes on a click', async () => {
    planFn.mockResolvedValue(answer({ ...FRESH, signedIn: true }, { ranges: [{ dependency: 'ledger', compatibility: '^2.3.0', proposed: '^2.3.0', accepted: true }], state: 'declared' }));
    acceptFn.mockResolvedValue({ published: 'ghcr.io/acme/cart@sha256:p', tag: '0.1.0', signed: true });
    await render({ signed: 'sha256:i1' });
    expect(planFn).toHaveBeenCalledWith({ serviceKey: KEY, intentDigest: 'sha256:i1', fromDraft: undefined });
    expect(text(q('[data-testid="declare-signed-return"]'))).toBe(`Signed in again as ${LONG_ID}.`);
    expect((q('input[aria-label="Accept ledger range"]') as HTMLInputElement).checked).toBe(true);
    expect(q('[data-testid="declare-sign"]')).toBeNull();
    expect(acceptFn).not.toHaveBeenCalled();
    await publish();
    await vi.waitFor(() => expect(q('[data-testid="declare-result"]')).toBeTruthy());
    expect(acceptFn).toHaveBeenCalledWith({ serviceKey: KEY, accept: ['ledger'], intentDigest: 'sha256:i1', mode: 'sign', fromDraft: undefined });
    expect(text(q('[data-testid="declare-result"]'))).toBe(`Published 0.1.0, signed by you as ${LONG_ID}.`);
    // A published version leaves nothing to sign or save.
    expect(q('[data-testid="declare-sign"]')).toBeNull();
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    expect(button('Publish 0.1.0')).toBeUndefined();
  });

  it('back from an expired or used signing login says so and offers Sign again, not Publish', async () => {
    planFn.mockResolvedValue(answer(FRESH));
    await render({ signed: 'sha256:i1' });
    expect(text(q('[data-testid="declare-moved"]'))).toBe('Your signing login expired or was used: check your ranges and sign again');
    expect(q('[data-testid="declare-signed-return"]')).toBeNull();
    expect(q('[data-testid="declare-sign"]')).toBeTruthy();
  });

  it('a refused publish brings the Sign link back', async () => {
    planFn.mockResolvedValue(answer({ ...FRESH, signedIn: true }));
    acceptFn.mockResolvedValue({ refusal: { code: 'SignerNotAllowed', message: 'sign in again to sign' } });
    await render({ signed: 'sha256:i1' });
    await publish();
    await vi.waitFor(() => expect(q('[data-testid="refusal"]')).toBeTruthy());
    expect(q('[data-testid="declare-sign"]')).toBeTruthy();
  });

  it('says the plan moved when the signing login came back for another intent', async () => {
    planFn.mockResolvedValue(answer({ ...FRESH, signedIn: true }));
    await render({ signed: 'sha256:other' });
    expect(text(q('[data-testid="declare-moved"]'))).toBe('The plan changed while you signed in, so sign again');
    expect(q('[data-testid="declare-sign"]')).toBeTruthy();
  });

  it('without a signing login shows Save draft and the command, no Sign, and saving lists the draft', async () => {
    planFn.mockResolvedValueOnce(answer()).mockResolvedValueOnce(answer({ drafts: [{ ...DRAFTS[0], tag: 'draft-3' }], draftsTotal: 1 }));
    acceptFn.mockResolvedValue({ tag: 'draft-3', draft: true, published: 'ghcr.io/acme/cart@sha256:d', command: 'pacto block plan service --start workload:cart --registry ghcr.io/acme --from-draft draft-3' });
    await render();
    expect(q('[data-testid="declare-sign"]')).toBeNull();
    expect(text(q('[data-testid="declare-signer"]'))).toBe('You do not sign here: run the command in your terminal to sign');
    expect(text(q('[data-testid="declare-command"]'))).toContain(COMMAND);
    button('Save draft').click();
    await vi.waitFor(() => expect(q('[data-testid="declare-draft"]')).toBeTruthy());
    expect(acceptFn).toHaveBeenCalledWith({ serviceKey: KEY, accept: [], intentDigest: 'sha256:i1', mode: 'draft', fromDraft: undefined });
    expect(text(q('[data-testid="declare-result"]'))).toContain('Saved draft-3.');
    expect(text(q('[data-testid="declare-accept-command"]'))).toContain('pacto block plan service --start workload:cart --registry ghcr.io/acme --from-draft draft-3');
  });

  it('shows the pull request command from your machine only when the answer carries one', async () => {
    const PR = 'pacto block plan service --start workload:cart --namespace shop --registry ghcr.io/acme --pr';
    planFn.mockResolvedValue(answer({ prCli: PR }));
    await render();
    const line = q('[data-testid="declare-pr-cli"]');
    expect(text(line)).toContain('Open a pull request with your own Git token from your machine:');
    expect(text(line)).toContain(PR);
    expect(line?.querySelector('button[aria-label^="Copy pull request command: "]')).toBeTruthy();
    unmount(comp!); comp = null;
    planFn.mockResolvedValue(answer());
    await render();
    expect(q('[data-testid="declare-pr-cli"]')).toBeNull();
  });

  it('with no write shows the reason and no Save draft', async () => {
    planFn.mockResolvedValue(answer({ ...FRESH, write: { available: false, reason: 'the installation gave the dashboard no push credential: run the command' } }));
    await render();
    expect(text(q('[data-testid="declare-no-write"]'))).toBe('the installation gave the dashboard no push credential: run the command');
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    expect(q('[data-testid="declare-sign"]')).toBeNull();
    expect(text(q('[data-testid="declare-command"]'))).toContain(COMMAND);
    // Signing is never promised where nothing can be signed.
    expect(text(q('[data-testid="declare-signer"]'))).not.toContain('after you sign in again');
  });

  it('says how complete the cluster read is', async () => {
    planFn.mockResolvedValue(answer({}, { clusterAsOf: '2026-11-20T10:00:00Z', coverage: [{ source: 'services', state: 'partial', reason: 'forbidden' }, { source: 'pods', state: 'complete' }],
      hidden: { services: 2 }, skipped: [{ tag: '1.0.0', why: 'unsigned' }] }));
    await render();
    expect(text(q('[data-testid="declare-completeness"]'))).toBe('Cluster read as of 2026-11-20T10:00:00Z: partial (services: forbidden); 2 called services you may not read are not listed; 1 published version was not taken as the baseline (1.0.0)');
  });

  it('a busy control stays focused and does nothing', async () => {
    let release: (v: unknown) => void = () => {};
    planFn.mockResolvedValueOnce(answer()).mockReturnValueOnce(new Promise((r) => { release = r; }));
    await render();
    const ledger = q('input[aria-label="Accept ledger range"]') as HTMLInputElement;
    ledger.focus();
    ledger.click();
    flushSync();
    expect(ledger.disabled).toBe(false);
    expect(ledger.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(ledger);
    ledger.click();
    expect(planFn).toHaveBeenCalledTimes(2);
    expect(button('Save draft').disabled).toBe(false);
    button('Save draft').click();
    expect(acceptFn).not.toHaveBeenCalled();
    release(answer());
  });

  it('the whole range label toggles its checkbox', async () => {
    planFn.mockResolvedValue(answer());
    await render();
    const label = q('[data-testid="declare-ranges"] label.fpf-control') as HTMLLabelElement;
    expect(label.querySelector('input[aria-label="Accept ledger range"]')).toBeTruthy();
    (label.querySelector('bdi') as HTMLElement).click();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledTimes(2));
  });

  it('replans when a range is checked, one mark per range row and none on the command', async () => {
    planFn.mockResolvedValueOnce(answer()).mockResolvedValueOnce(answer({}, {
      ranges: [{ dependency: 'ledger', compatibility: '^2.3.0', proposed: '^2.3.0', accepted: true }, { dependency: 'audit', compatibility: 'unknown' }], intentDigest: 'sha256:i2' }));
    await render();
    const rows = Array.from(target.querySelectorAll('[data-testid="declare-ranges"] .fpf-row'));
    expect(rows).toHaveLength(2);
    expect(rows.map((r) => r.querySelectorAll('.prov-mark').length)).toEqual([1, 1]);
    expect(q('[data-testid="declare-command"] .prov-mark')).toBeNull();
    expect(rows[0].classList.contains('fpf-inferred')).toBe(true);
    expect(text(rows[0])).toContain('keep unknown (proposed ^2.3.0)');
    const audit = q('input[aria-label="Accept audit range"]') as HTMLInputElement;
    expect(audit.disabled).toBe(true);
    const ledger = q('input[aria-label="Accept ledger range"]') as HTMLInputElement;
    ledger.click();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledTimes(2));
    expect(planFn).toHaveBeenLastCalledWith({ serviceKey: KEY, accept: ['ledger'], fromDraft: undefined });
    await vi.waitFor(() => expect(target.querySelector('[data-testid="declare-ranges"] .fpf-row')?.classList.contains('fpf-inferred')).toBe(false));
  });

  it('lists the drafts, an unsigned proposer as asserted, and accepts one only after loading its plan', async () => {
    const draftPlan = answer(FRESH, { intentDigest: 'sha256:dp', unbacked: ['owner set to ana'], state: 'declared' });
    planFn.mockResolvedValueOnce(answer({ ...FRESH, drafts: DRAFTS, draftsTotal: 2 })).mockResolvedValueOnce(draftPlan);
    await render();
    const rows = Array.from(target.querySelectorAll('[data-testid="declare-draft"]'));
    expect(rows.map((r) => text(r.querySelector('.dp-draft')))).toEqual(['draft-2 by an agent for ana, requests audit ^1.4.0', 'draft-1 is unreadable: not a bundle']);
    expect(rows[1].querySelector('.prov-mark')).toBeNull();
    expect(rows[0].querySelector('.prov-mark .prov-tip')?.textContent).toBe('Asserted by the proposer, unsigned: nobody proved ana asked for it');
    expect(rows[1].querySelector('button')).toBeNull();
    (rows[0].querySelector('button[aria-label="Accept draft-2"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(q('[data-testid="declare-unbacked"]')).toBeTruthy());
    expect(planFn).toHaveBeenLastCalledWith({ serviceKey: KEY, fromDraft: { tag: 'draft-2', digest: DRAFTS[0].digest } });
    expect(acceptFn).not.toHaveBeenCalled();
    expect(text(q('[data-testid="declare-draft-plan"]'))).toContain('Accepting draft-2.');
    // What nothing backs comes before Sign, and Sign carries the draft over the login.
    const unbacked = q('[data-testid="declare-unbacked"]') as HTMLElement;
    const sign = q('[data-testid="declare-sign"]') as HTMLAnchorElement;
    expect(unbacked.compareDocumentPosition(sign) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(text(unbacked)).toContain('owner set to ana');
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    // The draft's ranges stay acceptable: a tick replans the draft with it.
    expect((q('input[aria-label="Accept ledger range"]') as HTMLInputElement).disabled).toBe(false);
    sign.addEventListener('click', (e) => e.preventDefault());
    sign.click();
    expect(JSON.parse(sessionStorage.getItem('pacto-declare-draft:sha256:dp') ?? '')).toEqual({ tag: 'draft-2', digest: DRAFTS[0].digest });
  });

  it('back from signing a draft posts fromDraft with that plan digest', async () => {
    const from = { tag: 'draft-2', digest: DRAFTS[0].digest };
    sessionStorage.setItem('pacto-declare-draft:sha256:dp', JSON.stringify(from));
    planFn.mockResolvedValue(answer({ ...FRESH, signedIn: true }, { intentDigest: 'sha256:dp', state: 'declared' }));
    acceptFn.mockResolvedValue({ tag: '0.1.0', signed: true, published: 'r@sha256:x' });
    await render({ signed: 'sha256:dp' });
    expect(planFn).toHaveBeenCalledWith({ serviceKey: KEY, intentDigest: 'sha256:dp', fromDraft: from });
    await publish();
    await vi.waitFor(() => expect(acceptFn).toHaveBeenCalled());
    expect(acceptFn).toHaveBeenCalledWith({ serviceKey: KEY, accept: [], intentDigest: 'sha256:dp', mode: 'sign', fromDraft: from });
    await vi.waitFor(() => expect(sessionStorage.getItem('pacto-declare-draft:sha256:dp')).toBeNull());
  });

  it('shows a refusal with its code and command, and a stale plan says what moved', async () => {
    planFn.mockResolvedValue(answer());
    acceptFn.mockResolvedValueOnce({ refusal: { code: 'NotAllowed', message: 'ghcr.io/acme/cart belongs to other/cart', command: 'pacto block plan service --start workload:cart --namespace shop' } })
      .mockResolvedValueOnce({ refusal: { code: 'PlanStale', message: 'moved' }, plan: answer({}, { version: '0.2.0', intentDigest: 'sha256:i3' }) });
    await render();
    button('Save draft').click();
    await vi.waitFor(() => expect(q('[data-testid="refusal"]')).toBeTruthy());
    expect(q('[data-testid="refusal"]')?.getAttribute('data-code')).toBe('NotAllowed');
    expect(text(q('[data-testid="refusal"]'))).toContain('ghcr.io/acme/cart belongs to other/cart');
    expect(text(target)).toContain('pacto block plan service --start workload:cart --namespace shop');
    button('Save draft').click();
    await vi.waitFor(() => expect(q('[data-testid="declare-moved"]')).toBeTruthy());
    expect(text(q('[data-testid="declare-moved"]'))).toBe('The plan changed since you read it: the version (0.1.0 to 0.2.0) moved. Read it again');
    expect(q('[data-testid="refusal"]')).toBeNull();
  });

  it('shows a refused plan and a failed request', async () => {
    planFn.mockResolvedValueOnce(answer({ plan: undefined, refusal: { code: 'WorkloadNotFound', message: 'no workload cart in shop' } }));
    await render();
    expect(text(q('[data-testid="refusal"]'))).toContain('no workload cart in shop');
    expect(text(q('[data-testid="declare-command"]'))).toContain(COMMAND);
    unmount(comp!); comp = null; target.innerHTML = '';
    planFn.mockRejectedValueOnce(new ApiError(403, 'sign in to declare', 'IdentityRequired'));
    await render();
    expect(q('[data-testid="refusal"]')?.getAttribute('data-code')).toBe('IdentityRequired');
    unmount(comp!); comp = null; target.innerHTML = '';
    acceptFn.mockRejectedValueOnce(new ApiError(403, 'you may not update cart', 'ReviewFailed'));
    planFn.mockResolvedValueOnce(answer());
    await render();
    button('Save draft').click();
    await vi.waitFor(() => expect(q('[data-testid="refusal"]')?.getAttribute('data-code')).toBe('ReviewFailed'));
  });

  it('keeps the files collapsed in focusable, labelled boxes and notes a truncated one', async () => {
    planFn.mockResolvedValue(answer({}, { contract: { text: 'x'.repeat(10), truncated: true }, notes: ['a note'], policyNote: 'owner policy', owner: 'team-a', unchanged: '' }));
    await render();
    for (const [id, label] of [['declare-contract', 'pacto.yaml'], ['declare-record', 'pacto.inferred.yaml']]) {
      const fold = q(`[data-testid="${id}"]`) as HTMLDetailsElement;
      expect(fold.open).toBe(false);
      const pre = fold.querySelector('pre') as HTMLElement;
      expect(pre.getAttribute('tabindex')).toBe('0');
      expect(pre.getAttribute('aria-label')).toBe(label);
      expect(pre.closest('bdi')).toBeNull();
    }
    expect(text(q('[data-testid="declare-contract"]'))).toContain('Showing the first 64 KiB.');
    expect(text(target)).toContain('a note');
    expect(text(target)).toContain('owner policy');
    expect(text(target)).toContain('team-a');
  });

  it('writes nothing for an unchanged plan and goes back from a draft plan', async () => {
    planFn.mockResolvedValueOnce(answer({ drafts: DRAFTS, draftsTotal: 25 }, { unchanged: '0.1.0' }))
      .mockResolvedValueOnce(answer({}, { unbackedUnchecked: 'the baseline is unreadable' }))
      .mockResolvedValueOnce(answer());
    await render();
    expect(text(target)).toContain('nothing changed since 0.1.0, so nothing is written');
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    expect(text(q('[data-testid="declare-drafts"]'))).toContain('23 more');
    (q('[data-testid="declare-draft"] button[aria-label="Accept draft-2"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledTimes(2));
    await vi.waitFor(() => expect(text(q('[data-testid="declare-unbacked"]'))).toContain('the baseline is unreadable'));
    button('Back to a new declaration').click();
    await vi.waitFor(() => expect(q('[data-testid="declare-draft-plan"]')).toBeNull());
    expect(planFn).toHaveBeenLastCalledWith({ serviceKey: KEY, accept: [] });
  });
});

describe('DeclarePanel template', () => {
  it('renders a template plan with its notes and no cluster section or deploy row', async () => {
    const notes = ['drafted from template:default/springboot-service in Catalog (catalog.acme.io)', 'the golden path holds the contract only'];
    planFn.mockResolvedValue(answer({}, { service: 'springboot-service', inferredFrom: undefined, deploy: undefined, ranges: [], notes }));
    await render({ serviceKey: 'template:default/springboot-service' });
    expect(planFn).toHaveBeenCalledWith(expect.objectContaining({ serviceKey: 'template:default/springboot-service' }));
    for (const n of notes) expect(text(q('[data-testid="declare"]'))).toContain(n);
    expect(text(q('.dp-facts'))).not.toContain('Deploy');
    expect(q('[data-testid="declare-ranges"]')).toBeNull();
    expect(q('[data-testid="declare-completeness"]')).toBeNull();
    acceptFn.mockResolvedValue({ draft: true, tag: 'draft-1' });
    planFn.mockResolvedValue(answer({}, { deploy: undefined, ranges: [], notes }));
    button('Save draft').click();
    await vi.waitFor(() => expect(text(q('[data-testid="declare-result"]'))).toContain('update pactos in the installation namespace'));
  });
});

describe('DeclarePanel claim', () => {
  const CLAIM = 'external:stripe';
  const claimAnswer = (patch: Record<string, unknown> = {}) => answer({ command: 'pacto block plan service --start external:stripe --owner team-platform --registry ghcr.io/acme --intent sha256:i1', ...patch },
    { service: 'stripe', bundleRepo: 'ghcr.io/acme/stripe', inferredFrom: CLAIM, ranges: [], owner: 'team:team-platform' });
  async function open(props: Record<string, unknown> = {}) {
    comp = mount(DeclarePanel, { target, props: { serviceKey: CLAIM, open: true, ...props } });
    flushSync();
    await vi.waitFor(() => expect(q('[data-testid="claim-fields"]')).toBeTruthy());
  }
  const type = (testid: string, v: string) => {
    const el = q(`[data-testid="${testid}"]`) as HTMLInputElement;
    el.value = v;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    flushSync();
  };
  const submit = () => { (q('[data-testid="claim-fields"]') as HTMLFormElement).requestSubmit(); flushSync(); };

  it('plans nothing until the owner is named, then posts owner and name', async () => {
    planFn.mockResolvedValue(claimAnswer());
    await open();
    expect(planFn).not.toHaveBeenCalled();
    submit();
    expect(planFn).not.toHaveBeenCalled();
    expect(text(q('#dp-claim-error'))).toBe('Name the team that owns it');
    type('claim-owner', 'team-platform');
    type('claim-name', 'Bad Name');
    submit();
    expect(planFn).not.toHaveBeenCalled();
    expect(text(q('#dp-claim-error'))).toMatch(/^A service name uses/);
    type('claim-name', 'payments-stripe');
    submit();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledWith({ serviceKey: CLAIM, owner: 'team-platform', name: 'payments-stripe', fromDraft: undefined }));
    await vi.waitFor(() => expect(q('[data-testid="declare-signer"]')).toBeTruthy());
    expect(q('[data-testid="declare-ranges"]')).toBeNull();
  });

  it('marks only the name invalid when the name is the bad field, and ties the error to both inputs', async () => {
    planFn.mockResolvedValue(claimAnswer());
    await open();
    type('claim-owner', 'team-a');
    type('claim-name', 'Stripe_X');
    submit();
    expect(planFn).not.toHaveBeenCalled();
    const ownerEl = q('[data-testid="claim-owner"]') as HTMLInputElement;
    const nameEl = q('[data-testid="claim-name"]') as HTMLInputElement;
    expect(nameEl.getAttribute('aria-invalid')).toBe('true');
    expect(ownerEl.getAttribute('aria-invalid')).toBeNull();
    expect(nameEl.getAttribute('aria-describedby')).toBe('dp-claim-error');
    expect(ownerEl.getAttribute('aria-describedby')).toBe('dp-claim-error');
    type('claim-owner', '');
    expect(ownerEl.getAttribute('aria-invalid')).toBe('true');
    expect(nameEl.getAttribute('aria-invalid')).toBeNull();
  });

  it('says why no draft is saved when nothing else on the row acts', async () => {
    planFn.mockResolvedValue(claimAnswer({ signing: { mode: 'none', reason: 'you signed in with a token' }, noDraft: 'a shared dashboard claims only with your own signature' }));
    await open();
    type('claim-owner', 'team-platform');
    submit();
    await vi.waitFor(() => expect(q('[data-testid="declare-signer"]')).toBeTruthy());
    expect(text(q('[data-testid="declare-no-draft"]'))).toBe('a shared dashboard claims only with your own signature');
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
  });

  it('prefills the claimed name and offers only signing on a host that saves no claim draft', async () => {
    planFn.mockResolvedValue(claimAnswer({ ...FRESH, noDraft: 'a shared dashboard claims only with your own signature' }));
    await open({ claimedName: 'payments-stripe' });
    expect((q('[data-testid="claim-name"]') as HTMLInputElement).value).toBe('payments-stripe');
    type('claim-owner', 'team-platform');
    submit();
    await vi.waitFor(() => expect(q('[data-testid="declare-sign"]')).toBeTruthy());
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    expect(q('[data-testid="declare-no-draft"]')).toBeNull();
    (q('[data-testid="declare-sign"]') as HTMLAnchorElement).click();
    expect(JSON.parse(sessionStorage.getItem('pacto-claim:sha256:i1') ?? 'null')).toEqual({ owner: 'team-platform', name: 'payments-stripe' });
  });

  it('back from the signing login plans with the kept owner and name and posts them on publish', async () => {
    sessionStorage.setItem('pacto-claim:sha256:i1', JSON.stringify({ owner: 'team-platform', name: '' }));
    planFn.mockResolvedValue(claimAnswer({ ...FRESH, signedIn: true }));
    acceptFn.mockResolvedValue({ tag: '0.1.0', signed: true });
    await open({ signed: 'sha256:i1' });
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledWith({ serviceKey: CLAIM, owner: 'team-platform', name: undefined, intentDigest: 'sha256:i1', fromDraft: undefined }));
    await vi.waitFor(() => expect(button('Publish 0.1.0')).toBeTruthy());
    await publish();
    await vi.waitFor(() => expect(acceptFn).toHaveBeenCalledWith({ serviceKey: CLAIM, owner: 'team-platform', name: undefined, accept: [], intentDigest: 'sha256:i1', mode: 'sign', fromDraft: undefined }));
    await vi.waitFor(() => expect(sessionStorage.getItem('pacto-claim:sha256:i1')).toBeNull());
  });

  it('external claim shows Offering field', async () => {
    entitiesFn.mockResolvedValue({ entities: [{ kind: 'offering', key: 'postgresql', label: 'postgresql', owner: 'team-platform' }, { kind: 'offering', key: 'kafka', label: 'kafka' }] });
    planFn.mockResolvedValue(claimAnswer());
    await open();
    const field = q('[data-testid="claim-offering"]') as HTMLInputElement;
    expect(field).toBeTruthy();
    // A combobox of the fleet's offerings that also takes a new name.
    await vi.waitFor(() => expect(entitiesFn).toHaveBeenCalledWith(expect.objectContaining({ kinds: ['offering'] })));
    await vi.waitFor(() => {
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
      flushSync();
      expect([...target.querySelectorAll('[role="option"]')].map((o) => (o as HTMLElement).dataset.value)).toEqual(['postgresql', 'kafka']);
    });
    type('claim-owner', 'team-shop');
    type('claim-offering', 'Bad Slug');
    submit();
    expect(planFn).not.toHaveBeenCalled();
    expect(text(q('#dp-claim-error'))).toMatch(/^An offering uses/);
    expect(field.getAttribute('aria-invalid')).toBe('true');
    // Another team's offering: the claim becomes a draft for that team's approver.
    type('claim-offering', 'postgresql');
    expect(text(q('[data-testid="claim-offering-draft"]'))).toBe('team-platform provides postgresql, so the claim is saved as a draft that a person of team-platform accepts.');
    type('claim-owner', 'team-platform');
    expect(q('[data-testid="claim-offering-draft"]')).toBeNull();
    submit();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledWith(expect.objectContaining({ serviceKey: CLAIM, owner: 'team-platform', offering: 'postgresql' })));
  });

  it('service declare panel shows no Offering field', async () => {
    planFn.mockResolvedValue(answer());
    await render();
    expect(q('[data-testid="claim-offering"]')).toBeNull();
    expect(entitiesFn).not.toHaveBeenCalled();
  });

  it('renders a ClaimRepositoryInferred refusal with its command', async () => {
    planFn.mockResolvedValue({ signing: { mode: 'none' }, write: { available: true }, command: 'pacto block plan service/pacto-inferred --start external:stripe --owner team-platform --registry ghcr.io/acme',
      refusal: { code: 'ClaimRepositoryInferred', message: 'ghcr.io/acme/pacto-inferred is where Pacto publishes inferred contracts', command: 'pacto block plan service --start external:stripe --owner team-platform --registry ghcr.io/acme' } });
    await open();
    type('claim-owner', 'team-platform');
    submit();
    await vi.waitFor(() => expect(text(q('[role="alert"]'))).toContain('where Pacto publishes inferred contracts'));
    expect(text(q('[data-testid="declare-command"]'))).toContain('pacto block plan service/pacto-inferred --start external:stripe');
  });

  it('says a default approver accepts a saved claim draft', async () => {
    planFn.mockResolvedValue(claimAnswer());
    acceptFn.mockResolvedValue({ tag: 'draft-1', draft: true, command: 'pacto block plan service --start external:stripe --registry ghcr.io/acme --from-draft draft-1' });
    await open();
    type('claim-owner', 'team-platform');
    submit();
    await vi.waitFor(() => expect(q('[data-testid="declare-save-draft"]')).toBeTruthy());
    (q('[data-testid="declare-save-draft"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(text(q('[data-testid="declare-result"]'))).toContain('A default approver accepts it'));
  });
});

describe('DeclarePanel offering', () => {
  const OKEY = 'ghcr.io/acme/pacto-inferred/crossplane-6f1c/services/xbucket';
  const offeringAnswer = (patch: Record<string, unknown> = {}) => answer({ command: 'pacto block plan offering/xbucket --start inferred:<ref> --from oci://x --version 1.0.0 --owner team-storage --intent sha256:i1', ...patch },
    { service: 'xbucket', version: '1.0.0', bundleRepo: 'ghcr.io/acme/xbucket', inferredFrom: 'offering:crossplane-6f1c/xbucket@sha256:4c1e', ranges: [], owner: 'team:team-storage' });
  async function open(props: Record<string, unknown> = {}) {
    comp = mount(DeclarePanel, { target, props: { serviceKey: OKEY, offering: 'xbucket', open: true, ...props } });
    flushSync();
    await vi.waitFor(() => expect(q('[data-testid="offering-fields"]')).toBeTruthy());
  }
  const type = (testid: string, v: string) => {
    const el = q(`[data-testid="${testid}"]`) as HTMLInputElement;
    el.value = v;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    flushSync();
  };
  const submit = () => { (q('[data-testid="offering-fields"]') as HTMLFormElement).requestSubmit(); flushSync(); };

  it('plans nothing until a release version is set, then posts the version, owner and registry', async () => {
    planFn.mockResolvedValue(offeringAnswer());
    await open();
    expect(q('[data-testid="claim-fields"]')).toBeNull();
    submit();
    expect(planFn).not.toHaveBeenCalled();
    expect(text(q('#dp-offering-error'))).toBe('Set the version the declared offering is published at');
    expect(q('[data-testid="offering-version"]')!.getAttribute('aria-invalid')).toBe('true');
    type('offering-version', '1.0.0');
    type('offering-owner', 'team-storage');
    type('offering-registry', 'ghcr.io/acme/offerings');
    submit();
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledWith({ serviceKey: OKEY, offeringAcceptance: { version: '1.0.0', owner: 'team-storage', registry: 'ghcr.io/acme/offerings' }, fromDraft: undefined }));
    await vi.waitFor(() => expect(q('[data-testid="declare-signer"]')).toBeTruthy());
    expect(text(q('[data-testid="declare"] dl'))).toContain('1.0.0');
  });

  it('lists each open path of a refused open schema with the --dir command', async () => {
    planFn.mockResolvedValue({ signing: { mode: 'none' }, write: { available: true },
      refusal: { code: 'OfferingSchemaOpen', command: 'pacto block plan offering/xbucket --start inferred:<ref> --from oci://x --version 1.0.0 --dir <folder>',
        message: "the offering's parameters are not a closed space, open at provisioning: schema.properties.tags, provisioning: schema.properties.class: close each path in a folder (additionalProperties: false, a type, a class enum) and accept it with --dir" } });
    await open();
    type('offering-version', '1.0.0');
    submit();
    await vi.waitFor(() => expect(q('[data-testid="offering-open-paths"]')).toBeTruthy());
    expect(Array.from(target.querySelectorAll('[data-testid="offering-open-paths"] li')).map(text)).toEqual(['provisioning: schema.properties.tags', 'provisioning: schema.properties.class']);
    expect(text(q('[data-testid="refusal-next"]'))).toContain('--dir <folder>');
    // The paths are listed once: the server message folds under Details.
    expect(text(q('[data-testid="refusal"] .rn-head'))).toBe('Its parameters are not a closed space yet. OfferingSchemaOpen');
    expect(q('[data-testid="refusal"] details.rn-more')).toBeTruthy();
  });

  it('points at the owner field when a first acceptance names no owner', async () => {
    planFn.mockResolvedValue({ signing: { mode: 'none' }, write: { available: true },
      refusal: { code: 'OwnerRequired', message: 'a first acceptance names its owner: pass --owner', command: 'pacto block plan offering/xbucket --start inferred:<ref> --owner <team>' } });
    await open();
    type('offering-version', '1.0.0');
    submit();
    await vi.waitFor(() => expect(q('[data-code="OwnerRequired"]')).toBeTruthy());
    expect(text(q('[data-testid="refusal"] .rn-head'))).toBe('Name the team that owns it first. OwnerRequired');
    const ownerField = q('[data-testid="offering-owner"]')!;
    expect(ownerField.getAttribute('aria-invalid')).toBe('true');
    await vi.waitFor(() => expect(document.activeElement).toBe(ownerField));
  });

  it('shows an unverified source refusal with its next command', async () => {
    planFn.mockResolvedValue({ signing: { mode: 'none' }, write: { available: true },
      refusal: { code: 'OfferingSourceUnverified', message: 'no key of crossplane-6f1c verified the record', command: 'pacto block plan offering/xbucket --start inferred:<ref> --detected k8s:<namespace>/<configmap>' } });
    await open();
    type('offering-version', '1.0.0');
    submit();
    await vi.waitFor(() => expect(q('[data-code="OfferingSourceUnverified"]')).toBeTruthy());
    expect(text(q('[data-testid="refusal-next"]'))).toContain('--detected');
    expect(q('[data-testid="offering-open-paths"]')).toBeNull();
  });

  it('only signs on a shared host, and keeps the fields across the signing login', async () => {
    planFn.mockResolvedValue(offeringAnswer({ ...FRESH, noDraft: 'a shared dashboard accepts an offering only with your own signature' }));
    await open();
    type('offering-version', '1.0.0');
    submit();
    await vi.waitFor(() => expect(q('[data-testid="declare-sign"]')).toBeTruthy());
    expect(q('[data-testid="declare-save-draft"]')).toBeNull();
    (q('[data-testid="declare-sign"]') as HTMLAnchorElement).click();
    expect(JSON.parse(sessionStorage.getItem('pacto-offering:sha256:i1') ?? 'null')).toEqual({ version: '1.0.0', owner: '', registry: '' });
  });

  it('back from the signing login plans with the kept fields and posts them on publish', async () => {
    sessionStorage.setItem('pacto-offering:sha256:i1', JSON.stringify({ version: '1.0.0', owner: 'team-storage', registry: '' }));
    planFn.mockResolvedValue(offeringAnswer({ ...FRESH, signedIn: true }));
    acceptFn.mockResolvedValue({ tag: '1.0.0', signed: true });
    await open({ signed: 'sha256:i1' });
    await vi.waitFor(() => expect(planFn).toHaveBeenCalledWith({ serviceKey: OKEY, offeringAcceptance: { version: '1.0.0', owner: 'team-storage', registry: undefined }, intentDigest: 'sha256:i1', fromDraft: undefined }));
    await vi.waitFor(() => expect(button('Publish 1.0.0')).toBeTruthy());
    await publish('1.0.0');
    await vi.waitFor(() => expect(acceptFn).toHaveBeenCalledWith(expect.objectContaining({ serviceKey: OKEY, offeringAcceptance: { version: '1.0.0', owner: 'team-storage', registry: undefined }, mode: 'sign' })));
  });
});
