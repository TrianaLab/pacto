// HowToRead (#600 D9): a figure's key, every row in words.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
// @ts-expect-error — Svelte components have no declaration files
import HowToRead from './HowToRead.svelte';

let app: ReturnType<typeof mount> | null = null;
afterEach(() => { if (app) unmount(app); app = null; document.body.innerHTML = ''; });
const render = (items: unknown[]) => {
  app = mount(HowToRead, { target: document.body, props: { items } as never });
  flushSync();
  return document.body;
};

describe('HowToRead', () => {
  it('is a keyboard-reachable disclosure whose rows say each glyph, colour and line in words', () => {
    const b = render([
      { glyph: '✕', tone: 'err', label: 'Not compliant' },
      { tone: 'ok', label: 'Compliant' },
      { line: 'proj', label: 'Declared, not observed' },
      { line: 'broken', label: 'Missing' },
    ]);
    const d = b.querySelector('details.disclosure') as HTMLDetailsElement;
    expect(d.querySelector('summary')?.textContent?.trim()).toBe('How to read this');
    const rows = [...d.querySelectorAll('li')];
    expect(rows.map((r) => r.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['✕ Not compliant', 'Compliant', 'Declared, not observed', 'Missing']);
    // The marks are decoration beside the words.
    for (const r of rows) expect(r.querySelector('[aria-hidden="true"]')).not.toBeNull();
    expect(rows[2].querySelector('path')?.getAttribute('stroke-dasharray')).toBe('6 4');
    expect(rows[3].querySelectorAll('path')).toHaveLength(2);
  });

  it('renders nothing with no items', () => {
    expect(render([]).querySelector('details')).toBeNull();
  });
});
