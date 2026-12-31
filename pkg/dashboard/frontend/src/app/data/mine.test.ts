import { describe, it, expect, beforeEach } from 'vitest';
import { markMine, mineSet } from './mine.ts';

describe('the versions this person published (r4 C1)', () => {
  beforeEach(() => sessionStorage.clear());
  it('reads each published reference as its service and version', () => {
    markMine(['oci://ghcr.io/trianalab/pacto/payments-webhooks:1.9.0@sha256:abc', 'ghcr.io/x/cache:2.1.0', 'not a ref']);
    expect([...mineSet()]).toEqual(['payments-webhooks@1.9.0', 'cache@2.1.0']);
  });
});

describe('a publish remembers what it published (r4 C1)', () => {
  beforeEach(() => sessionStorage.clear());
  it('a published version counts as this person\'s; a draft does not', async () => {
    const { vi } = await import('vitest');
    const { api } = await import('../../lib/api.ts');
    const { createBlockFlow } = await import('./blockFlow.svelte.ts');
    (window as { __pactoSignIn?: unknown }).__pactoSignIn = () => {};
    const ok = (e: Event) => (e as CustomEvent<{ done: (b: boolean) => void }>).detail.done(true);
    window.addEventListener('pacto:signin', ok);
    vi.spyOn(api, 'blockPlan').mockResolvedValue({ kind: 'service', name: 'pay', intentDigest: 'sha256:a' } as never);
    const pub = vi.spyOn(api, 'blockPublish').mockResolvedValue({ ref: 'ghcr.io/x/pay:1.9.0@sha256:b', draft: true } as never);
    const f = createBlockFlow(() => [{ kind: 'offering', name: '' }] as never);
    await f.preview(); await f.publish();
    expect([...mineSet()]).toEqual([]);
    pub.mockResolvedValue({ ref: 'ghcr.io/x/pay:1.9.0@sha256:b', draft: false } as never);
    // the draft that waited resolved (its second person signed); the same publish asked while it waited is AlreadyWaiting
    (await import('./write.ts')).resetPending();
    f.reset(); await f.preview(); await f.publish();
    expect([...mineSet()]).toEqual(['pay@1.9.0']);
    window.removeEventListener('pacto:signin', ok);
    delete (window as { __pactoSignIn?: unknown }).__pactoSignIn;
    vi.restoreAllMocks();
  });
});
