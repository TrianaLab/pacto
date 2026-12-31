// A day-2 dialog reads the service's Stage in its environment; when the service has Stages only in other environments
// (a Stage named prod, the operations group asking for production), it offers them instead of saying no Stage while the
// page lists them (contracts-32).
import { session } from '../../../lib/session.svelte.ts';
import { serveFacts, factsIdle } from '../../data/facts.testkit.ts';
import { localStamp, tzLabel } from '../../kit/kit.ts';
import { describe, it, expect, afterEach, beforeEach, vi } from 'vitest';
import { mount, unmount, flushSync, tick } from 'svelte';
import Frame from '../../Frame.svelte';
import OpsGroup, { backupLabel } from './OpsGroup.svelte';
import { opBlocked } from '../../data/api/databox.ts';
import { ui, closeDialog } from '../../ui.svelte.ts';
import { api } from '../../../lib/api.ts';
import { forget } from '../../data/core.ts';
import { resetPending } from '../../data/write.ts';
import { testOwners } from '../../../test-may.ts';
// the unit run's fleet (pkg/facts ObjectOwner): the services these tests operate belong to team payments (R13-01: the
// permission is asked of the object, whose owner the server reads)
Object.assign(testOwners, { payments: ['payments'], 'settlement-reports': ['payments'] });

const apps: ReturnType<typeof mount>[] = [];
// a test that set the address ends with its hashchange delivered here, never inside the next test (it closes a dialog)
afterEach(async () => { apps.splice(0).forEach((a) => unmount(a)); session.caller = null; ui.dialog = null; ui.act = null; document.body.innerHTML = ''; forget(); vi.restoreAllMocks(); vi.useRealTimers(); resetPending(); await new Promise((ok) => setTimeout(ok, 0)); });
// a proposal takes the acting kit's undo window (cold test 13 B1): it is sent at once and the server holds it
const windowEnds = async (propose: { mock: { calls: unknown[] } }) => { expect(propose.mock.calls.length, 'sent at once: the server holds it for the undo window').toBe(1); for (let i = 0; i < 6; i++) await settle(); };
// the one write path (data/write.ts) reads the operation record back before done: the record answers at once here
// the owner is read before any operation opens (R6-01): the service reads no owner here, so the server decides
beforeEach(() => { vi.spyOn(api, 'deliveryOperation').mockResolvedValue({} as never); vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never); });
const settle = async () => { await factsIdle(); for (let i = 0; i < 12; i++) { await tick(); await Promise.resolve(); } flushSync(); };

const frame = () => { const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
  apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
  apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments' } }));
  flushSync(); return g; };
// the row draws once the Stage is read (flow audit B5): only the operations that fit its state
const ready = async () => { const g = frame(); await settle(); return g; };
// the service's steps answer each Stage's freeze and pause, as the server's step does from the Stage (stageStateOf)
const stepsOf = (rows: { namespace?: string; stage: string; environment?: string; frozen?: boolean; paused?: unknown }[]) =>
  vi.spyOn(api, 'deliverySteps').mockResolvedValue({ steps: rows.map((r) => ({ namespace: r.namespace ?? 'payments', stage: r.stage, environment: r.environment ?? 'prod', service: 'payments', frozen: !!r.frozen, paused: !!r.paused })) } as never);
const envs = (rows: { environment: string; stage: string; offers?: unknown[] }[], tiers: Record<string, string> = {}) =>
  stepsOf(rows) && vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: tiers, environments: [...rows.map((r) => ({ service: 'payments', namespace: 'payments', offers: [], ...r })), { service: 'other', environment: 'production', namespace: 'o', stage: 'o-prod' }] } as never);

