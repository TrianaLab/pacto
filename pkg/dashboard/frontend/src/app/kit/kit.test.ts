// The kit is the builders as components: mounted with a case's inputs, each serialises to the markup
// its builder returned for them (kit.fixtures.json). Markup a
// builder took as an HTML string arrives here as a snippet; <x-raw> wraps it and the comparison unwraps it.
import { describe, it, expect, afterEach } from 'vitest';
import { mount, unmount, flushSync, createRawSnippet, type Component } from 'svelte';
import fixtures from './kit.fixtures.json';
import { localStamp, asOfText, localDay, localTime } from './kit.ts';
import { lineDiff } from './lineDiff.ts';
import St from './St.svelte';
import Pv from './Pv.svelte';
import Crumb from './Crumb.svelte';
import Tabs from './Tabs.svelte';
import Cli from './Cli.svelte';
import Stamp from './Stamp.svelte';
import Pills from './Pills.svelte';
import Strip from './Strip.svelte';
import Station from './Station.svelte';
import Term from './Term.svelte';
import Tv from './Tv.svelte';
import Fig from './Fig.svelte';
import Table from './Table.svelte';
import Treemap from './Treemap.svelte';
import Waffle from './Waffle.svelte';
import Lbx from './Lbx.svelte';
import LbxChips from './LbxChips.svelte';
import Rsel from './Rsel.svelte';
import GlossTip from './GlossTip.svelte';
import Strip4 from './Strip4.svelte';
import ProbRows from './ProbRows.svelte';
import ApAll from './ApAll.svelte';
import ToastAct from './ToastAct.svelte';
import ContactLinks from './ContactLinks.svelte';
import ActionConfirm from './ActionConfirm.svelte';
import { promptCtx, type Problem } from './prompts.ts';
import pfx from './prompts.fixtures.json';
import { canon, canonAll } from './canon.ts';

const raw = (html: string) => createRawSnippet(() => ({ render: () => `<x-raw>${html}</x-raw>` }));
const rawCell = <T,>(f: (r: T) => string) => createRawSnippet((r: () => T) => ({ render: () => `<x-raw>${f(r())}</x-raw>` }));
const tiles = Array.from({ length: 14 }, (_, i) => ({ name: 'team-' + i, v: 40 - i * 2, href: '#/owners/team-' + i, tip: 'tip ' + i, sub: i + ' services', c: i % 3 ? { ok: 3, err: i % 2 } : undefined, err: i % 4, warn: i % 5 ? 1200 : 0, cls: i === 1 ? 'hot' : '', ent: i % 2 ? 'team:team-' + i : undefined }));
const rselProps = { id: 'r1', n: 10, lo: 2, hi: 5, x0: (i: number) => i / 10, x1: (i: number) => (i + 1) / 10, at: (f: number) => Math.floor(f * 10), text: (i: number) => 'd' + i, big: 3, commit() {}, reset() {} };

// the problems probRows case drew, with the payoff its payoffOf gave each and the source it says is not answering
const pf = pfx as Record<string, { html: string }>;
const probs: Problem[] = [0, 1, 2, 3].map((i) => {
  const raw = [
    { v: { name: 'a<b', team: 't1', consumers: 2, version: '1.2.0' }, pk: 'checks:a<b:runtime', text: 'a<b runtime: 2 checks fail <now>', sev: 'err', dim: 'runtime' },
    { v: { name: 'c', team: 't2', consumers: 0, version: '2.0.0' }, pk: 'range:c:zz-none', text: 'c accepts zz-none ^1 but 2.0 runs', sev: 'warn', dim: 'deps' },
    { v: { name: 'f', consumers: 1, version: '1.0.0' }, pk: 'checks:f:contract', text: 'f contract: SCHEMA_TYPE at spec', sev: 'warn', dim: 'contract' },
    { v: { name: 'e', consumers: 1, version: '1.0.0' }, pk: 'checks:e:health', text: 'e health: no evidence', sev: 'unknown', dim: 'health', src: 'us-west' },
  ][i];
  return { ...raw, payoff: JSON.parse(pf['probspec-' + i].html).payoff };
});
const plan = (id: string) => JSON.parse(pf[id].html);
promptCtx.actor = 'alice@acme.io';
const contacts = (t: string) => [{ href: `slack://channel?team=T0ACME&id=${t}`, label: `Slack #${t}` }, { href: `https://acme.pagerduty.com/schedules/${t}-primary`, label: `On-call ${t}-primary` }, { href: `mailto:${t}@acme.io`, label: `${t}@acme.io` }, { href: `https://wiki.acme.io/${t}`, label: 'Docs' }];

