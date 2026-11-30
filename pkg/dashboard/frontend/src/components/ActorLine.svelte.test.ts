/** The actor line (#640): the verb from the action, "an agent" with its name in the title, "for" the person. */
import { describe, it, expect } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte component has no declaration file
import ActorLine from './ActorLine.svelte';

function render(event: Record<string, unknown>) {
  const target = document.createElement('div');
  const c = mount(ActorLine, { target, props: { event } });
  flushSync();
  return { target, destroy: () => unmount(c) };
}

describe('ActorLine', () => {
  it('says an agent proposed it for a person, at a time of day', () => {
    const v = render({ action: 'proposed', actor: 'agent:refunds-agent on behalf of alice@acme.io', time: '2026-11-29T09:41:00Z', kind: 'k' });
    expect(v.target.textContent).toMatch(/^Proposed by an agent for alice@acme\.io at \d{2}:\d{2}\.$/);
    expect(v.target.querySelector('bdi')!.getAttribute('title')).toBe('refunds-agent');
    expect(v.target.querySelector('time')!.getAttribute('datetime')).toBe('2026-11-29T09:41:00Z');
    v.destroy();
  });
  it('names a person alone and leaves out a time it cannot read', () => {
    const v = render({ action: 'approved', actor: 'alice@acme.io', time: '', kind: 'k' });
    expect(v.target.textContent).toBe('Approved by alice@acme.io.');
    v.destroy();
  });
});
