// Where an offering is available, as one Review sends it (unified audit round 7, lane builder; R7-09, RC46): a create flow
// or a builder that collects availability keeps it in its own draft (the one draft store) and plans it in the same Review
// and publish as the change it belongs to, as a change of the platform map (ladder/platform-map). It never waits in a
// second, separate platform map draft that needs its own publish.
import { edFrom, edGraph, edDiff, mapChanges, mapYaml, type EdDraft, type PlatformMap } from '../api/arrives.ts';
import type { BlockChangeBody } from '../../../lib/api.ts';

// availDraft: the published map with only these availability edits (by environment id) on it
export const availDraft = (map: NonNullable<PlatformMap>, avail: Record<string, string[]> | undefined): EdDraft => ({ ...edFrom(map), ...(avail && Object.keys(avail).length ? { avail } : {}) });
// availSaid: what the edits change, in the platform map's own words ([] when nothing)
export const availSaid = (map: PlatformMap, avail: Record<string, string[]> | undefined): string[] => (map ? edDiff(map, availDraft(map, avail)) : []);
// availChanges: the platform map change that carries them, [] when they change nothing; origin names the flow they come from
export function availChanges(map: PlatformMap, avail: Record<string, string[]> | undefined, origin = ''): BlockChangeBody[] {
  if (!map || !availSaid(map, avail).length) return [];
  const md = availDraft(map, avail), G = edGraph(map, md);
  return mapChanges(map, G, md, () => [], mapYaml(G, md), origin) as BlockChangeBody[];
}

// R13-11 (RC86), the one registry answer per block: whether the registry holds a published revision of it. A block is
// published when the registry's organization index lists it (the block list, with its reference) or when the fleet reads a
// declared contract of it (a service published by its own CI, which the index may not list): the fleet's declared services
// are the same published revisions every service page names. Declare, the Add list (shared gateways), every field picker
// and the route panels read heldOf, so no door says "the registry holds no published revision" of a block another door
// routes through. refOf resolves the published reference a call plans with (the block list's, else the fleet's newest
// published revision's resolved reference), read once per name.
export type RegistryFacts = { refs: Readonly<Record<string, string>>; declared: readonly string[] };
export const declaredOf = (sn: { names: readonly string[]; inferred?: readonly string[] } | null): string[] => (sn ? sn.names.filter((n) => !(sn.inferred ?? []).includes(n)) : []);
// heldOf: every published block by name, its reference when the index gave one ('fleet' when only the fleet reads it)
export const heldOf = (f: RegistryFacts): Record<string, string> => ({ ...Object.fromEntries(f.declared.map((n) => [n, 'fleet'])), ...f.refs });
const refReads = new Map<string, Promise<string>>();
export function refOf(name: string, refs: Readonly<Record<string, string>>): Promise<string> {
  if (refs[name]) return Promise.resolve(refs[name]);
  let p = refReads.get(name);
  if (!p) {
    p = (async () => {
      const { detail } = await import('../api/entity.ts');
      const d = await detail('service', name).catch(() => null);
      const rev = (d as { service?: { publishedRevision?: { key?: string } } } | null)?.service?.publishedRevision?.key;
      if (!rev) return '';
      const r = await detail('revision', rev).catch(() => null);
      const id = (r as { revision?: { identity?: { resolvedRef?: string; requestedRef?: string } } } | null)?.revision?.identity;
      // the tag a person reads and the digest that pins it: oci://repo:1.2.3@sha256:…
      const tag = id?.requestedRef ?? '', dig = id?.resolvedRef?.split('@')[1] ?? '';
      return tag ? (dig && !tag.includes('@') ? `${tag}@${dig}` : tag) : id?.resolvedRef ?? '';
    })();
    refReads.set(name, p);
  }
  return p;
}
