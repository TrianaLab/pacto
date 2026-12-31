// An empty search result offers the way on (pe-test: Build's "Nothing found matches what you typed" pointed at a
// "Not listed?" it never opened). Every no-match sentence is drawn by the one State (kit/NoMatch, or kit/Empty with its
// action), whose noMatch branch always ends in a control: its act (the screen's own way on) or a search of everything.
// No view writes its own "Nothing matches" line beside a search box.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..', '..');
const walk = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? walk(p) : /\.(svelte|ts)$/.test(p) && !/\.test\.ts$|generated/.test(p) ? [p] : []; });
// a sentence that says a search or a filter kept nothing (capitalised: a field's hint, "no cluster matches region=eu",
// describes a value, never a list left empty)
const SAID = /\bNothing (found )?match|\bNo [a-z]+( [\w{}.]+){0,4} match(es)?\b|\bfinds no [a-z]+ that match/g;
const markup = (src: string) => src.replace(/<script[\s\S]*?<\/script>/g, (m) => ' '.repeat(m.length)).replace(/<!--[\s\S]*?-->/g, (m) => ' '.repeat(m.length));
// the no-match sentences a source draws itself: in markup, any not inside a kit State door's tag; in a .ts module, any
// "nothing matches" string a view could print
export function ownNoMatch(src: string, svelte: boolean): string[] {
  const text = svelte ? markup(src) : src;
  return [...text.matchAll(svelte ? SAID : /\bnothing (found )?match/gi)].filter((m) => !svelte || !/^<(NoMatch|Empty|State)\b/.test(text.slice(text.lastIndexOf('<', m.index), m.index))).map((m) => text.slice(Math.max(0, m.index! - 40), m.index! + 60).replace(/\s+/g, ' '));
}

it('the rule itself: a hand-drawn line fails, a State door passes', () => {
  expect(ownNoMatch('<p class="more" role="status">Nothing matches. Try "Not listed?"</p>', true)).toHaveLength(1);
  expect(ownNoMatch('<p role="status">No block matches “{q}”.</p>', true)).toHaveLength(1);
  expect(ownNoMatch('<p role="status">{n ? \'listed below\' : \'Pacto finds no block that matches\'}</p>', true)).toHaveLength(1);
  expect(ownNoMatch('<Calm>No target of {m.name} matches this filter.</Calm>', true)).toHaveLength(1);
  expect(ownNoMatch('<small>{on.length ? on : `no cluster matches ${sel}`}</small>', true)).toEqual([]);
  expect(ownNoMatch('<Empty title="No event matches these filters" act={a} />', true)).toEqual([]);
  expect(ownNoMatch('<NoMatch {q} where="word" />', true)).toEqual([]);
  expect(ownNoMatch("export const W = { noMatch: 'Nothing found matches what you typed.' };", false)).toHaveLength(1);
});

it('every no-match line is drawn by the one State, never by a view', () => {
  const bad = walk(SRC).filter((f) => !f.endsWith(join('kit', 'State.svelte'))).flatMap((f) => ownNoMatch(readFileSync(f, 'utf8'), f.endsWith('.svelte')).map((l) => `${relative(SRC, f)}: ${l}`));
  expect(bad, 'draw it with kit/NoMatch (act: the screen\'s own way on)').toEqual([]);
});

it('the no-match state always ends in a control', () => {
  const s = readFileSync(join(SRC, 'app', 'kit', 'State.svelte'), 'utf8');
  const branch = s.slice(s.indexOf("{:else if state === 'noMatch'}"), s.indexOf('\n', s.indexOf("{:else if state === 'noMatch'}")));
  expect(branch).toMatch(/\{#if act\?\.href\}<a href=\{act\.href\}[^>]*>[\s\S]*\{:else if act\}<button[^>]*onclick=\{act\.onclick\}[\s\S]*\{:else\}<button[^>]*onclick=/);
});
