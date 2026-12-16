// One button that opens a menu (#600 M16 phase 13): every menu button is kit/MenuButton.svelte, so its label is centred
// like any other button, and aria-expanded follows the menu.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import MenuButton from './MenuButton.svelte';

const SRC = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('kit MenuButton', () => {
  it('no hand-rolled summary.btn is left outside the kit component', () => {
    const bad = files(SRC).filter((p) => !p.endsWith('kit/MenuButton.svelte') && /<summary\b[^>]*\bclass="[^"]*\bbtn\b/.test(readFileSync(p, 'utf8')));
    expect(bad.map((p) => relative(SRC, p))).toEqual([]);
  });
  it('keeps aria-expanded in step with the menu', () => {
    const target = document.createElement('div'); document.body.append(target);
    app = mount(MenuButton, { target, props: { label: 'Export', cls: 'aud-x', children: createRawSnippet(() => ({ render: () => '<a href="#/">CSV</a>' })) } });
    flushSync();
    const d = target.querySelector('details')!, s = d.querySelector('summary')!;
    expect(s.className).toContain('btn');
    expect(s.getAttribute('aria-expanded')).toBe('false');
    d.open = true; d.dispatchEvent(new Event('toggle')); flushSync();
    expect(s.getAttribute('aria-expanded')).toBe('true');
    expect(d.querySelector('.ovm-l a')?.textContent).toBe('CSV');
  });
});