type Case = [Component<any>, Record<string, unknown>]; // eslint-disable-line @typescript-eslint/no-explicit-any
const CASES: Record<string, Case> = {
  'st-ok': [St, { s: 'ok' }],
  'st-label': [St, { s: 'unknown', label: 'Not seen <yet>' }],
  'st-other': [St, { s: 'weird' }],
  'pv-declared': [Pv, { kind: 'declared', tip: 'from the contract <v1> & "more"' }],
  'pv-inferred': [Pv, { kind: 'inferred', tip: 'Inferred from the workload' }],
  crumb: [Crumb, { parts: [['Services', '#/services'], ['a&b <c>']] }],
  tabs: [Tabs, { items: [['Overview', '#/a', null, 'o'], ['Changes', '#/b', 3, 'c'], ['Code', '#/c', 0, 'k']], cur: 'c' }],
  cli: [Cli, { s: 'pacto fleet get x' }],
  'cli-mcp': [Cli, { s: 'pacto fleet get x', mcp: 'pacto_fleet_get' }],
  stamp: [Stamp, { txt: 'Clear <now>', tone: 'ok' }],
  pills: [Pills, { err: 3, warn: 1200 }],
  'pills-warn': [Pills, { err: 0, warn: 2 }],
  strip: [Strip, { c: { err: 2, ok: 5, inferred: 1 } }],
  station: [Station, { name: 'staging', sub: raw('<b>v2</b> waiting'), state: 'warn', extra: raw('<i class="x">x</i>') }],
  'station-plain': [Station, { name: 'prod <eu>', sub: 'plain', state: 'weird' }],
  term: [Term, { k: 'stage' }],
  'term-text': [Term, { k: 'offering', text: 'offerings' }],
  tv: [Tv, { children: raw('<p>x</p>') }],
  'tv-open': [Tv, { children: raw('<p>x</p>') }],
  fig: [Fig, { question: 'Who breaks?', answer: '3 consumers', children: raw('<p>body</p>') }],
  'fig-long': [Fig, { question: 'Q', answer: 'one two three four five six seven eight nine ten eleven twelve thirteen', children: raw('<p>b</p>'), aside: raw('<p>a</p>'), foot: 'f', cls: 'wide', key: false }],
  'fig-nokey': [Fig, { question: 'Q', answer: 'short', children: raw('<p>b</p>'), key: false }],
  'fig-noanswer': [Fig, { question: 'Q', answer: '', children: raw('<p>b</p>') }],
  table: [Table, {
    cols: [{ l: 'Name', v: (r: { n: string }) => r.n }, { l: 'Count', num: true, w: '6rem', v: (r: { c: number }) => r.c.toLocaleString('en-US') }, { l: 'Link', hideS: true, cell: rawCell((r: { n: string }) => `<a href="#/x">${r.n}</a>`), t: (r: { n: string }) => 'go ' + r.n }],
    rows: [{ n: 'ab', c: 1200 }, { n: 'b', c: 2, _muted: true }], label: 'Things',
  }],
  'table-paged': [Table, { cols: [{ l: 'N', v: (r: { n: string }) => r.n }], rows: Array.from({ length: 330 }, (_, i) => ({ n: 's' + i })), page: 4, label: 'Services', base: '#/services' }],
  'table-total': [Table, { cols: [{ l: 'N', v: (r: { n: string }) => r.n }], rows: Array.from({ length: 50 }, (_, i) => ({ n: 't' + i })), page: 3, total: 500, pageKey: 'p2' }],
  treemap: [Treemap, { items: tiles, label: 'Teams' }],
  'treemap-h': [Treemap, { items: [{ name: 'a', v: 3, href: '#/a' }, { name: 'b', v: 1, href: '#/b' }], label: 'Small', H: 300 }],
  waffle: [Waffle, { list: [{ name: 'a', state: 'ok', items: 0 }, { name: 'b<c', state: 'err', items: 2 }, { name: 'c', state: 'err', items: 1 }, { name: 'd', state: 'inferred', items: 0 }, { name: 'e', state: 'unknown', items: 0 }], f: GOLDEN(5) }],
  'waffle-paged': [Waffle, { list: Array.from({ length: 8 }, (_, i) => ({ name: 's' + i, state: ['ok', 'warn'][i % 2], items: i })), f: GOLDEN(8), page: 2, per: 3 }],
  lbx: [Lbx, { id: 'f1', key: 'env', label: 'Environment', groups: [['', [['prod', 'Production', 3], ['stg', 'Staging']]]] }],
  'lbx-multi': [Lbx, { id: 'f2', key: 'team', label: 'Team', multi: true, sel: ['a', 'b', 'c'], all: 'All teams', groups: [['Mine', [['a', 'A', 1], ['b', 'B']]], ['Others', [['c', 'C'], ['d', 'D', 0]]], ['Empty', []]], cls: 'show-f', btnCls: 'sm', popCls: 'wide', qCls: 'q', ph: 'Find a team' }],
  'lbx-allv': [Lbx, { id: 'f3', key: 'k', label: 'Scope', allV: 'all', sel: ['all'], groups: [['', [['x', 'X'], ['inst:eu', 'EU']]]] }],
  'lbx-names': [Lbx, { id: 'f4', key: 'k', label: 'Scope', sel: ['x', 'inst:eu'], groups: [['', [['x', 'X']]]] }],
  lbxchips: [LbxChips, { items: [['team', 'Team', (v: string) => v.toUpperCase()], ['env', 'Environment'], ['none', 'None']] }],
  rsel: [Rsel, rselProps],
  glosstip: [GlossTip, {}],
  strip4: [Strip4, { name: 'a<b', status: { dims: { contract: { s: 'ok', r: 'the contract validates' }, runtime: { s: 'err', r: '3 conformance checks fail <now>' }, deps: { s: 'warn', r: 'accepts b ^1 but 2.0 runs', pk: 'range:a:b' }, health: { s: 'unknown', r: 'no health evidence' } }, worst: 'err', wd: 'runtime', headline: 'Runtime conforms: no, 3 conformance checks fail' } }],
  probrows: [ProbRows, { list: probs }],
  'probrows-more': [ProbRows, { list: probs, opts: { label: 'Needs <you>', max: 1, link: false, moreHref: '#/services?all=1' } }],
  'probrows-empty': [ProbRows, { list: [], opts: { empty: 'All <clear>.' } }],
  apall: [ApAll, { spec: { goal: 'Fix <all>', text: '' } }],
  toastact: [ToastAct, { msg: 'Approve <x>', id: 'approve:a&b' }],
  contactlinks: [ContactLinks, { links: contacts('pay<ments') }],
  actconfirm: [ActionConfirm, { id: 'claim:ext-<a>', plan: plan('actionspec-claim'), action: 'local' }],
  'actconfirm-approve': [ActionConfirm, { id: 'approve:promote-billing', plan: plan('actionspec-approve'), action: 'local' }],
  'strip4-ok': [Strip4, { name: 'c', status: { dims: { contract: { s: 'ok', r: 'c' }, runtime: { s: 'ok', r: 'r' }, deps: { s: 'ok', r: 'd' }, health: { s: 'ok', r: 'h' } }, worst: 'ok', wd: null, headline: 'Every dimension checks out' } }],
};

