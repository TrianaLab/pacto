// R4-40 (RC22): a count names its noun through plural() (kit/kit.ts), so one never reads '1 consumers'. This walks every
// source for a count written straight before a plural noun. There is no debt list: every file is judged.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const NOUNS = 'consumers|services|versions|checks|findings|events|records|environments|clusters|offerings|dependencies|revisions';
// a count expression ({n}, ${fmt(n)}, {x.length}) straight before a plural noun; a name ({name} versions) is no count
const RAW = new RegExp(`\\{(?:fmt\\()?([a-zA-Z_.]+)\\)?\\} (?:${NOUNS})\\b`, 'g');
const COUNT = /(?:total|count|Count|length|Total|^n|\.n|N|more|rows|events|users|services|^t)$/;
const count = (s: string) => [...s.matchAll(RAW)].filter((m) => COUNT.test(m[1])).length;
it('no count names its noun by hand', () => {
  const all = files(SRC).map((f) => [relative(SRC, f), count(readFileSync(f, 'utf8'))] as const);
  expect(all.filter(([, n]) => n > 0).map(([f, n]) => `${f}: ${n}`), 'use plural(n, noun)').toEqual([]);
}, 30_000);

// R9-39 (minor): a count's verb agrees with it: plural(n, 'service') followed by a bare verb read "1 service call it".
// The verb goes inside plural (plural(n, 'service calls', 'services call')), so one count never reads two numbers.
// R13-38: also a count joined by + ' call it', and a fact's figure (factSaid) followed by a bare verb ('1 caller call it')
const VERB = /(?:plural\([^()]*(?:\([^()]*\))?[^()]*,\s*'[a-z]+'\)|factSaid\((?:[^()]|\([^()]*(?:\([^()]*\))?[^()]*\))*\))(?:\}|\s*\+\s*')?\s+(?:call|need|use|depend|run|wait|fail|pass|break)\b/g;
it('no count is followed by a verb that cannot agree with it', () => {
  const bad = files(SRC).flatMap((f) => (readFileSync(f, 'utf8').match(VERB) ?? []).map((m) => `${relative(SRC, f)}: ${m}`));
  expect(bad, "put the verb in plural(n, 'service calls', 'services call')").toEqual([]);
  expect("${plural(n, 'service')} call it".match(VERB)).not.toBeNull();
  expect("plural(n, 'service') + ' call it'".match(VERB)).not.toBeNull();
  expect("${factSaid(fact('service.callers', { object: s.name }))} call it".match(VERB)).not.toBeNull();
}, 30_000);
