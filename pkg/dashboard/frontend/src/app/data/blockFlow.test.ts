import { describe, it, expect, vi, beforeEach } from 'vitest';
import { api } from '../../lib/api.ts';
import { createBlockFlow, changing, isChanging } from './blockFlow.svelte.ts';
import { session } from '../../lib/session.svelte.ts';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
// the owner of a kind is the server's (the session's kindOwners, as pkg/dashboard TestSessionKindOwners writes them)
const kindOwners = (JSON.parse(readFileSync(join(__dirname, '../../../../testdata/kind-owners.json'), 'utf8')) as { kindOwners: Record<string, string> }).kindOwners;

const plan = (d: string) => ({ intentDigest: d, declarations: d, refusals: [] }) as never;
describe('the block flow (frontend-07)', () => {
  beforeEach(() => vi.restoreAllMocks());

  // R15-fields: a new service's claims wait for its first revision (then), so the client used to judge their required fields
  // itself (review.ts requiredChecks over missingOf). The server judges them before the publish: each configuration a then
  // change consumes, by its pinned reference, through POST /api/block/check, and its refusals stop the one Review
  it('the server judges the values a then change consumes before the set publishes, and its refusal stops the publish', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:s'));
    const check = vi.spyOn(api, 'blockCheck').mockResolvedValue({ refusals: [{ code: 'ParameterRequired', path: 'values.host', message: 'values.host is required by this offering and has no value' }] } as never);
    const pinned = 'oci://reg.io/acme/http-route:1.0.0@sha256:d';
    const later = () => [{ kind: 'service', name: 'pay', edit: { add_configuration_refs: [{ name: 'web', ref: pinned, values: { visibility: 'public' } }, { name: 'bare', ref: 'grpc-route' }], set_environment_values: [{ environment: 'prod', configuration: 'web', values: { host: 'pay.example.io' } }] } }] as never;
    const f = createBlockFlow(() => [{ kind: 'service', name: 'pay', start: { scratch: {} } }] as never, { set: true, then: later });
    await f.preview();
    // only a pinned reference is judged now (a bare name is pinned and judged by the plan after the publish)
    expect(check).toHaveBeenCalledTimes(1);
    expect(check).toHaveBeenCalledWith({ ref: pinned, values: { visibility: 'public' }, environments: { prod: { visibility: 'public', host: 'pay.example.io' } } });
    expect(f.errs).toEqual([{ code: 'ParameterRequired', message: 'service pay: web: values.host is required by this offering and has no value', path: 'web.values.host', configuration: 'web', of: 'pay' }]);
    expect(f.ready, 'Publish waits for the value').toBe(false);
    check.mockResolvedValue({ refusals: [] } as never);
    await f.preview();
    expect(f.errs).toEqual([]);
    expect(f.ready).toBe(true);
  });

  // path-graph 34: the builder found the block a refusal is about from a second list rebuilt in errs' order, which left the
  // later changes out, so their refusals showed with no Select (a dead end). Every refusal of a plan or a later change
  // names the change it refuses (of) and the configuration it serves
  it('names the change and the configuration of every refusal it holds, the later changes\' too', async () => {
    vi.spyOn(api, 'blockPlan').mockImplementation(async (c) => ({ intentDigest: '', declarations: '', refusals: [{ code: 'ParameterRequired', path: 'values.database', message: 'required', configuration: 'lgtm' }] }) as never);
    vi.spyOn(api, 'blockCheck').mockResolvedValue({ refusals: [{ code: 'ParameterRequired', path: 'values.host', message: 'required' }] } as never);
    const pinned = 'oci://reg.io/acme/http-route:1.0.0@sha256:d';
    const f = createBlockFlow(() => [{ kind: 'service', name: 'pay', edit: {} }, { kind: 'service', name: 'web-a', edit: {} }] as never, { named: true, then: () => [{ kind: 'service', name: 'fresh', edit: { add_configuration_refs: [{ name: 'route', ref: pinned, values: {} }] } }] as never });
    await f.preview();
    expect(f.errs.map((r) => [r.of, r.configuration])).toEqual([['pay', 'lgtm'], ['web-a', 'lgtm'], ['fresh', 'route']]);
  });

  it('a flow that proposes sends each planned change to the owning team as a draft and never publishes it (cold test 11 B5)', async () => {
    // cold test 14 B1: a proposal plans as its ask stores it, never as a plain plan
    const plain = vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:x'));
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue(plan('sha256:p'));
    const pub = vi.spyOn(api, 'blockPublish');
    const ask = vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({} as never);
    const f = createBlockFlow(() => [{ kind: 'offering', name: 'postgresql', edit: { 'service.owner.team': 'payments' } }] as never, { propose: () => 'platform' });
    expect(f.proposeTo).toBe('platform');
    await f.preview();
    expect(await f.publish()).toBe(true);
    expect(ask).toHaveBeenCalledWith({ kind: 'offering', name: 'postgresql', edit: { 'service.owner.team': 'payments' } });
    expect(pub).not.toHaveBeenCalled();
    expect(plain).not.toHaveBeenCalled();
    expect(f.proposed).toBe('platform');
  });

  // R14-08 (RC46): one action is one request. After a reload the same change laid over the page again plans as sent: the flow
  // says it waits for the team and offers no second Send (Settings returned as unsent and resent into AlreadyWaiting)
  it('a change already sent to a team reads as sent on the next preview, never as one to send again (R14-08)', async () => {
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue(plan('sha256:p'));
    vi.spyOn(api, 'blockDraftAsk').mockResolvedValue({} as never);
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [], hidden: 0, asOf: '' } as never);
    const body = () => [{ kind: 'settings', values: { replicaCount: 3 } }] as never;
    const sent = createBlockFlow(body, { propose: () => 'platform' });
    await sent.preview();
    expect(await sent.publish()).toBe(true);
    const again = createBlockFlow(body, { propose: () => 'platform' });
    await again.preview();
    expect(again.ready, 'no second Send').toBe(false);
    expect(again.proposed, 'it reads as sent to platform').toBe('platform');
  });

  it('a service started from a golden path is the team\'s new service, never a change to team platform\'s golden path (r13 UC-GP-CREATE)', async () => {
    session.data = { self: { agent: false, teams: ['payments'] }, mode: 'shared', signedIn: true, user: 'alice@example.com', groups: ['team-payments'], kindOwners } as never; session.loaded = true;
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:x'));
    vi.spyOn(api, 'blockDraftAskPlan').mockResolvedValue(plan('sha256:p'));
    try {
      const start = createBlockFlow(() => [{ kind: 'golden-path', name: 'invoice-runs', owner: 'payments', start: { 'golden-path': 'http-service' } }] as never);
      await start.preview();
      expect(start.proposeTo).toBe('');
      // editing the golden path itself still goes to its owner, team platform
      const edit = createBlockFlow(() => [{ kind: 'golden-path', name: 'http-service', edit: {} }] as never);
      await edit.preview();
      expect(edit.proposeTo).toBe('platform');
    } finally { session.data = null; }
  });

  it('a preview for the old input that answers after an edit is dropped, and publish sends the changes it planned', async () => {
    let name = 'a';
    let release!: (v: unknown) => void;
    vi.spyOn(api, 'blockPlan').mockImplementationOnce(() => new Promise((r) => (release = r)) as never).mockResolvedValueOnce(plan('sha256:new'));
    const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'r' } as never);
    const ev = vi.fn(); window.addEventListener('pacto:refresh', ev);
    const f = createBlockFlow(() => [{ kind: 'offering', name, values: { n: name } }] as never);
    const old = f.preview();
    name = 'b';
    await f.preview();
    release(plan('sha256:old'));
    await old;
    expect(f.plan?.intentDigest).toBe('sha256:new');
    name = 'c'; // an edit after the preview is not what was reviewed
    expect(await f.publish()).toBe(true);
    expect(pub).toHaveBeenCalledWith({ kind: 'offering', name: 'b', values: { n: 'b' }, intentDigest: 'sha256:new' });
    expect(ev).toHaveBeenCalledTimes(1);
    expect(f.ready).toBe(false);
  });

  it('names the refusals by block, keeps a call failure and never publishes without a digest', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValueOnce({ intentDigest: 'd1', refusals: [] } as never).mockRejectedValueOnce(new Error('down'));
    const pub = vi.spyOn(api, 'blockPublish');
    const f = createBlockFlow(() => [{ kind: 'ladder', name: 'map' }, { kind: 'placement', name: 'p' }] as never);
    await f.preview();
    expect(f.errs).toEqual([{ code: '', message: 'placement p: down', of: 'p' }]); // a call that never reached the server has no code (R15-fields)
    expect(f.ready).toBe(false);
    expect(await f.publish()).toBe(false);
    expect(pub).not.toHaveBeenCalled();
  });

  it('reads a draft that cannot plan as its refusal', async () => {
    const f = createBlockFlow(() => ({ code: 'BadYaml', message: 'line 3' }));
    await f.preview();
    expect(f.errs).toEqual([{ code: 'BadYaml', message: 'line 3' }]);
    expect(f.busy).toBe(false);
  });

  // Store test (#600 M16 phase 1, test c): no zone shows the old shape once the result reads Published. Until the block
  // list serves the published reference the flow has not published as far as any page is concerned, and the object reads
  // Changing; the pages re-read before the result appears.
  it('says Published only once the store serves the new revision, and marks the object Changing until then', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:d'));
    vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'oci://reg/gates/prod-approval:2@sha256:new' } as never);
    let served = false;
    const seen: { published: number; changing: boolean }[] = [];
    const f = createBlockFlow(() => [{ kind: 'gate', name: 'prod-approval' }] as never);
    vi.spyOn(api, 'blockList').mockImplementation(async () => {
      seen.push({ published: f.published.length, changing: isChanging('gate', 'prod-approval') });
      return { blocks: [{ kind: 'gate', name: 'prod-approval', ref: served ? 'reg/gates/prod-approval:2@sha256:new' : 'reg/gates/prod-approval:1@sha256:old' }] } as never;
    });
    // a zone that re-reads on the refresh reads the new shape, and the result is not drawn yet
    const atRefresh: { published: number; ref: string }[] = [];
    const onRefresh = async () => { const published = f.published.length; const l = await api.blockList({ kind: 'gate' }); atRefresh.push({ published, ref: l.blocks![0].ref }); };
    window.addEventListener('pacto:refresh', onRefresh);
    await f.preview();
    setTimeout(() => (served = true), 600);
    expect(await f.publish()).toBe(true);
    window.removeEventListener('pacto:refresh', onRefresh);
    // while the old revision was served: never Published, always Changing
    const before = seen.filter((x) => x.changing);
    expect(before.length).toBeGreaterThan(1);
    expect(before.every((x) => x.published === 0)).toBe(true);
    expect(f.published.map((p) => p.ref)).toEqual(['oci://reg/gates/prod-approval:2@sha256:new']);
    expect(changing.keys).toEqual([]);
    await new Promise((r) => setTimeout(r, 0));
    expect(atRefresh[0]).toEqual({ published: 0, ref: 'reg/gates/prod-approval:2@sha256:new' });
  });

  it('a set publishes every plan as one ordered publish under one change set, and Publish again resumes from the failed step', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValueOnce(plan('sha256:a')).mockResolvedValueOnce(plan('sha256:b'));
    const set = vi.spyOn(api, 'blockPublishSet')
      .mockResolvedValueOnce({ changeSet: 'cs-1', steps: [{ kind: 'service', name: 'a', status: 'published', ref: 'oci://r/a:1' }, { kind: 'service', name: 'b', status: 'failed', code: 'PlanStale', error: 'moved' }] } as never)
      .mockResolvedValueOnce({ changeSet: 'cs-1', steps: [{ kind: 'service', name: 'a', status: 'skipped' }, { kind: 'service', name: 'b', status: 'published', ref: 'oci://r/b:1' }] } as never)
      .mockRejectedValueOnce(new Error('down'));
    const f = createBlockFlow(() => [{ kind: 'service', name: 'a' }, { kind: 'service', name: 'b' }] as never, { set: true });
    await f.preview();
    expect(await f.publish()).toBe(false);
    expect(set).toHaveBeenLastCalledWith({ changes: [{ kind: 'service', name: 'a', intentDigest: 'sha256:a' }, { kind: 'service', name: 'b', intentDigest: 'sha256:b' }] });
    expect(f.errs[0]).toMatchObject({ code: 'PlanStale', message: 'service b: moved; Publish again resumes from it' });
    expect(f.ready).toBe(true);
    expect(await f.publish()).toBe(true);
    expect(set).toHaveBeenLastCalledWith(expect.objectContaining({ changeSet: 'cs-1', resumeFrom: 1 }));
    expect(f.published.map((p) => p.ref)).toEqual(['oci://r/b:1']);
    expect(f.steps?.changeSet).toBe('cs-1');
    f.reset();
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:c'));
    await f.preview();
    expect(await f.publish()).toBe(false);
    expect(f.errs[0].message).toContain('down');
  });

  it('a set publishes what waited for it right after, planned against what it published, in the same change set', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValueOnce(plan('sha256:new')).mockResolvedValueOnce(plan('sha256:edit')).mockResolvedValueOnce(plan('sha256:n2')).mockResolvedValueOnce({ refusals: [{ code: 'AttachmentNotAccepted', message: 'no' }] } as never);
    const set = vi.spyOn(api, 'blockPublishSet')
      .mockResolvedValueOnce({ changeSet: 'cs-9', steps: [{ kind: 'service', name: 'svc', status: 'published', ref: 'oci://r/svc:0.1.0' }] } as never)
      .mockResolvedValueOnce({ changeSet: 'cs-9', steps: [{ kind: 'service', name: 'svc', status: 'published', ref: 'oci://r/svc:0.2.0' }] } as never)
      .mockResolvedValueOnce({ changeSet: 'cs-10', steps: [{ kind: 'service', name: 'svc', status: 'published', ref: 'oci://r/svc:0.1.0' }] } as never);
    // the service's page reads back what the set published last (R5-01: an unreadable page is never served)
    vi.spyOn(api, 'fleetEntityDetail').mockImplementation(async () => { const r = (await set.mock.results.at(-1)?.value) as { steps: { ref: string }[] }; const v = r.steps[0].ref.split(':').pop(); return { service: { publishedRevision: { label: `svc ${v}`, key: `svc@${v}` } } } as never; });
    const seen: string[] = [];
    const f = createBlockFlow(() => [{ kind: 'service', name: 'svc', start: { scratch: {} } }] as never, { set: true, then: (d) => { seen.push(d.changeSet); return [{ kind: 'service', name: 'svc', edit: { attach: [] } }] as never; } });
    await f.preview();
    expect(await f.publish()).toBe(true);
    expect(set).toHaveBeenLastCalledWith({ changes: [{ kind: 'service', name: 'svc', edit: { attach: [] }, intentDigest: 'sha256:edit' }], changeSet: 'cs-9' });
    expect(f.steps?.steps?.map((x) => x.ref)).toEqual(['oci://r/svc:0.1.0', 'oci://r/svc:0.2.0']);
    // the preview asks for what waits with nothing published yet (laterChecks judges what it can), the publish with the set
    expect(seen).toEqual(['', 'cs-9']);
    // what runs right after is refused: the first blocks stay published and the refusal says so
    f.reset();
    await f.preview();
    expect(await f.publish()).toBe(false);
    expect(f.published.map((p) => p.ref)).toEqual(['oci://r/svc:0.1.0']);
    expect(f.errs[0]).toMatchObject({ code: 'AttachmentNotAccepted', message: 'service svc: no; it was to run right after the blocks above, which published' });
  });
});

