// RC40 (unified audit round 2 V43), the accessible-name lint: every button and link in the app's templates has a name a
// screen reader says: words of its own, a component that draws its words, an aria-label, aria-labelledby or a title. An
// icon alone (an SVG, an isometric model, a lone glyph such as ✕ or −) is no name. Static, over every .svelte file, so a
// control added anywhere without a name fails here before any browser runs.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { parse } from 'svelte/compiler';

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

// R5-36 (RC66): a title is no accessible name a screen reader can rely on (and touch never shows it), so an icon-only
// control named only by its title fails; and every overlay (role=dialog: Dialog, Drawer, the drill, the palette) is modal
// and labelled, so the one modal primitive's contract holds wherever a dialog is drawn
export function titleOnlyControls(src: string): string[] {
  const s = strip(src, /<!--[\s\S]*?-->/g);
  const out: string[] = [];
  for (const m of s.matchAll(/<(button|a)\b((?:[^>{]|\{[^}]*\})*)>([\s\S]*?)<\/\1>/g)) {
    const [, tag, attrs, body] = m;
    if (!/\btitle=/.test(attrs) || /aria-label(ledby)?=|\{\.\.\./.test(attrs) || /<[A-Z]/.test(body)) continue;
    const text = strip(body.replace(/<(svg)[\s\S]*?<\/svg>/g, ''), /<[^>]+>/g).trim();
    if (!text || /^[^\p{L}\p{N}{]{1,3}$/u.test(text)) out.push(`<${tag}${attrs.slice(0, 100)}>`);
  }
  return out;
}
export function unmodalDialogs(src: string): string[] {
  const s = strip(src, /<!--[\s\S]*?-->/g);
  return [...s.matchAll(/<\w+\b((?:[^>{]|\{[^}]*\})*\brole="dialog"(?:[^>{]|\{[^}]*\})*)>/g)].map((m) => m[1]).filter((a) => !/aria-modal="true"/.test(a) || !/aria-label(ledby)?=/.test(a)).map((a) => a.slice(0, 120));
}
it('the overlay and title lints themselves', () => {
  expect(titleOnlyControls('<button type="button" title="Search"><svg></svg></button>')).toHaveLength(1);
  expect(titleOnlyControls('<button type="button" title="Search" aria-label="Search"><svg></svg></button><a title="x" href="#">Open</a>')).toEqual([]);
  expect(unmodalDialogs('<div role="dialog" aria-label="x">')).toHaveLength(1);
  expect(unmodalDialogs('<div class="d" role="dialog" aria-modal="true" aria-label={t}>')).toEqual([]);
});
it('no control is named only by its title, and every dialog is modal and labelled (R5-36)', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(`${process.cwd()}/src`);
  const rel = (f: string) => f.slice(process.cwd().length + 1);
  // the dashboard's overlays (src/app); the demo story's non-modal ending card is a dialog that leaves the page usable
  files.splice(0, files.length, ...files.filter((f) => rel(f).startsWith('src/app/')));
  expect(files.flatMap((f) => titleOnlyControls(readFileSync(f, 'utf8')).map((c) => `${rel(f)}: ${c}`))).toEqual([]);
  expect(files.flatMap((f) => unmodalDialogs(readFileSync(f, 'utf8')).map((c) => `${rel(f)}: ${c}`))).toEqual([]);
});

// R13-37 (RC96): one label names one control. A <label> that wraps two form controls gives both its words, so two
// controls share each name (the Expires label also naming the Persistent radio); the e2e crawler (vqa-detect.js no-name)
// holds the same rule over every rendered route.
export function sharedLabels(src: string): string[] {
  const s = strip(src, /<!--[\s\S]*?-->/g);
  const out: string[] = [];
  for (const m of s.matchAll(/<label\b[^>]*>((?:(?!<\/?label\b)[\s\S])*)<\/label>/g)) {
    // branches of an {#if} draw one control at a time: count the most any branch draws
    const n = Math.max(...m[1].split(/\{:else\b[^}]*\}/).map((b) => (b.match(/<(?:input(?![^>]*type="hidden")|select|textarea)\b/g) ?? []).length));
    if (n > 1) out.push(m[0].replace(/\s+/g, ' ').slice(0, 120));
  }
  return out;
}
it('the shared-label lint itself', () => {
  expect(sharedLabels('<label>Expires <input type="radio"> <input type="date"></label>')).toHaveLength(1);
  expect(sharedLabels('<label>Expires <input type="date"></label>')).toEqual([]);
  expect(sharedLabels('<label>X {#if a}<select></select>{:else}<input>{/if}</label>')).toEqual([]);
});
it('no label in the app names two controls', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(`${process.cwd()}/src`);
  const bad = files.flatMap((f) => sharedLabels(readFileSync(f, 'utf8')).map((c) => `${f.slice(process.cwd().length + 1)}: ${c}`));
  expect(bad).toEqual([]);
});