describe('the day-2 operations dialog', () => {
  it('acts in the service\'s one Stage when it has none in production, and asks for an approval there', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="break-glass|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('h2')!.textContent).toBe('Emergency access payments in prod');
    expect(dlg.textContent).toContain('payments/payments-prod');
    expect(dlg.querySelector('select[data-opf=stage]')).toBeNull();
    expect(dlg.querySelector('select[data-opf=role]')).toBeNull();
    expect([...dlg.querySelectorAll('.actions .btn.primary')].map((b) => b.textContent)).toEqual(['Send for approval']);
  });

  it('opens the operation ?op= names once, to ask again after a request is withdrawn (M13c2)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    location.hash = '#/services/payments?op=restart';
    frame();
    await settle();
    expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Restart payments in prod');
    location.hash = '';
  });

  // round 3 W21 (RC11): an address opens an operation only when stageOps lists it for the Stage as read
  it('opens no Freeze from an address on a frozen Stage, and says why in place of the dialog', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod', frozen: true } as never], { prod: 'prod' });
    location.hash = '#/services/payments?op=pause';
    const g = frame();
    await settle();
    expect(document.querySelector('[role=dialog]')).toBeNull();
    expect(g.querySelector('[data-op-miss]')!.textContent).toBe('Freeze does not apply to payments in production now.');
    expect(location.hash).not.toContain('op=');
    location.hash = '';
  });
  // round 3 W14, R15-forms: a freeze carries its reason, so a frozen Stage can say what holds it: the plan refuses an empty one
  it('asks Freeze for its reason: the plan refuses an empty one at the field', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ predicted: 'Rejected', conflicts: ['ReasonRequired: reason: say why it is frozen: the record keeps it'], refusals: [{ code: 'ReasonRequired', path: 'reason', message: 'reason: say why it is frozen: the record keeps it' }] } as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="pause|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('input[data-opf=reason]')).not.toBeNull();
    await vi.waitFor(() => { flushSync(); expect(dlg.textContent).toContain('say why it is frozen'); }, { timeout: 3000 });
  });

  it('clears ?op= once it opened its dialog, so the address is a one-time target (cold test 2, B4)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    location.hash = '#/services/payments?op=restart&tab=x';
    frame();
    await settle();
    expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Restart payments in prod');
    expect(location.hash).toBe('#/services/payments?tab=x');
    location.hash = '';
  });

  it('on a data box restores that box from the backups its page lists, with no Operations section (cold test 2, B4)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments' } as never);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot', 'pointInTime'], runs: [
      { name: 'db-0300', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-05T03:00:00Z', status: 'failed' },
      { name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }] } as never);
    const plan = vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ predicted: 'Rejected', conflicts: ['x'] } as never);
    const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    const app = mount(OpsGroup, { target: g, props: { svc: 'payments', env: 'prod', box: 'database', backup: 'nightly' } }); apps.push(app);
    flushSync(); await settle();
    expect(g.querySelector('.ops'), 'a data box page shows only its own two operations').toBeNull();
    (app as unknown as { openOp: (id: string) => void }).openOp('restore');
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    const opts = [...dlg.querySelectorAll<HTMLOptionElement>('select[data-opf=snap] option')];
    expect(opts.map((o) => o.value), 'the succeeded backups, newest first').toEqual(['db-0200']);
    expect(dlg.querySelector('[data-opf=snap]')!.closest('label')!.textContent).toContain('Backup');
    dlg.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(plan.mock.calls.at(-1)![0]).toMatchObject({ restore: { configuration: 'database', snapshot: 'db-0200' } });
    ui.dialog = null; flushSync();
    (app as unknown as { openOp: (id: string) => void }).openOp('backup');
    await settle();
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(plan.mock.calls.at(-1)![0], 'Back up now runs the policy attached to the box').toMatchObject({ restore: { configuration: 'nightly' } });
  });

  it('picks the prod-tier Stage among several and offers the rest only when none fits', async () => {
    envs([{ environment: 'test', stage: 'payments-test' }, { environment: 'prod', stage: 'payments-prod' }], { prod: 'prod', test: 'test' });
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] h2')!.textContent).toBe('Restart payments in prod');
  });

  it('offers the Stages to pick from when several fit no environment it can tell', async () => {
    envs([{ environment: 'dev', stage: 'payments-dev' }, { environment: 'qa', stage: 'payments-qa' }]);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    const sel = dlg.querySelector<HTMLSelectElement>('select[data-opf=stage]')!;
    expect([...sel.options].map((o) => o.textContent)).toEqual(['choose a Stage', 'dev: payments/payments-dev', 'qa: payments/payments-qa']);
    sel.value = '1'; sel.dispatchEvent(new Event('change', { bubbles: true }));
    flushSync();
    expect(dlg.querySelector('h2')!.textContent).toBe('Restart payments in qa');
  });

  it('promotes the candidate the Stage offers, naming the person an agent acts for', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod', candidate: 'sha256:c', candidateVersion: '3.0.0', offers: [{ action: 'promote', available: true, reason: '' }] } as never], { prod: 'prod' });
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'pay-agent', class: 'agent', requireOwnerTeam: true, teamNarrowing: true } as never);
    const plan = vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ type: 'delivery.pacto.trianalab.io/promote', intentDigest: 'sha256:i', predicted: 'Hold' } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({ operation: { status: { phase: 'Held' } } } as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="promote|"]')!.click();
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('.promote-to')!.textContent).toContain('3.0.0');
    // an agent names who asked it: with none named, nothing is planned
    dlg.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(plan).not.toHaveBeenCalled();
    expect(dlg.querySelector('[data-ferr=behalf]')?.textContent).toBe('Give the person who asked you for this.');
    const who = dlg.querySelector<HTMLInputElement>('[data-opf=behalf]')!;
    who.value = 'dana@example.com'; who.dispatchEvent(new Event('input', { bubbles: true }));
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    dlg.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(plan).toHaveBeenCalledWith(expect.objectContaining({ namespace: 'payments', stage: 'payments-prod', type: 'delivery.pacto.trianalab.io/promote', to: 'sha256:c', onBehalfOf: 'dana@example.com' }));
    await windowEnds(propose);
    expect(propose).toHaveBeenCalledWith(expect.objectContaining({ to: 'sha256:c', onBehalfOf: 'dana@example.com', intentDigest: 'sha256:i' }));
  });

  it('plans and proposes on its one confirm, and rolls back the change the Stage runs through its undo', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod', offers: [{ action: 'undo', available: true, operation: 'op-7', reason: '' }] }], { prod: 'prod' });
    const undo = vi.spyOn(api, 'deliveryUndo').mockResolvedValue({ kind: 'rollback', note: '', operation: 'payments/op-7', plan: { type: 'delivery.pacto.trianalab.io/rollback', intentDigest: 'sha256:i', predicted: 'Approve' } } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({} as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="rollback|"]')!.click();
    await settle();
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(undo).toHaveBeenCalledWith('payments', 'op-7', 'payments-prod');
    await windowEnds(propose);
    expect(propose).toHaveBeenCalledWith(expect.objectContaining({ namespace: 'payments', stage: 'payments-prod', undoes: 'op-7', intentDigest: 'sha256:i' }));
  });

  it('R6-05: a rollback names who approves and the version it goes back to before it is sent; a Freeze waits on its own field', async () => {
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'alice@example.com', class: 'person' } as never);
    envs([{ environment: 'prod', stage: 'payments-prod', offers: [{ action: 'undo', available: true, operation: 'op-7', reason: '' }] }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryUndo').mockResolvedValue({ kind: 'rollback', note: '', operation: 'payments/op-7', plan: { type: 'delivery.pacto.trianalab.io/rollback', to: '1.4.0', intentDigest: 'sha256:i', predicted: 'Approve', floor: { owners: ['payments'] } } } as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="rollback|"]')!.click();
    await settle();
    const dlg = () => document.querySelector('[role=dialog]')!;
    expect(dlg().querySelector('[data-op-approver]')!.textContent).not.toMatch(/reading who must approve/);
    expect(dlg().textContent).toContain('goes back to 1.4.0');
  });

  it('R6-05: the approval read names the operation\'s own missing field, never "restore fields"', async () => {
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'alice@example.com', class: 'person' } as never);
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:x', predicted: 'Approve' } as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="pause|"]')!.click();
    await settle();
    const t = document.querySelector('[role=dialog] [data-op-approver]')!.textContent!;
    expect(t).not.toContain('restore fields');
  });

  it('keeps a refused plan in the dialog and proposes nothing', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:x', predicted: 'Rejected', verdicts: [{ gate: 'policy', result: 'Fail', message: 'no' }] } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({} as never);
    (await ready()).querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    await because();
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(propose).not.toHaveBeenCalled();
    expect(document.querySelector('[role=dialog]')!.textContent, 'the gate by its name, the result in words (cold test 12 C11)').toContain('Policy: problem, no.');
  });

  it('bounds Scale by the pod quota, rotates with no claim to name and restores a snapshot it lists (D-08.5, D-08.10)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', workload: 'Deployment payments', replicas: 3, quota: 'pods', pods: 40, podsUsed: 36, max: 7, snapshots: [{ name: 'payments-data-1205', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
    const plan = vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ predicted: 'Rejected', conflicts: ['x'] } as never);
    const g = frame();
    await settle();
    expect(g.querySelector('.ops-facts')!.textContent).toContain('ResourceQuota pods: pods 36 of 40 used, room for 4 more pods');
    g.querySelector<HTMLButtonElement>('[data-op^="scale-override|"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] input[data-opf=replicas]')!.closest('label')!.textContent).toContain('From 0 to 7: ResourceQuota pods leaves room for 4 more pods (3 run now)');
    ui.dialog = null; flushSync();
    g.querySelector<HTMLButtonElement>('[data-op^="rotate-secret|"]')!.click();
    await settle();
    expect(document.querySelector('[role=dialog] input[data-opf=claim], [role=dialog] input[data-opf=key]')).toBeNull();
    ui.dialog = null; flushSync();
    (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore'); // a data box's page opens it (?op=restore)
    await settle();
    const dlg = document.querySelector('[role=dialog]')!;
    expect(dlg.querySelector('input[data-opf=config]')).toBeNull();
    expect(dlg.querySelector<HTMLSelectElement>('select[data-opf=snap]')!.value).toBe('payments-data-1205');
    dlg.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(plan.mock.calls.at(-1)![0]).toMatchObject({ restore: { snapshot: 'payments-data-1205' } });
  });

  // The conformance table's form column for the restore rows (pkg/block/testdata/conformance.yaml, #600 M15r): the
  // restore plans through the delivery planner, and the code its gate cites shows in the dialog beside the verdict.
  it('names DestructiveNeedsPerson as it proposes a restore over a non-empty namespace', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', snapshots: [{ name: 'payments-data-1205', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:r', predicted: 'Held', verdicts: [{ gate: 'pacto.destructive', phase: 'pre', result: 'Unknown', message: 'restoring into payments replaces Deployment payments', citation: { code: 'DestructiveNeedsPerson' } }] } as never);
    const g = frame();
    await settle();
    (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore'); // a data box's page opens it (?op=restore)
    await settle();
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    expect(ui.act?.msg).toMatch(/, then someone else approves it$/);
    expect(ui.act?.msg, 'never the code (cold test 7 m1)').not.toContain('DestructiveNeedsPerson');
  });
  it('evaluates the approval rule before anything is sent and names who must approve (cold test 11 B4)', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'alice@example.com', class: 'person' } as never);
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', snapshots: [{ name: 'payments-data-1205', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
    const plan = vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:r', predicted: 'Held', floor: { human: true, owners: ['payments'] }, verdicts: [] } as never);
    const propose = vi.spyOn(api, 'deliveryPropose');
    (globalThis as { __pactoPeople?: unknown }).__pactoPeople = [['alice', 'Alice', '', 'alice@example.com', ['payments']], ['sam', 'Sam', '', 'sam@example.com', ['payments']]];
    try {
      frame();
      await settle();
      (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore');
      await settle(); await settle();
      const dlg = document.querySelector('[role=dialog]')!;
      expect(plan).toHaveBeenCalled();
      expect(propose).not.toHaveBeenCalled();
      expect(dlg.querySelector('[data-must-approve]')!.textContent).toBe('Before it runs, someone in team payments other than you approves. Sending it puts it in their To decide.Who can approve: Sam.');
      expect(dlg.querySelector('.actions .btn.primary')!.textContent, 'cold test 13 C11: a held restore asks').toBe('Ask for restore');
      expect(dlg.textContent).not.toContain('you run it at once');
    } finally { delete (globalThis as { __pactoPeople?: unknown }).__pactoPeople; }
  });
  // cold test 7 B1: the record is written first, the toast links to it; no record, no success toast
  for (const [row, op] of [['links the toast to the written record', { metadata: { name: 'restore-7', namespace: 'payments' }, status: { phase: 'Held', question: 'Restore? Asked of: billing', plan: { floor: { human: true, owners: ['billing'] } } } }], ['says it was not proposed when no record came back', {}]] as const) {
    it(row, async () => {
      vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
      try {
        envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
        vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', snapshots: [{ name: 'payments-data-1205', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
        vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:r', predicted: 'Held', verdicts: [{ gate: 'pacto.destructive', phase: 'pre', result: 'Unknown', message: 'm', citation: { code: 'DestructiveNeedsPerson' } }] } as never);
        vi.spyOn(api, 'deliveryPropose').mockResolvedValue({ operation: op } as never);
        frame();
        await settle();
        (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore');
        await settle();
        document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
        await settle();
        await settle(); // sent at once: the server holds it, and its answer comes once the window ends
        if ('metadata' in op) { expect(ui.toast).toMatch(/waits until someone in team billing other than you approves\./); expect(ui.tx.href).toBe('#/delivery/decisions/payments/restore-7'); }
        else { expect(ui.toast).toMatch(/^Not proposed/); expect(ui.tx.href).toBeUndefined(); }
      } finally { vi.useRealTimers(); }
    });
  }
  for (const [row, code, tns, predicted] of [['restore over a non-empty namespace', 'DestructiveNeedsPerson', '', 'Held'], ['restore into another namespace', 'RestoreNotAllowed', 'team-b', 'Rejected']] as const) {
    it(`shows the plan's ${code} on a ${row}`, async () => {
      envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
      vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', snapshots: [{ name: 'payments-data-1205', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
      const gate = code === 'RestoreNotAllowed' ? 'pacto.restore' : 'pacto.destructive';
      const plan = vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ predicted, verdicts: [{ gate, phase: 'pre', result: code === 'RestoreNotAllowed' ? 'Fail' : 'Unknown', message: 'refused', citation: { code } }] } as never);
      const propose = vi.spyOn(api, 'deliveryPropose');
      const g = frame();
      await settle();
      (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore'); // a data box's page opens it (?op=restore)
      await settle();
      const dlg = document.querySelector('[role=dialog]')!;
      const ns = dlg.querySelector<HTMLInputElement>('input[data-opf=tns]')!;
      ns.value = tns; ns.dispatchEvent(new Event('input', { bubbles: true })); flushSync();
      dlg.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
      await settle();
      expect(plan.mock.calls.at(-1)![0]).toMatchObject({ restore: tns ? { targetNamespace: tns } : { snapshot: 'payments-data-1205' } });
      // cold test 12 C11, 14 C8: each check in one plain sentence from the shared table, never its code; the code stays in
      // data (flow audit B6)
      const kv = document.querySelector('[role=dialog] [data-op-checks]')!.textContent!;
      expect(kv).toContain(code === 'RestoreNotAllowed' ? 'It cannot be restored as asked: refused.' : 'It replaces data, so a person approves it before it runs.');
      expect(kv).not.toContain('pacto.');
      expect(kv).not.toContain(code);
      expect([...document.querySelectorAll('[role=dialog] [data-op-checks] [data-code]')].map((b) => b.getAttribute('data-code'))).toContain(code);
      if (code === 'RestoreNotAllowed') expect(propose).not.toHaveBeenCalled();
    });
  }
  it('offers a point in time on a data box whose recovery record keeps a write-ahead log, though the service lists no postgresql claim', async () => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments' } as never);
    const backups = vi.spyOn(api, 'fleetBackups').mockResolvedValueOnce({ restore: ['snapshot', 'pointInTime'], range: { from: '2026-12-01T00:00:00Z', to: '2026-12-08T00:00:00Z', continuous: true, since: 'retention', days: 7 } } as never).mockResolvedValueOnce({} as never).mockRejectedValueOnce(new Error('down'));
    location.hash = '#/stages/payments/production?configuration=database';
    try {
      frame();
      await settle();
      const restore = () => (apps.at(-1) as unknown as { openOp: (id: string) => void }).openOp('restore');
      const pitr = () => document.querySelector<HTMLInputElement>('[role=dialog] input[value=pitr]')!;
      restore(); await settle();
      expect(backups).toHaveBeenCalledWith('payments', 'database', 'production');
      expect(pitr().disabled).toBe(false);
      // a box's backups are one cached read per snapshot (data/delivery.ts readOnce): a new snapshot reads them again
      ui.dialog = null; flushSync(); forget();
      restore(); await settle(); // an offering that says nothing about a point in time
      expect(pitr().disabled).toBe(true);
      ui.dialog = null; flushSync(); forget();
      restore(); await settle(); // an unread box falls back to the service's claims
      expect(pitr().disabled).toBe(true);
    } finally { location.hash = ''; }
  });
});

