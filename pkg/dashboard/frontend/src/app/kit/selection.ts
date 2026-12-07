// The mockup's linked selection (#600, phase M2): one selection for the whole dashboard, kept in the address
// (?ctx=kind:name for an explicit filter, the detail route itself otherwise). Every mark carries data-ent="kind:name";
// selecting or hovering one highlights what relates to it (rel, hrel) and dims the rest (dim, hdim) on every visual of
// the page. Shift-click pins up to four marks for comparison (?pin=). What relates to what is the data layer's answer
// (related), never computed here.
import { q, withQ, pathOf } from './kit.ts';
import { toast } from '../ui.svelte.ts';

export type Sel = { k: string; n: string };
export type Related = Record<string, Set<string>>;
// The data layer sets this (fleet-neighborhood, /api/fleet/related once it lands); until then nothing relates.
export const relations: { of: (sel: Sel) => Related | null } = { of: () => null };

const ENT: Record<string, string | null> = { services: 'svc', owners: 'team', domains: 'dom', offerings: 'off', externals: 'ext', clusters: 'cl', sources: 'src', 'golden-paths': null, interfaces: null, adapters: null };
export const svcLink = (v: { name: string; external?: boolean }) => (v.external ? `#/externals/${encodeURIComponent(v.name)}` : `#/services/${encodeURIComponent(v.name)}`);
// The entity the route is about, if it is a detail page.
export function routeEntity(): Sel | null {
  const seg = pathOf().split('/').filter(Boolean).map(decodeURIComponent);
  if (seg[0] === 'stages' && seg[1]) return { k: 'stage', n: `${seg[1]}/${seg[2] || 'production'}` };
  if (seg[0] === 'changes' && q().get('svc')) return { k: 'chg', n: q().get('svc')! };
  if (ENT[seg[0]] && seg[1] && seg[2] !== 'create') return { k: ENT[seg[0]]!, n: seg[1] };
  return null;
}
export const curSel = (): Sel | null => { const r = routeEntity(); if (r) return r; const s = q().get('ctx'); if (!s) return null; const i = s.indexOf(':'); return { k: s.slice(0, i), n: s.slice(i + 1) }; };
export const isRel = (r: Related, entKey: string) => { const i = entKey.indexOf(':'); const k = entKey.slice(0, i), n = entKey.slice(i + 1); return r[k]?.has(n) || (k === 'stage' && r.svc?.has(n.split('/')[0])); };
export const pins = () => (q().get('pin') || '').split(',').filter(Boolean);

const HOVER: [string, string] = ['hrel', 'hdim'];
// Highlight related marks and dim the rest. Cheap: one pass over the marked nodes.
export function applySel(root: ParentNode = document, sel: Sel | null = q().get('ctx') ? curSel() : null, cls: [string, string] = ['rel', 'dim']) {
  const r = sel ? relations.of(sel) : null;
  for (const el of root.querySelectorAll<HTMLElement>('[data-ent]')) {
    if (!r) { el.classList.remove(cls[0], cls[1]); continue; }
    const on = !!isRel(r, el.dataset.ent!); el.classList.toggle(cls[0], on); el.classList.toggle(cls[1], !on);
  }
  document.body.classList.toggle(cls === HOVER ? 'hovering' : 'selecting', !!r);
  if (cls !== HOVER) applyPins();
}
export function applyPins() { const p = new Set(pins()); for (const el of document.querySelectorAll<HTMLElement>('[data-ent]')) el.classList.toggle('pinned', p.has(el.dataset.ent!)); }

const split = (ent: string): Sel => { const [k, ...n] = ent.split(':'); return { k, n: n.join(':') }; };
let hovered: Element | null = null;
// The page-wide handlers: hover and focus preview the relation in place, shift-click pins. Returns the uninstaller.
export function installSelection() {
  const over = (e: MouseEvent) => { const el = (e.target as Element).closest?.<HTMLElement>('[data-ent]'); if (!el || el === hovered) return; hovered = el; applySel(document, split(el.dataset.ent!), HOVER); };
  const out = (e: MouseEvent) => { const el = (e.target as Element).closest?.('[data-ent]'); if (!el || (e.relatedTarget && el.contains(e.relatedTarget as Node))) return; hovered = null; applySel(document, null, HOVER); document.body.classList.remove('hovering'); };
  const focusin = (e: FocusEvent) => { const el = (e.target as Element).closest?.<HTMLElement>('[data-ent]'); if (el) applySel(document, split(el.dataset.ent!), HOVER); };
  const pin = (e: MouseEvent) => {
    if (!e.shiftKey) return; const el = (e.target as Element).closest?.<HTMLElement>('[data-ent]'); if (!el || (e.target as Element).closest('.pmark')) return;
    e.preventDefault(); e.stopPropagation(); const p = pins(); const k = el.dataset.ent!;
    location.hash = withQ(pathOf(), { pin: (p.includes(k) ? p.filter((x) => x !== k) : p.concat(k)).slice(-4).join(',') });
    toast(p.includes(k) ? 'Unpinned' : 'Pinned for comparison: shift-click again to unpin');
  };
  document.addEventListener('mouseover', over); document.addEventListener('mouseout', out); document.addEventListener('focusin', focusin); document.addEventListener('click', pin, true);
  return () => { document.removeEventListener('mouseover', over); document.removeEventListener('mouseout', out); document.removeEventListener('focusin', focusin); document.removeEventListener('click', pin, true); };
}
