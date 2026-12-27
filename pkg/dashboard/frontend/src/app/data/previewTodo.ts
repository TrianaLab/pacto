// Home's preview to-do (#452 Lane M item 12): what the previews the signed-in person asked for ask of them. Which previews
// ask something is the server's: each is a row of the served todo.review (pkg/facts previewRows), read with the To do's own
// figure, so the Review list and its count are one answer; this module only words a row.
import { durText } from '../kit/kit.ts';
import { canvasHref, type AttItem } from './attention.svelte.ts';
import { previewOfRow } from './factRows.ts';
import type { FactRow } from './fact.svelte.ts';

// A preview the signed-in person asked for: its environment (preview-<id>), the one it previews from, whether it is ready
// and the seconds it has left
export type PreviewTodo = { name: string; service: string; from: string; ready: boolean; ttlLeft: number };
// previewItem: a ready preview asks its requester to try it, then publish or discard it; under an hour left, it reminds
// them it ends. A preview neither ready nor ending soon asks nothing yet.
export function previewItem(p: PreviewTodo): AttItem | null {
  // ready is the server's (fleet.PreviewState.ready): the environment and every box are ready
  const { ready } = p, soon = p.ttlLeft > 0 && p.ttlLeft < 3600;
  if (!ready && !soon) return null;
  const why = soon ? `It ends in ${durText(Math.max(60, Math.round(p.ttlLeft / 60) * 60))}: publish or discard it before Pacto removes it` : `${p.name} runs the changes you reviewed`;
  return { key: `preview:${p.name}`, group: 'review', svc: '', title: ready ? 'Your temporary environment is ready: try it, then publish or discard' : `Your temporary environment ${p.name} ends soon`, why, href: canvasHref(p.name, p.service, p.from), acts: [] };
}
// previewRow: one served todo.review row of a preview (data/factRows previewOfRow) as its to-do, null for a row of anything
// else or one that asks nothing
export function previewRow(r: FactRow): AttItem | null {
  const p = previewOfRow(r);
  return p ? previewItem(p) : null;
}