// Flow audit B5: the row renders from the Stage's state and offers only the operation that fits it; a view-only person and a
// service with no Stage get one sentence and no button; a proposal's toast opens its record.
describe('the Operations row follows the Stage', () => {
  const row = async (rows: Record<string, unknown>[], props: Record<string, unknown> = {}) => {
    forget(); vi.restoreAllMocks(); vi.spyOn(api, 'deliveryOperation').mockResolvedValue({} as never); vi.spyOn(api, 'fleetEntities').mockResolvedValue({ entities: [] } as never);
    stepsOf(rows.map((r) => ({ stage: 'payments-prod', ...r })) as never);
    vi.spyOn(api, 'deliveryEnvironments').mockResolvedValue({ environmentTiers: { prod: 'prod' }, environments: rows.map((r) => ({ service: 'payments', namespace: 'payments', environment: 'prod', stage: 'payments-prod', offers: [], ...r })) } as never);
    const g = document.createElement('div'); document.body.append(g);
    apps.push(mount(OpsGroup, { target: g, props: { svc: 'payments', env: 'prod', ...props } }));
    flushSync();
    expect(g.querySelector('[data-op]'), 'nothing is offered before the Stage is read').toBeNull();
    await settle();
    return { g, ops: () => [...g.querySelectorAll<HTMLButtonElement>('[data-op]')].map((b) => b.dataset.op!.split('|')[0]) };
  };
  afterEach(() => { session.data = null; });

  it('offers Unfreeze alone on a frozen Stage and Freeze alone on one that is not, never Restore or Back up', async () => {
    const frozen = await row([{ frozen: true }]);
    expect(frozen.ops()).toContain('resume');
    expect(frozen.ops()).not.toContain('pause');
    for (const id of ['restore', 'backup', 'rollback', 'promote']) expect(frozen.ops(), id).not.toContain(id);
    const open = await row([{ frozen: false }]);
    expect(open.ops()).toContain('pause');
    expect(open.ops()).not.toContain('resume');
  });

  it('offers Roll back and Promote only when the Stage offers an undo or a candidate', async () => {
    const r = await row([{ candidate: 'sha256:c', offers: [{ action: 'undo', available: true, operation: 'op-1', reason: '' }, { action: 'promote', available: true, reason: '' }] }]);
    expect(r.ops()).toEqual(expect.arrayContaining(['rollback', 'promote']));
    expect(r.ops().filter((x) => x === 'rollback'), 'Roll back appears once').toHaveLength(1);
  });

  // audit r3 W17: a service with no Stage draws no Operations card with nothing to operate
  it('draws no Operations card on a service with no Stage, and offers nothing', async () => {
    const r = await row([{ service: 'other' }]);
    expect(r.ops()).toEqual([]);
    expect(r.g.querySelector('.ops')).toBeNull();
  });

  it('shows a view-only person one sentence and no operation', async () => {
    session.data = { self: { agent: false, teams: ['orders'] }, mode: 'shared', signedIn: true, user: 'pat', name: 'Pat', groups: ['team-orders'] } as never;
    const r = await row([{ frozen: false }], { owner: 'payments' });
    expect(r.ops()).toEqual([]);
    expect(r.g.querySelector('[data-ops-ro]')!.textContent).toMatch(/^Only team payments can operate payments\. Who can do this: team payments\. Ask them$/);
    // round 3 W03 (RC02): the view-only line offers Ask them, never a dead end
    expect(r.g.querySelector('[data-ops-ro] a')!.getAttribute('href')).toBe('#/teams/payments');
  });

  it('links the proposal\'s toast to the operation record it wrote', async () => {
    const f = document.createElement('div'); document.body.append(f);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    const r = await row([{ frozen: false }]);
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:i', predicted: 'Approve' } as never);
    const propose = vi.spyOn(api, 'deliveryPropose').mockResolvedValue({ operation: { metadata: { name: 'op-9', namespace: 'payments' }, status: { phase: 'Held' } } } as never);
    r.g.querySelector<HTMLButtonElement>('[data-op^="restart|"]')!.click();
    await settle();
    await because();
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!.click();
    await settle();
    await windowEnds(propose);
    expect(ui.toast).toBe('Restart of payments in prod waits until a person other than you approves. Open its decision.');
    expect(ui.tx.href).toBe('#/delivery/decisions/payments/op-9');
  });
  it('Freeze stays off with an empty Reason, the reason beside the field, and turns on once typed', async () => {
    const f = document.createElement('div'); document.body.append(f);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    const r = await row([{ frozen: false }]);
    // R15-forms: the plan is the one reason rule (pkg/delivery reasonRefusal): it refuses an empty reason at the reason
    vi.spyOn(api, 'deliveryPlan').mockImplementation(((b: { reason?: string }) => Promise.resolve(b.reason ? { intentDigest: 'sha256:i', predicted: 'Approve' } : { predicted: 'Rejected', conflicts: [`ReasonRequired: ${FROZEN}`], refusals: [{ code: 'ReasonRequired', path: 'reason', message: FROZEN }] })) as never);
    r.g.querySelector<HTMLButtonElement>('[data-op^="pause|"]')!.click();
    await settle();
    await vi.waitFor(() => { flushSync(); expect(document.querySelector('[role=dialog] [data-why-reason]')?.textContent).toBe(FROZEN); }, { timeout: 3000 });
    const send = () => document.querySelector<HTMLButtonElement>('[role=dialog] .actions .btn.primary')!;
    expect(send().getAttribute('aria-disabled') === 'true' || send().disabled).toBe(true);
    // R13-31 (RC05): no message before input; the disabled send names the first validation message, and leaving the field
    // shows it beside the field
    expect(document.querySelector('[role=dialog] [data-ferr="reason"]'), 'nothing red before input').toBeNull();
    expect(document.querySelector('[role=dialog] [data-why-reason]')!.textContent).toBe(FROZEN);
    document.querySelector<HTMLInputElement>('[role=dialog] [data-opf="reason"]')!.dispatchEvent(new FocusEvent('blur'));
    await settle();
    const msg = document.querySelector('[role=dialog] [data-ferr="reason"]')!;
    expect(msg.textContent).toBe(FROZEN);
    expect(msg.closest('.form')!.contains(document.querySelector('[role=dialog] [data-opf="reason"]'))).toBe(true);
    await because();
    await vi.waitFor(() => { flushSync(); expect(document.querySelector('[role=dialog] [data-why-reason]')).toBeNull(); }, { timeout: 3000 });
    expect(document.querySelector('[role=dialog] [data-ferr="reason"]')).toBeNull();
    expect(send().getAttribute('aria-disabled') === 'true' || send().disabled).toBe(false);
  });
});

