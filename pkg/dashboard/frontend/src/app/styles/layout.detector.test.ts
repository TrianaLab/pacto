// R12-23 (RC39) detector: the layout rules that keep controls in view and text whole, read from the stylesheets every
// view shares. A full-screen map keeps its zoom controls fixed inside the viewport; a menu item's second line wraps,
// never clipped; the builder's environment picker shrinks to a phone's row; no rule breaks a word at any letter.
import { it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const css = (f: string) => readFileSync(join(__dirname, f), 'utf8');
const all = ['kit.css', 'views.css', 'shell.css', 'iso.css'].map(css).join('\n');

it('a full-screen map keeps its zoom controls fixed in the viewport, beside Exit full screen', () => {
  expect(css('views.css')).toMatch(/body\.fs \.graph > \.zoom \{[^}]*position: fixed;[^}]*inset-block-end: var\(--sp-4\)/);
  expect(css('views.css')).toMatch(/body\.fs #map-fs \{[^}]*position: fixed/);
});
it('a menu item\'s second line wraps at word ends, never clipped', () => {
  const sub = /\.m-sub \{([^}]*)\}/.exec(css('kit.css'))![1];
  expect(sub).not.toMatch(/nowrap|ellipsis/);
});
it('the builder header never scrolls a phone sideways: its picker shrinks to the row', () => {
  expect(css('views.css')).toMatch(/@media \(max-width: 600px\) \{ \.cb-envp \{ flex: 1 1 100%; max-inline-size: 100%; \}[^\n]*\.cb-envp select \{[^}]*min-inline-size: 0; max-inline-size: 100%/);
});
it('no rule breaks a word at any letter', () => {
  expect(all.match(/word-break:\s*break-all/g) ?? [], 'break-all splits words mid-letter; overflow-wrap breaks only what cannot fit').toHaveLength(0);
});
