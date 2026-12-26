// R14-11 (RC98, class detector): the offer, golden-path and agent wizards crashed on every entry ("each_key_duplicate")
// because a keyed list keyed on a card's content (JSON.stringify(it.start), {} for every XRD) instead of its identity.
// Two guards for the class: the Found list is one card per source identity, and no keyed list under src keys on a
// serialisation of its row, which two distinct rows can share.
import { describe, it, expect } from 'vitest';
import { readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { cfFound, cfCardKey } from '../../data/api/arrives.ts';

const SRC = join(__dirname, '..', '..', '..');
const files = (d: string): string[] => readdirSync(d).flatMap((f) => { const p = join(d, f); return statSync(p).isDirectory() ? files(p) : p.endsWith('.svelte') ? [p] : []; });

describe('keyed lists key on identity (R14-11)', () => {
  it('the Found list holds each source once, however often the catalog repeats it', () => {
    const xrd = (n: string) => ({ n, key: `offering:${n}`, prov: 'inferred', xrd: { group: 'x' } });
    const tpl = { n: 'springboot', key: 'template:default/springboot', prov: 'inferred', acceptable: true, pub: 'Backstage (a)' };
    const cat = { offerings: [xrd('xbucket'), xrd('xqueue'), xrd('xbucket')], golden: [tpl, { ...tpl, pub: 'Backstage (b)' }] };
    for (const goal of ['offer', 'golden-path']) {
      const ids = cfFound(goal, cat as never).map(cfCardKey);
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
});
