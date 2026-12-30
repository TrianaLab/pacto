// A model's badge is a problem mark only through the drill its node carries (kit/post.ts isoEnts). A drill read after the
// first draw (a cluster's worst service, any fact that answers later) must reach the badge: the node's entity follows
// every redraw, never only the first.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import IsoStage from './IsoStage.svelte';
import { focusScene } from './scenes.ts';
import { isoEnts } from '../kit/post.ts';

let app: ReturnType<typeof mount> | undefined;
afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

describe('IsoStage node entities', () => {
  it('a drill that arrives after the first draw reaches the model, and one that leaves is dropped', () => {
    const p = $state({ pk: undefined as string | undefined });
    const props = $state({ label: 'Test', build: () => focusScene({ center: { label: 'eu-prod', tone: 'ok' }, rt: 'Hosts', right: [{ label: 'services', tone: p.pk ? 'err' : 'unknown', pk: p.pk }] }, 'cluster') });
    app = mount(IsoStage, { target: document.body, props });
    flushSync();
    const model = () => [...document.querySelectorAll('.iso-n')].find((g) => (g.getAttribute('aria-label') ?? '').startsWith('Service services'))!;
    expect(isoEnts.get(model())?.pk).toBeUndefined();
    p.pk = 'checks:billing-cycles';
    props.build = () => focusScene({ center: { label: 'eu-prod', tone: 'ok' }, rt: 'Hosts', right: [{ label: 'services', tone: 'err', pk: p.pk }] }, 'cluster');
    flushSync();
    expect(isoEnts.get(model())?.pk).toBe('checks:billing-cycles');
    p.pk = undefined;
    props.build = () => focusScene({ center: { label: 'eu-prod', tone: 'ok' }, rt: 'Hosts', right: [{ label: 'services', tone: 'ok' }] }, 'cluster');
    flushSync();
    expect(isoEnts.get(model())?.pk).toBeUndefined();
  });
});
