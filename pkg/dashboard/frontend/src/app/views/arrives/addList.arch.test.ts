// #706 W3 P2: the Add list is one line per entry. Every row is an AddRow: its accessible name is the entry's name, it holds
// that name and at most one chip, and nothing else with words; a long name stays on one line (an ellipsis, never a wrap
// or an overlap), and a group shows ROW_PAGE rows at a time. Over 3,000 generated offerings with names up to 200
// characters.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync } from 'svelte';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import AddRow from './AddRow.svelte';
import { chipOf, pageOf, ROW_PAGE } from './addRow.ts';
import { NOT_YOURS } from './canvas.ts';

let apps: ReturnType<typeof mount>[] = [];
afterEach(() => { apps.forEach((a) => unmount(a)); apps = []; document.body.innerHTML = ''; });

function offerings(n: number, seed: number) {
  let x = seed; const rnd = () => ((x = (x * 1103515245 + 12345) % 2 ** 31) / 2 ** 31);
  return Array.from({ length: n }, (_, i) => {
    const r = rnd();
    return { name: `${'postgresql-ha-'.repeat(Math.floor(rnd() * 15))}o${i}`.slice(-200), muted: r < 0.1 ? NOT_YOURS : r < 0.15 ? 'not offered yet' : r < 0.2 ? 'proposed: it waits for review' : undefined, added: r > 0.9, fam: rnd() < 0.8 ? ['relational', 'cache', 'route', 'certificate'][i % 4] : '' };
  });
}

describe('the Add list: one line per entry', () => {
  it('chips: the muted state in short, added, else what it is', () => {
    expect(chipOf(NOT_YOURS, false, 'cache')).toBe('not available to you');
    expect(chipOf(undefined, true, 'cache')).toBe('added');
    expect(chipOf(undefined, false, 'cache')).toBe('cache');
  });
  it('3,000 rows: the accessible name is the name, one chip at most and no other words', () => {
    const list = document.body.appendChild(document.createElement('ul'));
    const os = offerings(3000, 11);
    for (const o of os) apps.push(mount(AddRow, { target: list, props: { name: o.name, model: 'offering', chip: chipOf(o.muted, o.added, o.fam) } }));
    flushSync();
    const bs = [...list.querySelectorAll('button')];
    expect(bs).toHaveLength(3000);
    bs.forEach((b, i) => {
      expect(b.getAttribute('aria-label')).toBe(os[i].name);
      const chips = b.querySelectorAll('[data-cb-chip]');
      expect(chips.length).toBeLessThanOrEqual(1);
      if (chips[0]) expect(b.getAttribute('aria-describedby')?.split(' ')).toContain(chips[0].id);
      const words = [...b.children].filter((c) => (c.textContent ?? '').trim() && c.tagName !== 'svg');
      expect(words.map((c) => c.className.includes('cb-p1') || c.hasAttribute('data-cb-chip'))).toEqual(words.map(() => true));
      expect(b.querySelector('.cb-p1')?.textContent).toBe(os[i].name);
    });
  });
  it('a long name stays on one line and a chip never wraps under it', () => {
    const css = readFileSync(join(__dirname, '../../styles/views.css'), 'utf8');
    const rule = (sel: string) => css.match(new RegExp(`${sel.replace(/[.]/g, '\\.')} \\{([^}]*)\\}`))?.[1] ?? '';
    expect(rule('.cb-pi .cb-p1')).toMatch(/white-space: nowrap/);
    expect(rule('.cb-pi .cb-p1')).toMatch(/text-overflow: ellipsis/);
    expect(rule('.cb-pi .cb-p1')).toMatch(/min-inline-size: 0/);
    expect(rule('.cb-pi .cb-chip')).toMatch(/white-space: nowrap/);
  });
  it('a group pages: ROW_PAGE rows, more on request', () => {
    const os = offerings(3000, 5);
    expect(pageOf(os, undefined)).toHaveLength(ROW_PAGE);
    expect(pageOf(os, ROW_PAGE * 2)).toHaveLength(ROW_PAGE * 2);
  });
  it('the builder draws every Add-list row as an AddRow, paged', () => {
    const all = readFileSync(join(__dirname, 'ServiceBuilder.svelte'), 'utf8'), at = all.indexOf('<section class="cb-pal card"');
    const src = all.slice(all.indexOf('{#snippet sharedGw('), all.indexOf('</section>', at));
    expect(at).toBeGreaterThan(0);
    expect(src, 'no hand-made row').not.toMatch(/<button [^>]*class="cb-pi"/);
    expect(src).toMatch(/\{#each pageOf\(items, palShown\[g\]\) as it/);
    expect(src).toMatch(/\{#each plainSvcs\.slice\(0, svcShown\) as x/);
    expect((src.match(/<AddRow /g) ?? []).length).toBe(3);
  });
});
