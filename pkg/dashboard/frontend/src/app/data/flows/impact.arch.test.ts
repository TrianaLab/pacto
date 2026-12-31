// One impact verdict (data/flows/words.ts impactOf): who else a change reaches is decided there once, and every line
// that says it reads that verdict. The delete dialog said "Services that request it: unknown" (DelMenu judged the
// kernel's in-use refusal itself) over "No other service is affected" (ChangeFlow judged the caller list itself).
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const APP = join(__dirname, '..', '..');
const HOME = join(__dirname, 'words.ts');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(f) && !/\.test\.ts$|testdata|fixtures/.test(p) ? [p] : []; });
const code = (s: string) => s.replace(/\/\/[^\n]*|\/\*[\s\S]*?\*\/|<!--[\s\S]*?-->/g, '');
// a source that decides the verdict on its own: it judges an in-use refusal, writes one of the verdict's sentences, or
// builds a verdict instead of asking impactOf
export function decides(src: string): string[] {
  const s = code(src), out: string[] = [];
  if (/InUse\$?\/|['"`][A-Za-z]*InUse['"`]\s*[)=]/.test(s) && /\.code\b/.test(s)) out.push('judges an in-use refusal');
  if (/No other service is affected|Nothing uses it|cannot say whether another/.test(s)) out.push('writes a verdict sentence');
  if (/import\s*\{[^}]*\b(impactSaid|impactOf|Impact)\b[^}]*\}\s*from\s*'[^']*words\.ts'/.test(s) && /\{\s*is:\s*'(named|none|unknown|planning|loading)'/.test(s)) out.push('builds a verdict');
  return out;
}

it('the rule itself: the dialog and the review as they were fail, reading impactOf passes', () => {
  // DelMenu before: its own in-use judgement and its own "Nothing uses it"
  expect(decides("counted = !p?.error && !(r && /InUse$/.test(r.code));\n<Calm data-del-uses=\"checked\">Nothing uses it.</Calm>")).toEqual(['judges an in-use refusal', 'writes a verdict sentence']);
  // ChangeFlow handed a verdict it made itself
  expect(decides("import { impactSaid } from '../data/flows/words.ts';\nimpactSaid({ is: 'none', reached: [], callers: [], uses: [], listed: [] }, o)")).toEqual(['builds a verdict']);
  expect(decides("import { impactOf, USES } from '../data/flows/words.ts';\nconst imp = (i) => impactOf(flow, i.kind, i.name, i.uses);\n<Calm>{USES.none}</Calm>")).toEqual([]);
});

it('no surface decides who else a change reaches on its own', () => {
  const files = walk(APP).filter((f) => f !== HOME);
  expect(files.length).toBeGreaterThan(100);
  const bad = files.flatMap((f) => decides(readFileSync(f, 'utf8')).map((w) => `${relative(APP, f)}: ${w}`));
  expect(bad, 'ask data/flows/words.ts impactOf and say it with impactSaid or USES').toEqual([]);
  // the two lines that say it read the one verdict
  const del = readFileSync(join(APP, 'kit', 'DelMenu.svelte'), 'utf8'), cf = readFileSync(join(APP, 'kit', 'ChangeFlow.svelte'), 'utf8');
  expect(del).toMatch(/impactOf\(/);
  expect(del).toMatch(/<ChangeFlow \{flow\} impact=\{im\}/);
  expect(cf).toMatch(/impact \?\? impactOf\(flow, kind, name\)/);
});
