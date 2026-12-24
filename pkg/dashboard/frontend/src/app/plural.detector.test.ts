// R4-40 (RC22): a count names its noun through plural() (kit/kit.ts), so one never reads '1 consumers'. This walks every
// source for a count written straight before a plural noun; the debt list only shrinks.
import { it, expect } from 'vitest';
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';

const SRC = join(__dirname, '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'generated' ? [] : files(p)) : /\.(ts|svelte)$/.test(f) && !/\.test\.ts$/.test(f) ? [p] : []; });
const NOUNS = 'consumers|services|versions|checks|findings|events|records|environments|clusters|offerings|dependencies|revisions';
// a count expression ({n}, ${fmt(n)}, {x.length}) straight before a plural noun; a name ({name} versions) is no count
const RAW = new RegExp(`\\{(?:fmt\\()?([a-zA-Z_.]+)\\)?\\} (?:${NOUNS})\\b`, 'g');
const COUNT = /(?:total|count|Count|length|Total|^n|\.n|N|more|rows|events|users|services|^t)$/;
// ponytail: the counts that still write their noun by hand, by owning lane; each moves onto plural()
const DEBT: Record<string, number> = {
  'app/data/api/arrives.ts': 1, 'app/data/api/offerings.ts': 2, 'app/kit/Waffle.svelte': 1, 'app/views/arrives/canvas.ts': 1, 'app/views/entity/ViewContract.svelte': 1, 'app/views/entity/ViewDomain.svelte': 1,
  'app/views/home/MapList.svelte': 2, 'app/views/ops/ViewSource.svelte': 1, 'app/views/home/OvFolds.svelte': 1, 'app/views/offerings/ViewOfferings.svelte': 1, 'app/views/ops/ViewAudit.svelte': 1, 'app/views/ops/ops.ts': 1,
};
const count = (s: string) => [...s.matchAll(RAW)].filter((m) => COUNT.test(m[1])).length;
it('no count names its noun by hand beyond the debt list', () => {
  const all = files(SRC).map((f) => [relative(SRC, f), count(readFileSync(f, 'utf8'))] as const);
  expect(all.filter(([f, n]) => n > (DEBT[f] ?? 0)).map(([f, n]) => `${f}: ${n}`), 'use plural(n, noun)').toEqual([]);
  expect(Object.entries(DEBT).filter(([f, n]) => (all.find(([x]) => x === f)?.[1] ?? 0) < n).map(([f]) => f), 'lower these in DEBT').toEqual([]);
}, 30_000);

// R9-39 (minor): a count's verb agrees with it: plural(n, 'service') followed by a bare verb read "1 service call it".
// The verb goes inside plural (plural(n, 'service calls', 'services call')), so one count never reads two numbers.
const VERB = /plural\([^()]*(?:\([^()]*\))?[^()]*,\s*'[a-z]+'\)\}?\s+(?:call|need|use|depend|run|wait|fail|pass|break)\b/g;
it('no count is followed by a verb that cannot agree with it', () => {
  const bad = files(SRC).flatMap((f) => (readFileSync(f, 'utf8').match(VERB) ?? []).map((m) => `${relative(SRC, f)}: ${m}`));
  expect(bad, "put the verb in plural(n, 'service calls', 'services call')").toEqual([]);
  expect("${plural(n, 'service')} call it".match(VERB)).not.toBeNull();
}, 30_000);
