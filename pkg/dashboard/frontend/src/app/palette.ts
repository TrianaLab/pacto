// The mockup's redesigned command palette (paletteIndex filtering, ranking and grouping, palMark), without the DOM.
import type { PaletteItem } from './ui.svelte.ts';

export const PAL_G: [string, string[]][] = [['Services', ['Service', 'Inferred service', 'Contract', 'External system']], ['Actions', ['Action']], ['Teams', ['Owner', 'Person']], ['Domains', ['Domain']], ['Offerings', ['Offering']], ['Clusters and environments', ['Cluster']], ['Repositories', ['Repository']]];
export type Group = { g: string; list: PaletteItem[]; n: number };

const norm = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();

export function paletteGroups(input: string, items: PaletteItem[], recent: string[], versions: (name: string, major: string) => PaletteItem[]): { groups: Group[]; words: string[] } {
  const all = items.map((r) => (r.k === 'Action' ? { ...r, kw: r.s || '', s: '' } : r)); // keywords match, they are never shown
  let s = norm(input);
  let ver: string | null = null;
  const m = s.match(/^(.+?)@(\d+)(\.\d+)?$/);
  if (m) { s = m[1]; ver = m[2]; }
  const words = s ? s.split(' ') : [];
  if (!s) {
    const rec = recent.map((h) => all.find((r) => r.h === h)).filter((r): r is PaletteItem => !!r).slice(0, 5);
    return { words, groups: [{ g: 'Recent', list: rec, n: rec.length }, { g: 'Actions', list: all.filter((r) => r.k === 'Action').slice(0, 6), n: 6 }, { g: 'Services', list: all.filter((r) => r.mine && r.k === 'Service').slice(0, 6), n: 6 }] };
  }
  let res = all.filter((r) => words.every((w) => norm(r.t).includes(w) || norm(r.s || '').includes(w) || norm(r.kw || '').includes(w)));
  if (ver) res = res.filter((r) => r.k === 'Contract' || r.k === 'Service').flatMap((r) => versions(r.t.split('@')[0], ver).map((x) => ({ ...x, mine: r.mine })));
  res.sort((a, b) => (b.pin || 0) - (a.pin || 0) || (b.mine ? 1 : 0) - (a.mine ? 1 : 0) || (norm(a.t).startsWith(words[0]) ? 0 : 1) - (norm(b.t).startsWith(words[0]) ? 0 : 1) || a.t.length - b.t.length);
  const seen = new Set<string>();
  res = res.filter((r) => !seen.has(r.h) && !!seen.add(r.h));
  const groups = PAL_G.map(([g, ks]) => { const list = res.filter((r) => ks.includes(r.k)); return { g, list, n: list.length }; }).filter((x) => x.list.length);
  const pinned = res.find((r) => r.pin);
  if (pinned) groups.sort((a, b) => (b.list.includes(pinned) ? 1 : 0) - (a.list.includes(pinned) ? 1 : 0));
  return { groups, words };
}

// palMark: the first occurrence of each typed word, marked; text segments only, so nothing is parsed as markup.
export function marks(t: string, words: string[]): { t: string; mark?: boolean }[] {
  const ranges: [number, number][] = [];
  for (const w of words.filter((x) => x.length > 1)) {
    const i = t.toLowerCase().indexOf(w.toLowerCase());
    if (i >= 0 && !ranges.some(([a, b]) => i < b && i + w.length > a)) ranges.push([i, i + w.length]);
  }
  ranges.sort((a, b) => a[0] - b[0]);
  const out: { t: string; mark?: boolean }[] = [];
  let at = 0;
  for (const [a, b] of ranges) {
    if (a > at) out.push({ t: t.slice(at, a) });
    out.push({ t: t.slice(a, b), mark: true });
    at = b;
  }
  if (at < t.length) out.push({ t: t.slice(at) });
  return out;
}
