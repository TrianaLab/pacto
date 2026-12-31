// The press rule (lib/afterPress.ts): a blur or focusout handler draws nothing while the press that moved the focus is
// under way, or the click lands on whatever holds both ends of the press. This walks every component and module: an
// onblur, onfocusout, 'blur' or 'focusout' listener runs its work through afterPress.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';
import { afterPress } from './afterPress.ts';

const SRC = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? (e.name === 'node_modules' ? [] : walk(join(d, e.name))) : /\.(svelte|ts)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []));
// a blur handler in one source, as file:line, that never reaches afterPress on its own line
export function blursOutside(src: string, rel: string): string[] {
  return src.split('\n').flatMap((l, i) => [...l.matchAll(/onblur=\{|onfocusout=\{|addEventListener\(\s*'(?:blur|focusout)'/g)].map((m) => {
    const tail = l.slice(m.index!, m.index! + 400);
    // a named handler is judged by its own definition in the same source
    const named = /^(?:onblur|onfocusout)=\{(\w+)\}|^addEventListener\(\s*'(?:blur|focusout)',\s*(\w+)\s*[,)]/.exec(tail);
    const name = named?.[1] ?? named?.[2];
    const def = name ? src.split('\n').filter((x) => new RegExp(`(?:const|let|function)\\s+${name}\\b|\\b${name} = `).test(x)).join('\n') : '';
    return /afterPress\(/.test(name ? def : tail) ? '' : `${rel}:${i + 1}`;
  }).filter(Boolean));
}

it('every blur and focusout handler runs through afterPress', () => {
  const bad = walk(SRC).filter((f) => !f.endsWith('afterPress.ts')).flatMap((f) => blursOutside(readFileSync(f, 'utf8'), relative(SRC, f)));
  expect(bad).toEqual([]);
});

it('integrity: the pre-fix builder blur is found; one through afterPress is not', () => {
  expect(blursOutside(`<input onblur={() => leftStart('workload')} />`, 'b.svelte')).toEqual(['b.svelte:1']);
  expect(blursOutside(`x.addEventListener('focusout', leaving);`, 'l.ts')).toEqual(['l.ts:1']);
  expect(blursOutside(`<input onblur={() => afterPress(() => leftStart('workload'))} />`, 'b.svelte')).toEqual([]);
});

it('runs at once with no press, and once the press is over with one', async () => {
  const seen: string[] = [];
  afterPress(() => seen.push('tab'));
  expect(seen).toEqual(['tab']);
  dispatchEvent(new Event('pointerdown'));
  afterPress(() => seen.push('press'));
  expect(seen).toEqual(['tab']);
  dispatchEvent(new Event('pointerup'));
  await new Promise((r) => setTimeout(r));
  expect(seen).toEqual(['tab', 'press']);
});
