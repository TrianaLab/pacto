import type { CfDraft } from '../../data/api/arrives.ts';
// The code-editor helpers for the builder paths (#600, M12d).

// fcSize: the editor's textarea grows with its text, so the highlighted layer under it never scrolls apart from it.
export const fcSize = (t: HTMLTextAreaElement | null) => { if (!t) return; t.style.blockSize = 'auto'; t.style.blockSize = Math.max(240, t.scrollHeight + 2) + 'px'; };

// audit r3 W18: the one definition of a golden path, read by every page that names one (the builder's start list, Build's
// catalog, the golden path's own page and Offerings)
export const GP_IS = 'A golden path is a ready template for a new service, with the offerings and policies it needs, kept by your platform team.';

// RC25 (audit r3 W33, B1): the builder door registry lives in kit/doors.ts (shared below the area chunks)
export { builderHref, builderOrigin, builderNavPath, BUILDER_ORIGINS, NEW_SERVICE_DOOR, type BuilderOrigin, type BuilderIntent } from '../../kit/doors.ts';

// R5-03 (RC64), one planned change per wizard: every value the create flow collected, with where it is kept. where '' is
// the published document itself (the declarations or one of the plan's files, such as producers.yaml for an adapter);
// anything else names the other place that keeps it (the platform map draft, the portal that holds a template), so the
// side card, the review's sentences and the result say each value once and never drop one. value: what the planned change
// carries for it, to find in the plan's text; shown: how it reads.
export type Collected = { what: string; shown: string; value: string; where: string; href?: string };
// R7-09 (RC46): availability goes out in the same Review as a platform map change, never left in a second draft to publish
export const MAP_DRAFT = 'the platform map, published with it in this Review';
export function cfCollected(d: CfDraft, o: { adapterLabel?: (ref: string) => string } = {}): Collected[] {
  const out: Collected[] = [];
  const at = (what: string, value: string, where = '', shown = value, href?: string) => { if (value) out.push({ what, shown, value, where, ...(href ? { href } : {}) }); };
  at('Name', d.name); at('Version', d.version); at('Owner', d.owner.trim());
  const p = d.pick;
  if (p?.src === 'iface') {
    // R10-06 (RC64): the interface as the planned change implements it (its pinned reference), never the pick's title alone
    at('Interface', d.ifaceRef ?? '', '', p.title);
    for (const [e, ref] of Object.entries(d.adapters ?? {})) if (ref) at(e ? `Adapter in ${e}` : 'Adapter in every environment', ref, '', o.adapterLabel?.(ref) || ref);
    // R6-14: each value the adapter needs from the platform, as the planned change carries it (adapterValues.<field>)
    for (const [f, v] of Object.entries(d.adapterValues ?? {})) { let x: unknown = v; try { x = JSON.parse(v); } catch { /* as typed */ } const said = Array.isArray(x) ? x.join(', ') : String(x); at(f.replace(/([a-z0-9])([A-Z])/g, '$1 $2').replace(/^./, (c) => c.toUpperCase()), Array.isArray(x) ? String(x[0] ?? '') : said, '', said); }
  } else if (p?.src === 'starter') at('Starter', p.id, 'the starter catalog Pacto ships: planning copies it into your registry');
  else if (p?.src === 'run') at('Release', p.id, '', `${p.id} (${p.tag})`);
  else if (p && d.goal === 'golden-path') at('Template', String((p.start as { inferred?: string }).inferred ?? p.id), 'your portal, such as Backstage: the golden path holds its contract only, and the portal keeps the template\'s steps and files', p.title);
  else if (p) at('Chart', p.id, '', p.title);
  if (d.goal === 'offer') at('Available in', (d.avail ?? []).join(', ') || 'no environment yet', MAP_DRAFT, (d.avail ?? []).join(', ') || 'no environment yet');
  return out;
}
// the sentence a collected value reads as in the review: the value, then where it is kept when that is not the document
export const collectedSaid = (c: Collected) => `${c.what}: ${c.shown}${c.where ? `. Kept in ${c.where}.` : ''}`;
// dropped: the values that say they are in the published document and that the planned text does not carry (the check the
// review and the property test share): empty when the plan holds every value it was given
export const dropped = (cs: readonly Collected[], planned: string) => cs.filter((c) => !c.where && !planned.includes(c.value));
