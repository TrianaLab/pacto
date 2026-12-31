// R6-28 (RC22) detector: a page's text never interpolates a raw API form (an object's kind, a finding code, a digest, a
// uid or a reference) bare: it reads through the one humanizer (kit/human.ts) or a word table, and a raw form stays only
// in a mono or code element (Code, Ask an agent). This walks the markup of every component through the Svelte parser.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { parse } from 'svelte/compiler';

const APP = __dirname;
const RAW = new Set(['kind', 'digest', 'code', 'uid', 'ref', 'gate', 'subject', 'issuer']);
// files of other lanes that still offend, each fixed by its lane against this list (it only shrinks), and the Code
// dialog, whose job is the raw form
const OK: Record<string, string> = {
  'CodeDialog.svelte': 'the Code dialog shows the raw form by design',
  'views/arrives/ViewRepo.svelte': 'lane flows: the run kind reads through human()',
  'views/ops/ViewSource.svelte': 'lane sources: the source kind reads through its word table',
};
type N = { type?: string; start: number; end: number; expression?: { type: string; computed?: boolean; property?: { name?: string } }; name?: string; attributes?: N[] } & Record<string, unknown>;
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : f.endsWith('.svelte') ? [p] : []; });
function bare(n: unknown, anc: N[], src: string, out: string[]) {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { for (const x of n) bare(x, anc, src, out); return; }
  const node = n as N;
  if (node.type === 'ExpressionTag' && anc.every((a) => a.type !== 'Attribute')) {
    const e = node.expression!;
    const inCode = anc.some((a) => a.type === 'RegularElement' && a.attributes?.some((t) => t.name === 'class' && /mono|code/.test(src.slice(t.start, t.end))));
    if (e.type === 'MemberExpression' && !e.computed && RAW.has(e.property?.name ?? '') && !inCode) out.push(src.slice(node.start, node.end));
    return;
  }
  for (const [k, v] of Object.entries(node)) if (k !== 'parent' && v && typeof v === 'object') bare(v, [...anc, node], src, out);
}
it('no markup interpolates a raw API form outside human() (R6-28)', () => {
  const bad = files(APP).flatMap((f) => { const rel = relative(APP, f); if (OK[rel]) return []; const s = readFileSync(f, 'utf8'); const out: string[] = []; bare(parse(s, { modern: true }).fragment, [], s, out); return out.map((x) => `${rel}: ${x}`); });
  expect(bad).toEqual([]);
}, 60_000);
it('every exception still offends (the list only shrinks)', () => {
  for (const rel of Object.keys(OK)) { if (rel === 'CodeDialog.svelte') continue; const s = readFileSync(join(APP, rel), 'utf8'); const out: string[] = []; bare(parse(s, { modern: true }).fragment, [], s, out); expect(out.length, rel).toBeGreaterThan(0); }
}, 60_000);