// U03: a service publish whose reference names no version and no digest (an exception record) cannot be read back, so it
// counts as served, never as a publish Pacto is unsure of
import { untilServed } from './blockFlow.svelte.ts';
import { api as api2 } from '../../lib/api.ts';
describe('untilServed', () => {
  it('counts a reference it cannot match as served', async () => {
    const spy = vi.spyOn(api2, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { key: 'x', label: 'x 1.0.0' } } } as never);
    expect(await untilServed('service', 'payments-batch', 'demo.pacto.local/payments-batch', undefined, 1)).toBe(true);
    expect(await untilServed('service', 'payments-batch', 'demo.pacto.local/payments-batch:2.0.0', undefined, 1)).toBe(false);
    spy.mockRestore();
  });
  it('reads a block back by its digest, whether the list names it with its tag or without', async () => {
    const list = async () => ({ blocks: [{ name: 'payments-stack', ref: 'demo.pacto.local/payments-stack@sha256:ab12' }] }) as never;
    expect(await untilServed('offering', 'payments-stack', 'oci://demo.pacto.local/payments-stack:0.1.0@sha256:ab12', list, 1)).toBe(true);
    expect(await untilServed('offering', 'payments-stack', 'oci://demo.pacto.local/payments-stack:0.1.0@sha256:cd34', list, 1)).toBe(false);
  });
});

