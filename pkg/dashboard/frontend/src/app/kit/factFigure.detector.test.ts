// The crawl's fact-figure detector (e2e-functional/vqa-detect.js __vqaFactFigs, run on every route by fact-figure.mjs),
// over real renders: a figure kit/Num draws from a fact result passes, and a figure drawn the old ways (figAttrs' data-fig
// with no words, a bare number in a badge) fails, so a surface that counts on its own cannot ship.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import Num from './Num.svelte';
import { fact } from '../data/facts.registry.ts';
import { figAttrs } from '../data/figures.ts';

// eslint-disable-next-line no-new-func
new Function(readFileSync(join(process.cwd(), 'e2e-functional', 'vqa-detect.js'), 'utf8'))();
const detect = () => (window as unknown as { __vqaFactFigs: () => { cat: string; msg: string }[] }).__vqaFactFigs();
const apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.splice(0).forEach((a) => unmount(a)); document.body.innerHTML = ''; });

describe('fact-figure detector', () => {
  it('passes a figure Num draws from a fact result', () => {
    const main = document.createElement('main'); document.body.append(main);
    apps.push(mount(Num as never, { target: main, props: { fact: { ...fact('services.error', ['a', 'b']), scope: 'team payments', env: 'prod', window: '30d' }, to: '#/' } as never }));
    flushSync();
    expect(detect()).toEqual([]);
  });
  it('fails a figure drawn with a key but no words, one with no key, and a bare number in a badge', () => {
    const attrs = Object.entries(figAttrs('todo.own')).map(([k, v]) => `${k}="${v}"`).join(' ');
    document.body.innerHTML = `<main><span ${attrs}>26</span><span data-num="service">8 services</span><span class="badge">26</span><h2>Problems <span class="cnt">11</span></h2></main>`;
    const msgs = detect().map((f) => f.msg);
    expect(msgs.some((m) => m.startsWith('fact todo.own is drawn without its scope'))).toBe(true);
    expect(msgs.some((m) => m.startsWith('a figure with no fact key'))).toBe(true);
    expect(msgs.filter((m) => m.startsWith('the bare number')).length).toBe(2);
  });
});
