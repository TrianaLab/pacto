import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { BlockDraftList } from '../../../lib/api.ts';

const { plan, publish, withdraw } = vi.hoisted(() => ({ plan: vi.fn(), publish: vi.fn(), withdraw: vi.fn() }));
vi.mock('../../../lib/api.ts', async (orig) => ({
  ...(await orig<typeof import('../../../lib/api.ts')>()),
  api: { blockDrafts: vi.fn(), blockDraftPlan: plan, blockDraftPublish: publish, blockDraftWithdraw: withdraw },
}));

import { draftNeeds, installDrafts } from './drafts.ts';
import { actions } from '../../kit/acting.ts';

const list = (o: Partial<BlockDraftList> = {}): BlockDraftList => ({
  drafts: [{ id: 'draft-3', kind: 'service', name: 'legacy-billing', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }],
  hidden: 0, asOf: '2026-12-07T10:00:00Z', ...o,
});

describe('agent drafts in Needs you', () => {
  beforeEach(() => { plan.mockReset(); publish.mockReset(); withdraw.mockReset(); });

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
    expect(draftHref({ kind: 'golden-path', name: 'web' })).toBe('#/golden-paths/web');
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
    const sp = await actions.plan('draft-publish:draft-3');
    expect(sp?.title).toBe("Publish service legacy-billing: the agent's draft draft-3");
    expect(sp?.plan).toContain('checkout: reads it');
    expect(sp?.facts).toContainEqual(['Intent digest', 'sha256:b']);
    expect(await actions.confirm('draft-publish:draft-3')).toEqual({ receipt: 'Published oci://r/legacy-billing:0.1.0' });
    expect(publish).toHaveBeenCalledWith('draft-3');
  });

  it('shows a refused plan with its refusal and the draft intent digest', async () => {
    installDrafts();
    plan.mockRejectedValue(Object.assign(new Error('refused'), { blockPlan: { intentDigest: 'sha256:c', refusals: [{ code: 'PlanStale', message: 'the block moved' }] } }));
    const sp = await actions.plan('draft-publish:draft-3');
    expect(sp?.refused).toBe('PlanStale: the block moved');
    expect(sp?.facts).toEqual([['Intent digest', 'sha256:c']]);
  });

  it('withdraws a draft', async () => {
    installDrafts();
    withdraw.mockResolvedValue({ id: 'draft-3', state: 'withdrawn' });
    expect((await actions.plan('draft-withdraw:draft-3'))?.title).toBe("Withdraw the agent's draft draft-3");
    expect(await actions.confirm('draft-withdraw:draft-3')).toEqual({ receipt: 'draft-3 withdrawn' });
  });
});
