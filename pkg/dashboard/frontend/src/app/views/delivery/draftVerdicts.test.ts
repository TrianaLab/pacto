// The platform map panels show the server's verdict on the draft, at the field (R15-forms, RC05): the draft edits write
// what the person did, and each field draws what POST /api/field-check (a name, Runs on, a limit, the temporary cap) or the
// platform map plan (POST /api/block/plan of ladder/platform-map: a step twice, a second gate of a kind) answers there.
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';

const api = vi.hoisted(() => ({
  facts: vi.fn().mockRejectedValue(new Error('unread')),
  deliveryEnvironments: vi.fn(),
  audit: vi.fn(),
  blockPlan: vi.fn(),
  blockList: vi.fn(),
  fleetClusters: vi.fn(),
  fieldCheck: vi.fn(),
}));
vi.mock('../../../lib/api.ts', async (importOriginal) => ({ ...(await importOriginal<typeof import('../../../lib/api.ts')>()), api }));

import { ApiError } from '../../../lib/api.ts';
import { resetCore } from '../../data/core.ts';
import { mapOf, edFrom, type EdDraft } from '../../data/api/arrives.ts';
import * as drafts from '../../data/draftStore.ts';
import EnvPanel from './EnvPanel.svelte';
import LadderPanel from './LadderPanel.svelte';
import GateDialog from './GateDialog.svelte';

const meta = { asOf: '2026-12-27T10:00:00Z', completeness: 'complete' };
const ENV = {
  environmentNames: ['dev', 'prod'], environmentTiers: { prod: 'prod' }, environments: [], ...meta,
  ladders: [{ id: 'web', name: 'web', colour: 0, stations: ['dev', 'prod'], services: 2, provenance: 'declared', source: 'stages', segments: [{ from: 'dev', to: 'prod', gates: [{ type: 'approval', rule: '1 approval', state: 'pass', stages: 1, group: 'platform', block: 'approval' }] }] }],
};
const plan = (refusals: { code: string; path: string; message: string }[] = []) => ({ kind: 'ladder', name: 'platform-map', declarations: 'x', intentDigest: 'sha256:p', refusals });
// the tab's shared draft each panel edits when its host hands it none
const saved = () => drafts.read<EdDraft>('platform-map', 'platform')!.value;
const change = (el: HTMLInputElement | null, v: string) => { el!.value = v; el!.dispatchEvent(new Event('change', { bubbles: true })); flushSync(); };

