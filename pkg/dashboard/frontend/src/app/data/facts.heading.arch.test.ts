// One figure per section (r16 M13, single-source data architecture): a section whose heading states a count ("Offerings
// 25") and whose count sentence states a total ("You can add 18 of the 30 offerings") reads both from one served fact.
// b638eb7cb7 moved The catalog's sentence to offerings.all (its parts sum) and left its heading on offerings.declared, so
// one section said 25 and 30. For every <section aria-labelledby> of every component whose heading carries a figure
// (figAttrs('k') or data-fig="k"), each total its body states (a count sentence's all= prop, an "of the <FactFig>") must
// resolve to that same fact key; a total the rule cannot resolve fails too, so none slips past unread.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : p.endsWith('.svelte') ? [p] : []; });

// each <section ...aria-labelledby="id"> with its balanced body (nested sections counted)
function sections(src: string): { id: string; body: string }[] {
  const out: { id: string; body: string }[] = [];
  for (const m of src.matchAll(/<section\b[^>]*aria-labelledby="([^"{]+)"[^>]*>/g)) {
    let d = 1, i = m.index! + m[0].length;
    const re = /<section\b|<\/section>/g; re.lastIndex = i;
    for (let t; (t = re.exec(src)); ) { d += t[0] === '</section>' ? -1 : 1; if (!d) { out.push({ id: m[1], body: src.slice(i, t.index) }); break; } }
  }
  return out;
}
// the fact key an expression names in this file: fact('k', …), an offeringFacts() field (OF.all is offerings.all), or a
// const/@const bound to either
function resolve(expr: string, src: string): string | null {
  const e = expr.trim().replace(/\?$/, '');
  const lit = e.match(/^fact\('([^']+)'/); if (lit) return lit[1];
  const f = e.match(/^(\w+)\.(\w+)$/);
  if (f && new RegExp(`\\b${f[1]} = offeringFacts\\(`).test(src)) return `offerings.${f[2]}`;
  const id = e.match(/^\w+$/) && src.match(new RegExp(`\\b${e} = (?:\\$derived\\()?(fact\\('[^']+'[^)]*\\))`));
  return id ? resolve(id[1], src) : null;
}
export function mismatches(src: string): string[] {
  const out: string[] = [];
  for (const { id, body } of sections(src)) {
    const h = body.match(new RegExp(`<h[1-6][^>]*\\bid="${id}"[^>]*>([\\s\\S]*?)</h[1-6]>`));
    const key = h && (h[1].match(/figAttrs\('([^']+)'/) ?? h[1].match(/data-fig="([^"{]+)"/))?.[1];
    if (!key) continue;
    const totals = [...body.matchAll(/<[A-Z]\w* [^>]*\ball=\{([^}]+)\}/g), ...body.matchAll(/of the <FactFig f=\{([^}]+)\}/g)].map((m) => m[1]);
    for (const t of totals) { const k = resolve(t, src); if (k !== key) out.push(`${id}: heading reads ${key}, a total reads ${k ?? `an unresolved ${t}`}`); }
  }
  return out;
}

it('the rule itself: a heading and a total on two facts fail, on one fact pass', () => {
  const page = (h: string, t: string) => `{@const OF = offeringFacts()}<section aria-labelledby="s"><h2 id="s">Offerings <span {...figAttrs('${h}')}></span></h2><p><OfferingCount all={OF.${t}} mine={OF.requestable} /></p></section>`;
  expect(mismatches(page('offerings.declared', 'all'))).toHaveLength(1);
  expect(mismatches(page('offerings.all', 'all'))).toEqual([]);
  expect(mismatches(`<section aria-labelledby="s"><h2 id="s">X <span data-fig="a.b"></span></h2><p>2 of the <FactFig f={fact('a.c', {})} /></p></section>`)).toHaveLength(1);
  expect(mismatches(`<section aria-labelledby="s"><h2 id="s">X <span data-fig="a.b"></span></h2><p>2 of the <FactFig f={weird()} /></p></section>`), 'an unresolved total fails').toHaveLength(1);
});

it('every section heading count and the totals its sentences state read one fact', () => {
  const files = walk(APP);
  let judged = 0;
  const bad = files.flatMap((f) => { const s = readFileSync(f, 'utf8'); judged += sections(s).length; return mismatches(s).map((m) => `${relative(APP, f)}: ${m}`); });
  expect(judged, 'labelled sections found').toBeGreaterThan(20);
  expect(bad).toEqual([]);
}, 60_000);
