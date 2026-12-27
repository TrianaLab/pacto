// R10 S0 (d), RC12: a number in a heading, chip, badge, tab, tile, toast or live region comes from a registry fact: a <Num
// fact=..> or an element carrying data-fact / data-fig (figAttrs), so the static check knows which fact it shows and
// stress.spec.ts and the Go parity tests (tests/factstest) hold every surface of the fact to one number. This walks every component and
// fails a figure surface that draws a number (plural(), fmt(), a .total, .length or .size, a bare count) without a key.
// There is no figure debt (round 12, lane facts): every component is judged and none is excused.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
const uncommented = (s: string) => { let t = s, u = ''; while (u !== t) { u = t; t = t.replace(/<!--[\s\S]*?-->/g, ''); } return t; };
// a figure surface: a heading, a toast or live region, or an element whose class names a chip, badge, tab, tile or key figure
// (R11 S3) widened: a big number, a key-figure row (kpis, num), a metric, a drill heading, a lens sentence, a lead, a toast,
// a legend count and a row count (a "more" line, a caption) are figure surfaces too
const SURFACE = /<(h[1-6]|caption|legend|figcaption)\b([^>]*)>([\s\S]*?)<\/\1>|<(\w+)\b([^>]*(?:class="[^"]*\b(?:chip|chipl|badge|tab|tile|kpis?|count|big|num|metric|drill[\w-]*|lens[\w-]*|lead|toast[\w-]*|more|legend[\w-]*)\b[^"]*"|aria-live=|role="(?:status|alert)")[^>]*)>([^<]*?)<\/\4>/g;
// a toast or live-region announcement written from script: toast(..), toastLive(..), toastAct(..), say(..)
const TOAST = /\b(?:toast|toastLive|toastAct|say)\(\s*(`(?:[^`\\]|\\.)*`)/g;
// a number drawn in it
const NUMBER = /\{[^{}]*(?:\bplural\(|\bfmt\(|\.total\b|\.length\b|\.size\b|\bcount\b)[^{}]*\}/;
// a served fact read in place (FactFig, factSaid, factMore) names its registry key too
const KEYED = /data-fact|data-fig|figAttrs\(|<Num\b[^>]*\bfact=|<FactFig\b|\b(?:factSaid|factMore)\(/;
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

// (convergence round 1, target B) a served fact drawn in markup renders its unit, its scope and its window or as-of: through
// <FactFig f={fact}> (kit/FactFig.svelte), which reads them from the fact result. A fact's words ({factSaid(F)}) or its bare
// total ({F.total}, plural(F.total, ..)) in a text node draw the number without its scope and as-of, and fail. (Inside an
// attribute or a script string, where no component goes, factSaid names the unit.)
const textOf = (markup: string): string => {
  let out = '', i = 0;
  while (i < markup.length) {
    const c = markup[i];
    if (c === '<' && /[A-Za-z/!]/.test(markup[i + 1] ?? '')) {
      let d = 0, q = '';
      for (i++; i < markup.length; i++) { const x = markup[i]; if (q) { if (x === q) q = ''; } else if (x === '"' || x === "'") { if (!d) q = x; } else if (x === '{') d++; else if (x === '}') d--; else if (x === '>' && !d) break; }
      i++; out += ' ';
    } else { out += c; i++; }
  }
  return out;
};
export function unlabelled(src: string, at?: string[]): number {
  const s = uncommented(src), cut = s.lastIndexOf('</script>'), script = cut < 0 ? '' : s.slice(0, cut), text = textOf(cut < 0 ? s : s.slice(cut + 9));
  const vars = [...s.matchAll(/(?:const|let)\s+(\w+)\s*=\s*\$derived\(\s*fact\(|\{@const\s+(\w+)\s*=\s*fact\(/g)].map((m) => m[1] ?? m[2]);
  void script;
  const bad = [...text.matchAll(/(?<!\$)\{\s*(?:factSaid|factN)\(/g)].map((m) => m[0]);
  for (const v of vars) for (const m of text.matchAll(new RegExp(String.raw`(?<!\$)\{\s*${v}\??\.total\s*\}|plural\(\s*${v}\??\.total\b`, 'g'))) bad.push(m[0]);
  at?.push(...bad);
  return bad.length + (/\bfactN\(/.test(s) ? 1 : 0);
}

// (convergence round 2, item 12) an element labelled with a registry key (figAttrs(key), data-fig) draws that key's served
// value: through <FactFig>, factSaid or factMore of a fact(...) result. One that carries the key over a number the client
// counted (a .length, a client sum, plural() or fmt() of anything else, a count variable) is a figure dressed as served, and
// fails; so does a data-fig-value bound to anything but a fact's total.
const FIG_EL = /<(\w+)\b([^>]*(?:\{\.\.\.figAttrs\(|data-fig=)[^>]*)>([\s\S]*?)<\/\1>/g;
const SERVED = /<FactFig\b|\b(?:factSaid|factMore)\(/;
const DRAWN_NUMBER = /\{[^{}]*(?:\bplural\(|\bfmt\(|\.length\b|\.size\b|\.total\b|\bcount\b|\b[a-z]\w*N\b)[^{}]*\}/;
export function figNotServed(src: string, at?: string[]): number {
  let n = 0;
  const s = uncommented(src);
  for (const m of s.matchAll(FIG_EL)) {
    const attrs = m[2], body = m[3].replace(/<FactFig\b[^>]*\/>/g, '');
    const value = attrs.match(/data-fig-value=\{([^}]*)\}/)?.[1];
    const bad = (DRAWN_NUMBER.test(unguarded(body)) && !SERVED.test(m[3])) || (value != null && !/\.total\b/.test(value)) || (value != null && /\.length\b|\.size\b/.test(value));
    if (bad) { n++; at?.push(m[0].slice(0, 200)); }
  }
  return n;
}
describe('a figure labelled with a registry key draws the served value (convergence round 2, item 12)', () => {
  it('no element carries figAttrs or data-fig over a number the client counted', () => {
    const bad = files(APP).flatMap((f) => { const at: string[] = []; return figNotServed(readFileSync(f, 'utf8'), at) ? [`${relative(APP, f)}: ${at.join(' | ')}`] : []; });
    expect(bad, 'draw the served fact: <FactFig f={fact(key, scope)} />').toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(figNotServed("<p {...figAttrs('ladder.checks')} class=\"more\">{checks.length ? gatesSaid(checks) : count?.said}</p>"), 'a key over a list length').toBe(1);
    expect(figNotServed("<b {...figAttrs('offerings.unavailable')}>{plural(cannotN, 'offering')}</b>"), 'a key over a client sum').toBe(1);
    expect(figNotServed("<span {...figAttrs('todo.repositories')} data-fig-value={x.repos}>x</span>"), 'a value bound to no fact').toBe(1);
    expect(figNotServed("<span {...figAttrs('todo.decide')} data-fig-value={rows.length}>x</span>"), 'a value bound to a length').toBe(1);
    expect(figNotServed("<b {...figAttrs('services')}><FactFig f={F} /></b>"), 'through FactFig').toBe(0);
    expect(figNotServed("<b {...figAttrs('services')} data-fig-value={F.total}>{factSaid(F)}</b>"), 'factSaid of the fact').toBe(0);
    expect(figNotServed("<h2 {...figAttrs('todo.view')}>To do</h2>"), 'no number drawn').toBe(0);
  });
});

describe('every served figure renders its unit, scope and as-of (convergence round 1, B)', () => {
  it('no component draws a served fact outside <FactFig>', () => {
    const bad = files(APP).flatMap((f) => { const at: string[] = []; return unlabelled(readFileSync(f, 'utf8'), at) ? [`${relative(APP, f)}: ${at.join(' | ') || 'factN'}`] : []; });
    expect(bad, 'draw it with <FactFig f={fact} />').toEqual([]);
  });
  it('the detector catches each class (seeded cases)', () => {
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script><h2>Items <span>{factSaid(F)}</span></h2>'), 'words in a text node').toBe(1);
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script><b>{F.total}</b>'), 'a bare total').toBe(1);
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script><b>{plural(F?.total, \'x\')}</b>'), 'a plural of the total').toBe(1);
    expect(unlabelled('{#each xs as r}{@const A = fact(\'x\', { object: r })}<b>{A.total}</b>{/each}'), 'a {@const} fact').toBe(1);
    expect(unlabelled('<script>const s = factN(F);</script>'), 'factN anywhere').toBe(1);
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script><h2>Items <FactFig f={F} /></h2>'), 'through FactFig').toBe(0);
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script><Fold summary="{factSaid(F)} waiting" />'), 'an attribute').toBe(0);
    expect(unlabelled('<script>const F = $derived(fact(\'x\'));</script>{#if F.total > 2}<p>many</p>{/if}'), 'a condition').toBe(0);
  });
});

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
