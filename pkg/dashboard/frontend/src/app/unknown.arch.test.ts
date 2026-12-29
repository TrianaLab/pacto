// Unknown is never collapsed to a default (root review 18, item 11). A count, a score or a total the server serves is
// read as served: a page never puts the rows it holds in place of a served total (`.total ?? rows.length`,
// `.runsInTotal || R.length`), and never defaults a served count the schema always carries to 0 (`.revisions ?? 0`,
// `.minScore ?? 0` behind a cast): when that default runs, the value was unknown (an unread parent, a cast that widened
// the type), and the page must say unknown, never 0. Served fields are read from the generated OpenAPI types: a field
// some schema declares as a number is a served count; one every schema that types it a number requires is always
// present when its parent is, so a default of 0 on it only ever runs where it is unknown. Every non-test source under data/api and views is judged; nothing is left out.
import { describe, it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = __dirname;
const SCHEMA = readFileSync(join(APP, '..', 'lib', 'generated', 'schema.ts'), 'utf8');

// every field name the generated schema declares: whether some schema types it a number, whether some types it otherwise,
// and whether a schema that types it a number leaves it optional
const fields = new Map<string, { num: boolean; other: boolean; numOptional: boolean }>();
for (const m of SCHEMA.matchAll(/^\s+"?([A-Za-z_][\w]*)"?(\?)?: ([^;\n]+);$/gm)) {
  const f = fields.get(m[1]) ?? { num: false, other: false, numOptional: false };
  if (m[3].replace(/ \| null$/, '').startsWith('number')) { f.num = true; f.numOptional ||= !!m[2]; } else f.other = true;
  fields.set(m[1], f);
}
// a served count: some schema types it a number; onlyCount: none types it otherwise (so || reads it as a number);
// always: every schema that types it a number requires it
const count = (k: string) => k !== 'length' && !!fields.get(k)?.num;
const onlyCount = (k: string) => count(k) && !fields.get(k)!.other;
const always = (k: string) => count(k) && !fields.get(k)!.numOptional;

export type Hit = { file: string; line: number; text: string; why: string };
// collapsed(text): every place in one source a served count is collapsed to a default
export function collapsed(text: string): Omit<Hit, 'file'>[] {
  const out: Omit<Hit, 'file'>[] = [];
  text.split('\n').forEach((l, i) => {
    for (const m of l.matchAll(/\.([A-Za-z_]\w*)\s*(\?\?|\|\|)\s*[A-Za-z_][\w?.()]*\.length\b/g))
      if (m[2] === '??' ? count(m[1]) : onlyCount(m[1])) out.push({ line: i + 1, text: m[0], why: `the served ${m[1]} is replaced by the rows the page holds` });
    for (const m of l.matchAll(/\.([A-Za-z_]\w*)\s*(\?\?|\|\|)\s*0(?![\d.])/g))
      if (always(m[1])) out.push({ line: i + 1, text: m[0], why: `the served ${m[1]} is always present when known: a default of 0 says 0 where it is unknown` });
  });
  return out;
}

function sources(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => { const p = join(dir, n); return statSync(p).isDirectory() ? sources(p) : /\.(ts|svelte|js)$/.test(n) && !/\.test\.|\.testkit\./.test(n) ? [p] : []; });
}

describe('a served count is never collapsed to a default', () => {
  it('the detector reads the generated schema (it knows served counts)', () => {
    expect(count('total') && always('revisions') && onlyCount('runsInTotal') && !count('label')).toBe(true);
    expect(collapsed('x = page.total ?? events.length; y = ev?.revisions ?? 0; z = it.runsInTotal || R.length; w = a.label || b.length').map((h) => h.text))
      .toEqual(['.total ?? events.length', '.runsInTotal || R.length', '.revisions ?? 0']);
  });
  it('no source under data/api or views collapses one', () => {
    const files = [...sources(join(APP, 'data', 'api')), ...sources(join(APP, 'views'))];
    expect(files.length).toBeGreaterThan(100);
    const hits = files.flatMap((f) => collapsed(readFileSync(f, 'utf8')).map((h) => `${relative(APP, f)}:${h.line}: ${h.text}: ${h.why}`));
    expect(hits).toEqual([]);
  });
});
