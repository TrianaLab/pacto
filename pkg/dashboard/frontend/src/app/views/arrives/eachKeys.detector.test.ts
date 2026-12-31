// R14-11 (RC98, class detector): the offer, golden-path and agent wizards crashed on every entry ("each_key_duplicate")
// because a keyed list keyed on a card's content (JSON.stringify(it.start), {} for every XRD) instead of its identity.
// Two guards for the class: the Found list is one card per source identity, and no keyed list under src keys on a
// serialisation of its row, which two distinct rows can share.
// The Delivery map's held change opened nothing (round 19): its dialog keyed "what keeps it from promoting" on each
// blocker's sentence, and three rejected promotes say the same one. A row with an identity keys on it (a blocker: its kind
// and subject); a list of sentences with none keys on its position. No keyed list keys on a sentence (text, message, why,
// reason). Every journey and detector job also fails on any each_key_duplicate page error (journeys/lib.ts guard,
// e2e-functional/serve-mem.mjs jobContext), the behavioural half of this class.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { cfFound, cfPickKey } from '../../data/api/arrives.ts';

const SRC = join(__dirname, '..', '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });

describe('keyed lists key on identity (R14-11)', () => {
  it('the Found list holds each source once, however often the catalog repeats it', () => {
    const xrd = (n: string) => ({ n, key: `offering:${n}`, prov: 'inferred', xrd: { group: 'x' } });
    const tpl = { n: 'springboot', key: 'template:default/springboot', prov: 'inferred', acceptable: true, pub: 'Backstage (a)' };
    const cat = { offerings: [xrd('xbucket'), xrd('xqueue'), xrd('xbucket')], golden: [tpl, { ...tpl, pub: 'Backstage (b)' }] };
    for (const goal of ['offer', 'golden-path']) {
      const ids = cfFound(goal, cat as never).map(cfPickKey);
      expect(ids.length).toBeGreaterThan(0);
      expect(new Set(ids).size, goal).toBe(ids.length);
    }
    // a release of one name in two namespaces is two cards, never merged
    const rel = (ns: string) => ({ name: 'redis', ns, cluster: 'c', kind: 'helm', found: true });
    expect(cfFound('offer', cat as never, [rel('a'), rel('b'), rel('a')] as never).filter((it) => it.src === 'run')).toHaveLength(2);
  });
  it('no keyed each keys on a serialisation of its row alone', () => {
    const bad = files(SRC).flatMap((p) => [...readFileSync(p, 'utf8').matchAll(/\{#each [^}]*? as [^}]*?\((JSON\.stringify\([^)]*\))\)\}/g)].map((m) => `${relative(SRC, p)}: ${m[1]}`));
    expect(bad, 'key the list on the row\'s identity (an id), never on its content').toEqual([]);
  }, 30_000);
  it('every Playwright spec runs under the duplicate-key guard (e2e/fatal.ts), and every detector job under keyGuard', () => {
    const FE = join(SRC, '..');
    const ts = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? (f === 'node_modules' ? [] : ts(p)) : /\.ts$/.test(p) ? [p] : []; });
    const specs = ['e2e', 'e2e-live', 'e2e-goldens', 'e2e-screenshots', 'e2e-functional/journeys'].flatMap((d) => ts(join(FE, d)));
    expect(specs.filter((p) => p.endsWith('.spec.ts')).length).toBeGreaterThan(80);
    // a test taken from @playwright/test itself runs with no guard; a spec takes it from e2e/fatal.ts or a module built on it
    const bare = specs.filter((p) => !p.endsWith(join('e2e', 'fatal.ts')) && /import \{[^}]*\btest\b[^}]*\} from '@playwright\/test'/.test(readFileSync(p, 'utf8'))).map((p) => relative(FE, p));
    expect(bare, 'import test from e2e/fatal.ts (or journeys/lib.ts), never from @playwright/test').toEqual([]);
    expect(readFileSync(join(FE, 'e2e-functional', 'serve-mem.mjs'), 'utf8')).toMatch(/export function jobContext\(ctx\) \{[^}]*\bkeyGuard\(ctx\)/);
  }, 30_000);
  it('no keyed each keys on a sentence of its row (text, message, why, reason)', () => {
    const bad = files(SRC).flatMap((p) => [...readFileSync(p, 'utf8').matchAll(/\{#each [^}]*? as [^}]*?\(\s*(?:[\w$]+\.)?(?:text|message|why|reason)\s*\)\}/g)].map((m) => `${relative(SRC, p)}: ${m[0]}`));
    expect(bad, 'key the list on the row\'s identity, or on its position when the rows are sentences with none').toEqual([]);
  }, 30_000);
});
