// R8-07 (RC73): a platform map write patches only what its flow changed onto the published document. The editor's model
// is normalized (a ladder read from Stages gets a slug name, upstreams are dropped, assignments are only the draft's
// rules), so writing that model whole renamed environments, added ladders, dropped every upstream and reordered gates for
// an offering made available in three environments. patchDoc diffs the model before and after the edit and applies only
// that difference to the document the registry holds; docDiff says the difference of the bytes sent, in words, for Review.
import { plain } from '../plain.ts';

type Doc = Record<string, unknown>;
type Item = Record<string, unknown> & { name?: unknown };
const slug = (v: unknown) => String(v ?? '').toLowerCase().replace(/[^a-z0-9-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 63);
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const list = (v: unknown): Item[] => (Array.isArray(v) ? (v as Item[]) : []);
const NAMED = ['environments', 'ladders'] as const;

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
  if (!same(base.assignments, next.assignments)) {
    const set = new Set(list(next.assignments).map((a) => slug(a.ladder)));
    const kept = list(doc.assignments).filter((a) => !set.has(slug(a.ladder)));
    out.assignments = [...kept, ...list(next.assignments)];
  }
  return out;
}

// docDiff: what sent changes in doc, one sentence per field, in the platform map's words (the Review of the bytes sent)
export function docDiff(doc: Doc | undefined, sent: Doc): string[] {
  const d = doc ?? {};
  const out: string[] = [];
  const words = (v: unknown) => (Array.isArray(v) ? (v.length ? v.join(', ') : 'none') : v && typeof v === 'object' ? JSON.stringify(v) : String(v));
  for (const k of NAMED) {
    const label = k === 'environments' ? 'environment' : 'ladder';
    const was = new Map(list(d[k]).map((x) => [String(x.name), x]));
    const now = new Map(list(sent[k]).map((x) => [String(x.name), x]));
    for (const [n] of was) if (!now.has(n)) out.push(`Delete ${label} ${n}`);
    for (const [n, x] of now) {
      const w = was.get(n);
      if (!w) { out.push(`Add ${label} ${n}${Array.isArray(x.path) ? `: ${(x.path as string[]).join(' → ')}` : ''}`); continue; }
      for (const f of new Set([...Object.keys(w), ...Object.keys(x)])) {
        if (f === 'name' || same(w[f], x[f])) continue;
        const what = f === 'offerings' ? `Offerings in ${n}` : f === 'path' ? `Ladder ${n}` : f === 'upstreams' ? `Upstreams of ${n}` : f === 'gates' ? `Gates of ladder ${n}` : `${f} of ${n}`;
        out.push(x[f] === undefined ? `${what}: removed` : `${what}: ${f === 'path' ? (x[f] as string[]).join(' → ') : words(x[f])}`);
      }
    }
  }
  for (const k of new Set([...Object.keys(d), ...Object.keys(sent)])) {
    if ((NAMED as readonly string[]).includes(k) || same(d[k], sent[k])) continue;
    out.push(k === 'assignments' ? 'Which services follow each ladder changes' : `${k}: ${sent[k] === undefined ? 'removed' : words(sent[k])}`);
  }
  return out;
}

// R8-07 (RC73): the one Review of a platform map write, for every flow that plans one (the create flow's availability, the
// platform map's own Review): what each planned ladder/platform-map change writes, against the published document, in
// words. Never the intent the flow collected: what the bytes sent change, so a renamed environment, a dropped upstream or
// a new ladder can never pass unnamed.
// With no published document (a platform map never published) the write is the whole document and the flow's own words say it.
export function writtenMapSaid(plans: readonly { c: { kind: string; name?: string; values?: unknown } }[], doc: Doc | undefined): string[] {
  if (!doc) return [];
  return plans.filter((p) => p.c.kind === 'ladder' && p.c.name === 'platform-map' && p.c.values && typeof p.c.values === 'object').flatMap((p) => docDiff(doc, p.c.values as Doc));
}
