// R10 S0 (d), RC12: a number in a heading, chip, badge, tab, tile, toast or live region comes from a registry fact: a <Num
// fact=..> or an element carrying data-fact / data-fig (figAttrs), so the static check knows which fact it shows and
// stress.spec.ts and facts.property.test.ts hold every surface of the fact to one number. This walks every component and
// fails a figure surface that draws a number (plural(), fmt(), a .total, .length or .size, a bare count) without a key.
// There is no figure debt (round 12, lane facts): every component is judged and none is excused.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (['__snapshots__', 'testdata'].includes(f) ? [] : files(p)) : f.endsWith('.svelte') ? [p] : []; });
const uncommented = (s: string) => { let t = s, u = ''; while (u !== t) { u = t; t = t.replace(/<!--[\s\S]*?-->/g, ''); } return t; };
// a figure surface: a heading, a toast or live region, or an element whose class names a chip, badge, tab, tile or key figure
// (R11 S3) widened: a big number, a key-figure row (kpis, num), a metric, a drill heading, a lens sentence, a lead, a toast,
// a legend count and a row count (a "more" line, a caption) are figure surfaces too
const SURFACE = /<(h[1-6]|caption|legend|figcaption)\b([^>]*)>([\s\S]*?)<\/\1>|<(\w+)\b([^>]*(?:class="[^"]*\b(?:chip|chipl|badge|tab|tile|kpis?|count|big|num|metric|drill[\w-]*|lens[\w-]*|lead|toast[\w-]*|more|legend[\w-]*)\b[^"]*"|aria-live=|role="(?:status|alert)")[^>]*)>([^<]*?)<\/\4>/g;
// a toast or live-region announcement written from script: toast(..), toastLive(..), toastAct(..), say(..)
const TOAST = /\b(?:toast|toastLive|toastAct|say)\(\s*(`(?:[^`\\]|\\.)*`)/g;
// a number drawn in it
const NUMBER = /\{[^{}]*(?:\bplural\(|\bfmt\(|\.total\b|\.length\b|\.size\b|\bcount\b)[^{}]*\}/;
// a served fact read in place (factSaid, factN, factMore) and a held figure (heldFigure, heldSaid) name their registry key too
const KEYED = /data-fact|data-fig|figAttrs\(|<Num\b[^>]*\bfact=|\b(?:factSaid|factN|factMore|heldFigure|heldSaid)\(/;
// a length read only to pick a word or a branch (`xs.length > 1 ? 'allow' : 'allows'`, `xs.length ? a : b`) draws no number
// (R12) a call's length picks a word as much as a name's does (runIn(d).length ? 'in …' : …)
const unguarded = (b: string) => b.replace(/[\w.?]+(?:\([^()]*\))?\.(?:length|size)\s*(?:(?:[<>]=?|[!=]==?)\s*\d+\s*)?\?/g, '?');
export function keyless(src: string, at?: string[]): number {
  let n = 0;
  for (const m of uncommented(src).matchAll(SURFACE)) {
    const attrs = m[2] ?? m[5] ?? '', body = m[3] ?? m[6] ?? '';
    if (NUMBER.test(unguarded(body.replace(/<Num\b[^>]*>/g, ''))) && !KEYED.test(attrs) && !KEYED.test(body)) { n++; at?.push(m[0].slice(0, 260)); }
  }
  // a toast's number reads its fact through factSaid (the registry's unit and key); a template that counts by itself is keyless
  for (const m of src.matchAll(TOAST)) if (/\$\{[^}]*(?:\bplural\(|\.total\b|\.length\b|\.size\b|\bcount\b)/.test(unguarded(m[1])) && !KEYED.test(m[1])) { n++; at?.push(m[0].slice(0, 260)); }
  return n;
}

describe('every figure surface names its registry fact (R10 S0 d)', () => {
  const counts = Object.fromEntries(files(APP).map((f) => [relative(APP, f), keyless(readFileSync(f, 'utf8'))] as const).filter(([, n]) => n > 0));
  it('no component draws a keyless figure', () => {
    expect(Object.entries(counts).map(([f, n]) => `${f}: ${n} keyless: draw it through <Num fact>, figAttrs or factSaid`)).toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(keyless('<h2 class="h4">Clusters <span class="more">{plural(n, \'cluster\')}</span></h2>')).toBe(1);
    expect(keyless('<span class="chip">{rows.length}</span>')).toBe(1);
    expect(keyless('<p aria-live="polite">{fmt(total)} shown</p>')).toBe(1);
    expect(keyless('<h2>Clusters <span {...figAttrs(\'clusters.fleet\')}>{plural(n, \'cluster\')}</span></h2>')).toBe(0);
    expect(keyless('<h2>Services <Num n={F} one="service" to="#/" fact="services" /></h2>')).toBe(0);
    expect(keyless('<h2>{name}</h2>')).toBe(0);
    // (R11 S3) the widened surfaces: a row count, a big number, a lens sentence, a legend, a toast
    expect(keyless('<p class="more">{plural(rest.length, \'more service\')}</p>'), 'a row count').toBe(1);
    expect(keyless('<b class="big">{fmt(n.total)}</b>'), 'a big number').toBe(1);
    expect(keyless('<p class="lens-s">{plural(count, \'service\')} carry it</p>'), 'a lens sentence').toBe(1);
    expect(keyless('<legend>{rows.length} revisions</legend>'), 'a legend count').toBe(1);
    expect(keyless('toast(`Published ${plural(rows.length, \'revision\')}`)'), 'a toast number').toBe(1);
    expect(keyless('toast(`Published ${factSaid(F)}`)'), 'a toast through factSaid').toBe(0);
    expect(keyless('toast(`Published ${name}`)'), 'a toast without a number').toBe(0);
    expect(keyless('<p class="more">{xs.length > 1 ? \'they allow\' : \'it allows\'} nothing</p>'), 'a length that picks a word').toBe(0);
    expect(keyless('<span class="more">{runIn(d).length ? \'in prod\' : \'nowhere\'}</span>'), 'a call\'s length that picks a word').toBe(0);
    expect(keyless('say(`Choose ${x.open.length === 1 ? \'it\' : \'each\'} now`)'), 'a toast whose length picks a word').toBe(0);
    expect(keyless('<p class="more" data-fig="services">{plural(n, \'service\')}</p>'), 'a keyed row count').toBe(0);
  });
});