// R14-14 (RC96): one control, one name, from the string it shows. Three static rules over every component; the e2e crawler
// (vqa-detect.js no-name) holds the same over every rendered route:
//   hiddenCopies   a visually hidden twin of an element's title (the Code view's agent line: its hidden copy squashed the
//                  command's spacing and shortened its digest while the title had the right one): draw the string once
//   nestedControls a link or button inside another (an anchor nested in a button is announced as a link inside a button)
//   nameMismatch   an aria-label that leaves out a word the control shows (WCAG 2.5.3 label in name)
// markupOf: a component's markup as the Svelte compiler reads it, its scripts, style and comments blanked in place (offsets
// kept), so no regex decides where a tag ends
const markup = (src: string): string => {
  type N = { type?: string; start?: number; end?: number; [k: string]: unknown };
  const ast = parse(src, { modern: true }) as unknown as { instance?: N; module?: N; css?: N; fragment: N };
  const cut = [ast.instance, ast.module, ast.css].filter((n): n is N => !!n).map((n) => [n.start!, n.end!] as [number, number]);
  const walk = (n: unknown): void => {
    if (Array.isArray(n)) { n.forEach(walk); return; }
    if (!n || typeof n !== 'object') return;
    const o = n as N;
    if (o.type === 'Comment') cut.push([o.start!, o.end!]);
    for (const [k, v] of Object.entries(o)) if (k !== 'parent' && v && typeof v === 'object') walk(v);
  };
  walk(ast.fragment);
  let out = src;
  for (const [a, b] of cut.sort((x, y) => y[0] - x[0])) out = out.slice(0, a) + ' '.repeat(b - a) + out.slice(b);
  return out;
};
export function hiddenCopies(src: string): string[] {
  const s = markup(src), out: string[] = [];
  for (const m of s.matchAll(/\btitle=\{([^}]+)\}/g)) {
    const x = m[1].trim().match(/^[A-Za-z_$][\w$.]*/)?.[0];
    if (!x) continue;
    const v = s.slice(m.index, m.index + 600).match(/class="visually-hidden"[^>]*>([\s\S]*?)<\/span>/);
    const re = new RegExp('(^|[^\\w.])' + x.replace(/[.*+?^${}()|[\]\\]/g, '\\$&') + '(?!\\w)');
    if (v && [...v[1].matchAll(/\{([^}]*)\}/g)].some((e) => re.test(e[1]))) out.push(`title={${x}} with a visually hidden copy`);
  }
  return out;
}
export function nestedControls(src: string): string[] {
  const s = markup(src), out: string[] = [];
  for (const m of s.matchAll(/<(button|a)\b(?:[^>{]|\{[^}]*\})*>([\s\S]*?)<\/\1>/g)) if (/<(?:a|button)\b|<Act\b|<Identifier\b/.test(m[2])) out.push(m[0].replace(/\s+/g, ' ').slice(0, 120));
  return out;
}
const WORDS = (t: string) => (t.toLowerCase().match(/\p{L}{3,}/gu) ?? []);
export function nameMismatch(src: string): string[] {
  const s = markup(src), out: string[] = [];
  for (const m of s.matchAll(/<(button|a)\b((?:[^>{]|\{[^}]*\})*)\baria-label="([^"{]+)"(?:[^>{]|\{[^}]*\})*>([^<{]+)<\/\1>/g)) {
    const name = m[3].toLowerCase(), lost = WORDS(m[4].replace(/&\w+;/g, ' ')).filter((w) => !name.includes(w));
    if (lost.length) out.push(`aria-label="${m[3]}" leaves out "${lost.join(' ')}"`);
  }
  return out;
}
it('the R14-14 lints themselves', () => {
  expect(hiddenCopies('<p title={note}>x<span class="visually-hidden"> · {note}</span></p>')).toHaveLength(1);
  expect(hiddenCopies('<li title={s}>{s}<span class="visually-hidden">{st === 1 ? "done" : ""}</span></li>')).toEqual([]);
  expect(nestedControls('<button type="button">Why? <a href="#/x">Why waiting?</a></button>')).toHaveLength(1);
  expect(nestedControls('<button type="button">Save</button><a href="#/">Home</a>')).toEqual([]);
  expect(nameMismatch('<button type="button" aria-label="Open the plan">Unfreeze</button>')).toHaveLength(1);
  expect(nameMismatch('<a href="#/" aria-label="Back to the map">← Map</a><button aria-label="Close">✕</button>')).toEqual([]);
});
it('R14-14: no control or command carries a second, hidden copy of its words, a nested control or a name that drops its words', () => {
  const files: string[] = [];
  const walk = (d: string) => { for (const f of readdirSync(d)) { const p = join(d, f); if (statSync(p).isDirectory()) walk(p); else if (p.endsWith('.svelte')) files.push(p); } };
  walk(`${process.cwd()}/src/app`);
  const rel = (f: string) => f.slice(process.cwd().length + 1);
  const bad = files.flatMap((f) => { const t = readFileSync(f, 'utf8'); return [...hiddenCopies(t), ...nestedControls(t), ...nameMismatch(t)].map((c) => `${rel(f)}: ${c}`); });
  expect(bad).toEqual([]);
});

// #706 W3 P2: an Add-list row is named by its entry's name alone (AddRow's aria-label), so a screen reader says
// "postgresql", never the name run together with its chip; every row of the builder's Add list is one
it('every Add-list row is named by its name', () => {
  const row = readFileSync(join(process.cwd(), 'src/app/views/arrives/AddRow.svelte'), 'utf8');
  expect(row).toMatch(/<button [^>]*aria-label=\{name\}/);
  const sb = readFileSync(join(process.cwd(), 'src/app/views/arrives/ServiceBuilder.svelte'), 'utf8');
  for (const m of sb.matchAll(/<AddRow ((?:[^>{]|\{[^}]*\})*)\/>/g)) expect(m[1], m[1].slice(0, 80)).toMatch(/^name=\{/);
});
