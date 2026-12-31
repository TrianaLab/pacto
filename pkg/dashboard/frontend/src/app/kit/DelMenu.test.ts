// One delete lifecycle (frontend-06): the dialog plans through the kernel, opens the one Review and publish (kit/ChangeFlow),
// publishes the plan reviewed and the page reads again at once; a failure that is not an API answer still says what happened.
import { serveFacts } from '../data/facts.testkit.ts';
import { describe, it, expect, afterEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../Frame.svelte';
import DelMenu from './DelMenu.svelte';
import { ui } from '../ui.svelte.ts';
import { api, ApiError } from '../../lib/api.ts';
import { forget } from '../data/core.ts';
import { resultOf } from '../data/changeFlow.ts';
import { gpDel, offeringDelItems, svcDelItems, removal, cliOf, tempEnvItems, asksOf } from './del.ts';
import { W } from './words.ts';
import { memberDel } from '../views/ops/ops.ts';
import { session } from '../../lib/session.svelte.ts';
import type { Fact } from '../data/fact.svelte.ts';
const GS2: Fact = { state: 'known', key: 'golden.services', total: 2, more: false, unit: 'service', rows: [], scope: {}, asOf: '' };

const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); ui.dialog = null; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); });
const settle = async () => { for (let i = 0; i < 8; i++) { await tick(); await Promise.resolve(); await new Promise((r) => setTimeout(r, 0)); } flushSync(); };
const show = async (items: ReturnType<typeof gpDel>) => {
  const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(DelMenu, { target: g, props: { items } }));
  await settle();
  return g;
};

