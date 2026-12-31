// R8-07 (RC73): a platform map write patches only what its flow changed onto the published document. The editor's model
// is normalized (a ladder read from Stages gets a slug name, upstreams are dropped, assignments are only the draft's
// rules), so writing that model whole renamed environments, added ladders, dropped every upstream and reordered gates for
// an offering made available in three environments. patchDoc diffs the model before and after the edit and applies only
// that difference to the document the registry holds; docDiff says the difference of the bytes sent, in words, for Review.
import { plain, same, canon } from '../plain.ts';
import { leafChanges, keyWords } from '../deltaWords.ts';

type Doc = Record<string, unknown>;
type Item = Record<string, unknown> & { name?: unknown };
const slug = (v: unknown) => String(v ?? '').toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);
const list = (v: unknown): Item[] => (Array.isArray(v) ? (v as Item[]) : []);
const NAMED = ['environments', 'ladders'] as const;
const strs = (v: unknown): string[] => (Array.isArray(v) ? v.map(String) : []);
const rec = (v: unknown): Record<string, unknown> => (v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : {});
// R10-06 (RC64): a ladder's gates are patched by id. Per step, the gate blocks the edit added join the document's list and
// the ones it took off leave it; every other id the document names (a soak, a budget, waves the editor draws as another
// kind or not at all) stays, in the document's order. Never the editor's kinds written whole over the step.
export function gatesPatch(doc: unknown, base: unknown, next: unknown): Record<string, string[]> | undefined {
  const d = rec(doc), b = rec(base), n = rec(next), out: Record<string, string[]> = {};
  for (const step of new Set([...Object.keys(d), ...Object.keys(b), ...Object.keys(n)])) {
    const bs = strs(b[step]), ns = strs(n[step]);
    const kept = strs(d[step]).filter((x) => !bs.includes(x) || ns.includes(x));
    const v = [...kept, ...ns.filter((x) => !bs.includes(x) && !kept.includes(x))];
    if (v.length) out[step] = v;
  }
  return Object.keys(out).length ? out : undefined;
}
// the assignments grouped by the ladder they name
// R11-06 (RC64): a ladder's rules are a set: their order in the document says nothing, so they are kept sorted
const byLadder = (v: unknown) => { const m = new Map<string, Item[]>(); for (const a of list(v)) { const l = slug(a.ladder); m.set(l, [...(m.get(l) ?? []), a].sort((x, y) => canon(x).localeCompare(canon(y)))); } return m; };

