// The queue beside the map draws the attention model. It highlights its most important Fix item once, on arrival; when
// that item leaves the list (the scope resolved after the first answer) the new top item is highlighted, so the map never
// keeps a stale highlight.
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import MeQueueHTML from './MeQueueHTML.svelte';
import { attentionOf, draftsOf, type AttInput } from '../data/attention.svelte.ts';
import { draftHref } from '../data/api/drafts.ts';

const finding = (svc: string) => ({ code: 'X', category: 'invalid', severity: 'error', service: svc, summary: 'invalid', entity: { key: `service:${svc}`, label: svc } }) as never;
const input = (svcs: string[], over: Partial<AttInput> = {}): AttInput => ({ agent: false, label: 'the payments team', findings: svcs.map(finding), waits: [], decisions: [], drafts: [], ciGap: null, ...over });

describe('MeQueueHTML', () => {
  it('re-highlights the top item when the highlighted one leaves the list, and not on a refresh that keeps it', () => {
    const calls: (string | null)[] = [];
    const props = $state({ probs: [], model: attentionOf(input(['catalog', 'orders'])), onhi: (pk: string | null) => calls.push(pk) });
    const app = mount(MeQueueHTML, { target: document.body, props });
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['catalog', 'orders', 'ledger']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.model = attentionOf(input(['payments', 'orders']));
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract', 'checks:payments:contract']);
    unmount(app);
  });

  it('lists the agent drafts waiting for a person under Review, linked to the page that owns them, with the sum shown', () => {
    const drafts = draftsOf({ drafts: [{ id: 'd-1', kind: 'settings', name: 'pacto-settings', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }], hidden: 0, asOf: '2026-12-07T10:00:00Z' } as never, draftHref);
    const app = mount(MeQueueHTML, { target: document.body, props: { probs: [], model: attentionOf(input([], { drafts })) } });
    flushSync();
    const li = document.querySelector('[data-mqdraft="draft:d-1"]')!;
    expect(li.querySelector('a')!.getAttribute('href')).toBe('#/settings');
    expect(li.textContent).toContain("an agent's draft to review");
    expect([...li.querySelectorAll('button')].map((b) => b.dataset.act)).toEqual(['draft-publish:d-1', 'draft-withdraw:d-1']);
    expect(document.querySelector('#mq-review')!.textContent).toBe('Review 1');
    expect(document.querySelector('#mq-sum')!.textContent).toBe('Decide 0 + Fix 0 + Review 1 = 1 for the payments team');
    unmount(app);
  });
});