// R8-26 (RC22): a refusal that reaches the page as a raw sentence ('NotPermitted: break-glass is off', drawn by a view
// that never asked refusalSaid) still reads in words: the render-time humanizer (kit/post.ts over humanText) drops the
// code head of every code in the refusal catalog, and a team reference or a pod-spec reads as words
import { humanText } from './kit/human.ts';
import { RAW_FORMS } from './kit/rawforms.ts';
import { humanizeText } from './kit/post.ts';
const catalog = [...readFileSync(join(APP, '..', '..', '..', '..', '..', 'docs', 'refusal-reference.md'), 'utf8').matchAll(/^\| `([A-Za-z0-9_]+)` \|/gm)].map((m) => m[1]);
it('every catalog code at the head of a sentence reads in words (R8-26)', () => {
  expect(catalog.length).toBeGreaterThan(100);
  const bad = catalog.filter((c) => /^[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+$/.test(c) || /^[A-Z0-9_]+$/.test(c)).filter((c) => humanText(`${c}: the thing is off`).includes(c));
  expect(bad).toEqual([]);
  expect(humanText('NotPermitted: break-glass is off')).toBe('Break-glass is off');
  expect(humanText('Owned by team:payments')).toBe('Owned by team payments');
  expect(humanText('GitHub: signed in')).toBe('GitHub: signed in');
  expect(humanText('Unclaimed: routed to approvers')).toBe('No owner: routed to approvers');
  expect(humanText('so it stays unclaimed')).toBe('so it stays without an owner');
});

// R13-07 (RC22) property: every string the demo serves (the facts, steps and map fixtures the routes read) reads in words
// through the one humanizer: no query string, full digest, Kubernetes principal, generated freeze name, UPPER_SNAKE enum,
// prefixed identity or doubled label survives it. No allow list: a new served form that the humanizer cannot read fails here.
// the forms are the one list (kit/rawforms.ts), the post-processor's trigger and the browser detectors' too
const served = (v: unknown, out: string[]) => { if (typeof v === 'string') { if (/\s/.test(v) || /[=&]/.test(v)) out.push(v); } else if (v && typeof v === 'object') for (const x of Object.values(v)) served(x, out); };
it('every served string reads with no raw form after the humanizer (R13-07)', () => {
  const dir = join(APP, 'data', 'testdata');
  const strs: string[] = [];
  for (const f of readdirSync(dir).filter((x) => x.endsWith('.json'))) served(JSON.parse(readFileSync(join(dir, f), 'utf8')), strs);
  expect(strs.length).toBeGreaterThan(500);
  const bad = [...new Set(strs)].flatMap((s) => { const h = humanText(s); return RAW_FORMS.filter(({ re }) => re.test(h)).map(({ name }) => `${name}: ${h.slice(0, 160)}`); });
  expect(bad.slice(0, 40)).toEqual([]);
});
it('the round-13 raw forms read as names (R13-07)', () => {
  expect(humanText('The platform map sets 2 gates on this step: block=check&group=platform&holds=0&platform=true&rule=&stages=3&state=unknown&type=check, block=impact&group=platform&holds=0&platform=true&rule=&stages=3&state=unknown&type=impact.')).toBe('The platform map sets 2 gates on this step: Contract check, Impact check.');
  expect(humanText('payments-freeze-61: frozen by bob@example.com: while the database fails over')).toBe('Frozen by bob@example.com: while the database fails over');
  expect(humanText('Frozen checkout-freeze-1df47cbc5c: frozen by bob@example.com: while it fails over')).toBe('Frozen by bob@example.com: while it fails over');
  expect(humanText('Ask to revoke agent access agent access authoring')).toBe('Ask to revoke agent access authoring');
});
import { decLabel } from './kit/words.ts';
it('a decision whose version is a digest names the service (R13-07)', () => {
  expect(decLabel({ svc: 'pay-agent', ver: `sha256:${'d8a6'.repeat(16)}`, env: 'prod' })).toBe('Approve pay-agent into prod');
  expect(decLabel({ svc: 'pay-agent', ver: '1.0.0', env: 'prod' })).toBe('Approve 1.0.0 into prod');
});

// R14-15, R16-14 (RC22): every raw form of the one list reads in words through the one humanizer, and the render-time
// post-processor reaches it: its trigger is that list, so a form humanText words is never left unread by a trigger that
// forgot it (round 16 found an API path and an indexed field path on the page, worded by humanText, never triggered)
it('every raw form reads in words, and the post-processor runs on it (R14-15, R16-14)', () => {
  expect(RAW_FORMS.length).toBeGreaterThan(20);
  for (const f of RAW_FORMS) {
    expect(f.re.test(f.sample), `${f.name}: its sample holds it`).toBe(true);
    const h = humanText(f.sample);
    expect(RAW_FORMS.filter(({ re }) => re.test(h)).map(({ name }) => name), `${f.sample} -> ${h}`).toEqual([]);
    const p = document.createElement('p'); p.textContent = f.sample; document.body.append(p); humanizeText(p);
    expect(RAW_FORMS.filter(({ re }) => re.test(p.textContent ?? '')).map(({ name }) => name), `the page: ${f.sample} -> ${p.textContent}`).toEqual([]); p.remove();
  }
  expect(humanText('Pacto changes interfaces[name=http].type to grpc')).toBe('Pacto changes the type of interface http to grpc');
  expect(humanText('Signed by repo:acme/payments:ref:refs/heads/main')).toBe('Signed by acme/payments (main)');
  expect(humanText('Open acme.io and plan-1.json')).toBe('Open acme.io and plan-1.json');
});

// a refusal never shows the reader a value path (values.sizes, spec.url): every block check words its refusals by the
// path for the CLI and MCP, and the one humanizer names the field. The corpus is every message the server's checks give
// (the plan check's field cases and the conformance form's, both regenerated from Go), so a new producer that words a
// path some other way fails here, not on a screen
const messagesOf = (v: unknown, out: string[]) => { if (Array.isArray(v)) v.forEach((x) => messagesOf(x, out)); else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) { if (k === 'message' && typeof x === 'string') out.push(x); else messagesOf(x, out); } };
it('no refusal the server words shows a value path after the humanizer', () => {
  const msgs: string[] = [];
  for (const f of [join(APP, 'kit', 'testdata', 'fieldcheck-cases.json'), join(APP, 'kit', 'conformance-form.fixtures.json')]) messagesOf(JSON.parse(readFileSync(f, 'utf8')), msgs);
  const path = RAW_FORMS.find((f) => f.name === 'value path')!;
  expect(msgs.filter((m) => path.re.test(m)).length, 'the corpus holds paths to word').toBeGreaterThan(10);
  expect([...new Set(msgs)].map(humanText).filter((h) => path.re.test(h))).toEqual([]);
  expect(humanText('The field values.sizes.0 is outside this policy\'s parameters')).toBe('The sizes field is outside this policy\'s parameters');
  expect(humanText('The field values.approvers is outside this policy\'s parameters')).toBe('The approvers field is outside this policy\'s parameters');
  expect(humanText('The field environments[production].values.storageGi is outside')).toBe('The storage gi field in production is outside');
  expect(humanText('About the field values.ui.login: name one')).toBe('About the login field: name one');
  expect(humanText('Set it in values.yaml')).toBe('Set it in values.yaml');
});
it("the crawler's copy lint reads the same value path", async () => {
  const { RULES } = await import('../../e2e-functional/copy-lint.mjs');
  expect((RULES as [string, RegExp][]).find(([n]) => n === 'value-path')?.[1].source).toBe(RAW_FORMS.find((f) => f.name === 'value path')!.re.source);
});