// patchDoc: doc with base→next applied. Named lists (environments, ladders) match by name, a document's own name read as
// the model's slug; a field the edit did not change keeps the document's value; assignments change per ladder.
export function patchDoc(doc: Doc, base: Doc, next: Doc): Doc {
  // R9-06 (RC75): a plain copy (data/plain.ts): the document may arrive as a reactive proxy, which structuredClone refuses
  const out: Doc = plain(doc);
  // the document's name for a model name (edge-cluster/staging for edge-cluster-staging), so a changed path keeps it
  const envName = new Map(list(doc.environments).map((e) => [slug(e.name), String(e.name)]));
  const back = (k: string, v: unknown): unknown => {
    if (k === 'path' && Array.isArray(v)) return v.map((x) => envName.get(String(x)) ?? x);
    if (k === 'gates' && v && typeof v === 'object') return Object.fromEntries(Object.entries(v).map(([s, g]) => [s.split('>').map((x) => envName.get(x) ?? x).join('>'), g]));
    return v;
  };
  for (const k of new Set([...Object.keys(base), ...Object.keys(next)])) {
    if (k === 'assignments' || (NAMED as readonly string[]).includes(k) || same(base[k], next[k])) continue;
    if (next[k] === undefined) delete out[k]; else out[k] = next[k];
  }
  const reordered = new Set<string>();
  for (const k of NAMED) {
    const b = new Map(list(base[k]).map((x) => [slug(x.name), x]));
    const n = new Map(list(next[k]).map((x) => [slug(x.name), x]));
    let items = list(out[k]);
    items = items.filter((x) => !b.has(slug(x.name)) || n.has(slug(x.name)));
    for (const [name, nx] of n) {
      const bx = b.get(name);
      const at = items.findIndex((x) => slug(x.name) === name);
      // a ladder the document lacks (read from Stages) that the edit wrote: its environments' upstreams are its path now
      if (at < 0) { if (!bx || !same(bx, nx)) { items.push(Object.fromEntries(Object.entries(nx).map(([f, v]) => [f, back(f, v)]))); if (k === 'ladders') for (const e of list(nx.path)) reordered.add(String(e)); } continue; }
      const it: Item = { ...items[at] };
      for (const f of new Set([...Object.keys(bx ?? {}), ...Object.keys(nx)])) {
        if (f === 'name' || same(bx?.[f], nx[f])) continue;
        if (k === 'ladders' && f === 'path') for (const e of list(nx.path)) reordered.add(String(e));
        if (k === 'ladders' && f === 'gates') { const g = gatesPatch(it.gates, back(f, bx?.gates), back(f, nx.gates)); if (g) it.gates = g; else delete it.gates; continue; }
        if (nx[f] === undefined) delete it[f]; else it[f] = back(f, nx[f]);
      }
      items[at] = it;
    }
    if (items.length || out[k] !== undefined) out[k] = items;
  }
  // a ladder names only environments the document holds: one the model read from Stages (dev on a ladder read from
  // them) joins the document with the ladder that steps through it, or the kernel refuses the ladder
  const have = new Set(list(out.environments).map((e) => slug(e.name)));
  const model = new Map(list(next.environments).map((e) => [slug(e.name), e]));
  for (const e of new Set(list(out.ladders).flatMap((l) => list(l.path).map((x) => slug(x))))) {
    const m = model.get(e);
    if (!have.has(e) && m) { out.environments = [...list(out.environments), m]; have.add(e); }
  }
  // a ladder whose order changed: its environments' published upstreams would contradict it (LadderNotLinear)
  if (reordered.size) out.environments = list(out.environments).map((e) => { if (!reordered.has(slug(e.name)) || !('upstreams' in e)) return e; const { upstreams: _u, ...rest } = e; void _u; return rest; });
  // assignments: the rules of the ladders the edit sets replace that ladder's published rules; the rest stay
  // R10-06 (RC64): only a ladder whose rules differ from the document's is rewritten, in place; a draft that sets the rule
  // a ladder already has changes nothing ('Which services follow each ladder changes' stood on every draft)
  // R11-06 (RC64): which ladders' rules the edit changed is base→next (what the person changed), never the document against
  // the editor's model, which keeps one rule per ladder and so would rewrite (and drop the extra rules of) a ladder the
  // person never touched
  const was = byLadder(base.assignments), set = byLadder(next.assignments);
  const moved = [...new Set([...was.keys(), ...set.keys()])].filter((l) => !same(was.get(l) ?? [], set.get(l) ?? []));
  if (moved.length) out.assignments = [...list(doc.assignments).filter((a) => !moved.includes(slug(a.ladder))), ...moved.flatMap((l) => set.get(l) ?? [])];
  return out;
}

