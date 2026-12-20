import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { BlockDraftList } from '../../../lib/api.ts';

const { plan, publish, withdraw, blockList, blockGet } = vi.hoisted(() => ({ plan: vi.fn(), publish: vi.fn(), withdraw: vi.fn(), blockList: vi.fn(), blockGet: vi.fn() }));
vi.mock('../../../lib/api.ts', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api.ts')>()),
  api: { blockDrafts: vi.fn(), blockDraftPlan: plan, blockDraftPublish: publish, blockDraftWithdraw: withdraw, blockList, blockGet },
}));

import { draftNeeds, installDrafts } from './drafts.ts';
import { actions, confirmAct } from '../../kit/acting.ts';
import { ui } from '../../ui.svelte.ts';

const list = (o: Partial<BlockDraftList> = {}): BlockDraftList => ({
  drafts: [{ id: 'draft-3', kind: 'service', name: 'legacy-billing', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }],
  hidden: 0, asOf: '2026-12-07T10:00:00Z', ...o,
});

describe('agent drafts in Needs you', () => {
  beforeEach(() => { plan.mockReset(); publish.mockReset(); withdraw.mockReset(); blockList.mockReset().mockResolvedValue({ blocks: [] }); blockGet.mockReset(); });

  it('lists each draft with Review and publish and Withdraw, never applied, and counts what the view hides', () => {
    const [n] = draftNeeds(list({ hidden: 2 }));
    expect(n.key).toBe('draft:draft-3');
    expect(n.title).toBe("service legacy-billing: an agent's draft to review");
    expect(n.href).toBe('#/services/legacy-billing');
    expect(n.acts).toEqual([['draft-publish:draft-3', 'Review and publish'], ['draft-withdraw:draft-3', 'Withdraw']]);
    expect(n.ev).toContain('planned by claude@acme');
    expect(n.ev).toContain('never applied');
    expect(n.ev).toMatch(/2 more drafts you may not see$/);
  });

  it('links each draft to the page that owns its kind and lists it there, never a page without it (#600 M15l P10)', async () => {
    const { draftHref, draftKindsAt } = await import('./drafts.ts');
    expect(draftHref({ kind: 'settings', name: 'pacto-settings' })).toBe('#/settings');
    expect(draftHref({ kind: 'agent-access', name: 'reviewers' })).toBe('#/settings?open=set-agents');
    expect(draftHref({ kind: 'source', name: 'argo' })).toBe('#/sources');
    expect(draftHref({ kind: 'policy', name: 'prod-gate' })).toBe('#/build');
    expect(draftHref({ kind: 'golden-path', name: 'web' })).toBe('#/build/golden-paths/web');
    expect(draftHref({ kind: 'offering', name: 'pg' })).toBe('#/build/offer/pg');
    expect(draftHref({ kind: 'something-new', name: 'x' })).toBe('#/build');
    expect(draftHref({ kind: 'adapter', name: 'pg' })).toBe('#/adapters/pg');
    expect(draftKindsAt('#/settings').sort()).toEqual(['agent-access', 'settings']);
    expect(draftKindsAt('#/sources')).toEqual(['source']);
    expect(draftKindsAt('#/build')).toEqual([]);
  });

  it('shows nothing when the drafts are unread: unknown is never "none pending" and never a row', () => {
    expect(draftNeeds(null)).toEqual([]);
  });

  it('plans the draft again for the person and publishes it once confirmed', async () => {
    installDrafts();
    plan.mockResolvedValue({ kind: 'service', name: 'legacy-billing', intentDigest: 'sha256:b', grade: 'NON_BREAKING', impact: [{ service: 'checkout', why: 'reads it' }] });
    publish.mockResolvedValue({ id: 'draft-3', state: 'published', ref: 'oci://r/legacy-billing:0.1.0' });
    draftNeeds(list());
    const sp = await actions.plan('draft-publish:draft-3');
    expect(sp?.title).toBe("Approve and publish: service legacy-billing, an agent's draft, planned by claude@acme");
    expect(sp?.plan).toContain('checkout: reads it');
    expect(sp?.facts).toContainEqual(['Intent digest', 'sha256:b']);
    expect(await actions.confirm('draft-publish:draft-3')).toEqual({ receipt: 'r/legacy-billing:0.1.0' });
    expect(publish).toHaveBeenCalledWith('draft-3');
  });

  it('shows a refused plan with its refusal and the draft intent digest', async () => {
    installDrafts();
    plan.mockRejectedValue(Object.assign(new Error('refused'), { blockPlan: { intentDigest: 'sha256:c', refusals: [{ code: 'PlanStale', message: 'the block moved' }] } }));
    const sp = await actions.plan('draft-publish:draft-3');
    expect(sp?.refused).toBe('The plan changed after you reviewed it. The block moved. Review the new plan, then confirm again.');
    expect(sp?.facts).toEqual([['Intent digest', 'sha256:c']]);
  });

  it('withdraws a draft', async () => {
    installDrafts();
    withdraw.mockResolvedValue({ id: 'draft-3', state: 'withdrawn' });
    // cold test 14 B2: a draft is named by its title, never its id
    expect((await actions.plan('draft-withdraw:draft-3'))?.title).toBe('Withdraw: service legacy-billing');
    expect(await actions.confirm('draft-withdraw:draft-3')).toEqual({ receipt: 'service legacy-billing: withdrawn' });
  });

  // every demo draft opens on a non-empty before and after: the seeded agent draft accepts an offering not published yet
  // (every field is new) and a person's ask edits a published service (only what it changes)
  it('renders every demo draft as a non-empty before and after', async () => {
    installDrafts();
    plan.mockResolvedValueOnce({ kind: 'offering', name: 's3-bucket', intentDigest: 'sha256:d', declarations: 'kind: offering\nname: s3-bucket\nversion: 0.1.0\nowner: team-storage\n' });
    const seeded = await actions.plan('draft-publish:1-abc');
    expect(seeded!.deltas!.length).toBeGreaterThan(0);
    expect(seeded!.deltas).toContainEqual({ key: 'owner', from: '', to: 'team-storage' });
    blockList.mockResolvedValue({ blocks: [{ name: 'payments-service', kind: 'service', ref: 'oci://r/payments-service:2.2.0' }] });
    blockGet.mockResolvedValue({ declarations: 'service:\n  name: payments-service\n  size: small\n  retention: 30 days\n' });
    plan.mockResolvedValueOnce({ kind: 'service', name: 'payments-service', intentDigest: 'sha256:e', declarations: 'service:\n  name: payments-service\n  size: large\n  retention: 90 days\n' });
    const ask = await actions.plan('draft-publish:2-ask-0');
    expect(ask!.deltas).toEqual([{ key: 'service.size', from: 'small', to: 'large' }, { key: 'service.retention', from: '30 days', to: '90 days' }]);
    expect(blockGet).toHaveBeenCalledWith({ ref: 'oci://r/payments-service:2.2.0', detail: 'code' });
  });

  it('never says Published for a publish that waits for a second signature', async () => {
    installDrafts();
    plan.mockResolvedValue({ kind: 'service', name: 'legacy-billing', intentDigest: 'sha256:b' });
    publish.mockResolvedValue({ id: 'draft-3', state: 'published', ref: 'oci://r/legacy-billing:0.1.0-draft.1', draft: true });
    const sp = (await actions.plan('draft-publish:draft-3'))!;
    const d = await actions.confirm('draft-publish:draft-3');
    expect(JSON.stringify(d)).not.toMatch(/Published/);
    await actions.plan('draft-publish:draft-3');
    await confirmAct('draft-publish:draft-3', sp);
    expect(ui.toast).not.toMatch(/Published/);
    expect(ui.toast).toMatch(/second person signs it/);
  });

  // cold test 12 C18: a draft's title says what it changes and credits whoever planned it; agent only for an agent
  it('titles each draft by what it changes and credits the person who planned it', async () => {
    const { draftTitle, draftCredit } = await import('./drafts.ts');
    const d = { id: 'a1', kind: 'offering', name: 'postgresql', author: 'alice@example.com', authorSource: 'reviewed' as const, actorClass: 'person', intentDigest: 'sha256:a', createdAt: '', expiresAt: '2026-12-14T10:00:00Z',
      fields: ['adapters.prod.ref', 'adapters.prod.values.region', 'allowedAccounts'] };
    expect(draftTitle(d)).toBe('Change adapters and allowed accounts of offering postgresql');
    expect(draftTitle({ ...d, fields: ['service.owner.team'] })).toBe('Change owner of offering postgresql');
    expect(draftCredit(d)).toBe('proposed by alice@example.com');
    const [n] = draftNeeds(list({ drafts: [d] }));
    expect(n.title).toBe('Change adapters and allowed accounts of offering postgresql: a draft to review');
    expect(n.ev).toContain('Proposed by alice@example.com');
    expect(n.ev).not.toContain(n.key.slice(6));
    expect(n.ev).not.toMatch(/agent/);
  });

  // cold test 12 B8 and C4: what the server says the person may not publish never counts as needing them; their own waits
  // on others, with the server's reason
  it('keeps a draft the person may not publish out of Needs you, their own under Waiting with the reason', async () => {
    const { draftAsked } = await import('./drafts.ts');
    const mine = { id: 'a1', kind: 'offering', name: 'postgresql', author: 'alice@example.com', authorSource: 'reviewed' as const, actorClass: 'person', intentDigest: 'sha256:a', createdAt: '', expiresAt: '2026-12-14T10:00:00Z',
      fields: ['allowedAccounts'], notPublishable: 'you planned this draft yourself: a person who may publish offering postgresql reviews and publishes it' };
    const theirs = { ...mine, id: 'b1', author: 'bob@example.com', notPublishable: 'only team platform publishes a offering' };
    const l = list({ drafts: [mine, theirs, ...list().drafts!] });
    expect(draftNeeds(l).map((n) => n.key)).toEqual(['draft:draft-3']);
    expect(draftAsked(l, 'alice@example.com')).toEqual([{ key: 'draft:a1', title: 'Change allowed accounts of offering postgresql', href: '#/build/offer/postgresql',
      why: 'Waits for review: you planned this draft yourself: a person who may publish offering postgresql reviews and publishes it' }]);
    expect(draftAsked(l, '')).toEqual([]);
    // the review dialog refuses it with the same words the server refuses the publish with
    installDrafts();
    plan.mockResolvedValue({ kind: 'offering', name: 'postgresql', intentDigest: 'sha256:b', base: 'a: 1\n', declarations: 'a: 1\n' });
    expect((await actions.plan('draft-publish:a1'))?.refused).toBe(mine.notPublishable);
  });

  // cold test 12 B5: the review diffs against the revision the draft was planned on, never against an empty document
  it('shows a one-field draft as exactly one changed field, against the base the server answers', async () => {
    installDrafts();
    const base = 'pactoVersion: "2.6"\nservice:\n  name: postgresql\n  owner: infra-data\nallowedAccounts: []\n';
    plan.mockResolvedValue({ kind: 'offering', name: 'postgresql', intentDigest: 'sha256:f', base, declarations: base.replace('allowedAccounts: []', 'allowedAccounts: ["123456789012"]') });
    const sp = await actions.plan('draft-publish:one');
    expect(sp!.deltas).toEqual([{ key: 'allowedAccounts', from: '', to: '123456789012' }]);
    expect(blockGet).not.toHaveBeenCalled();
    // an offering's adapter lives in its producers file: the file diffs against the same revision
    plan.mockResolvedValue({ kind: 'offering', name: 'postgresql', intentDigest: 'sha256:g', base, declarations: base, files: { 'producers.yaml': 'adapter: aws\nregion: eu\n' }, baseFiles: { 'producers.yaml': 'adapter: cnpg\nregion: eu\n' } });
    expect((await actions.plan('draft-publish:two'))!.deltas).toEqual([{ key: 'adapter', from: 'cnpg', to: 'aws' }]);
  });
});