it('the round-16 raw forms read as words (R16-14)', () => {
  expect(humanText('The failing verdict: no-record-store: the recorder is not writing')).toBe('The failing verdict: the recorder is not writing');
  expect(humanText('not valid at configurations[2].values')).toBe('not valid at the values of configuration 3');
  expect(humanText('reason: expected length >= 1')).toBe('reason: cannot be empty');
  expect(humanText('Called by receipts and shop/Deployment/legacy-billing')).toBe('Called by receipts and legacy-billing (deployment in shop)');
  expect(humanText('the one resolver (unified audit R14-34) both read')).toBe('the one resolver both read');
  expect(humanText('Adapter fields go under extensions.<adapterKey>')).toBe('Adapter fields go under extensions (one entry per adapter)');
  expect(humanText('a delivery.pacto.trianalab.io/rollback ended')).toBe('a rollback ended');
  expect(humanText('a cluster-7f1a-4c55-9d1e-2b8a4e6f0a11/shop/Deployment/legacy-billing calls fraud-service')).toBe('a legacy-billing (deployment in shop) calls fraud-service');
  expect(humanText('trianalab/postgresql (publish.yml)')).toBe('trianalab/postgresql (publish.yml)');
});

// R16-14 follow-up (RC22): the classes the round-16 follow-up added read in words: a field by its label, a version and
// what happened to it, a state word once, an object by its name and namespace, a gate by its name
it('the round-16 follow-up classes read as words (R16-14)', () => {
  expect(humanText('accept vulnerability.reason: expected length >= 1'.replace('accept vulnerability', 'acceptVulnerability'))).toBe('the reason: cannot be empty');
  expect(humanText('The Audit log records 1.2.0-accepted-2')).toBe('The Audit log records 1.2.0 (accepted)');
  expect(humanText('Unknown: unknown: several environments have no one figure.')).toBe('Unknown: several environments have no one figure.');
  expect(humanText('Argo CD (Application prod/payments, tracking annotation) applies Deployment payments')).toBe('Argo CD (Application payments in namespace prod, tracking annotation) applies Deployment payments');
  expect(humanText('Gate window-into-prod on main: staging → prod')).toBe('Gate change window on main: staging → prod');
  expect(humanText('version 1.0.0-rc.1 and stale; stale counts')).toBe('version 1.0.0-rc.1 and stale; stale counts');
});