// W01 RC03: a block list that holds blocks of the kind but not the one published has not served it, so the result is
// Not confirmed, never Published; a kind the list holds nothing of cannot be waited on
describe('untilServed over the block list', () => {
  const list = (blocks: { name: string; ref: string }[]) => (async (q: { q?: string }) => ({ blocks: blocks.filter((b) => !q.q || b.name === q.q) })) as never;
  it('waits for a block of an indexed kind and gives up as not served', async () => {
    expect(await untilServed('offering', 'event-queue', 'demo.pacto.local/event-queue:0.1.0', list([{ name: 'postgresql', ref: 'demo.pacto.local/postgresql:1.0.0' }]), 1)).toBe(false);
    expect(await untilServed('offering', 'event-queue', 'demo.pacto.local/event-queue:0.1.0', list([{ name: 'event-queue', ref: 'demo.pacto.local/event-queue:0.1.0' }]), 1)).toBe(true);
    // R5-01 (RC03): a list that indexes nothing of the kind has not shown it: never assumed served
    expect(await untilServed('ladder', 'x', 'demo.pacto.local/x:1', list([]), 1)).toBe(false);
  });
});

// R9-06 (RC75): a plan is made of plain data, and a browser fault on the way says the one human sentence, never its own words
describe('R9-06: plans are plain data, refusals human (RC75)', () => {
  beforeEach(() => vi.restoreAllMocks());
  it('a change held as reactive state plans as data structuredClone takes', async () => {
    let got: unknown = null;
    vi.spyOn(api, 'blockPlan').mockImplementation(async (c) => { got = c; return plan('sha256:x'); });
    const c = new Proxy({ kind: 'ladder', name: 'platform-map', values: new Proxy({ environments: [{ name: 'dev' }] }, {}) }, {});
    const f = createBlockFlow(() => [c] as never);
    await f.preview();
    expect(() => structuredClone(got)).not.toThrow();
    expect(f.errs).toEqual([]);
  });
  it('a DataCloneError thrown while planning or gathering the changes reads as the human sentence', async () => {
    const { PAGE_TEXT } = await import('./errors.ts');
    const boom = new DOMException("Failed to execute 'structuredClone' on 'Window': #<Object> could not be cloned.", 'DataCloneError');
    vi.spyOn(api, 'blockPlan').mockRejectedValue(boom);
    const f = createBlockFlow(() => [{ kind: 'offering', name: 'pg' }] as never);
    await f.preview();
    expect(f.errs.map((e) => e.message)).toEqual([PAGE_TEXT]);
    const g = createBlockFlow(() => { throw boom; });
    await g.preview();
    expect(g.errs.map((e) => e.message)).toEqual([PAGE_TEXT]);
  });
});

