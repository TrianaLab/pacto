// The explain-cause rule: a problem glyph that names its cause (data-drill) is the mark that opens it (kit/post.ts
// markProblems: focusable, role=button, "… explain cause"). Inside a link, a button or a summary it cannot be one (no
// control nests in another), so markProblems leaves it a mouse-only pmark-in and a keyboard, a screen reader and the
// journeys find no mark: the team page's service cards and the domain page's error chips lost theirs that way. The glyph
// sits beside the control it marks, never inside it. This test holds every component to that.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = join(__dirname, '..');
const walk = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(dir, e.name)) : e.name.endsWith('.svelte') ? [join(dir, e.name)] : []));
type N = { type?: string; name?: string; attributes?: N[]; start?: number; [k: string]: unknown };
const HOST = /^(a|button|summary)$/;

// the data-drill glyphs of one component's source drawn inside a link, a button or a summary, as file:line
export function marksInControls(src: string, rel: string): string[] {
  const ast = parse(src, { modern: true }) as unknown as { fragment: unknown };
  const out: string[] = [];
  const visit = (n: unknown, inside: boolean): void => {
    if (!n || typeof n !== 'object') return;
    if (Array.isArray(n)) { n.forEach((x) => visit(x, inside)); return; }
    const e = n as N;
    const el = e.type === 'RegularElement';
    if (el && inside && (e.attributes ?? []).some((a) => a.type === 'Attribute' && a.name === 'data-drill')) out.push(`${rel}:${src.slice(0, e.start).split('\n').length}`);
    const now = inside || (el && HOST.test(e.name ?? ''));
    for (const [k, v] of Object.entries(e)) if (k !== 'parent' && k !== 'metadata' && k !== 'attributes') visit(v, now);
  };
  visit(ast.fragment, false);
  return out;
}

it('no problem glyph that names its cause is drawn inside a link, a button or a summary', () => {
  const bad = walk(APP).flatMap((f) => marksInControls(readFileSync(f, 'utf8'), relative(APP, f)));
  expect(bad).toEqual([]);
});

it('integrity: a glyph planted inside a link, inside a block, is found; one beside the link is not', () => {
  expect(marksInControls(`{#if x}<a href="#/s"><span class="g" data-drill="gap:s">✕</span>s</a>{/if}`, 'p.svelte')).toEqual(['p.svelte:1']);
  expect(marksInControls(`<button>\n<b><span data-drill={k}>!</span></b></button>`, 'p.svelte')).toEqual(['p.svelte:2']);
  expect(marksInControls(`<div><span class="g" data-drill="gap:s">✕</span><a href="#/s">s</a></div>`, 'p.svelte')).toEqual([]);
});