// R16-14 (RC22): no text a component draws names an internal ticket. This reads every component's markup text and every
// string of its script and of every module (the TypeScript and Svelte parsers, so a ticket id inside a sentence or a
// template is read and a comment is not); the Go side holds the same rule (tests/architecture TestNoTicketIDInProductStrings)
import ts from 'typescript';
const TICKET = RAW_FORMS.find((f) => f.name === 'ticket id')!.re;
const srcFiles = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' || f === 'testdata' ? [] : srcFiles(p)) : /\.(svelte|ts)$/.test(f) && f !== 'rawforms.ts' && !/\.test\.ts$|\.d\.ts$/.test(f) ? [p] : []; });
const tsStrings = (code: string, out: string[]) => { const walk = (n: ts.Node) => { if (ts.isStringLiteralLike(n) || ts.isTemplateHead(n) || ts.isTemplateMiddle(n) || ts.isTemplateTail(n)) out.push((n as ts.LiteralLikeNode).text); ts.forEachChild(n, walk); }; walk(ts.createSourceFile('x.ts', code, ts.ScriptTarget.Latest, true)); };
const svelteText = (n: unknown, src: string, out: string[]) => { if (!n || typeof n !== 'object') return; if (Array.isArray(n)) { for (const x of n) svelteText(x, src, out); return; } const node = n as N; if (node.type === 'Text') out.push(String(node.data ?? '')); if (node.type === 'Literal' && typeof node.value === 'string') out.push(node.value as string); if (node.type === 'TemplateElement') out.push(String((node.value as { cooked?: string })?.cooked ?? '')); if (node.type === 'Comment') return; for (const [k, v] of Object.entries(node)) if (k !== 'parent' && v && typeof v === 'object') svelteText(v, src, out); };
it('no component or module draws an internal ticket id (R16-14)', () => {
  const bad = srcFiles(join(APP, '..')).flatMap((f) => {
    const s = readFileSync(f, 'utf8'); const out: string[] = [];
    if (f.endsWith('.svelte')) { const ast = parse(s, { modern: true }); svelteText(ast.fragment, s, out); for (const sc of [ast.instance, ast.module]) if (sc) { const c = sc.content as unknown as { start: number; end: number }; tsStrings(s.slice(c.start, c.end), out); }; } else tsStrings(s, out);
    return out.filter((x) => TICKET.test(x)).map((x) => `${relative(APP, f)}: ${x.slice(0, 120)}`);
  });
  expect(bad).toEqual([]);
}, 120_000);

// R16-14 follow-up (RC22): no component or module says a state twice ("Unknown: unknown: several environments"): no string
// doubles a state word, and no template puts a state word ahead of a constant that opens with it again (`Unknown: ${POOL}`
// over POOL = 'unknown: ...'); the page's words say why it is unknown, once
const DOUBLED = RAW_FORMS.find((f) => f.name === 'doubled state word')!.re;
const STATE = /\b(unknown|known|loading|unavailable|pending|stale|held)\W*$/i;
const composedTwice = (code: string, out: string[]) => {
  const src = ts.createSourceFile('x.ts', code, ts.ScriptTarget.Latest, true); const consts = new Map<string, string>();
  const collect = (n: ts.Node) => { if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && ts.isStringLiteralLike(n.initializer)) consts.set(n.name.text, n.initializer.text); ts.forEachChild(n, collect); };
  collect(src);
  const walk = (n: ts.Node) => { if (ts.isTemplateExpression(n)) { let before = n.head.text; for (const sp of n.templateSpans) { const m = before.match(STATE); const v = ts.isIdentifier(sp.expression) ? consts.get(sp.expression.text) : undefined; if (m && v && new RegExp(`^${m[1]}\\b`, 'i').test(v)) out.push(`${before}${v}`); before = sp.literal.text; } } ts.forEachChild(n, walk); };
  walk(src);
};
it('no component or module says a state word twice (R16-14)', () => {
  const bad = srcFiles(join(APP, '..')).flatMap((f) => {
    const s = readFileSync(f, 'utf8'); const out: string[] = []; const composed: string[] = [];
    if (f.endsWith('.svelte')) { const ast = parse(s, { modern: true }); svelteText(ast.fragment, s, out); for (const sc of [ast.instance, ast.module]) if (sc) { const c = sc.content as unknown as { start: number; end: number }; tsStrings(s.slice(c.start, c.end), out); composedTwice(s.slice(c.start, c.end), composed); }; } else { tsStrings(s, out); composedTwice(s, composed); }
    return [...out.filter((x) => DOUBLED.test(x)), ...composed].map((x) => `${relative(APP, f)}: ${x.slice(0, 120)}`);
  });
  expect(bad).toEqual([]);
}, 120_000);

