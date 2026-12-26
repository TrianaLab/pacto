import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { runInNewContext } from 'node:vm';
import { bootParam, demoState, DEMO_STATES } from './bootParam.ts';

// U01: a boot switch after the hash opens the same dashboard as one in the query, in the page and in the demo's boot.js
const BOOT = readFileSync(join(__dirname, '../../../../../../examples/demo/boot.js'), 'utf8');
const bootJs = (loc: { search: string; hash: string }, name: string) => {
  const src = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
  return runInNewContext(`${src}; bootParam(${JSON.stringify(name)})`, { window: { location: loc }, URLSearchParams });
};
const CASES: [{ search: string; hash: string }, string, string | null][] = [
  [{ search: '?scale=1000', hash: '#/' }, 'scale', '1000'],
  [{ search: '', hash: '#/?scale=1000' }, 'scale', '1000'],
  [{ search: '', hash: '#/services/x?tab=a&live=0' }, 'live', '0'],
  [{ search: '?scale=10', hash: '#/?scale=1000' }, 'scale', '10'],
  [{ search: '', hash: '#/' }, 'as', null],
];
describe('bootParam', () => {
  it.each(CASES)('%o %s', (loc, name, want) => {
    expect(bootParam(name, loc)).toBe(want);
    expect(bootJs(loc, name)).toBe(want);
  });
  it('is the one reader of a boot switch: no page reads one from location.search alone', () => {
    const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(ts|svelte)$/.test(f) && !/\.test\./.test(f) ? [p] : []; });
    const bad = walk(join(__dirname, '..')).filter((p) => /new URLSearchParams\(location\.search\)/.test(readFileSync(p, 'utf8')));
    expect(bad).toEqual([]);
  }, 30_000);
});

// RC52: ?as= is an identity only when it names a person of the demo; a page's own ?as= (Read as) is never one
describe('boot.js identity', () => {
  const pick = (hash: string) => {
    const fn = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
    const sel = BOOT.match(/ {10}var PEOPLE = \[[\s\S]*?var as = storyMode[^\n]*\n/)![0];
    const window: Record<string, unknown> = { location: { search: '', hash }, localStorage: { getItem: () => null } };
    return runInNewContext(`${fn}; var storyMode = false; ${sel}; [as, window.__pactoAsIgnored || '']`, { window, URLSearchParams });
  };
  it.each([
    ['#/sources/connect?as=static', ['alice', 'static']],
    ['#/?as=pay-agent', ['pay-agent', '']],
    ['#/settings?as=viewer', ['alice', 'viewer']],
  ])('%s', (hash, want) => expect(pick(hash)).toEqual(want));
});

// R6-39 (RC72): one switch opens every state the audit plan names, in the page and in boot.js alike, with the older
// spellings landing on the same state; the README's table names every one
describe('demoState', () => {
  const bootState = (loc: { search: string; hash: string }) => {
    const fn = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
    const ds = BOOT.match(/function demoState\(\) \{[\s\S]*?\n  \}/)![0];
    return runInNewContext(`${fn}; ${ds}; demoState()`, { window: { location: loc }, URLSearchParams });
  };
  const STATES: [{ search: string; hash: string }, string][] = [
    ...DEMO_STATES.map((s) => [{ search: `?state=${s}`, hash: '#/' }, s] as [{ search: string; hash: string }, string]),
    [{ search: '', hash: '#/?state=empty' }, 'empty'],
    [{ search: '?empty=1', hash: '#/' }, 'empty'],
    [{ search: '?fail=1', hash: '#/' }, 'error'],
    [{ search: '?state=fail', hash: '#/' }, 'error'],
    [{ search: '?fixture=long', hash: '#/' }, 'long'],
    [{ search: '', hash: '#/services/x?names=long' }, 'long'], // R13-12: the spelling a person tries for long names
    // R14-09: the spellings the audit tried; a scale that empties a collection is the empty state
    [{ search: '?long=1', hash: '#/' }, 'long'],
    [{ search: '', hash: '#/offerings?fixture=P4' }, 'long'],
    [{ search: '?scale=offerings:0', hash: '#/' }, 'empty'],
    [{ search: '', hash: '#/?scale=services:0' }, 'empty'],
    [{ search: '?scale=services:40', hash: '#/' }, ''],
    [{ search: '?demo=error', hash: '#/' }, 'error'],
    [{ search: '?state=expired', hash: '#/' }, 'stopped'],
    [{ search: '', hash: '#/' }, ''],
  ];
  it.each(STATES)('%o is %s', (loc, want) => {
    expect(demoState(loc)).toBe(want);
    expect(bootState(loc)).toBe(want);
  });
  it('boot.js plays each state: the fleet of large and long, the reads of empty, loading and error, val for restricted, the stopped decision', () => {
    expect(BOOT).toMatch(/FIXTURES = \{ long: "services:40,names:120,offerings:3", large: "1000" \}/);
    expect(BOOT).toMatch(/\["empty", "loading", "error", "partial"\]\.indexOf\(DEMO_STATE\)/);
    expect(BOOT).toMatch(/DEMO_STATE === "restricted" \? "val"/);
    expect(BOOT).toMatch(/DEMO_STATE === "stopped"/);
  });
  // R7-32: a tab that ran a story keeps it in sessionStorage; a state asked on a bare address opens that state, never the story
  it('a state or a scale on the address opens the dashboard, not the story the tab resumed', () => {
    const fn = BOOT.match(/function bootParam\(name\) \{[\s\S]*?\n  \}/)![0];
    const sm = BOOT.match(/var storyMode = \(function \(\) \{[\s\S]*?\n  \}\)\(\);/)![0];
    const story = (search: string) => runInNewContext(`${fn}; ${sm}; storyMode`, { window: { location: { search, hash: '' }, sessionStorage: { getItem: () => '{"frame":"see"}' } }, URLSearchParams });
    expect(story(''), 'a bare address resumes the story').toBe(true);
    for (const q of ['?empty=1', '?fixture=long', '?demo=error', '?state=empty', '?scale=10']) expect(story(q), q).toBe(false);
  });
  // R8-31 (RC72): a state typed into a running tab boots it again in that state, and moves into the query so links keep it
  it('a state typed after boot reloads the tab, and the switch moves into the query', () => {
    expect(BOOT).toMatch(/demoState\(\) !== DEMO_STATE\) \{ window\.location\.reload\(\); \}/);
    expect(BOOT).toMatch(/\["scale", "fixture", "state", "demo", "empty", "fail", "names"\]\.forEach/);
  });
  it('the README documents every state', () => {
    const readme = readFileSync(join(__dirname, '../../../../../../examples/demo/README.md'), 'utf8');
    for (const s of DEMO_STATES) expect(readme, s).toContain(`?state=${s}`);
  });
});