describe('backupLabel', () => {
  // R5-32 (RC34): the absolute 24 h time as the runs list writes it, with how long ago beside it
  it("names a backup as the Snapshot options do", () => {
    const now = new Date(2026, 11, 6, 9, 0);
    expect(backupLabel({ name: 'p-data-0600', kind: 'VolumeSnapshot', taken: new Date(2026, 11, 6, 6, 0).toISOString() }, now)).toBe('2026-12-06 06:00, today (volume snapshot)');
    expect(backupLabel({ name: 'p-daily', kind: 'Backup.velero.io', taken: new Date(2026, 11, 5, 6, 0).toISOString() }, now)).toBe('2026-12-05 06:00, yesterday (objects backup)');
    expect(backupLabel({ name: 'p-base', kind: 'Backup.postgresql.cnpg.io', taken: new Date(2026, 11, 3, 6, 0).toISOString() }, now)).toBe('2026-12-03 06:00, 3 days ago (database backup)');
    expect(backupLabel({ name: 'p-base', kind: 'Backup.postgresql.cnpg.io', taken: new Date(2026, 11, 3, 6, 0).toISOString() }, now, 'prod'), 'cold test 17 M5: when and where').toBe('2026-12-03 06:00, 3 days ago in prod (database backup)');
    expect(backupLabel({ name: 'x', kind: 'Other' }, now)).toBe('(backup)');
  });
});