// the browser detectors read the same list: vqa-detect.js (injected into every route the crawlers open) holds a copy of
// RAW_FORMS, regenerated from it, never a list of its own
it('vqa-detect.js scans every route for the one list of raw forms (R16-14)', () => {
  const det = readFileSync(join(APP, '..', '..', 'e2e-functional', 'vqa-detect.js'), 'utf8');
  const m = det.match(/^window\.__rawForms = (\[.*\])\.map\(/m);
  expect(m, 'vqa-detect.js sets window.__rawForms').toBeTruthy();
  expect(JSON.parse(m![1]), 'vqa-detect.js window.__rawForms drifted from kit/rawforms.ts: copy RAW_FORMS in').toEqual(RAW_FORMS.map((x) => [x.name, x.re.source]));
});

// R11-21 (RC22): the raw forms the round saw on screen read in words through the one humanizer: a draft id, a kebab code
// and a kind whose name spells acronyms (one acronym table for human() and every form label)
import { human } from './kit/human.ts';
import { labelOf } from './kit/labels.ts';
it('a draft id, a kebab code and an acronym kind read in words (R11-21)', () => {
  // one rule for a draft's registry tag (R17-06): the draft it is, by its number
  expect(humanText('saved as draft-1-saved-4')).toBe('saved as draft 1');
  expect(humanText('refused: no-record-store')).toBe('refused: no record store');
  expect(humanText('pushed to ghcr.io/acme/payments')).toBe('pushed to ghcr.io/acme/payments');
  expect(human('aws-rds_v1')).not.toMatch(/Aws|rds/);
  expect(labelOf('aws-rds')).toBe('AWS RDS');
  expect(labelOf('cpuMillis')).toBe('CPU');
  expect(labelOf('egressCidr')).toBe('Outbound address range');
});

// R17-17 (RC22): the plumbing behind a page stays out of its words: a chart's schema file, the OCI word "referrers" and a
// CI workflow's file name are the Code view's, never product text outside a mono or code element
const PLUMBING = /values\.schema\.json|\breferrers?\b|\.github\/workflows\/|\b[\w-]+\.ya?ml\)/i;
function plumbing(n: unknown, anc: N[], src: string, out: string[]) {
  if (!n || typeof n !== 'object') return;
  if (Array.isArray(n)) { for (const x of n) plumbing(x, anc, src, out); return; }
  const node = n as N & { data?: string };
  if (node.type === 'Comment' || node.type === 'Attribute') return;
  if (node.type === 'Text' && PLUMBING.test(node.data ?? '') && !anc.some((a) => a.type === 'RegularElement' && (a.name === 'code' || a.name === 'pre' || a.attributes?.some((t) => t.name === 'class' && /mono|code/.test(src.slice(t.start, t.end)))))) out.push((node.data ?? '').trim().slice(0, 100));
  for (const [k, v] of Object.entries(node)) if (k !== 'parent' && v && typeof v === 'object') plumbing(v, [...anc, node], src, out);
}
it('no markup says the plumbing behind it in words (R17-17)', () => {
  const bad = files(APP).flatMap((f) => { const rel = relative(APP, f); if (rel === 'CodeDialog.svelte') return []; const s = readFileSync(f, 'utf8'); const out: string[] = []; plumbing(parse(s, { modern: true }).fragment, [], s, out); return out.map((x) => `${rel}: ${x}`); });
  expect(bad).toEqual([]);
}, 60_000);