describe('the platform map panels show the server\'s verdict at the field', () => {
  let app: ReturnType<typeof mount> | null = null;
  beforeEach(() => {
    resetCore(); (sessionStorage.clear(), localStorage.clear());
    for (const f of Object.values(api)) f.mockReset();
    api.facts.mockRejectedValue(new Error('unread'));
    api.fleetClusters.mockResolvedValue({ hub: { name: 'hub', uid: 'h' }, clusters: [], ...meta });
    api.blockList.mockResolvedValue({ blocks: [], hidden: 0, pinned: false });
    api.audit.mockRejectedValue(new ApiError(503, 'no registry', 'NoRegistry'));
    api.blockPlan.mockResolvedValue(plan());
    // the server's field rules, as pkg/validation answers them for these values
    api.fieldCheck.mockImplementation(async (b: { rule: string; value: string; path: string }) => ({ refusals:
      b.rule === 'quantity' && b.value === 'lots' ? [{ code: 'ParameterOutOfRange', path: b.path, message: '"lots" is no quantity for pods' }]
        : b.rule === 'name' && b.value === 'prod' ? [{ code: 'NameTaken', path: b.path, message: 'prod already names another environment: pick a new name' }]
          : b.rule === 'lifetime' && b.value === '3 weeks' ? [{ code: 'ParameterOutOfRange', path: b.path, message: 'write days, such as 14d, at most 9999d, not "3 weeks"' }]
            : [] }));
  });
  afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

  it('an environment\'s name and limit go into the draft and show the field rules\' refusals', async () => {
    const m = mapOf(ENV as never);
    app = mount(EnvPanel, { target: document.body, props: { id: 'dev', map: m, first: 'definition' } });
    flushSync();
    change(document.body.querySelector('[data-env-name="dev"]'), 'prod');
    expect(saved().envs[0].name).toBe('prod');
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="name"] [data-refusal][data-code="NameTaken"]')).not.toBeNull());
    expect(api.fieldCheck).toHaveBeenCalledWith(expect.objectContaining({ rule: 'name', value: 'prod', held: ['prod'] }));
  });

  it('a limit the quantity rule refuses stays in the draft and shows the refusal at its field', async () => {
    const m = mapOf(ENV as never);
    app = mount(EnvPanel, { target: document.body, props: { id: 'dev', map: m, first: 'definition' } });
    flushSync();
    change(document.body.querySelector('[data-env-lim="dev|pods"]'), 'lots');
    expect((saved().envs[0].doc?.limits as { resourceQuota: { hard: Record<string, string> } }).resourceQuota.hard.pods).toBe('lots');
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="lim.pods"] [data-refusal][data-code="ParameterOutOfRange"]')).not.toBeNull());
  });

  it('the temporary environments\' cap shows the lifetime rule\'s refusal', async () => {
    const m = mapOf(ENV as never);
    app = mount(EnvPanel, { target: document.body, props: { id: 'temporary', map: m, first: 'definition' } });
    flushSync();
    change(document.body.querySelector('[data-tmp-max]'), '3 weeks');
    expect(saved().maxLifetime).toBe('3 weeks');
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="maxLifetime"] [data-refusal][data-code="ParameterOutOfRange"]')).not.toBeNull());
  });

  it('a ladder\'s path shows the platform map plan\'s refusal at its path', async () => {
    const m = mapOf(ENV as never), d: EdDraft = edFrom(m);
    d.ladders[0].path = ['dev', 'prod', 'dev'];
    api.blockPlan.mockImplementation(async (c: { values: { ladders: { name: string; path: string[] }[] } }) => plan(c.values.ladders[0].path.length === 3 ? [{ code: 'LadderCycle', path: 'ladders.web.path', message: 'ladder web passes through dev twice: a ladder is one straight path' }] : []));
    app = mount(LadderPanel, { target: document.body, props: { id: 'web', map: m, draft: d, first: 'definition' } });
    flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="path"] [data-refusal][data-code="LadderCycle"]')).not.toBeNull());
    expect(api.blockPlan).toHaveBeenCalledWith(expect.objectContaining({ kind: 'ladder', name: 'platform-map' }));
  });

  // owner decision 2026-12-30: a move that would make a cycle is held before the press with the server's reason
  it('Move later is held with the plan\'s LadderCycle when the swap would make one, and only then', async () => {
    const m = mapOf(ENV as never), d: EdDraft = edFrom(m);
    d.ladders[0].path = ['dev', 'prod'];
    // the server finds a cycle only in the swapped path (prod > dev), as another ladder runs dev > prod
    api.blockPlan.mockImplementation(async (c: { values: { ladders: { path: string[] }[] } }) => plan(c.values.ladders[0].path[0] === 'prod' ? [{ code: 'LadderCycle', path: 'environments.prod', message: 'the environments take their versions from each other: prod > dev > prod' }] : []));
    app = mount(LadderPanel, { target: document.body, props: { id: 'web', map: m, draft: d, first: 'definition' } });
    flushSync();
    const later = () => document.body.querySelector<HTMLButtonElement>('[data-ld-mv="web|0|1"]')!;
    await vi.waitFor(() => expect(later().disabled).toBe(true));
    expect(document.body.textContent).toContain('Not this way: the environments take their versions from each other: prod > dev > prod.');
    expect(document.body.querySelector<HTMLButtonElement>('[data-ld-mv="web|1|-1"]')!.disabled, 'the same swap seen from the other step').toBe(true);
  });

  it('a deleted ladder stays drawn with the plan\'s refusal of the delete while services follow it', async () => {
    const m = mapOf(ENV as never);
    api.blockPlan.mockImplementation(async (c: { values: { ladders: { name: string }[] } }) => plan(c.values.ladders.some((l) => l.name === 'web') ? [] : [{ code: 'LadderInUse', path: 'ladders.web', message: 'ladder web: orders and billing would lose their binding to it; bind them to another ladder first' }]));
    app = mount(LadderPanel, { target: document.body, props: { id: 'web', map: m, first: 'definition' } });
    flushSync();
    document.body.querySelector<HTMLButtonElement>('[data-ld-del="web"]')!.click();
    flushSync();
    expect(saved().ladders).toEqual([]);
    expect(document.body.querySelector('[data-ld-gone="web"]')).not.toBeNull();
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="ladder"] [data-refusal][data-code="LadderInUse"]')).not.toBeNull());
  });

  it('a step shows the plan\'s refusal of a second gate of one kind there', async () => {
    api.deliveryEnvironments.mockResolvedValue(ENV);
    api.blockList.mockImplementation(async (q: { kind: string }) => (q.kind === 'ladder' ? { blocks: [], hidden: 0, pinned: false } : { blocks: [], hidden: 0, pinned: false }));
    api.blockPlan.mockResolvedValue(plan([{ code: 'GateAlreadyOnStep', path: 'ladders.web.gates.dev>prod', message: 'the step already has an approval gate' }]));
    const m = mapOf(ENV as never), d: EdDraft = edFrom(m);
    const X = { rungs: m.rungs, ladders: m.ladders, toks: [], flat: false };
    app = mount(GateDialog, { target: document.body, props: { X: X as never, r: m.rungs[1], from: 'dev', lad: 'web', draft: d } });
    flushSync();
    await vi.waitFor(() => expect(document.body.querySelector('[data-ferr="step:web"] [data-refusal][data-code="GateAlreadyOnStep"]')).not.toBeNull(), { timeout: 3000 });
  });
});
