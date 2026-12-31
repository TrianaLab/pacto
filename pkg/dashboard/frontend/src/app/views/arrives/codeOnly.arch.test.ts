// W3 P3 (#706 spec 4.2): code sits behind Code. No page draws a JSON document inline in a <pre> (a generated cloud policy,
// a plan's body): JSON.stringify output reaches the reader only through the Code view (kit/CodeBtn opening the code dialog).
// This walks every .svelte file of the app and fails one whose <pre> renders JSON.stringify, so a new inline dump cannot land.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..', '..');
const OWN = /(^|\/)(CodeBtn|CodeDialog)\.svelte$/;

function svelteFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((f) => {
    const p = join(dir, f);
    return statSync(p).isDirectory() ? svelteFiles(p) : p.endsWith('.svelte') ? [p] : [];
  });
}

export function inlineJson(src: string): string[] {
  return [...src.matchAll(/<pre\b[^>]*>([\s\S]*?)<\/pre>/g)].filter((m) => /JSON\.stringify\(/.test(m[1])).map((m) => m[0].slice(0, 100));
}

it('finds a <pre> that renders JSON.stringify, and passes text or a CodeBtn', () => {
  expect(inlineJson('<pre class="code">{JSON.stringify(p, null, 2)}</pre>')).toHaveLength(1);
  expect(inlineJson('<pre class="code">{id.providerConfig}</pre><CodeBtn code={{ files: [{ text: JSON.stringify(p) }] }} />')).toEqual([]);
});

it('no page draws JSON inline: it sits behind Code', () => {
  const hits = svelteFiles(APP).filter((f) => !OWN.test(f)).flatMap((f) => inlineJson(readFileSync(f, 'utf8')).map((h) => `${relative(APP, f)}: ${h}`));
  expect(hits).toEqual([]);
});