describe('kit DelMenu', () => {
  // RC85: while who may remove it loads, the removal is busy: never the owner line's ask, and the dialog says what Pacto
  // reads instead of opening the ask (DelMenu read loading as "may not remove" and drew the ask)
  it('a removal whose answer still loads is busy, never the ask', async () => {
    const g0 = globalThis as { __pactoTestMay?: (o: string, v: string, obj: string) => string | null | undefined };
    const was = g0.__pactoTestMay, sd = session.data, sl = session.loaded;
    g0.__pactoTestMay = () => null;
    try {
      session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'sam@example.com', groups: ['team-payments'] } as never;
      session.loaded = true;
      const g = await show(gpDel('go-http', ['a', 'b'], GS2, '1.2.0'));
      expect(g.querySelector('[data-ask], [data-owner], [data-del-ask]'), 'no ask while it loads').toBeNull();
      const b = g.querySelector<HTMLButtonElement>('[data-del="retire-mgp:go-http"]')!;
      // busy, never disabled (busy.notDisabled.arch.test.ts): a press while the answer loads is kept, not dropped
      expect([b.disabled, b.getAttribute('aria-busy')]).toEqual([false, 'true']);
    } finally { g0.__pactoTestMay = was; session.data = sd; session.loaded = sl; }
  });
  it('retiring a golden path publishes the plan reviewed and the page reads again without waiting for the poll', async () => {
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    const publish = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/gp:2', draft: false } as never);
    // the store serves it at once: untilServed reads the block list, which an unmocked fetch answers only when jsdom gives up
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [{ name: 'go-http', ref: 'oci://r/gp:2' }] } as never);
    const read = vi.fn(); window.addEventListener('pacto:refresh', read);
    const g = await show(gpDel('go-http', ['a', 'b'], GS2, '1.2.0'));
    g.querySelector<HTMLButtonElement>('[data-del="retire-mgp:go-http"]')!.click();
    // opening it plans the removal and opens its review: nothing publishes before the person presses Publish
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')?.disabled).toBe(false));
    expect(plan).toHaveBeenCalledWith({ kind: 'golden-path', name: 'go-http', action: 'retire', version: '1.2.0' });
    expect(publish, 'nothing publishes before the confirm').not.toHaveBeenCalled();
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.click();
    await settle();
    // the first publish loads the sign-in module: wait for it rather than for a fixed number of ticks
    await vi.waitFor(() => expect(publish).toHaveBeenCalledWith({ kind: 'golden-path', name: 'go-http', action: 'retire', version: '1.2.0', intentDigest: 'sha256:i' }));
    await vi.waitFor(() => expect(read).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-cf-result] .callout.ok')?.textContent).toContain('Retired go-http. The change is published.'));
    window.removeEventListener('pacto:refresh', read);
  });

  it('a draft says where it is recorded, in the one wording every page uses (#600 M15l P16)', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'golden-path', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/gp:2', draft: true } as never);
    const g = await show(gpDel('go-http', ['a', 'b'], GS2, '1.2.0'));
    g.querySelector<HTMLButtonElement>('[data-del="retire-mgp:go-http"]')!.click();
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')?.disabled).toBe(false));
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.click();
    await settle();
    await vi.waitFor(() => expect(document.querySelector('[role=dialog] [data-cf-result]')?.textContent).toContain(resultOf({ ref: 'oci://r/gp:2', draft: true }).text));
  });

  it('a failure that is not an API answer says Pacto did not answer, never the transport\'s words or a code', async () => {
    vi.spyOn(api, 'blockPlan').mockRejectedValue(new TypeError('Failed to fetch'));
    const g = await show(offeringDelItems('postgresql', '1.0.0', ['orders']));
    g.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] [role=alert]')?.textContent?.trim()).toBe('✕ Problem: Pacto did not answer. Try again in a moment.');
    expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.disabled, 'a removal Pacto could not plan never publishes').toBe(true);
  });

  it('a removal whose in-use check lists nothing says unknown in both lines, never "No other service is affected" under it', async () => {
    vi.spyOn(api, 'blockPlan').mockRejectedValue(new ApiError(409, 'who requests postgresql could not be read', 'OfferingInUse'));
    const g = await show(offeringDelItems('postgresql', '1.0.0', []));
    g.querySelector<HTMLButtonElement>('[data-del="offering:postgresql"]')!.click();
    await settle();
    const h = [...document.querySelectorAll('[role=dialog] h3')].find((x) => x.textContent!.startsWith('Services that request it'))!;
    expect(h.textContent).toBe('Services that request it unknown');
    expect(document.querySelector('[role=dialog] [data-cf-impact]')!.textContent).toBe('Pacto cannot tell what uses postgresql, so it cannot say whether another service is affected.');
  });

  it('a temporary environment renews, expires and deletes through an edit of its service contract (#600 M15p)', async () => {
    const [rn, ex, dl] = tempEnvItems('orders', 'pr-1', new Date('2026-12-10T08:00:00.123Z'));
    expect(rn.change).toEqual({ kind: 'service', name: 'orders', edit: { set_environment_expires: [{ name: 'pr-1', expires: '2026-12-17T08:00:00Z' }] } });
    expect(ex.change).toEqual({ kind: 'service', name: 'orders', edit: { set_environment_expires: [{ name: 'pr-1', expires: '2026-12-10T08:00:00Z' }] } });
    expect(dl.change).toEqual({ kind: 'service', name: 'orders', edit: { remove_environments: ['pr-1'] } });
    // r5 leftover: the expiry copy says what happens in plain words, never 'the promoter'
    expect([rn, ex, dl].flatMap((x) => x.uses ?? []).join(' ')).not.toMatch(/promoter/i);
    expect(cliOf(dl.change!)).toBe(`pacto block plan service/orders --set remove_environments='["pr-1"]'`);
    // the plan the kernel answers is what the dialog says: a destructive delete asks a person before it applies
    const plan = vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', intentDigest: 'sha256:i', declarations: 'x', refusals: [], needsPerson: ['DestructiveNeedsPerson'], needsPersonWhy: 'it deletes a stateful offering, which only a person decides' } as never);
    const g = await show([rn, ex, dl] as never);
    g.querySelector<HTMLButtonElement>('[data-del="delete:orders:pr-1"]')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith(dl.change);
    // cold test 5 C13: in the catalog's words, never the code
    expect(document.querySelector('[role=dialog]')?.textContent).toMatch(/Only a person approves this: it deletes the [^,]+ pr-1[^,]*, which only a person decides\./);
    expect(document.querySelector('[role=dialog]')?.textContent).not.toContain('DestructiveNeedsPerson');
  });

  it('Remove from the fleet shows the person\'s own command, as Approve does (#600 M15p)', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'cluster-member', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    const g = await show([memberDel('eu-1', [], 'pacto cluster remove aaaa --registry r')] as never);
    g.querySelector<HTMLButtonElement>('[data-del="cluster:eu-1"]')!.click();
    await settle();
    const d = document.querySelector('[role=dialog]')!;
    expect(d.querySelector('details.bmore summary')?.textContent).toBe('Or run it yourself');
    expect(d.querySelector('details.bmore')?.textContent).toContain('pacto cluster remove aaaa --registry r');
  });

  it('the builders plan the kernel change pacto block plan takes', () => {
    expect(removal('cluster member', 'eu-1', 'Delete')).toEqual({ kind: 'cluster-member', name: 'eu-1', action: 'delete' });
    expect(cliOf(gpDel('gp', [], { state: 'loading', key: 'golden.services' }, '2.0.0')[0].change!)).toBe('pacto block plan golden-path/gp --action retire --version 2.0.0');
    // one offering requested twice (a configuration and a dependency) is two items with their own keys and labels
    const two = svcDelItems('refunds', '0.2.0', 0, [{ offering: 'pg', dep: 'database' }, { offering: 'pg', dep: 'postgresql' }, { offering: 'pg', dep: 'postgresql' }]).filter((i) => i.key.startsWith('claim:'));
    expect(two.map((i) => [i.key, i.label])).toEqual([['claim:refunds:pg:database', `${W.removeRequest} pg (database)`], ['claim:refunds:pg:postgresql', `${W.removeRequest} pg (postgresql)`]]);
    expect(svcDelItems('orders', '1.0.0', 1, [{ offering: 'pg', dep: 'db' }], '2026-12-08').map((i) => i.change)).toEqual([
      { kind: 'service', name: 'orders', action: 'retire', version: '1.0.0' },
      { kind: 'service', name: 'orders', edit: { 'service.lifecycle.deprecated': '2026-12-08' } },
      { kind: 'service', name: 'orders', edit: { 'dependencies.db': null } },
    ]);
  });
});