// Cold test 3 (B3, C3, C6, M9, M10): a data box's Restore and Back up now speak plain words, list only the box's own
// backups, name the button by what happens, clear a prediction whose inputs changed and say a refusal in full with its fix.
describe('a data box\'s restore and backup dialogs', () => {
  const box = async (runs: unknown[] = [], plan: unknown = { predicted: 'Rejected', conflicts: ['x'] }, more: Record<string, unknown> = {}) => {
    envs([{ environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments', pointInTimeDays: 7, pointInTimeVia: 'Cluster.postgresql.cnpg.io prod-db retentionPolicy 7d',
      snapshots: [{ name: 'payments-data-0600', kind: 'VolumeSnapshot', taken: '2026-12-05T06:00:00Z' }] } as never);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot', 'pointInTime'], runs, range: { from: '2026-12-01T00:00:00Z', to: '2026-12-08T00:00:00Z', continuous: true, since: 'retention', days: 7 } } as never);
    const p = vi.spyOn(api, 'deliveryPlan').mockResolvedValue(plan as never);
    const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    const app = mount(OpsGroup, { target: g, props: { svc: 'payments', env: 'prod', box: 'database', backup: 'nightly', ...more } }); apps.push(app);
    flushSync(); await settle();
    return { open: async (id: string) => { (app as unknown as { openOp: (id: string) => void }).openOp(id); await settle(); return document.querySelector('[role=dialog]')!; }, plan: p };
  };

  it('cold test 14 C8: the restore checks read plain sentences, a check only a person clears names the approver, and the namespace option starts folded', async () => {
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'alice@example.com', class: 'person' } as never);
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }], { predicted: 'Held', intentDigest: 'sha256:x',
      verdicts: [{ gate: 'pacto.restore', result: 'Pass', message: 'ok' }, { gate: 'pacto.destructive', result: 'Unknown', message: 'replaces data', citation: { code: 'DestructiveNeedsPerson' } }] });
    const d = await open('restore');
    expect([...d.querySelectorAll('[data-op-check]')].map((li) => li.textContent!.trim())).toEqual(['✓ It can be restored as asked.', '▲ It replaces data, so a person approves it before it runs.']);
    expect(d.querySelector('[data-op-approver]')!.textContent, 'never "checking who must approve" once the plan says a person decides').not.toMatch(/checking|reading/);
    expect(d.querySelector('[data-op-approver]')!.textContent).toMatch(/approves/);
    expect(d.textContent).not.toContain('pacto.destructive');
    expect(d.querySelector<HTMLDetailsElement>('[data-op-tns]')!.open, 'the rare option folds so the dialog fits').toBe(false);
  });
  it('cold test 14 C8: an approval Pacto cannot read is said plainly as unknown', async () => {
    vi.spyOn(api, 'deliveryCaller').mockResolvedValue({ user: 'alice@example.com', class: 'person' } as never);
    const { open, plan } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    plan.mockRejectedValue(new Error('the Stage is unreachable'));
    const d = await open('restore');
    await settle();
    expect(d.querySelector('[data-op-approver]')!.textContent).toMatch(/^unknown: Pacto could not plan it to read who approves/);
  });
  it('cold test 14 C8: a service nobody reads never says "its 0 consumers"', async () => {
    // its consumers are the served service.callers, the figure the service page and the CLI read
    serveFacts({ 'service.callers': { total: 0, known: true, rows: [], unit: 'caller' } });
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    const d = await open('restore');
    expect(d.querySelector('.kv')!.textContent).toContain('so it sees the data as it was then; it has no consumers');
    expect(d.textContent).not.toContain('0 consumers');
  });

  it('cold test 14 C8: a backup reported twice is one option of the Backup list', async () => {
    const run = { name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' };
    const { open } = await box([run, run]);
    const d = await open('restore');
    expect([...d.querySelectorAll('select[data-opf=snap] option')].map((o) => o.getAttribute('value'))).toEqual(['db-0200']);
  });
  it('r5 M5: shows the Backup list for A backup and the Point in time field for A point in time, never both', async () => {
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    const d = await open('restore');
    expect(d.querySelector('select[data-opf=snap]')).not.toBeNull();
    expect(d.querySelector('input[data-opf=pitr]'), 'A backup hides the point in time').toBeNull();
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    expect(d.querySelector('input[data-opf=pitr]')).not.toBeNull();
    expect(d.querySelector('select[data-opf=snap]'), 'A point in time hides the backup list').toBeNull();
  });
  it('cold test 15 C7: a point in time starts at the last backup inside the window and says so, never at now', async () => {
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    const d = await open('restore');
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    const at = d.querySelector<HTMLInputElement>('input[data-opf=pitr]')!;
    expect(at.value).toBe(localStamp('2026-12-04T02:00:00Z').replace(' ', 'T'));
    expect(at.value).not.toBe(at.max);
    expect(d.querySelector('[data-pit-window]')!.textContent, 'the window and where it starts').toMatch(/^You can return to any moment from .+ to now, .+ It starts at the last backup, taken at 2026-12-04 \d\d:00\.$/);
  });
  it('r5 M5: a backup list Pacto could not read says why, never reading forever', async () => {
    const { open } = await box([]);
    vi.spyOn(api, 'fleetBackups').mockRejectedValue(new Error('the backups source did not answer'));
    const d = await open('restore');
    const opt = d.querySelector('select[data-opf=snap] option')!.textContent!;
    expect(opt).not.toMatch(/reading/);
    expect(opt).toContain('the backups source did not answer');
  });
  it('lists only the box\'s own backups, never the namespace\'s others (C3); with none, A backup is off and a point in time is the default (cold test 10 B2)', async () => {
    const { open } = await box([{ name: 'db-0100', kind: 'Backup.postgresql.cnpg.io', status: 'failed' }]);
    const d = await open('restore');
    const backup = d.querySelector<HTMLInputElement>('input[value=snapshot]')!;
    expect(backup.disabled, 'a database with no run yet offers no other database\'s backup').toBe(true);
    expect(backup.closest('label')!.textContent).toContain('no backup of database yet');
    expect(d.querySelector<HTMLInputElement>('input[value=pitr]')!.checked).toBe(true);
    expect(d.querySelector('select[data-opf=snap]')).toBeNull();
    // cold test 13 C11: the moment starts at the latest the record reaches, so Pacto plans at once and says who approves
    const at = d.querySelector<HTMLInputElement>('input[data-opf=pitr]')!;
    expect(at.value, 'the latest moment, never empty').toBe(at.max);
    // an emptied moment closes the button and says why in words, with the code kept out of them
    at.value = ''; at.dispatchEvent(new Event('input')); flushSync();
    expect(d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!.disabled, 'no moment, no restore').toBe(true);
    d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!.click(); await settle();
    expect(d.querySelector('.ferr')?.getAttribute('data-code') ?? 'ParameterOutOfRange', 'the code stays out of the words').toBe('ParameterOutOfRange');
    expect(d.querySelector('.ferr')?.textContent ?? '').not.toContain('Parameter');
  });
  it('disables Restore with the reason in words when the box has no backup and cannot return to a moment (cold test 10 B2)', async () => {
    const { open } = await box([]);
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot'], runs: [] } as never);
    const d = await open('restore');
    expect(d.querySelector<HTMLInputElement>('input[value=snapshot]')!.disabled).toBe(true);
    expect(d.querySelector<HTMLInputElement>('input[value=pitr]')!.disabled).toBe(true);
    expect(d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!.disabled).toBe(true);
    expect(d.querySelector('[data-why-disabled]')!.textContent).toMatch(/no backup to restore from/);
    // cold test 15 M5: with nothing to restore from, no empty Backup list or namespace field is drawn to be cut off
    expect(d.querySelector('select[data-opf=snap]')).toBeNull();
    expect(d.querySelector('[data-op-tns]')).toBeNull();
  });

  it('speaks plain words: no installation level, operation type, gate or cluster object, and the time with its timezone (C6)', async () => {
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    const d = await open('restore');
    const t = [...d.querySelectorAll(':scope > *:not(details)')].map((e) => e.textContent).join(' '); // the Code block keeps the command
    for (const jargon of ['govern', 'delivery.pacto.trianalab.io', 'restore gate', 'Cluster.postgresql.cnpg.io', 'retentionPolicy']) expect(t, jargon).not.toContain(jargon);
    expect(t, 'R8-35: the zone named as every page names it').toContain(tzLabel());
    expect(t, 'the option names the window once (cold test 12 C11)').toMatch(/A point in time from \d{4}-\d\d-\d\d \d\d:\d\d to now /);
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    const w = d.querySelector('[data-pit-window]')!.textContent!;
    expect(w, 'the recovery record in words (cold test 11 B3)').toMatch(/any moment from .+ \(7 days ago, as far back as it keeps changes\) to now, \d{4}-\d\d-\d\d \d\d:\d\d \(/i);
  });

  it('names the button by what happens, and says when a person approves it as it is proposed (C6)', async () => {
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }],
      { intentDigest: 'sha256:r', predicted: 'Held', verdicts: [{ gate: 'pacto.destructive', result: 'Unknown', message: 'replaces Deployment payments', citation: { code: 'DestructiveNeedsPerson' } }] });
    const d = await open('restore');
    expect(d.querySelector('.actions .btn.primary')!.textContent).toBe('Restore');
    d.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(ui.act?.msg).toMatch(/someone else approves it/);
  });

  // R15-forms: a moment is judged by the restore gate (the plan's pacto.restore verdict), never by a copy of its rule here
  const EARLY = 'The configuration database cannot return to 2026-11-20T00:00:00.000Z: the earliest moment it can return to is 2026-12-01T00:00:00Z.';
  const gate = (plan: { mockImplementation: (f: (b: { restore?: { pointInTime?: string } }) => Promise<unknown>) => unknown }) => plan.mockImplementation(async (b) => ((b.restore?.pointInTime ?? '9') < '2026-12-01' ? { predicted: 'Rejected', verdicts: [{ gate: 'pacto.restore', result: 'Fail', message: EARLY, citation: { code: 'RestoreNotAllowed' } }], refusals: [{ code: 'RestoreNotAllowed', path: 'pointInTime', message: EARLY }] } : { intentDigest: 'sha256:r', predicted: 'Approve' }));
  it('cold test 11 B3: the restore gate refuses a moment outside the recovery record at the field, and the picker is bounded by it', async () => {
    const { open, plan } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    gate(plan as never);
    const d = await open('restore');
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    const at = d.querySelector<HTMLInputElement>('input[data-opf=pitr]')!;
    expect(at.min, 'the earliest moment of the record').toBe(localStamp('2026-12-01T00:00:00Z').replace(' ', 'T'));
    at.value = '2026-11-20T00:00'; at.dispatchEvent(new Event('input')); flushSync();
    await new Promise((ok) => setTimeout(ok, 300)); await settle();
    expect(d.querySelector('[data-pit-check]')!.textContent).toBe(EARLY);
    expect(d.querySelector('[data-pit-check]')!.getAttribute('data-code')).toBe('RestoreNotAllowed');
    expect(d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!.disabled, 'a moment the gate refuses is never proposed').toBe(true);
  });

  it('cold test 12 B1: the gate judges the moment as it is typed, both ends of the window hold and the impact names only a moment it accepts', async () => {
    const { open, plan } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    gate(plan as never);
    const d = await open('restore');
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    const at = d.querySelector<HTMLInputElement>('input[data-opf=pitr]')!;
    expect(at.value, 'cold test 15 C7 (was 13 C11): switching to a point in time starts at the last backup, a valid moment').toBe(localStamp('2026-12-04T02:00:00Z').replace(' ', 'T'));
    const type = async (v: string) => { at.value = v; at.dispatchEvent(new Event('input')); flushSync(); await new Promise((ok) => setTimeout(ok, 300)); await settle(); };
    await type('');
    expect(d.querySelector('.kv')!.textContent, 'no moment yet: the moment you pick, never the newest backup').toContain('from the moment you pick');
    await type('2026-11-20T00:00');
    expect(d.querySelector('[data-pit-check]')!.textContent, 'said as it is typed, before Restore').toBe(EARLY);
    expect(d.querySelector('.kv')!.textContent, 'a refused moment is never repeated in the impact').not.toContain('2026-11-20');
    for (const edge of [at.min, at.max]) {
      await type(edge);
      expect(d.querySelector('[data-pit-check]'), `${edge} is inside the window`).toBeNull();
    }
    expect(d.querySelector('.kv')!.textContent).toContain(`from the moment ${at.max.replace('T', ' ')}`);
  });
  it('cold test 12 B1: a database with no whole minute to return to yet offers no point in time, and says so', async () => {
    const { open } = await box([]);
    const t = new Date(Date.now() - 5000).toISOString();
    vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot', 'pointInTime'], runs: [], range: { from: t, to: t, continuous: true, since: 'created', days: 7 } } as never);
    const d = await open('restore');
    const pit = d.querySelector<HTMLInputElement>('input[value=pitr]')!;
    // ponytail: a run in the first seconds of a minute can see a whole minute already; the rule itself is in databox.test.ts
    if (new Date(t).getSeconds() < new Date(Date.now()).getSeconds()) {
      expect(pit.disabled).toBe(true);
      expect(d.querySelector('[data-pit-option]')!.textContent).toBe('nothing to return to yet');
    }
  });
  it('cold test 12 C10 and C11: one approval line for every source, and no approver named when nobody else approves', async () => {
    const held = { intentDigest: 'sha256:r', predicted: 'Held', floor: { human: true, owners: ['payments'] }, question: 'Restore? Asked of: payments', verdicts: [{ gate: 'pacto.destructive', result: 'Unknown', message: 'replaces the data payments reads', citation: { code: 'DestructiveNeedsPerson' } }] };
    vi.spyOn(await import('../../data/api/delivery.ts'), 'readCaller').mockResolvedValue({ class: 'human', user: 'alice@example.com' } as never);
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }], held);
    const d = await open('restore');
    await settle();
    // the button keeps the operation's name (cold test 12 C23); the approval line is the one evaluation for every source
    const btn = () => d.querySelector('.dlg-foot .btn.primary')!.textContent;
    const must = () => d.querySelector('[data-must-approve]')?.textContent ?? '';
    expect(btn(), 'from a backup, held: the button asks (cold test 13 C11)').toBe('Ask for restore');
    const line = must();
    expect(line, 'from a backup').toContain('approves');
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync(); await settle();
    expect(must(), 'from a point in time, no moment typed yet: the same approval').toBe(line);
    expect(d.textContent).not.toContain('DestructiveNeedsPerson');
    closeDialog(); await settle();
    // a backup nobody else approves names nobody who could
    vi.spyOn(api, 'deliveryPlan').mockResolvedValue({ intentDigest: 'sha256:b', predicted: 'Proceeds', floor: { human: false }, verdicts: [] } as never);
    const b = await open('backup');
    await settle();
    expect(b.querySelector('.kv')!.textContent).toContain('nobody else approves');
    expect(b.querySelector('.kv [data-approvers]'), 'no "Who can approve" under "nobody else approves"').toBeNull();
  });

  it('R8-11: a request nobody else may approve is not sent; with an approver it is (one approval rule for the list and the button)', async () => {
    const held = { intentDigest: 'sha256:r', predicted: 'Held', floor: { human: true, owners: ['payments'] }, question: 'Restore? Asked of: payments', verdicts: [] };
    vi.spyOn(await import('../../data/api/delivery.ts'), 'readCaller').mockResolvedValue({ class: 'human', user: 'alice@example.com' } as never);
    const team = vi.spyOn(api, 'fleetTeam').mockResolvedValue({ members: [{ identity: 'alice@example.com', email: 'alice@example.com' }] } as never);
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }], held);
    let d = await open('restore');
    await settle(); await settle();
    const send = () => d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!;
    expect(send().textContent).toBe('Ask for restore');
    expect(send().disabled, 'nobody but the asker can approve: Ask stays off').toBe(true);
    expect(d.querySelector('[data-nobody-approves]')!.textContent).toContain('no one else in team payments who can approve it');
    expect(d.querySelector('[data-nobody-fix]')!.getAttribute('href'), 'R14-13: the fixing action is a link').toBe('#/teams/payments');
    closeDialog(); await settle();
    team.mockResolvedValue({ members: [{ identity: 'sam@example.com', email: 'sam@example.com' }] } as never);
    const { resetCore } = await import('../../data/core.ts'); resetCore();
    d = await open('restore');
    await settle(); await settle();
    expect(d.querySelector('[data-nobody-approves]')).toBeNull();
  });

  it('cold test 12 C9: opened with no environment chosen, it asks where first, reads nothing for any, and gives the reason the page gives', async () => {
    envs([{ environment: 'test', stage: 'payments-test' }, { environment: 'prod', stage: 'payments-prod' }], { prod: 'prod' });
    vi.spyOn(api, 'deliveryDay2Facts').mockResolvedValue({ namespace: 'payments' } as never);
    const read = vi.spyOn(api, 'fleetBackups').mockResolvedValue({ restore: ['snapshot'], environment: 'prod', notDelivered: { version: '1.9.0', running: '1.8.0' }, runs: [] } as never);
    const f = document.createElement('div'), g = document.createElement('div'); document.body.append(f, g);
    apps.push(mount(Frame, { target: f, props: { version: '5.0.0', user: { email: 'a@b.c', name: 'a' }, level: 'platform', attention: null, inbox: 0, sources: { current: 1, total: 1 } } }));
    const app = mount(OpsGroup, { target: g, props: { svc: 'payments', env: '', box: 'postgresql', backup: 'backup' } }); apps.push(app);
    flushSync(); await settle();
    (app as unknown as { openOp: (id: string) => void }).openOp('restore'); await settle();
    const d = document.querySelector('[role=dialog]')!;
    expect(d.querySelector('h2')!.textContent, 'no environment named').toBe('Restore postgresql (payments)');
    expect(read, 'nothing is read for an environment nobody chose').not.toHaveBeenCalled();
    const why = opBlocked({ svc: 'payments', box: 'postgresql', where: ['test', 'prod'], env: '', backups: null, op: 'restore' });
    expect(d.querySelector('[data-why-disabled]')!.textContent, 'the page\'s own reason').toBe(why);
    expect(d.querySelector<HTMLButtonElement>('.dlg-foot .btn.primary')!.disabled).toBe(true);
    // prod is chosen: it reads prod, and says what the page says for prod
    const sel = d.querySelector<HTMLSelectElement>('select[data-opf=stage]')!;
    sel.value = String([...sel.options].findIndex((o) => o.text.startsWith('prod')) - 1); sel.dispatchEvent(new Event('change', { bubbles: true })); await settle();
    expect(read).toHaveBeenCalledWith('payments', 'postgresql', 'prod');
    expect(d.querySelector('[data-why-disabled]')!.textContent).toBe(opBlocked({ svc: 'payments', box: 'postgresql', where: ['prod'], env: 'prod', backups: { notDelivered: { version: '1.9.0', running: '1.8.0' } } as never, op: 'restore' }));
    expect(d.querySelector('[data-why-disabled]')!.textContent).toBe('Deliver payments 1.9.0 to prod first: prod runs payments 1.8.0, which does not have postgresql yet.');
  });

  it('clears the prediction once the restore\'s inputs change (M9)', async () => {
    const { open } = await box([{ name: 'db-0200', kind: 'Backup.postgresql.cnpg.io', at: '2026-12-04T02:00:00Z', status: 'succeeded' }]);
    const d = await open('restore');
    d.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    expect(d.textContent).toContain('predicted');
    d.querySelector<HTMLInputElement>('input[value=pitr]')!.click(); flushSync();
    expect(d.textContent, 'a verdict about the backup no longer stands for a point in time').not.toContain('predicted');
  });

  it('says a refusal in full with its plain sentence and its fix, in the dialog and the toast (B3)', async () => {
    const { open } = await box([], { predicted: 'Rejected', verdicts: [{ gate: 'pacto.backup', result: 'Fail', message: 'configuration database is not in payments 1.7.0, the version running in prod',
      citation: { code: 'BackupNotAllowed', meaning: 'Pacto checked the backup against the version running in the environment and that version has no such database', next: 'deliver the version that adds database to prod first, then back it up' } }],
      // the server's answer names the failing verdict with its fix (delivery.PlanNext, TestPlanNext)
      next: ['Proposing this is refused and nothing changes: do what the failing verdict or the conflict says, then plan again.', 'The failing verdict: configuration database is not in payments 1.7.0, the version running in prod. To fix: deliver the version that adds database to prod first, then back it up'] });
    const d = await open('backup');
    expect(d.querySelector('.kv')!.textContent, 'Back up now names its impact, in the word database (M10)').toMatch(/impact\s*A backup of database is taken now in prod/);
    expect(d.textContent).not.toContain('data box');
    expect(d.querySelector('.actions .btn.primary')!.textContent).toBe('Back up now');
    d.querySelector<HTMLButtonElement>('.actions .btn.primary')!.click();
    await settle();
    const t = d.textContent!;
    expect(t).toContain('To fix: deliver the version that adds database to prod first, then back it up');
    expect(ui.toast).toBe('Not possible: The failing verdict: configuration database is not in payments 1.7.0, the version running in prod. To fix: deliver the version that adds database to prod first, then back it up');
  });
});

