// R8-30 (RC40, REPEAT of R7-31): a drawing's caption is read from what it draws. For many focus specs (every ISO_DETAIL
// route draws one: a CVE, a person, a repository, a cluster...) with grouped nodes, an entity both sides list, and sides
// past seven: every model drawn on a plate is named in the caption, the caption names no model that is not drawn, an
// entity is drawn once, and every mark drawn has its words in the caption and the legend.
import { describe, it, expect } from 'vitest';
import { focusScene } from './scenes.ts';
import { legendOf } from './geo.ts';
import type { FocusNode } from '../kit/Focus.svelte';

const TONES = ['ok', 'warn', 'err', 'unknown'];
// a small seeded generator, so every run draws the same cases
function rng(seed: number) { let s = seed; return () => ((s = (s * 1103515245 + 12345) % 2147483648) / 2147483648); }
function spec(seed: number) {
  const r = rng(seed), n = (k: number) => Math.floor(r() * k);
  const side = (pfx: string, count: number): FocusNode[] => Array.from({ length: count }, (_, i) => ({ label: `${pfx}${i} 1.${i}.0`, ent: `svc:${pfx}${i}`, tone: TONES[n(4)], ...(n(2) ? { grp: ['prod', 'test'][n(2)] } : {}) }));
  const left = side('carrier', 1 + n(10)), right = side('dependent', n(6));
  // an entity both sides list (a carrier that also depends on another carrier)
  if (right.length && n(2)) right.push({ ...left[0], label: left[0].label.split(' ')[0], tone: 'warn' });
  return { center: { label: 'jsonkit', tone: 'err' }, lt: 'Revisions that carry it', rt: `Who depends on them (${right.length})`, left, right };
}
const said = (note: string, plate: string) => { const m = note.match(new RegExp(`On the plate “${plate.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}”[^:]*: (.*?)\\.(?=\\s|$)`)); return m ? m[1].split(/, | and /).filter((x) => !/^\d[\d,]* more$/.test(x)) : []; };

describe('captions come from the drawn list (R8-30)', () => {
  it.each(Array.from({ length: 40 }, (_, i) => i + 1))('focus spec %i', (seed) => {
    const sp = spec(seed), sc = focusScene(sp);
    const drawn = sc.nodes.filter((x) => x.name !== 'jsonkit' && !/^\+\d/.test(x.name)).map((x) => x.name);
    const named = [...said(sc.note ?? '', sp.lt), ...said(sc.note ?? '', sp.rt)];
    expect(new Set(named), `${sc.note}`).toEqual(new Set(drawn));
    // one model per entity
    const ents = sc.nodes.map((x) => x.ent).filter(Boolean);
    expect(new Set(ents).size, 'an entity is drawn once').toBe(ents.length);
    // every mark drawn is explained in the caption and the legend
    for (const m of legendOf(sc).marks.filter((x) => x.k !== 'sel')) expect(sc.note, m.g).toContain(m.g);
  });
});
