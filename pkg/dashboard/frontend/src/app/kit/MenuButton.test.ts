// One button that opens a menu (#600 M16 phase 13): every menu button is kit/MenuButton.svelte, so its label is centred
// like any other button, and aria-expanded follows the menu.
import { describe, it, expect, afterEach, beforeAll } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet } from 'svelte';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import MenuButton from './MenuButton.svelte';
import { installOvm } from './ovm.ts';

const SRC = join(__dirname, '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });

// read once at import, so a loaded runner's file reads never count against one test's timeout
const SOURCES = files(SRC).map((p) => [p, readFileSync(p, 'utf8')] as const);

beforeAll(() => installOvm());
let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });

describe('kit MenuButton', () => {
  it('no hand-rolled summary.btn is left outside the kit component', () => {
    const bad = SOURCES.filter(([p, text]) => !p.endsWith('kit/MenuButton.svelte') && /<summary\b[^>]*\bclass="[^"]*\bbtn\b/.test(text)).map(([p]) => p);
    expect(bad.map((p) => relative(SRC, p))).toEqual([]);
  });
  it('the trigger is a real button with its accessible name, not a summary inside a group', () => {
    const target = document.createElement('div'); document.body.append(target);
    app = mount(MenuButton, { target, props: { label: 'More', children: createRawSnippet(() => ({ render: () => '<a href="#/">CSV</a>' })) } });
    flushSync();
    const b = target.querySelector<HTMLElement>('[aria-haspopup="menu"]');
    expect(b?.tagName).toBe('BUTTON');
    expect(b?.getAttribute('type')).toBe('button');
    expect(b?.getAttribute('aria-label') || b?.textContent?.trim()).toBe('More');
    expect(target.querySelector('details, summary')).toBeNull();
  });
  it('keeps aria-expanded in step with the menu: opens on click, closes on Escape (focus back), outside click and another menu', () => {
    const target = document.createElement('div'); document.body.append(target);
    const kid = createRawSnippet(() => ({ render: () => '<a href="#/">CSV</a>' }));
    app = mount(MenuButton, { target, props: { label: 'Export', cls: 'aud-x', children: kid } });
    const t2 = document.createElement('div'); document.body.append(t2);
    const app2 = mount(MenuButton, { target: t2, props: { label: 'More', children: kid } });
    flushSync();
    const d = target.querySelector<HTMLElement>('.ovm')!, b = d.querySelector<HTMLButtonElement>(':scope > button')!;
    const b2 = t2.querySelector<HTMLButtonElement>('.ovm > button')!;
    const tick = () => new Promise((r) => setTimeout(r, 0));
    return (async () => {
      expect(b.className).toContain('btn');
      expect(b.getAttribute('aria-expanded')).toBe('false');
      b.focus(); b.click(); await tick();
      expect(d.hasAttribute('open')).toBe(true);
      expect(b.getAttribute('aria-expanded')).toBe('true');
      expect(document.querySelector('.ovm-l a')?.textContent).toBe('CSV');
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' })); await tick();
      expect(d.hasAttribute('open')).toBe(false); expect(b.getAttribute('aria-expanded')).toBe('false'); expect(document.activeElement).toBe(b);
      b.click(); await tick(); document.body.click(); await tick();
      expect(d.hasAttribute('open')).toBe(false);
      b.click(); await tick(); b2.click(); await tick();
      expect(d.hasAttribute('open')).toBe(false); expect(b2.getAttribute('aria-expanded')).toBe('true');
      b2.click(); await tick();
      expect(b2.getAttribute('aria-expanded')).toBe('false');
      unmount(app2);
    })();
  });
});
