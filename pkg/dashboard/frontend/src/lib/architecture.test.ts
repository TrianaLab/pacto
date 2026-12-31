import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, relative } from 'node:path';

/**
 * Architecture guard (ADR-6): the generated OpenAPI SDK is
 * the ONLY way the dashboard talks to the backend. This test fails if new code
 * bypasses it - a raw fetch of a backend route, or a hand-built `/api/...` URL -
 * outside the single transport seam and the facade. It keeps the wire contract
 * from drifting back into scattered handwritten clients.
 *
 * Allowed exceptions, by design:
 *  - lib/transport.ts   the single fetch seam behind the generated client;
 *  - lib/api.ts         the facade, which passes typed operation paths to the
 *                       generated client (type-checked against the contract, not
 *                       URL construction);
 *  - lib/generated/**   the generated SDK itself.
 *
 * The remaining item-9 invariants are enforced at COMPILE time in api.typetest.ts
 * (svelte-check, threshold error), which is stronger than a regex and is what
 * TypeScript can verify directly: facade request types derive from the generated
 * operations, no facade method returns `Promise<unknown>`, and product entity detail
 * leaves the facade as NarrowedEntityDetail. This file covers the structural
 * invariants TypeScript cannot: where raw fetch and backend paths may appear, that
 * the static fixtures are request-semantic, and that no hand-written wire DTO mirror
 * has returned.
 */

const SRC = join(process.cwd(), 'src'); // vitest runs from the frontend package root

// story/main.ts is the demo-only story build: it reads the demo's own version.json, never the backend.
const FETCH_ALLOW = ['lib/transport.ts', 'story/main.ts'];
const API_PATH_ALLOW = ['lib/transport.ts', 'lib/api.ts'];

function sourceFiles(dir: string): string[] {
  const out: string[] = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (entry.name === 'generated' || entry.name === 'node_modules') continue;
      out.push(...sourceFiles(full));
      continue;
    }
    if (!/\.(ts|svelte)$/.test(entry.name)) continue;
    // Test and compile-time-test files legitimately reference paths/fetch mocks.
    if (/\.(test|typetest)\.ts$/.test(entry.name)) continue;
    out.push(full);
  }
  return out;
}

const files = sourceFiles(SRC).map((f) => ({ rel: relative(SRC, f), body: readFileSync(f, 'utf8') }));
// The dashboard (#600): the detector suite (e2e-functional/) and app/frame.test.ts judge its design.
const PORT = /^app\//;

