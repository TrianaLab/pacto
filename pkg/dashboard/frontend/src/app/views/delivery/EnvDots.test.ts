// dlv-large (one figure, one place): EnvDots' label counted the delivery.targets fact (3 places) while its dots and state
// words counted the target read (r.envs, 60 targets): two populations in one sentence. The label's figure, the dots and the
// state words are one population (data/api/delivery.ts placesOf), so for every fact and every target read the label says the
// figure the dots draw, and the state words name only states drawn.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import EnvDots from './EnvDots.svelte';
import { serveFacts, settle } from '../../data/facts.testkit.ts';
import type { Rung, Target } from '../../data/api/delivery.ts';

const t = (name: string, st: Target['st'], at: string[]): Target => ({ name, group: `cluster ${name}`, st, why: st, at });
const reads: [string, Target[]][] = [
  ['no target read', []],
  ['one cluster, three namespaces', [t('c1', 'current', ['c1/a', 'c1/b', 'c1/c'])]],
  ['sixty targets, three places counted', Array.from({ length: 60 }, (_, i) => t(`m${i}`, i % 20 === 0 ? 'held' : i === 7 ? 'unknown' : 'current', [`m${i}/prod`]))],
  ['a place nobody read', [t('c2', 'held', ['c2/x'])]],
];
const facts: [string, string[], number][] = [
  ['no place', [], 0],
  ['three places', ['c1/a', 'c1/b', 'm0/prod'], 3],
  ['a page of the places', ['m0/prod', 'm1/prod'], 5],
  ['the dashboard\'s own cluster', ['this cluster/x'], 1],
];
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('EnvDots: one population for the figure, the dots and the state words', () => {
  it.each(reads.flatMap(([rn, envs]) => facts.map(([fn, rows, total]) => [`${rn} × ${fn}`, envs, rows, total] as const)))('%s', async (_n, envs, rows, total) => {
    serveFacts({ 'delivery.targets': { total, known: true, rows, unit: 'target' } });
    app = mount(EnvDots, { target: document.body, props: { r: { id: 'prod', name: 'prod', envs } as unknown as Rung } });
    flushSync();
    await settle();
    const host = document.querySelector('.lm-dots')!;
    const label = host.getAttribute('aria-label')!;
    const drawn = host.querySelectorAll('.lmd');
    expect(Number(/^(\d+) /.exec(label)?.[1]), `the label's figure is the drawn dots: ${label}`).toBe(drawn.length);
    expect(drawn.length).toBe(total);
    const words = label.split(': ')[1]?.split(', ') ?? [];
    const states = new Set([...drawn].map((d) => [...d.classList].find((c) => c.startsWith('lmd-'))!.slice(4)));
    expect(words.length, `each drawn state named once: ${label}`).toBe(states.size);
  });
});
