import { describe, expect, it } from 'vitest';
import { flushSync, mount, unmount } from 'svelte';
import Prose from './Prose.svelte';

describe('Prose', () => {
  it('sets commands and codes as code and leaves the words as text', () => {
    const t = document.createElement('div');
    const c = mount(Prose, { target: t, props: { s: 'approve or remove it (pacto cluster list); CONSUMER_EVIDENCE_STALE on 2' } });
    flushSync();
    expect([...t.querySelectorAll('code')].map((e) => e.textContent)).toEqual(['pacto cluster list', 'CONSUMER_EVIDENCE_STALE']);
    expect(t.textContent).toBe('approve or remove it (pacto cluster list); CONSUMER_EVIDENCE_STALE on 2');
    unmount(c);
  });
});
