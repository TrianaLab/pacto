// Combine blocks into one offering (#706 W3 P4, decision D3): a composed offering made of the blocks a person selected on
// a service. Each selected block is one part: its offering's pinned reference, the values set on it (the defaults teams
// start from) and the fields left unset (what teams fill). The server plans the whole as one offering change
// (`pacto block plan offering/<name> --set parts=[...]`), the same call the CLI and MCP make, and a service that adds the
// offering claims each part as a configuration of its own. The mode lives in the address (?combine=1), so it survives
// arrival and reload; the selection lives in this tab until the result page reads it.
import { configsOf, type Off } from './reads.ts';

export const COMBINE_KEY = 'pacto-combine';
// one part of the composed offering, as service.parts writes it
export type Part = { name: string; ref: string; values?: Record<string, string>; open?: string[] };
export type Combine = { from: string; name: string; owner: string; blocks: string[]; parts: Part[] };
// the drawn blocks combineOf reads: a node of the service builder's canvas
export type Drawn = { id: string; kind: string; name: string; offering?: string; values?: Record<string, string> };

// the address the mode reads: Combine is on while ?combine=1 stands
export const combining = (q: URLSearchParams): boolean => q.get('combine') === '1';

// toggle: the selection with id added, or taken off when it is in it (a plain click and a checkbox do the same)
export const toggle = (sel: readonly string[], id: string): string[] => (sel.includes(id) ? sel.filter((x) => x !== id) : [...sel, id]);

// selectable: the blocks a selection may hold, the offerings the service uses, in drawing order; a service is never one
export const selectable = <N extends Drawn>(nodes: readonly N[]): N[] => nodes.filter((n) => n.kind === 'offering');

// the parts the selection ids makes, in drawing order: each block's offering reference (the pinned one its catalog row
// serves, else its bare name, which the server pins to the newest version), the values set on it and the fields of its
// offering left unset. Anything selected that is no offering is left out.
export function combineOf(nodes: readonly Drawn[], ids: readonly string[], offs: readonly Off[]): Pick<Combine, 'blocks' | 'parts'> {
  const picked = selectable(nodes).filter((n) => ids.includes(n.id));
  const parts = picked.map((n): Part => {
    const o = offs.find((x) => x.n === n.offering);
    const values = Object.fromEntries(Object.entries(n.values ?? {}).filter(([, v]) => v !== '' && v != null));
    const open = (o?.tune ?? []).map((t) => t.k).filter((k) => !(k in values));
    const ref = (o && configsOf(o)[0]?.ref) || o?.snippet?.ref || o?.ref || n.offering || n.name;
    return { name: n.name, ref, ...(Object.keys(values).length ? { values } : {}), ...(open.length ? { open } : {}) };
  });
  return { blocks: picked.map((n) => n.name), parts };
}

// the selection kept for the result page in this tab (null when none, or one that does not read)
export function readCombined(): Combine | null {
  try { const x = JSON.parse(sessionStorage.getItem(COMBINE_KEY) ?? 'null'); return Array.isArray(x?.parts) && Array.isArray(x.blocks) ? x : null; } catch { return null; }
}
export function keepCombined(x: Combine) {
  try { sessionStorage.setItem(COMBINE_KEY, JSON.stringify(x)); } catch { /* storage off: the result page says how to select again */ }
}
export const dropCombined = () => { try { sessionStorage.removeItem(COMBINE_KEY); } catch { /* storage off: nothing kept */ } };
