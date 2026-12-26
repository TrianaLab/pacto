// unified audit round 1, U38 (RC33): the chain view says a verified block is verified, and Next problem is offered only
// when there is a problem, with the reason beside it when there is none.
import { it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import AudChain from './AudChain.svelte';
import { route } from '../../router.ts';
import type { Route } from '../../router.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });
const at = (h: string) => { location.hash = h; return (route(h) as { route: Route }).route; };
const ev = (n: string, verdict: string) => ({ time: '2026-11-09T09:00:00Z', registry: 'r', repository: 'payments', digest: 'sha256:' + n.repeat(64).slice(0, 64), kind: 'application/vnd.pacto.bundle.v1+json', action: 'published', actor: 'oidc:alice@example.com', object: 'payments', verdict, tags: ['1.0.' + n] });

for (const [verdict, problems] of [['verified', 0], ['invalid', 1]] as const) {
  it(`a ${verdict} chain`, () => {
    app = mount(AudChain, { target: document.body, props: { events: [ev('1', verdict)] as never, more: false, route: at('#/audit?view=chain') } });
    flushSync();
    const next = document.querySelector<HTMLButtonElement>('[data-chjump="j"]')!;
    expect(next.disabled).toBe(problems === 0);
    expect(document.getElementById('ch-np')!.textContent).toMatch(problems ? /^Problems: / : /^No problem/);
    expect(!!document.querySelector('[data-ch-verified]')).toBe(verdict === 'verified');
  });
}
