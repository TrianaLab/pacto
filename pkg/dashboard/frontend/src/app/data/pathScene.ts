// The path-to-production scene's layout and its one selector (W5 P1, product review #706 C2). MetroCore draws the scene
// (views/delivery) and the isometric ladders (iso/scenes.ts) read their rungs through pathRows; both live here, outside the
// area views, so the scenes import them statically (views load through the router only).
export type MetroG = { rungs: { id: string; name: string }[]; lads: { id: string; name: string; path: string[] }[] };
// stations by depth over every ladder's edges, one column per depth; with no step at all (no ladder) every station takes
// its own column, so an organization with no promotion order reads as one row on the same scene (W5 P1)
export function mLayout(G: MetroG) {
  const edges = G.lads.flatMap((l) => l.path.slice(1).map((b, i) => [l.path[i], b])); const depth: Record<string, number> = {};
  if (!edges.length) G.rungs.forEach((r, i) => (depth[r.id] = i));
  const dOf = (id: string, seen = new Set<string>()): number => { if (depth[id] != null) return depth[id]; if (seen.has(id)) return 0; seen.add(id); const ups = edges.filter(([, b]) => b === id).map(([a]) => a); depth[id] = ups.length ? 1 + Math.max(...ups.map((u) => dOf(u, new Set(seen)))) : 0; return depth[id]; };
  G.rungs.forEach((r) => dOf(r.id)); const cols: string[][] = []; G.rungs.forEach((r) => (cols[depth[r.id]] ||= []).push(r.id)); const C = cols.filter(Boolean); const pos: Record<string, { c: number; r: number }> = {}; C.forEach((col, c) => col.forEach((id, r) => (pos[id] = { c, r })));
  return { cols: C, pos, rows: Math.max(1, ...C.map((x) => x.length)) };
}
// pathRows: the scene's one selector (W5 P1). The environments it draws, in promotion order (by their column on the map; one
// on no ladder after them, in the order read), and the ladders through them. Filtered to envs (a service's served
// service.environments), it keeps those environments only, each ladder trimmed to them and one with none left out. The 2D
// scene (MetroCore) and the isometric ladders (iso/scenes.ts) both read their rungs here.
export function pathRows<R extends { id: string; name: string }, L extends { id: string; name: string; path: string[] }>(G: { rungs: readonly R[]; lads: readonly L[] }, f: { envs?: readonly string[] | null } = {}): { rungs: R[]; lads: L[] } {
  const keep = f.envs ? new Set(f.envs) : null;
  const rungs = keep ? G.rungs.filter((r) => keep.has(r.id) || keep.has(r.name)) : [...G.rungs];
  const ids = new Set(rungs.map((r) => r.id));
  const lads = G.lads.map((l) => (keep ? { ...l, path: l.path.filter((e) => ids.has(e)) } : l)).filter((l) => l.path.length);
  const on = new Set(lads.flatMap((l) => l.path)); const Y = mLayout({ rungs, lads });
  const at = (id: string) => (on.has(id) ? Y.pos[id].c : Infinity);
  return { rungs: rungs.sort((a, b) => at(a.id) - at(b.id)), lads };
}
