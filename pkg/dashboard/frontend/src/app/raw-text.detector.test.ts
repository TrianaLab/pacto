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
  'kit/AudRow.svelte': 'lane sources: the record digest moves behind Code',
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

// R12-21 (RC22): the raw forms round 12 met in visible text each read in words through the one humanizer
it('percent-encoding, API paths, media types, Go durations and gate ids read in words (R12-21)', () => {
  const RAW_FORM = [/%[0-9A-Fa-f]{2}/, /(^|\s)\/api\//, /application\/vnd\./, /\b\d+h\d*m?\b/, /\bsha256:[0-9a-f]{20,}/];
  const samples = ['Waiting on gate%3Avuln%2Fprod', 'Read /api/fleet/services/payments', 'stored as application/vnd.pacto.bundle.v1+tar', 'scans no older than 168h', `Approve sha256:${'a'.repeat(64)}?`];
  for (const x of samples) { const h = humanText(x); expect(RAW_FORM.filter((re) => re.test(h)), `${x} -> ${h}`).toEqual([]); }
});

// R13-07 (RC22) property: every string the demo serves (the facts, steps and map fixtures the routes read) reads in words
// through the one humanizer: no query string, full digest, Kubernetes principal, generated freeze name, UPPER_SNAKE enum,
// prefixed identity or doubled label survives it. No allow list: a new served form that the humanizer cannot read fails here.
const RAW_FORMS: [string, RegExp][] = [
  ['query string', /(?<![\w/?#=&%.-])[a-z][\w.]*=[^\s&,;]*&[a-z][\w.]*=/],
  ['full digest', /\bsha256:[0-9a-f]{20,}/],
  ['k8s principal', /\bsystem:serviceaccount:/],
  ['prefixed identity', /\b(?:oidc|email|user):[^\s]/],
  ['freeze object name', /\b[a-z][\w-]*-(?:freeze|pause)-[0-9a-f]+:\s/],
  ['UPPER_SNAKE enum', /\b[A-Z][A-Z0-9]+(?:_[A-Z0-9]+)+\b/],
  ['doubled label', /\b([A-Za-z][a-z]{2,}(?: [a-z]+)?) \1\b/],
  ['percent-encoding', /%[0-9A-Fa-f]{2}/],
];
const served = (v: unknown, out: string[]) => { if (typeof v === 'string') { if (/\s/.test(v) || /[=&]/.test(v)) out.push(v); } else if (v && typeof v === 'object') for (const x of Object.values(v)) served(x, out); };
it('every served string reads with no raw form after the humanizer (R13-07)', () => {
  const dir = join(APP, 'data', 'testdata');
  const strs: string[] = [];
  for (const f of readdirSync(dir).filter((x) => x.endsWith('.json'))) served(JSON.parse(readFileSync(join(dir, f), 'utf8')), strs);
  expect(strs.length).toBeGreaterThan(500);
  const bad = [...new Set(strs)].flatMap((s) => { const h = humanText(s); return RAW_FORMS.filter(([, re]) => re.test(h)).map(([n]) => `${n}: ${h.slice(0, 160)}`); });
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

// R14-15 (RC22): the round-14 raw forms read in words through the one humanizer: field paths, contract keys, CI signers,
// service-account subjects, API paths, gate keys and digests never reach visible text
it('the round-14 raw forms read in words (R14-15)', () => {
  const RAW14: [string, RegExp][] = [['field path', /\w\[name=/], ['contract key', /\bowner\.team\b/], ['CI signer', /\brepo:[^\s]+:ref:/], ['k8s principal', /system:serviceaccount:/], ['API path', /(^|\s)\/api\//], ['gate key', /\bgates? (?:vuln|person|waves|soak)\b|\b(?:vuln|person|waves|soak) gate\b/], ['full digest', /sha256:[0-9a-f]{20,}/]];
  const samples = ['Pacto changes interfaces[name=http].type to grpc', 'Set owner.team first', 'Signed by repo:acme/payments:ref:refs/heads/main', 'Run as system:serviceaccount:agents:pay-agent', 'Read from /api/delivery/environments', 'Waiting on gate vuln and the soak gate', `Approve sha256:${'b'.repeat(64)}`];
  for (const x of samples) { const h = humanText(x); expect(RAW14.filter(([, re]) => re.test(h)).map(([n]) => n), `${x} -> ${h}`).toEqual([]); }
  expect(humanText('Pacto changes interfaces[name=http].type to grpc')).toBe('Pacto changes the type of interface http to grpc');
  expect(humanText('Signed by repo:acme/payments:ref:refs/heads/main')).toBe('Signed by acme/payments (main)');
  expect(humanText('Open acme.io and plan-1.json')).toBe('Open acme.io and plan-1.json');
});
