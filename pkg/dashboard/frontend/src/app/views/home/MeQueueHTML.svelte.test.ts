// The queue beside the map highlights its most important item once, on arrival; when that item leaves the list (the
// scope resolved after the first answer) the new top item is highlighted, so the map never keeps a stale highlight.
import { describe, it, expect, vi } from 'vitest';
import { api } from '../../../lib/api.ts';
import { mount, unmount, flushSync } from 'svelte';
import MeQueueHTML from './MeQueueHTML.svelte';
import type { Problem } from '../../kit/prompts.ts';

const prob = (name: string, score = 2): Problem => ({ v: { name }, pk: `checks:${name}:contract`, text: `${name} invalid`, sev: 'err', dim: 'contract', payoff: { text: '', origin: '', score } }) as Problem;

describe('MeQueueHTML', () => {
  it('re-highlights the top item when the highlighted one leaves the list, and not on a refresh that keeps it', () => {
    const calls: (string | null)[] = [];
    const props = $state({ probs: [prob('catalog'), prob('orders', 1)], decisions: null, onhi: (pk: string | null) => calls.push(pk) });
    const app = mount(MeQueueHTML, { target: document.body, props });
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.probs = [prob('catalog'), prob('orders', 1), prob('ledger', 1)];
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract']);
    props.probs = [prob('payments'), prob('orders', 1)];
    flushSync();
    expect(calls).toEqual(['checks:catalog:contract', 'checks:payments:contract']);
    unmount(app);
  });

  it('lists the agent drafts waiting for a person under Decisions, linked to the page that owns them (#600 M15l P10)', async () => {
    vi.spyOn(api, 'blockDrafts').mockResolvedValue({ drafts: [{ id: 'd-1', kind: 'settings', name: 'pacto-settings', author: 'claude@acme', authorSource: 'reviewed', actorClass: 'agent', intentDigest: 'sha256:a', createdAt: '2026-12-07T10:00:00Z', expiresAt: '2026-12-14T10:00:00Z' }], hidden: 0, asOf: '2026-12-07T10:00:00Z' } as never);
    const app = mount(MeQueueHTML, { target: document.body, props: { probs: [], decisions: [] } });
    await vi.waitFor(() => expect(document.querySelector('[data-mqdraft="draft:d-1"]')).not.toBeNull());
    const li = document.querySelector('[data-mqdraft="draft:d-1"]')!;
    expect(li.querySelector('a')!.getAttribute('href')).toBe('#/settings');
    expect([...li.querySelectorAll('button')].map((b) => b.dataset.act)).toEqual(['draft-publish:d-1', 'draft-withdraw:d-1']);
    expect(document.querySelector('#mq-decide')!.textContent).toBe('Decisions 1');
    unmount(app);
    vi.restoreAllMocks();
  });
});