// the served fact a Waffle draws (golden.services): its pager's total is the fact's, never the squares counted
function GOLDEN(total: number) { return { key: 'golden.services', total, known: true, rows: [], unit: 'service', scope: { object: 'gp' }, asOf: '' }; }
const fx = fixtures as Record<string, { hash?: string; call: string; html: string }>;
const parse = (html: string) => { const t = document.createElement('template'); t.innerHTML = html; return t.content; };

describe('the kit renders the recorded builders, character for character', () => {
  let app: ReturnType<typeof mount> | undefined;
  afterEach(() => { if (app) unmount(app); app = undefined; document.body.innerHTML = ''; });

  it('has a case for every recorded fixture', () => expect(Object.keys(CASES).sort()).toEqual(Object.keys(fx).sort()));

  for (const [id, [C, props]] of Object.entries(CASES)) {
    it(id, () => {
      history.replaceState(null, '', fx[id].hash ?? '#/');
      const host = document.createElement('div');
      document.body.append(host);
      app = mount(C, { target: host, props });
      flushSync();
      // rselMount draws into a host the page gave it and marks it, so its case compares the host itself
      // an Agent prompt button's id is a page-wide sequence: only that it has one counts
      const ap = (x: string) => x.replace(/data-ap-prev="ap\d+"/g, 'data-ap-prev="ap"');
      const got = ap(id === 'rsel' ? canon(host) : canonAll(host));
      const want = ap(canonAll(parse(fx[id].html)));
      // on a difference, show where: the first differing character with some context
      let i = 0; while (i < want.length && got[i] === want[i]) i++;
      expect(got.slice(Math.max(0, i - 60), i + 140)).toBe(want.slice(Math.max(0, i - 60), i + 140));
      expect(got).toBe(want);
    });
  }
});

describe('short (D4, pkg/digest.Short)', async () => {
  const { short } = await import('./kit.ts');
  it('cuts a digest to its algorithm and 12 hex characters, and leaves anything else', () => {
    expect(short('sha256:0123456789abcdef0123')).toBe('sha256:0123456789ab…');
    expect(short('sha512:0123456789abcdef')).toBe('sha512:0123456789ab…');
    expect(short('sha256:0123456789ab')).toBe('sha256:0123456789ab');
    expect(short('not-a-digest-at-all-long-text')).toBe('not-a-digest-at-all-long-text');
  });
});

