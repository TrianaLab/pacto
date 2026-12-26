// Home's preview to-do (#452 Lane M item 12): what the previews the signed-in person asked for ask of them. It loads with
// the attention read only once a preview runs (attention.svelte.ts readInput).
import { api } from '../../lib/api.ts';
import { soft } from './core.ts';
import { durText } from '../kit/kit.ts';
import { canvasHref, type AttItem } from './attention.svelte.ts';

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
// previewsOf reads the state of each preview who asked for (a temporary environment preview-<id> they own), at most five
export async function previewsOf(temp: { name: string; service?: string; owner?: string; from?: string }[], who: string): Promise<PreviewTodo[]> {
  const mine = [...new Map(temp.filter((t) => who && t.owner === who && t.name.startsWith('preview-')).map((t) => [t.name, t])).values()].slice(0, 5);
  const st = await Promise.all(mine.map((t) => soft(api.blockPreviewState(t.name))));
  return mine.flatMap((t, i) => { const x = st[i]; return x ? [{ name: t.name, service: t.service || x.boxes?.find((b) => b.kind === 'service')?.service || '', from: x.from || t.from || '', ready: x.ready, ttlLeft: x.ttlLeft }] : []; });
}

// previewTodos is what each preview who asked for asks of them now
export const previewTodos = async (temp: { name: string; service?: string; owner?: string; from?: string }[], who: string): Promise<AttItem[]> =>
  (await previewsOf(temp, who)).flatMap((p) => previewItem(p) ?? []);
