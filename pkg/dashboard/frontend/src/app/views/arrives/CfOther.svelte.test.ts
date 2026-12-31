// R5-12 (RC05) and R5-30 (RC58): the agent access wizard reads one validation result for its checks, its Continue and its
// review; its name is a suggestion that follows the level until typed; a grant of the same name is added to, never
// duplicated, and the review says so
import { it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import CfOther from './CfOther.svelte';
import { api } from '../../../lib/api.ts';
import { checksIdle } from '../../kit/fieldCheck.testkit.ts';

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; vi.restoreAllMocks(); localStorage.clear(); sessionStorage.clear(); });
// R15-forms: the name's verdict is the server's name rule (POST /api/field-check), which answers after CHECK_MS
const settle = async () => { await checksIdle(); for (let i = 0; i < 5; i++) { await tick(); await Promise.resolve(); } flushSync(); };
const put = async (step: number, grants: object[] = []) => {
  vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: grants } as never);
  location.hash = `#/build/new?goal=agent&step=${step}`;
  const props = $state({ goal: 'agent' as const, kind: 'agent-access', step, map: null, rail: null as never });
  apps.push(mount(CfOther, { target: document.body, props }));
  await settle();
  return props;
};

it('R5-12: the rail\'s checks and Continue read one result; the name follows the level until typed', async () => {
  const p = await put(1);
  const name = document.querySelector<HTMLInputElement>('[data-cff="name"]')!;
  expect(name.value).toBe('');
  expect(name.placeholder).toBe('agents-read-only');
  expect(document.querySelector<HTMLButtonElement>('[data-cfnext="1"]')!.disabled).toBe(false);
  document.querySelector<HTMLInputElement>('input[value="propose"]')!.click(); await settle();
  expect(name.placeholder).toBe('agents-propose');
  vi.spyOn(api, 'fieldCheck').mockImplementation(async (b) => ({ refusals: b.value === 'Bad Name!' ? [{ code: 'NameInvalid', path: 'name', message: '"Bad Name!" is no agent access name: use lower-case letters, digits and dashes, starting and ending with a letter or digit' }] : [] }) as never);
  name.value = 'Bad Name!'; name.dispatchEvent(new Event('input', { bubbles: true })); await settle();
  expect(document.querySelector<HTMLButtonElement>('[data-cfnext="1"]')!.disabled).toBe(true);
  // the rail's checks are drawn by the flow itself from the same result (H3: no verdict bound out), so the field says it
  expect(document.querySelector('#cf-e-name')!.textContent, 'the check fails while Continue is off').toContain('is no agent access name');
  expect(typeof (p.rail as unknown as { checks: unknown }).checks, 'the rail carries the drawing, never a verdict').toBe('function');
});

it('R5-30: a grant of the same name is added to: its identities kept, the review says it adds', async () => {
  const ro = { kind: 'agent-access', name: 'agents-read-only', ref: 'r', values: { identities: ['sa:agents:old'], tools: ['pacto_block_list'], namespaces: ['*'] } };
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'agent-access', name: 'agents-read-only', declarations: 'x: 1', intentDigest: 'sha256:a', refusals: [] } as never);
  localStorage.clear();
  const { save } = await import('../../data/draftStore.ts');
  save('wizard', 'agent', { name: '', mode: 'read', envs: [], ids: 'sa:agents:new', edit: '' }, { base: { rev: '' }, source: '' });
  // how many identities the published grant names: the served agent.identities (pkg/facts over the agent-access blocks)
  const { serveFacts } = await import('../../data/facts.testkit.ts');
  await put(4, [ro]);
  serveFacts({ 'agent.identities|||||agents-read-only': { total: 1, known: true, rows: ['sa:agents:old'], unit: 'identity' } });
  await settle(); await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ name: 'agents-read-only', values: expect.objectContaining({ identities: ['sa:agents:old', 'sa:agents:new'] }) }));
  expect(document.querySelector('.cf-sents')!.textContent).toContain('Add sa:agents:new to the agent access agents-read-only, which already names 1 identity');
});

// R6-13 (RC64), the property: every field the steps collect is said alike by the review and the side card; empty
// environments have one meaning (the grant leaves them out, so it acts wherever its tools reach), for no pick and a pick
for (const envs of [[], ['test']]) {
  it(`R6-13: the review and the side card say one scope for environments ${JSON.stringify(envs)}`, async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'agent-access', name: 'agents-read-only', declarations: 'x: 1', intentDigest: 'sha256:a', refusals: [] } as never);
    const { save } = await import('../../data/draftStore.ts');
    save('wizard', 'agent', { name: 'reviewers', mode: 'read', envs, ids: 'sa:agents:r', edit: '' }, { base: { rev: '' }, source: '' });
    const p = await put(4);
    const rail = p.rail as unknown as { creates: string[]; avail: string };
    const review = document.querySelector('.cf-sents')!.textContent!;
    const said = envs.length ? envs.join(', ') : 'every environment, not limited to any';
    expect(review).toContain(`Environments: ${said}`);
    expect(rail.creates).toContain(`Acts in ${said}`);
    expect(rail.avail).toBe(said);
    for (const [f, v] of [['name', 'reviewers'], ['identity', 'sa:agents:r']]) { expect(review, f).toContain(v); expect(JSON.stringify(rail), f).toContain(v === 'reviewers' ? v : ''); }
  });
}

// R7-21 (RC58, RC64): one agent identity however it is spelled, never "already has access" for the grant being edited;
// Review counts the one change it plans, not its four sentences
it('R7-21: agent:claude and claude are one identity, and Review counts one change', async () => {
  const ro = { kind: 'agent-access', name: 'agents-read-only', ref: 'r', values: { identities: ['agent:claude@acme.com'], tools: ['pacto_block_list'], namespaces: ['*'] } };
  const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'agent-access', name: 'agents-read-only', declarations: 'x: 1', intentDigest: 'sha256:a', refusals: [] } as never);
  const { save } = await import('../../data/draftStore.ts');
  save('wizard', 'agent', { name: '', mode: 'read', envs: [], ids: 'claude@acme.com', edit: '' }, { base: { rev: '' }, source: '' });
  await put(4, [ro]);
  await settle();
  expect(plan).toHaveBeenCalledWith(expect.objectContaining({ values: expect.objectContaining({ identities: ['agent:claude@acme.com'] }) }));
  expect(document.querySelector('.cf-sents')!.textContent).toContain('Identities: claude@acme.com');
  expect(document.querySelector('.cf-sents')!.textContent).not.toContain('agent:claude');
  expect(document.querySelector('[data-cf-granted]'), 'no warning that claude already has the grant this adds to').toBeNull();
});