// R15-fields: what a set says when a step fails or a waiting change does not plan is the server's code and words, and a
// page that waits (a read on its way, a draft another tab moved) holds the plan without a refusal or a code
import { ApiError } from '../../lib/api.ts';
describe('served failures and holds (R15-fields)', () => {
  beforeEach(() => vi.restoreAllMocks());
  it('a failed step reads its served code, and a waiting change that did not plan reads its served refusal', async () => {
    vi.spyOn(api, 'blockPlan').mockResolvedValueOnce(plan('sha256:a')).mockRejectedValueOnce(new ApiError(422, 'Pacto planned no intent digest for this change, so nothing can publish it: plan it again', 'Unplannable'));
    vi.spyOn(api, 'blockPublishSet').mockResolvedValueOnce({ changeSet: 'cs-1', steps: [{ kind: 'service', name: 'a', status: 'published', ref: 'oci://r/a:1' }] } as never);
    vi.spyOn(api, 'fleetEntityDetail').mockResolvedValue({ service: { publishedRevision: { label: 'a 1', key: 'a@1' } } } as never);
    const f = createBlockFlow(() => [{ kind: 'service', name: 'a' }] as never, { set: true, then: (d) => (d.changeSet ? [{ kind: 'service', name: 'a', edit: { attach: [] } }] : []) as never });
    await f.preview();
    expect(await f.publish()).toBe(false);
    expect(f.errs[0]).toEqual({ code: 'Unplannable', message: 'service a: Pacto planned no intent digest for this change, so nothing can publish it: plan it again; it was to run right after the blocks above, which published' });
    vi.restoreAllMocks();
    vi.spyOn(api, 'blockPlan').mockResolvedValue(plan('sha256:b'));
    vi.spyOn(api, 'blockPublishSet').mockResolvedValue({ changeSet: 'cs-2', steps: [{ kind: 'service', name: 'b', status: 'failed', code: 'CallFailed', error: 'the registry closed the connection' }] } as never);
    const g = createBlockFlow(() => [{ kind: 'service', name: 'b' }] as never, { set: true });
    await g.preview();
    expect(await g.publish()).toBe(false);
    expect(g.errs[0]).toEqual({ code: 'CallFailed', message: 'service b: the registry closed the connection; Publish again resumes from it' });
  });
  it('a hold plans nothing, is no refusal and keeps Publish off', async () => {
    const p = vi.spyOn(api, 'blockPlan');
    const f = createBlockFlow(() => ({ hold: 'reading', why: 'Pacto is reading what postgresql brings to the service' }));
    await f.preview();
    expect(p).not.toHaveBeenCalled();
    expect(f.hold).toEqual({ hold: 'reading', why: 'Pacto is reading what postgresql brings to the service' });
    expect(f.errs).toEqual([]);
    expect(f.refused).toBeNull();
    expect(f.ready).toBe(false);
    f.reset();
    expect(f.hold).toBeNull();
  });
});