describe('frontend backend-access architecture', () => {
  it('scans a non-trivial set of source files', () => {
    expect(files.length).toBeGreaterThan(20);
  });

  // RAW_NETWORK flags common raw network-capability usage: bare `fetch(`, the global
  // fetch qualified or optional-chained (`window.fetch(`, `globalThis.fetch(`,
  // `self.fetch(`, `window?.fetch(`), and the other raw-HTTP capabilities
  // (`new XMLHttpRequest`/`EventSource`/`WebSocket`, `.sendBeacon(`). It is a
  // best-effort defense-in-depth text scan: a dynamic alias (`const f = fetch`) or a
  // bracket-access spelling (`globalThis['fetch']`) can still evade a text scan, so a
  // lint-level no-restricted rule is the durable enforcement (a noted follow-up). It
  // deliberately does NOT match the word "fetch" in prose or a `fetch:` property.
  const RAW_NETWORK =
    /(?<![.\w])fetch\s*\(|\b(?:globalThis|window|self)\s*\??\.\s*fetch\s*\(|new\s+(?:XMLHttpRequest|EventSource|WebSocket)\b|\.sendBeacon\s*\(/;
  // BACKEND_PATH flags a hand-built backend route literal. `/health` and `/metrics`
  // are anchored to a full path segment (a trailing char that is neither a word char
  // nor a hyphen) so a client route or asset like `/metrics-overview`, `/health-report`
  // or `/metricsIcon` is NOT a false positive in a fleet health/metrics dashboard.
  // (an app route built by the router's href builder, hrefFor('/metrics'), is no backend path)
  const BACKEND_PATH = /(?<!hrefFor\()['"`]\/(?:api\/|(?:health|metrics)(?![\w-]))/;

  it('performs raw backend network access only in the transport seam', () => {
    const offenders = files
      .filter((f) => !FETCH_ALLOW.includes(f.rel))
      .filter((f) => RAW_NETWORK.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `raw network access outside the transport seam: ${offenders.join(', ')}`).toEqual([]);
  });

  it('references a backend path only in the facade and transport', () => {
    const offenders = files
      .filter((f) => !API_PATH_ALLOW.includes(f.rel))
      .filter((f) => BACKEND_PATH.test(f.body))
      .map((f) => f.rel);
    expect(offenders, `hand-built backend URL outside the generated-SDK facade: ${offenders.join(', ')}`).toEqual([]);
  });

  it('the guard patterns catch common raw-access spellings without lookalike false positives', () => {
    // Self-test the regexes so a future weakening (or an over-broad tweak) is caught.
    for (const bad of [
      'fetch("/x")', 'window.fetch(u)', 'globalThis.fetch(u)', 'self.fetch(u)',
      'window?.fetch(u)', 'new XMLHttpRequest()', 'new WebSocket(u)', 'new EventSource(u)', 'navigator.sendBeacon(u)',
    ]) {
      expect(RAW_NETWORK.test(bad), `RAW_NETWORK should flag: ${bad}`).toBe(true);
    }
    for (const ok of ['// a failed fetch never', 'fetch: fetchAll', 'const refetch = () => {}', 'obj.prefetch(x)']) {
      expect(RAW_NETWORK.test(ok), `RAW_NETWORK must not flag: ${ok}`).toBe(false);
    }
    for (const bad of ["'/api/services'", "'/health'", "`/metrics`", "'/health/x'"]) {
      expect(BACKEND_PATH.test(bad), `BACKEND_PATH should flag: ${bad}`).toBe(true);
    }
    for (const ok of ["'/metrics-overview'", "'/health-report'", "'/metricsIcon.svg'", "'/apiary'"]) {
      expect(BACKEND_PATH.test(ok), `BACKEND_PATH must not flag lookalike: ${ok}`).toBe(false);
    }
  });

  it('matches static fixtures by request semantics, not by raw pathname', () => {
    const transport = readFileSync(join(SRC, 'lib/transport.ts'), 'utf8');
    // A request-semantic model: fixtures carry method + path + normalized query (+
    // body), and the matcher compares those - never a raw-URL/pathname table lookup.
    expect(transport, 'StaticRoute must carry an HTTP method').toMatch(/interface StaticRoute[\s\S]*method:/);
    expect(transport, 'StaticRoute must carry a path').toMatch(/interface StaticRoute[\s\S]*path:/);
    expect(transport, 'the matcher must compare the request method').toMatch(/r\.method/);
    // The old pathname-only lookup ("pathname in data.routes") must not return.
    expect(transport, 'static matching must not be pathname-only').not.toMatch(/\bin\s+data\.routes\b/);
    expect(transport).not.toMatch(/data\.routes\[/);
  });

  it('keeps no hand-written wire DTO mirror (the generated schema is the only wire truth)', () => {
    // ADR-6 reversed the hand-maintained productTypes.ts mirror + in-Go structural
    // drift parser. Neither may return: the generated SDK is the single wire truth.
    const files = readdirSync(join(SRC, 'lib'));
    expect(files, 'a hand-written wire DTO mirror (productTypes.ts) must not exist').not.toContain('productTypes.ts');
    expect(files).not.toContain('productTypes' + '.typetest.ts');
  });
});

describe('the ported dashboard (#600)', () => {
  const port = files.filter((f) => PORT.test(f.rel) && f.rel.endsWith('.svelte'));
  it('scans the port', () => expect(port.length).toBeGreaterThan(5));
  // Svelte's templating escapes every API string; a raw-HTML block would let one through, so the port has none.
  it('renders no raw HTML', () => expect(port.filter((f) => /\{@html\b/.test(f.body)).map((f) => f.rel)).toEqual([]));
  // The poll and Refresh read the next snapshot; a POST /api/refresh a local dashboard refuses would only be swallowed.
  it('never asks the server to refresh, so no refused refresh is swallowed', () =>
    expect(files.filter((f) => f.body.includes("'/api/refresh'")).map((f) => f.rel)).toEqual([]));
  // A drawing or a list that caps opens the rest in place (+N more), never sends the reader to a table (#600 M15s).
  it('never caps a list into the table view', () => expect(port.filter((f) => /(more|links are) in the table view/.test(f.body)).map((f) => f.rel)).toEqual([]));
});

// noHandWrittenBlockValidation (#600, M10b; the building-block system): a block parameter's control comes from its
// input_schema through SchemaForm, and POST /api/block/check judges its value. No other port file gives a control a bound
// or reads one to judge a value; the catalog's adapter (offerings.ts) only turns the API's parameters into that schema
// and the cards' figures.
describe('noHandWrittenBlockValidation', () => {
  const port = files.filter((f) => PORT.test(f.rel) && !/\.test\.ts$/.test(f.rel));
  // OpsGroup bounds the restore's point in time by the recovery record (fleet.Recovery), which is no block parameter (cold test 11 B3)
  // ExceptionForm bounds a vulnerability exception's expiry by the kernel's 30-day ceiling, which is no block parameter (R5-12)
  // HistorySection bounds its date range by the first and last history bin it read, which is no block parameter (R14-18)
  const OWN = new Set(['app/kit/SchemaForm.svelte', 'app/data/api/offerings.ts', 'app/views/entity/OpsGroup.svelte', 'app/views/arrives/ExceptionForm.svelte', 'app/views/changes/HistorySection.svelte']);
  const BOUND_ATTR = /<(?:input|select|textarea)\b[^>]*\s(?:min|max|pattern|minlength|maxlength)=/;
  const BOUND_READ = /\.(?:minimum|maximum|exclusiveMinimum|exclusiveMaximum|minLength|maxLength)\b|\.p\??\.pattern\b/;
  const bad = (body: string) => BOUND_ATTR.test(body) || BOUND_READ.test(body);
  it('catches a bound on a control and a bound read to judge a value', () => {
    expect([bad('<input name="p.x" min={t.range?.[0]}>'), bad('if (n > p.maximum) return out()'), bad('<input name="q">')]).toEqual([true, true, false]);
  });
  it('gives no control a bound and reads none outside SchemaForm and the catalog adapter', () => {
    expect(port.some((f) => f.rel === 'app/kit/SchemaForm.svelte' && bad(f.body))).toBe(true);
    expect(port.filter((f) => !OWN.has(f.rel) && bad(f.body)).map((f) => f.rel)).toEqual([]);
  });
});

describe('the ported dashboard data layer (#600, M3)', () => {
  const port = files.filter((f) => PORT.test(f.rel));
  // the raw network and backend path rules of the first describe scan every file under src/, the port's data layer included
  it('is under the backend-access rules', () => expect(port.some((f) => f.rel === 'app/data/live.svelte.ts')).toBe(true));
  // the suite's globals are written in one place, so a page never grows a hidden window API
  it('writes window globals only in hooks.ts', () => {
    const W = /\b(?:window|globalThis|self)\s*\.\s*[\w$]+\s*=(?!=)|Object\.assign\(\s*(?:window|globalThis)\b/;
    expect(port.filter((f) => f.rel !== 'app/hooks.ts' && W.test(f.body)).map((f) => f.rel)).toEqual([]);
  });
  // each area is its own chunk, loaded by the router before its page renders
  it('imports area views only through import() in router.ts', () => {
    const stat = /\bimport\s[^;(]*?from\s+['"][^'"]*\/views\//;
    const dyn = /\bimport\(\s*['"][^'"]*\/views\//;
    expect(port.filter((f) => stat.test(f.body) || (f.rel !== 'app/router.ts' && dyn.test(f.body))).map((f) => f.rel)).toEqual([]);
  });
  // no seed in production: the generators, random source, id arithmetic and its invented names stay out of the port
  it('holds no seed data', () => {
    const SEED = /\brng\(|Math\.random|\.id %|\bgenerate\(|acme\.io|alice@|\b(?:invoices|payments-reconciler-2|shipping-quote-3|github-2|payments-edge|sven\.T|us-west|team-billing|kafka-topic|go-http-postgres|promote-billing)\b/;
    expect(port.filter((f) => SEED.test(f.body)).map((f) => f.rel)).toEqual([]);
  });
});

/**
 * Agent parity (Amendment A11): every operation a view calls through the
 * generated SDK has an agent path in internal/cli/testdata/agent-paths.yaml,
 * the map TestEveryUIOperationHasAnAgentPath holds to the dashboard OpenAPI
 * and the MCP tools. A view cannot call an endpoint the map does not know.
 */
describe('agent parity', () => {
  const spec = JSON.parse(readFileSync(join(SRC, 'lib/generated/openapi.json'), 'utf8')) as {
    paths: Record<string, Record<string, { operationId?: string }>>;
  };
  const mapped = new Set(
    readFileSync(join(process.cwd(), '../../../internal/cli/testdata/agent-paths.yaml'), 'utf8')
      .split('\n')
      .map((l) => /^([a-z][a-z0-9-]*):/.exec(l)?.[1])
      .filter((id): id is string => !!id),
  );
  const CALL = /\.(GET|POST|PUT|PATCH|DELETE)\(\s*['"`]([^'"`]+)['"`]/g;

  it('uiCallsOnlyMappedOperations', () => {
    const calls = files.flatMap((f) => [...f.body.matchAll(CALL)].map((m) => ({ rel: f.rel, method: m[1].toLowerCase(), path: m[2] })));
    expect(calls.length).toBeGreaterThan(20);
    const offenders = calls
      .map((c) => ({ ...c, id: spec.paths[c.path]?.[c.method]?.operationId }))
      .filter((c) => !c.id || !mapped.has(c.id))
      .map((c) => `${c.rel}: ${c.method.toUpperCase()} ${c.path} (${c.id ?? 'no operation'})`);
    expect(offenders, 'operations a view calls with no agent path in internal/cli/testdata/agent-paths.yaml').toEqual([]);
  });
});

// Svelte drops the spaces that open or close a block's text ({#if x} · y renders "x· y", M12d). svelte.config.js keeps the
// spaces written on one line beside a block tag, once for every file, so a view writes its copy.
describe('no copy space lost at a block edge', () => {
  it('keeps the spaces beside a block tag and leaves layout whitespace to Svelte', async () => {
    const { preprocess, compile } = await import('svelte/compiler');
    // @ts-expect-error — the config is plain JavaScript with no declaration file
    const { keepBlockSpace } = await import('../../svelte.config.js');
    const src = `<b>{a}</b>{#if a} · {a}{/if}{#if a}<b>p</b> · {/if}{#each [a] as c, i (c)}{#if i}, {/if}{c} {/each}{#if a}\n  <b>q</b>\n{/if}{#if a} <i>r</i>{/if}`;
    const out = compile((await preprocess(src, keepBlockSpace)).code, { generate: 'server' }).js.code;
    for (const t of ['--> · ${', '<b>p</b> · `', '-->, `', '(c)} `', '--><b>q</b>`', '--><i>r</i>`']) expect(out).toContain(t);
  }, 30000); // the compiler import is slow on a loaded runner
});

// A guard a comment cites exists (R15-fields): a comment that names a test file as the guard of a rule names one that is
// there, so no rule reads guarded by a test that was renamed or never written (data/served.ts cited a provenance arch
// test that did not exist).
describe('cited guards', () => {
  const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(join(d, e.name)) : /\.(ts|svelte|mjs)$/.test(e.name) ? [join(d, e.name)] : []));
  const all = walk(SRC);
  const names = new Set(all.map((f) => f.split('/').pop()!));
  // every word of the text that names a test file, by its file name (one linear split, never a backtracking scan)
  const cited = (text: string) => text.split(/[^\w.-]+/).filter((w) => /^[\w-]+(?:\.[\w-]+)*\.(?:test|typetest|testkit)\.ts$/.test(w));
  it('finds a cited test file that is not there (probe)', () => {
    const gone = 'provenance.arch' + '.test.ts';
    expect(cited(`// the provenance detector (kit/${gone}) fails it`).filter((n) => !names.has(n))).toEqual([gone]);
  });
  it('every test file a comment cites exists', () => {
    const bad = all.flatMap((f) => cited(readFileSync(f, 'utf8')).filter((n) => !names.has(n)).map((n) => `${relative(SRC, f)}: ${n}`));
    expect(bad, 'cite the guard that holds the rule, or write it').toEqual([]);
  }, 60_000);
});

// Node loads the browser specs (e2e*/) and every module they import natively, where a JSON module without its import
// attribute is refused (the dashboard-e2e shards failed on states.json); Vite reads the attribute too. So every JSON import
// a script can reach, in src and in the specs, says what it is.
describe('JSON modules', () => {
  const ROOT = join(SRC, '..');
  const scripts = (dir: string): string[] => readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = join(dir, e.name);
    if (e.isDirectory()) return e.name === 'node_modules' || e.name === 'generated' ? [] : scripts(full);
    return /\.(ts|mts|mjs|js|svelte)$/.test(e.name) ? [full] : [];
  });
  const bare = (src: string) => [...src.matchAll(/^\s*import\s[^;]*?from\s+['"][^'"]+\.json['"]\s*(?:with\s*\{[^}]*\})?\s*;?/gm)].map((m) => m[0].trim()).filter((s) => !/with\s*\{\s*type:\s*['"]json['"]\s*\}/.test(s));
  it('every JSON import carries with { type: \'json\' }', () => {
    const dirs = readdirSync(ROOT, { withFileTypes: true }).filter((e) => e.isDirectory() && (e.name === 'src' || e.name.startsWith('e2e'))).map((e) => join(ROOT, e.name));
    const bad = dirs.flatMap(scripts).flatMap((f) => bare(readFileSync(f, 'utf8')).map((s) => `${relative(ROOT, f)}: ${s}`));
    expect(bad).toEqual([]);
  });
  it('the rule sees an import without the attribute and passes one with it', () => {
    expect(bare("import S from '../x/states.json';\nimport G from './g.json' with { type: 'json' };")).toEqual(["import S from '../x/states.json';"]);
  });
});

// The browser specs (e2e*/) import app modules that node loads natively and that no svelte-check run covers: a module that
// needs Svelte's compiler (a .svelte file, or runes in a .svelte.ts) fails the whole shard at load ($state is not defined),
// and a name the module no longer exports fails it too (FAMILY after familyOf replaced it). Both are judged here, on every
// spec's imports into src, transitively.
describe('the browser specs import only what node runs', () => {
  const ROOT = join(SRC, '..');
  const specs = readdirSync(ROOT, { withFileTypes: true }).filter((e) => e.isDirectory() && e.name.startsWith('e2e')).flatMap((e) => {
    const walk = (d: string): string[] => readdirSync(d, { withFileTypes: true }).flatMap((x) => (x.isDirectory() ? (x.name === 'node_modules' ? [] : walk(join(d, x.name))) : /\.(ts|mts)$/.test(x.name) ? [join(d, x.name)] : []));
    return walk(join(ROOT, e.name));
  }).filter((f) => /from\s+['"](\.\.\/)+src\//.test(readFileSync(f, 'utf8')));
  const resolveFrom = (from: string, spec: string) => {
    const f = join(from, '..', spec);
    return [f, `${f}.ts`, join(f, 'index.ts')].find((c) => { try { return readdirSync(join(c, '..')).includes(c.slice(c.lastIndexOf('/') + 1)) && !c.endsWith('/'); } catch { return false; } });
  };
  // compiled: the chain from a spec to the first module that needs Svelte's compiler, '' for none
  const compiled = (spec: string): string => {
    const prev = new Map<string, string | null>([[spec, null]]), q = [spec];
    while (q.length) {
      const f = q.shift()!;
      for (const m of readFileSync(f, 'utf8').matchAll(/^\s*import\s+(?!type\b)[^;]*?from\s+['"](\.{1,2}\/[^'"]+)['"]/gm)) {
        const r = resolveFrom(f, m[1]);
        if (!r || prev.has(r)) continue;
        prev.set(r, f);
        if (/\.svelte(\.ts)?$/.test(r)) { const chain: string[] = []; for (let x: string | null | undefined = r; x; x = prev.get(x)) chain.unshift(relative(ROOT, x)); return chain.join(' -> '); }
        if (r.endsWith('.ts')) q.push(r);
      }
    }
    return '';
  };
  it('finds the specs that import the app', () => {
    expect(specs.length).toBeGreaterThan(3);
  });
  it('no spec reaches a module that needs the Svelte compiler', () => {
    expect(specs.map(compiled).filter(Boolean)).toEqual([]);
  });
  it('every name a spec imports from the app exists', async () => {
    const ts = (await import('typescript')).default;
    const program = ts.createProgram(specs, { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext, moduleResolution: ts.ModuleResolutionKind.Bundler, allowImportingTsExtensions: true, resolveJsonModule: true, noEmit: true, skipLibCheck: true, types: ['node'] });
    // the import diagnostics alone: no module, no such export
    const IMPORT = new Set([2305, 2307, 2614, 2724, 2459, 2460]);
    const bad = specs.flatMap((f) => program.getSemanticDiagnostics(program.getSourceFile(f)).filter((d) => IMPORT.has(d.code)).map((d) => `${relative(ROOT, f)}: ${ts.flattenDiagnosticMessageText(d.messageText, ' ')}`));
    expect(bad).toEqual([]);
  });
});
