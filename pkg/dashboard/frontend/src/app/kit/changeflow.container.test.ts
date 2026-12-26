// R13-23 (RC50): every write a person reviews opens the one ChangeFlow container: every file that makes a flow
// (createBlockFlow, createDeclareFlow) renders <ChangeFlow> with it, and every side panel dialog (openDialog slide) carries
// its close control in its heading and a title, so no claim, accept or publish opens a drawer without a way out.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
const files = walk(APP).map((f) => ({ rel: relative(APP, f).split('\\').join('/'), src: readFileSync(f, 'utf8') }));
it('every component that makes a write flow reviews it in ChangeFlow', () => {
  // a flow that only checks a draft as it is typed (Build › Advanced's code, published from the unsaved bar) publishes nothing
  // a flow that only checks a draft as it is typed (Build › Advanced's code, published from the unsaved bar) publishes nothing
  const bad = files.filter((f) => /\bcreate(Block|Declare)Flow\(/.test(f.src) && /\.publish\(/.test(f.src) && !/<ChangeFlow\b/.test(f.src)).map((f) => f.rel);
  expect(bad, 'a flow reviewed outside the one container').toEqual([]);
});
it('every side panel dialog has a heading with its close control', () => {
  const slides = files.filter((f) => /slide: true/.test(f.src));
  expect(slides.length).toBeGreaterThan(0);
  for (const f of slides) expect(f.src, `${f.rel}: a close control in the heading`).toMatch(/<header class="dlg-head"><h2[^>]*>[^<]*(\{[^}]*\}[^<]*)*<\/h2><button type="button" class="icon-btn" aria-label="Close" data-dclose="1">/);
});