describe('kit DelMenu without the right (#600 M16 phase 4)', () => {
  afterEach(() => { session.data = null; });
  it('a person off team platform sees the owner line and asks for the change, never the removal', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'] } as never;
    const ask = vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({ id: 'ask-1' } as never);
    const g = await show(offeringDelItems('postgresql', '1.0.0', []));
    expect(g.querySelector('[data-del]')).toBeNull();
    expect(g.querySelector('.owner-line')?.textContent).toBe('Owned by team platform. Only they change it.');
    g.querySelector<HTMLButtonElement>('.ovm-ask')!.click();
    await settle();
    expect(ask).toHaveBeenCalledWith(removal('offering', 'postgresql', 'Retire', '1.0.0'));
    await vi.waitFor(() => expect(g.textContent).toContain("It waits in the platform team's Review.")); // the ask answers after a busy runner's settle
  });
  it('r4 B4: retiring a service version says it removes the service when it is the only version, before the confirm', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    const g = await show(svcDelItems('trial', '0.1.0', 0, []));
    g.querySelector<HTMLButtonElement>('[data-del="retire:trial@0.1.0"]')!.click();
    await settle();
    expect(document.querySelector('[data-del-note]')!.textContent).toBe('When 0.1.0 is the only version of trial, retiring it removes the service trial: it leaves the fleet, search and the builder. The Audit log keeps its records.');
  });

  it('cold test 10 C19: the count of what uses it waits until Pacto checked, never 0 beside checking', async () => {
    serveFacts({ 'service.callers': { total: 0, known: true, rows: [], unit: 'caller' } }); // the one verdict reads its callers too
    let answer: (v: unknown) => void = () => {};
    vi.spyOn(api, 'blockPlan').mockReturnValue(new Promise((r) => { answer = r; }) as never);
    location.hash = '#/services/trial';
    const g = await show(svcDelItems('trial', '0.1.0', 0, [], '2026-12-16', 1));
    g.querySelector<HTMLButtonElement>('[data-del="retire:trial@0.1.0"]')!.click();
    await settle();
    const h = () => [...document.querySelectorAll('[role=dialog] h3')].find((x) => x.textContent!.startsWith('Consumers'))!;
    expect(h().textContent).toBe('Consumers');
    expect(document.querySelector('[role=dialog]')!.textContent).toContain('Pacto is checking what uses it.');
    answer({ kind: 'service', intentDigest: 'sha256:i', declarations: 'x', refusals: [] });
    await settle();
    // item 2: no count of what uses it is drawn; the list (or its absence) says it
    expect(h().textContent!.trim()).toBe('Consumers');
  });

  it('cold test 5 C13, r4 M14 and cold test 11 C21: the removal opens its review, Keep editing goes back, Publish signs it and Remove service ends on its result', async () => {
    serveFacts({ 'service.callers': { total: 0, known: true, rows: [], unit: 'caller' } });
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', intentDigest: 'sha256:i', declarations: 'x', refusals: [] } as never);
    const publish = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://r/trial:0.1.0', draft: false } as never);
    vi.spyOn(api, 'blockList').mockResolvedValue({ blocks: [] } as never);
    // the removal reads back: the service's page no longer answers (R4-01)
    vi.spyOn(api, 'fleetEntityDetail').mockRejectedValue(Object.assign(new Error('not found'), { status: 404 }));
    location.hash = '#/services/trial';
    const g = await show(svcDelItems('trial', '0.1.0', 0, [], '2026-12-16', 1));
    g.querySelector<HTMLButtonElement>('[data-del="retire:trial@0.1.0"]')!.click();
    await settle();
    const step = () => document.querySelector('[role=dialog] .cf-steps [aria-current=step]')?.textContent;
    expect(step(), 'the plan is done: the review is the step that asks').toBe('Review and publish');
    expect(document.querySelector('[data-del-uses]')!.getAttribute('data-del-uses'), 'the consumer check stays checked').toBe('checked');
    expect(document.querySelector('[role=dialog] [data-cf-objects]')!.textContent).toContain('Remove service trial');
    expect([...document.querySelectorAll('[role=dialog] [data-cf-note]')].map((n) => n.textContent)).toContain('Remove service trial: this cannot be undone from here.');
    expect(document.querySelector('[role=dialog]')!.textContent).not.toContain('no refusal');
    expect(publish).not.toHaveBeenCalled();
    // Keep editing goes back; its button, named as the step it takes, plans the removal again
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-keep]')!.click();
    await settle();
    expect(step(), 'Keep editing returns to the impact').toBe('Edit');
    const c = document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-review]')!;
    expect(c.textContent).toBe('Confirm: remove service');
    c.click();
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')?.disabled).toBe(false));
    document.querySelector<HTMLButtonElement>('[role=dialog] [data-cf-publish]')!.click();
    await vi.waitFor(() => expect(publish).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(step(), 'the removal ends on its result').toBe('Result'));
    expect(document.querySelector('[data-del-uses]')!.getAttribute('data-del-uses'), 'the consumer check never flips back to checking').toBe('checked');
    expect(document.querySelector('[role=dialog] [data-cf-result]')!.textContent).toContain('Removed trial.');
    expect(document.querySelector<HTMLAnchorElement>('[role=dialog] [data-cf-next]')!.getAttribute('href'), 'Continue lands on Home, never over Service not found').toBe('#/');
    location.hash = '';
  });

  it('the only published version reads Remove service and says the service goes (cold test 4, B4)', () => {
    const [r] = svcDelItems('trial', '0.1.0', 0, [], '2026-12-16', 1);
    expect([r.key, r.label, r.change]).toEqual(['retire:trial@0.1.0', 'Remove service', { kind: 'service', name: 'trial', action: 'retire', version: '0.1.0' }]);
    expect(r.note).toBe('0.1.0 is the only version of trial, so this retires it and removes the service trial: it leaves the fleet, search and the builder. The Audit log keeps its records.');
    expect(svcDelItems('trial', '0.2.0', 0, [], '2026-12-16', 2)[0].label).toBe('Retire version 0.2.0');
  });

  it('a person on the owner team removes, and an agent reads that agents propose', async () => {
    session.data = { self: { agent: false, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'pat@example.com', groups: ['team-platform'] } as never;
    expect((await show(offeringDelItems('postgresql', '1.0.0', []))).querySelector('[data-del]')).not.toBeNull();
    session.data = { self: { agent: true, teams: ['platform'] }, mode: 'shared', signedIn: true, user: 'system:serviceaccount:agents:pay-agent', groups: ['team-platform'] } as never;
    const g = await show(svcDelItems('payments', '2.0.0', 1, []));
    // R9-05 (RC02): an owner the page does not name answers by the one rule (kit/acting noOwner): on a shared dashboard
    // nobody is offered the removal, the same answer actMay and canAct give for that person and object
    expect(g.querySelector('[data-del]')).toBeNull();
    const h = document.createElement('div'); document.body.append(h);
    apps.push(mount(DelMenu, { target: h, props: { items: svcDelItems('payments', '2.0.0', 1, []), owner: 'payments' } }));
    await settle();
    expect(h.querySelector('[data-del]')).toBeNull();
    expect(h.querySelector('.owner-line')?.textContent).toBe('Agents propose; a person publishes');
  });
});

describe('asksOf', () => {
  it('names a request once: Ask to remove request postgresql of orders-service', () => {
    const asks = asksOf(svcDelItems('orders-service', '1.0.0', 1, [{ offering: 'postgresql', dep: 'db' }]));
    expect(asks.map((a) => a.label)).toContain('Remove request postgresql of orders-service');
    expect(asks.every((a) => !/\b(\S+) \1\b/.test(a.label))).toBe(true);
  });
});

describe('delTitle', () => {
  it('names the item once: a heading that names it stands alone (flow audit M7)', async () => {
    const { delTitle } = await import('./del.ts');
    expect(delTitle({ label: 'Remove from the fleet', heading: 'Remove ap-dev from the fleet', name: 'ap-dev' })).toBe('Remove ap-dev from the fleet');
    expect(delTitle({ label: 'Delete offering', name: 'dns-record' })).toBe('Delete offering dns-record');
    // a heading that does not name the item takes the name after it
    expect(delTitle({ label: 'Delete', heading: 'Delete producer', name: 'cloudnative-pg' })).toBe('Delete producer cloudnative-pg');
  });
});
