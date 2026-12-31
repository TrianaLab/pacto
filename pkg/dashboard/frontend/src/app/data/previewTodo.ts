// Home's preview to-do (#452 Lane M item 12): what the previews the signed-in person asked for ask of them. Which previews
// ask something is the server's: each is a row of the served todo.drafts (pkg/facts previewRows), read with the To do's own
// figure, so the Review list and its count are one answer; this module only words a row.
import { durText } from '../kit/kit.ts';
import { canvasHref, type AttItem } from './attention.svelte.ts';
import { previewOfRow } from './factRows.ts';
import type { FactRow } from './fact.svelte.ts';

// A preview the signed-in person asked for: its environment (preview-<id>), the one it previews from, whether it is ready
// and the seconds it has left (unknown when the row writes none)
export type PreviewTodo = { name: string; service: string; from: string; ready: boolean; ttlLeft: number | undefined };
// previewItem: a ready preview asks its requester to try it, then publish or discard it; one not ready asks because it
// ends soon. Which previews ask is the server's (pkg/facts previewRows): a served row is never dropped here, and seconds
// left that are unknown are never worded as a time
export function previewItem(p: PreviewTodo): AttItem {
  // ready is the server's (fleet.PreviewState.ready): the environment and every box are ready
  const { ready, ttlLeft: t } = p, soon = t != null && t > 0 && t < 3600;
  const why = soon ? `It ends in ${durText(Math.max(60, Math.round(t / 60) * 60))}: publish or discard it before Pacto removes it` : ready ? `${p.name} runs the changes you reviewed` : 'It ends soon: publish or discard it before Pacto removes it';
  return { key: `preview:${p.name}`, group: 'drafts', svc: '', title: ready ? 'Your temporary environment is ready: try it, then publish or discard' : `Your temporary environment ${p.name} ends soon`, why, href: canvasHref(p.name, p.service, p.from), acts: [] };
}
// previewRow: one served todo.drafts row of a preview (data/factRows previewOfRow) as its to-do, null for a row of anything else
export function previewRow(r: FactRow): AttItem | null {
  const p = previewOfRow(r);
  return p ? previewItem(p) : null;
}