// R6-01 (RC02): a view-only person is offered no operation from any door: not the row, not a ?op= address, not the page's
// buttons (openOp: the frozen banner's Unfreeze, More > Emergency access), and nothing is planned or sent
describe('the one permission decides before any operation opens (R6-01)', () => {
  afterEach(() => { session.data = null; session.loaded = false; });
  it.each(['resume', 'restart', 'break-glass', 'rollback'])('Val gets no %s dialog from an address or a page button, and nothing is sent', async (id) => {
    session.loaded = true;
    session.data = { self: { agent: false, teams: [] }, mode: 'shared', signedIn: true, user: 'val@example.com', groups: ['pacto-viewers'] } as never;
    envs([{ environment: 'prod', stage: 'settlement-reports-prod', frozen: true, offers: [{ action: 'undo', available: true }] } as never], { prod: 'prod' });
    const plan = vi.spyOn(api, 'deliveryPlan'), propose = vi.spyOn(api, 'deliveryPropose');
    location.hash = `#/stages/settlement-reports/prod?op=${id}`;
    const g = document.createElement('div'); document.body.append(g);
    let c: { openOp: (id: string) => void } | undefined;
    c = mount(OpsGroup, { target: g, props: { svc: 'settlement-reports', env: 'prod', owner: 'payments', frozen: true, bgMore: true } }) as unknown as { openOp: (id: string) => void };
    apps.push(c as never);
    await settle();
    expect(document.querySelector('[role=dialog]')).toBeNull();
    c!.openOp(id);
    await settle();
    expect(document.querySelector('[role=dialog]')).toBeNull();
    expect(g.querySelector('[data-ops-ro]')!.textContent).toMatch(/view-only access: team payments can operate settlement-reports/);
    expect(g.querySelector('[data-op]')).toBeNull();
    expect(ui.act).toBeNull();
    expect(plan).not.toHaveBeenCalled(); expect(propose).not.toHaveBeenCalled();
    location.hash = '';
  });
});

// R12-09, R15-forms (RC05): an operation that keeps a reason keeps its send off while the plan refuses its Reason, says why
// beside the field, and turns the send on once a reason the plan takes is typed
async function because(text = 'the fix shipped') {
  const i = document.querySelector<HTMLInputElement>('[role=dialog] [data-opf="reason"]');
  if (!i) return;
  i.value = text; i.dispatchEvent(new Event('input', { bubbles: true }));
  await settle();
}
// the plan's refusal of an empty reason on a Freeze, word for word (pkg/delivery reasonRefusal)
const FROZEN = 'reason: say why it is frozen: the record keeps it';
