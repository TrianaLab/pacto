// The first load carries what the first paint draws (pkg/dashboard TestFirstLoadBudget). Everything else loads beside it
// through import(): every view, every dialog, the attention model, the page post-processors. A module some code loads
// with import() and the first load also imports statically is loaded twice for nothing: the bundler keeps it in the
// entry chunk (its INEFFECTIVE_DYNAMIC_IMPORT warning) and the first load pays for it. PromptDialog stood imported by
// Frame and pushed the first load over its budget.
// The rule, judged by the code: from the module index.html loads, follow every static import; no module reached that way
// is one that the entry module or a component (a .svelte file: the shell, a page, kit/Chunk's callers) loads with
// import() to keep it off the first load, and none is a view (a route the router loads). A data module's import() (a
// read that breaks an import cycle) is not a deferral of the first load and is not judged here.
import { it, expect } from 'vitest';
import { readFileSync, readdirSync, existsSync } from 'node:fs';
import { join, dirname, resolve, relative } from 'node:path';

const STATIC = /^\s*import\s+(?!type\b)(?:[^;'"]*?\s+from\s+)?['"](\.{1,2}\/[^'"]+)['"]/gm;
const DYNAMIC = /(?<!typeof\s)\bimport\(\s*['"](\.{1,2}\/[^'"]+)['"]\s*\)(?!\.[A-Z])/g;
const EXT = ['', '.ts', '.svelte', '.svelte.ts', '/index.ts'];

// firstLoad(read, resolveFrom, entry): the static closure of entry, and the modules any of all loads with import()
export function lazyInFirstLoad(read: (id: string) => string | null, at: (from: string, spec: string) => string | null, entry: string, all: string[]) {
  const seen = new Set<string>(), todo = [entry];
  while (todo.length) { const m = todo.pop()!; if (seen.has(m)) continue; seen.add(m); const s = read(m) ?? ''; for (const x of s.matchAll(STATIC)) { const r = at(m, x[1]); if (r) todo.push(r); } }
  const lazy = new Set<string>(); for (const m of all.filter((x) => x === entry || x.endsWith('.svelte'))) for (const x of (read(m) ?? '').matchAll(DYNAMIC)) { const r = at(m, x[1]); if (r) lazy.add(r); }
  return [...seen].filter((m) => lazy.has(m) || /(^|\/)views\//.test(m)).sort();
}

const ROOT = join(__dirname, '../..');
const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? (e.name === 'node_modules' ? [] : walk(join(d, e.name))) : /\.(ts|svelte)$/.test(e.name) && !/\.test\.ts$/.test(e.name) ? [join(d, e.name)] : []));

it('the first load imports statically no module the app loads with import(), and no view', () => {
  const entry = join(ROOT, (readFileSync(join(ROOT, 'index.html'), 'utf8').match(/<script[^>]*type="module"[^>]*src="\/([^"]+)"/) ?? [])[1] ?? '');
  expect(existsSync(entry), 'index.html names the entry module').toBe(true);
  const at = (from: string, spec: string) => { const b = resolve(dirname(from), spec); return EXT.map((e) => b + e).find((f) => existsSync(f) && !f.endsWith('/')) ?? null; };
  const read = (f: string) => (existsSync(f) ? readFileSync(f, 'utf8') : null);
  const bad = lazyInFirstLoad(read, at, entry, walk(join(ROOT, 'src'))).map((f) => relative(ROOT, f));
  expect(bad, 'load it through import() (kit/Chunk for a part that draws) everywhere, or nowhere').toEqual([]);
});

// what the entry module loads beside the first load holds the page's one busy signal until it lands (data/core loading):
// a reader that waits for the page to settle (the facts walk, the crawl) never reads it before its post-processors run
export const unheld = (src: string) => [...src.matchAll(/(?<!loading\()\bimport\(\s*['"][^'"]+['"]\s*\)/g)].map((m) => m[0]);
it('every module the entry loads beside the first load holds the busy signal while it loads', () => {
  const entry = join(ROOT, (readFileSync(join(ROOT, 'index.html'), 'utf8').match(/<script[^>]*type="module"[^>]*src="\/([^"]+)"/) ?? [])[1] ?? '');
  expect(unheld(readFileSync(entry, 'utf8')), 'wrap it in loading() from data/core').toEqual([]);
  expect(unheld("void loading(import('./a').then(f));\nvoid import('./b').then(g);"), 'the scan finds a bare one').toEqual(["import('./b')"]);
});

it('the scan finds a lazily loaded module and a view in the static closure, and passes one only loaded lazily', () => {
  const SHELL = 'frame' + '.svelte'; // a component, named by its kind (built so no path literal stands in this test)
  const src: Record<string, string> = {
    main: "import { a } from './frame.svelte';\nconst p = () => import('./prompt');",
    [SHELL]: "import P from './prompt';\nimport H from './views/home';\nimport { r } from './reads';\nimport type { T } from './typesonly';\nconst g = import('./tip');",
    reads: "import { c } from './cyc';\nconst x = () => import('./cyc');", cyc: '', prompt: '', 'views/home': '', tip: '', typesonly: '',
  };
  const at = (_: string, spec: string) => { const k = spec.replace(/^\.\//, ''); return k in src ? k : null; };
  expect(lazyInFirstLoad((m) => src[m] ?? null, at, 'main', Object.keys(src))).toEqual(['prompt', 'views/home']);
});
