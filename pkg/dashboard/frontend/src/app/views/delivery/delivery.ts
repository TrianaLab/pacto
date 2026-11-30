// Delivery's page logic (#600, phase M8): the mockup's helpers for the live map, verbatim where they only read the model.
// The model itself (environments, ladders, gates, changes) is the data layer's (data/api/delivery.ts).
import type { Rung, Tok, Target, Ladder, Gate } from '../../data/api/delivery.ts';
import { withQ } from '../../kit/kit.ts';
import { toYaml, type DlvModel } from '../../data/api/delivery.ts';
import type { CodeSpec } from '../../ui.svelte.ts';

export type MapX = { rungs: Rung[]; ladders: Ladder[]; toks: Tok[]; flat: boolean };

// a target's glyph by its state
export const ENV_G: Record<string, [string, string]> = { current: ['ok', '✓'], rolling: ['run', '→'], held: ['warn', '▲'], unknown: ['unknown', '?'], running: ['run', '→'], passed: ['ok', '✓'], expired: ['warn', '▲'] };
// a change's glyph by its state
export const TKG: Record<string, [string, string]> = { waiting: ['wait', '⧗'], running: ['run', '→'], moving: ['run', '→'], passed: ['ok', '✓'] };
export const PV0 = 'Hover a chip, gate or environment for a preview; select it for details.';

export const envSummary = (envs: { st: string }[]) => { const c: Record<string, number> = {}; envs.forEach((e) => (c[e.st] = (c[e.st] || 0) + 1)); return Object.entries(c).sort((a, b) => b[1] - a[1]).map(([k, n]) => `${n} ${k}`).join(', '); };

// the reason a held change shows on its chip, in one or two words
export const shortWhy = (t: Pick<Tok, 'why'>) => { const w = t.why || ''; const m = w.match(/readiness (\d+)/); if (m) return `readiness ${m[1]}`; if (/^held: breaks/.test(w)) return 'breaks consumers'; if (/^paused/.test(w)) return 'paused'; if (/^refused/.test(w)) return 'refused'; if (/rolled back/.test(w)) return 'rolled back'; if (/held by you/.test(w)) return 'held by you'; if (/expired/.test(w)) return 'expired'; return w.split(/[:·]/)[0].trim().slice(0, 18); };

// the gates on the step from `from` into r: the ladder's own when one is asked, else the first ladder's with that step
export function gatesAt(L: MapX, r: Rung, from: string, lad?: Ladder | null): Gate[] {
  const k = `${from}>${r.id}`;
  return (lad?.gates[k] ?? L.ladders.find((l) => l.gates[k])?.gates[k]) ?? [];
}
// every gate into r, one per type, over every step into it
export function gatesOf(L: MapX, r: Rung): Gate[] {
  const seen = new Map<string, Gate>();
  for (const u of r.ups) for (const g of gatesAt(L, r, u)) if (!seen.has(g.type)) seen.set(g.type, g);
  return [...seen.values()];
}

// The environment graph's layers: an environment's depth is one more than its deepest upstream (a cycle stops at 0).
export function lgLayers(rungs: Rung[]): Record<string, number> {
  const lay: Record<string, number> = {}; const by = new Map(rungs.map((r) => [r.id, r]));
  const go = (id: string, seen = new Set<string>()): number => { if (id in lay) return lay[id]; if (seen.has(id)) return 0; seen.add(id); const r = by.get(id); const v = r && r.ups.length ? 1 + Math.max(...r.ups.map((u) => go(u, seen))) : 0; lay[id] = v; return v; };
  rungs.forEach((r) => go(r.id)); return lay;
}
// one column per depth, each ordered by its upstreams' positions so branches and merges do not cross
export function lgCols(rungs: Rung[]): number[][] {
  const lay = lgLayers(rungs); const cols: number[][] = []; rungs.forEach((r, i) => (cols[lay[r.id]] ||= []).push(i)); const pos: Record<string, number> = {};
  cols.forEach((c, li) => { const bary = (i: number) => { const u = rungs[i].ups; return u.length ? u.reduce((a, x) => a + (pos[x] ?? 0), 0) / u.length : 0; }; if (li) c.sort((a, b) => bary(a) - bary(b)); c.forEach((i, j) => (pos[rungs[i].id] = j)); });
  return cols.filter(Boolean);
}

export const dlvTabs: [string, string, null, string][] = [['Now', '#/delivery', null, 'inbox'], ['History', '#/delivery/history', null, 'history'], ['Published', '#/delivery/published', null, 'published']];
export const ladderHref = (id: string) => withQ('#/delivery', { ladder: id });
export const targetGroups = (ts: Target[]) => { const groups = new Map<string, Target[]>(); ts.forEach((e) => (groups.get(e.group) || groups.set(e.group, []).get(e.group)!).push(e)); return [...groups]; };

// The mockup's flipFirst/flipPlay: when the live poll moves a change, its chip glides from where it was (never under
// reduced motion). First is read before the update lands, play after.
const RM = () => typeof matchMedia === 'function' && matchMedia('(prefers-reduced-motion: reduce)').matches;
export const flipFirst = () => { const m = new Map<string, DOMRect>(); document.querySelectorAll<HTMLElement>('#app [data-tok]').forEach((el) => m.set(el.dataset.tok!, el.getBoundingClientRect())); return m; };
export const flipPlay = (m: Map<string, DOMRect> | null) => { if (RM() || !m) return; document.querySelectorAll<HTMLElement>('#app [data-tok]').forEach((el) => { const a = m.get(el.dataset.tok!); if (!a || typeof el.animate !== 'function') return; const b = el.getBoundingClientRect(); const dx = a.left - b.left, dy = a.top - b.top; if (Math.abs(dx) + Math.abs(dy) < 2) return; el.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 1100, easing: 'cubic-bezier(.3,.7,.25,1)' }); }); };

// The Code view on Delivery: the environment graph and its ladders as the environments read answers them, with each
// step's gates and where the order was read from. Read, never written here: the ladder itself lives where its source says.
export function ladderCode(M: Pick<DlvModel, 'rungs' | 'ladders' | 'asOf'>): CodeSpec {
  const doc = {
    environments: M.rungs.map((r) => ({ name: r.name, upstreams: r.ups, provenance: r.source, source: r.prov })),
    ladders: M.ladders.map((l) => ({ name: l.name, path: l.path, provenance: l.provenance, source: l.source, gates: Object.fromEntries(Object.entries(l.gates).filter(([, g]) => g.length).map(([k, g]) => [k.replace('>', ' -> '), g.map((x) => x.type)])) })),
  };
  return { title: 'Environments and ladders', ref: 'delivery/environments', cmd: 'pacto delivery status', mcp: 'pacto_delivery_environments', files: [{ name: 'environments.yaml', kind: 'environments read', text: `# The environments and ladders as Pacto read them, as of ${M.asOf}\n${toYaml(doc).trimStart()}`, nodiff: true }] };
}
