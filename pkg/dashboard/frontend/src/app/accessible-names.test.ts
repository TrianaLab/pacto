// RC40 (unified audit round 2 V43), the accessible-name lint: every button and link in the app's templates has a name a
// screen reader says: words of its own, a component that draws its words, an aria-label, aria-labelledby or a title. An
// icon alone (an SVG, an isometric model, a lone glyph such as ✕ or −) is no name. Static, over every .svelte file, so a
// control added anywhere without a name fails here before any browser runs.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

// until nothing more matches: one pass over '<!<!---->--' would leave a comment behind (CodeQL multi-character sanitizing)
const strip = (s: string, re: RegExp, by = '') => { for (let p = ''; p !== s; ) { p = s; s = s.replace(re, by); } return s; };
export function unnamedControls(src: string): string[] {
  const s = strip(src, /<!--[\s\S]*?-->/g);
  const out: string[] = [];
  for (const m of s.matchAll(/<(button|a)\b((?:[^>{]|\{[^}]*\})*)>([\s\S]*?)<\/\1>/g)) {
    const [, tag, attrs, body] = m;
    if (/aria-label(ledby)?=|\btitle=|\{\.\.\./.test(attrs)) continue;
    // a component draws its own words (an isometric model draws only a picture)
    if (/<[A-Z]/.test(body.replace(/<IsoMini[\s\S]*?\/>/g, ''))) continue;
    const text = body.replace(/<title>[\s\S]*?<\/title>/g, 'T').replace(/<(svg|IsoMini)[\s\S]*?(<\/\1>|\/>)/g, '');
    const text2 = strip(text, /<[^>]+>/g).trim();
    if (!text2 || /^[^\p{L}\p{N}{]{1,3}$/u.test(text2)) out.push(`<${tag}${attrs.slice(0, 100)}>`);
  }
  return out;
}

it('the lint itself: an icon-only control fails, a named one passes', () => {
  expect(unnamedControls('<button type="button"><svg><path d="M0 0" /></svg></button>')).toHaveLength(1);
  expect(unnamedControls('<button type="button">✕</button>')).toHaveLength(1);
  expect(unnamedControls('<a href="#/x"><IsoMini kind="service" /></a>')).toHaveLength(1);
  expect(unnamedControls('<button type="button" aria-label="Close the legend">✕</button>')).toEqual([]);
  expect(unnamedControls('<button type="button">{label}</button><a href="#"><Sw word="valid" /></a><button>Search</button>')).toEqual([]);
});

it('every button and link in the app has an accessible name', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(`${process.cwd()}/src`);
  expect(files.length).toBeGreaterThan(100);
  const bad = files.flatMap((f) => unnamedControls(readFileSync(f, 'utf8')).map((c) => `${f.slice(process.cwd().length + 1)}: ${c}`));
  expect(bad).toEqual([]);
});

// RC40 (round 3, W32): a form field is named too: wrapped in its <label>, pointed at by a label's for=, or labelled by
// aria-label, aria-labelledby or title. A placeholder is no name.
export function unlabelledFields(src: string): string[] {
  const s = strip(src, /<!--[\s\S]*?-->/g);
  const fors = new Set([...s.matchAll(/\bfor="([^"{]+)"/g)].map((m) => m[1]));
  const out: string[] = [];
  for (const m of s.matchAll(/<(input|select|textarea)\b((?:[^>{]|\{[^}]*\})*)>/g)) {
    const [, tag, attrs] = m;
    if (/type="(?:hidden|submit|button|reset)"/.test(attrs) || /aria-label(ledby)?=|\btitle=|\{\.\.\./.test(attrs)) continue;
    const id = attrs.match(/\bid="([^"{]+)"/)?.[1];
    if (id && fors.has(id)) continue;
    const before = s.slice(0, m.index);
    if ((before.match(/<label\b/g) ?? []).length > (before.match(/<\/label>/g) ?? []).length) continue;
    out.push(`<${tag}${attrs.slice(0, 100)}>`);
  }
  return out;
}

it('the field lint itself: a bare field fails, a labelled one passes', () => {
  expect(unlabelledFields('<input placeholder="Search">')).toHaveLength(1);
  expect(unlabelledFields('<label>Name <input></label><label for="q">Q</label><input id="q"><input aria-label="x"><input type="hidden">')).toEqual([]);
});

it('every form field in the app has an accessible name', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(`${process.cwd()}/src`);
  const bad = files.flatMap((f) => unlabelledFields(readFileSync(f, 'utf8')).map((c) => `${f.slice(process.cwd().length + 1)}: ${c}`));
  expect(bad).toEqual([]);
});