// docChanges: what sent changes in doc, one item per field in the platform map's words, each with the object it changes
// (of), so a review counts objects and lists fields (R10-07: one count). R10-06 (RC64): only what changed, every effect,
// in plain words: a step's gates by what it adds and removes, a ladder's rule by who follows it, a nested field by its
// path, never raw JSON.
export type DocChange = { text: string; of: string };
const ruleSaid = (a: Item) => (a.default ? 'every service no other rule takes' : a.domain ? `services of domain ${a.domain}` : a.team ? `services of team ${a.team}` : a.label ? `services labelled ${a.label}` : 'no service');
export function docChanges(doc: Doc | undefined, sent: Doc): DocChange[] {
  const d = doc ?? {};
  const out: DocChange[] = [];
  const arrow = (s: string) => s.split('>').join(' → ');
  for (const k of NAMED) {
    const label = k === 'environments' ? 'environment' : 'ladder';
    const was = new Map(list(d[k]).map((x) => [String(x.name), x]));
    const now = new Map(list(sent[k]).map((x) => [String(x.name), x]));
    for (const [n] of was) if (!now.has(n)) out.push({ text: `Delete ${label} ${n}`, of: `${label}:${n}` });
    for (const [n, x] of now) {
      const w = was.get(n), of = `${label}:${n}`;
      if (!w) { out.push({ text: `Add ${label} ${n}${Array.isArray(x.path) ? `: ${(x.path as string[]).join(' → ')}` : ''}`, of }); continue; }
      for (const f of new Set([...Object.keys(w), ...Object.keys(x)])) {
        if (f === 'name' || same(w[f], x[f])) continue;
        if (f === 'gates') {
          const gw = rec(w.gates), gx = rec(x.gates);
          for (const st of new Set([...Object.keys(gw), ...Object.keys(gx)])) {
            const a = strs(gw[st]), b = strs(gx[st]), add = b.filter((g) => !a.includes(g)), del = a.filter((g) => !b.includes(g));
            // one sentence per gate, so each can be read (and removed from the draft) on its own
            for (const g of add) out.push({ text: `Ladder ${n}, step ${arrow(st)}: adds the gate ${g}`, of });
            for (const g of del) out.push({ text: `Ladder ${n}, step ${arrow(st)}: takes off the gate ${g}`, of });
            if (!add.length && !del.length && !same(a, b)) out.push({ text: `Ladder ${n}, step ${arrow(st)}: checks its gates in the order ${b.join(', ')}`, of });
          }
          continue;
        }
        if (f === 'path') { out.push({ text: `Ladder ${n}: ${strs(x.path).join(' → ')}`, of }); continue; }
        if (f === 'offerings') { out.push({ text: `Offerings in ${n}: ${strs(x.offerings).join(', ') || 'none'}`, of }); continue; }
        if (f === 'upstreams') { out.push({ text: x.upstreams === undefined ? `${n} is promoted in the order of its ladder, no longer from its own list (${strs(w.upstreams).join(', ')})` : `${n} is promoted from ${strs(x.upstreams).join(', ') || 'nothing'}`, of }); continue; }
        for (const c of leafChanges(w[f], x[f], f)) out.push({ text: `${keyWords(c.path)} of ${n}: ${c.said}`, of });
      }
    }
  }
  if (!same(d.assignments, sent.assignments)) {
    const a = byLadder(d.assignments), b = byLadder(sent.assignments);
    for (const l of new Set([...a.keys(), ...b.keys()])) if (!same(a.get(l) ?? [], b.get(l) ?? [])) out.push({ text: `Ladder ${l} is followed by ${(b.get(l) ?? []).map(ruleSaid).join(' and ') || 'no service'}`, of: `ladder:${l}` });
  }
  for (const k of new Set([...Object.keys(d), ...Object.keys(sent)])) {
    if ((NAMED as readonly string[]).includes(k) || k === 'assignments' || same(d[k], sent[k])) continue;
    for (const c of leafChanges(d[k], sent[k], k)) out.push({ text: `${k === 'maxLifetime' ? 'Longest life of a temporary environment' : keyWords(c.path)}: ${c.said}`, of: k });
  }
  return out;
}
// docDiff: the same changes as sentences
export const docDiff = (doc: Doc | undefined, sent: Doc): string[] => docChanges(doc, sent).map((c) => c.text);

// R8-07 (RC73): the one Review of a platform map write, for every flow that plans one (the create flow's availability, the
// platform map's own Review): what each planned ladder/platform-map change writes, against the published document, in
// words. Never the intent the flow collected: what the bytes sent change, so a renamed environment, a dropped upstream or
// a new ladder can never pass unnamed.
// With no published document (a platform map never published) the write is the whole document and the flow's own words say it.
export function writtenMapSaid(plans: readonly { c: { kind: string; name?: string; values?: unknown } }[], doc: Doc | undefined): string[] {
  return writtenMap(plans, doc).map((c) => c.text);
}
export function writtenMap(plans: readonly { c: { kind: string; name?: string; values?: unknown } }[], doc: Doc | undefined): DocChange[] {
  if (!doc) return [];
  return plans.filter((p) => p.c.kind === 'ladder' && p.c.name === 'platform-map' && p.c.values && typeof p.c.values === 'object').flatMap((p) => docChanges(doc, p.c.values as Doc));
}