// one term per concept (#600 M15l D9, D14): the installed package is a producer, a provider the service a dependency
// resolves to, a binding says which one it is, and the owner is a team apart from who signed it
import { GLOSS as GL } from './kit.ts';
it('names one concept per glossary term', () => {
  expect(GL.producer[0]).toBe('Producer');
  expect(GL.producer[1]).toContain('Crossplane provider');
  expect(GL.provider[1]).toMatch(/dependency/);
  expect(GL.binding[1]).toMatch(/adapter binding[\s\S]*identity binding/);
  expect(GL.owner[0]).toBe('Owner (team)');
});

// cold test 2, C3: Show the change reads as a diff against the published file, with a little context around each change
describe('localStamp: the one way every page writes a time (r5 B3, M10)', () => {
  it('reads the reader\'s clock on 24 hours, with no zone and no AM or PM', () => {
    expect(localStamp(new Date(2026, 11, 16, 15, 30).toISOString())).toBe('2026-12-16 15:30');
    expect(localStamp(new Date(2026, 11, 16, 8, 5).toISOString())).toBe('2026-12-16 08:05');
    expect(localStamp('')).toBe('');
    expect(localStamp('soon')).toBe('soon');
  });
  // cold test 15 M3: the header's as-of, a day and a time of day are cut from the same stamp, never another format
  it('is the format of the as-of, the day and the time of day too', () => {
    const t = new Date(2026, 10, 9, 13, 11);
    expect(asOfText(t.toISOString())).toBe('2026-11-09 13:11');
    expect([localDay(t.getTime()), localTime(t.getTime())]).toEqual(['2026-11-09', '13:11']);
    expect(asOfText('')).toBe('');
    expect([localDay(NaN), localTime(NaN)], 'a record with no valid time writes nothing and throws nothing').toEqual(['', '']);
  });
});

describe('lineDiff', () => {
  it('marks what a change adds and drops, with context, and folds what it leaves alone', () => {
    const was = ['a', 'b', 'c', 'd', 'e', 'f', 'g', 'h'].join('\n');
    const now = ['a', 'b', 'c', 'd', 'e', 'f', 'G', 'h', 'i'].join('\n');
    expect(lineDiff(was, now, 1)).toBe(['…', '  f', '- g', '+ G', '  h', '+ i'].join('\n'));
    expect(lineDiff(was, was)).toBe('');
  });
});

// V44 detector: a state glyph is drawn once, never as the kit glyph followed by the same glyph in the text ("✓ ✓ Published")
import { readFileSync as rf, readdirSync as rd, statSync as stt } from 'node:fs';
import { join as jn } from 'node:path';
it('no glyph is doubled by its text', () => {
  const files = (d: string): string[] => rd(d).flatMap((f) => { const p = jn(d, f); return stt(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });
  const bad = files('src/app').flatMap((f) => [...rf(f, 'utf8').matchAll(/>([✓✕▲⧗])<\/span>\s*(?:<[^>]+>\s*)*\1/g)].map((m) => `${f}: ${m[0].slice(0, 60)}`));
  expect(bad).toEqual([]);
});

// V39b: an opened panel scrolls into view and takes focus
import { reveal } from './post.ts';
it('reveal brings an opened panel into view and focuses it', async () => {
  const el = document.createElement('section'); document.body.append(el);
  let seen = false; el.scrollIntoView = () => { seen = true; };
  reveal(el);
  await new Promise((r) => requestAnimationFrame(() => r(null)));
  expect(seen).toBe(true);
  expect(document.activeElement).toBe(el);
  el.remove();
});

// V03 (RC02): a page with no draft control promises no draft
import { ownerOnlySaid } from './kit.ts';
it('the owner line promises drafts only where a draft control exists', () => {
  expect(ownerOnlySaid('team-platform')).toContain('drafts they review');
  expect(ownerOnlySaid('team-platform', false)).toBe('Owned by team platform. Only they change it.');
});

// V38 (RC42): one glossary record: every key once (a duplicate crashes the Glossary), and the terms testers met unexplained
import { GLOSSARY as GLOSS_ALL } from './kit.ts';
it('the glossary holds each term once and explains applier, WAL, member, re-approve and canvas', () => {
  const ks = GLOSS_ALL.map((e) => e.k);
  expect(ks.length).toBe(new Set(ks).size);
  for (const t of ['applier', 'wal archive', 'member cluster', 're-approve', 'canvas']) expect(GLOSS_ALL.some((e) => e.t.toLowerCase() === t), t).toBe(true);
});
