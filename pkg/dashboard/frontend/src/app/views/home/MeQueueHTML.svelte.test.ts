// The queue beside the map highlights its most important item once, on arrival; when that item leaves the list (the
// scope resolved after the first answer) the new top item is highlighted, so the map never keeps a stale highlight.
import { describe, it, expect } from 'vitest';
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
});
