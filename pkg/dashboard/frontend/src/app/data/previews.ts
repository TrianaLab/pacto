// The previews this browser started (cold test 1 B10, cold test 5 B3): each service's running preview, kept so the builder
// reopens it with its status and controls (Extend, Discard, Publish) after the person leaves, reloads or comes back, and so
// the service page can list it under Where it runs. Kept in this browser (localStorage) one per service, as the builder's
// drafts are (canvas.ts): its id, end and plans are written once when it starts and read back everywhere, never made
// again. A preview past its end is dropped when read; Discard and Publish drop it at once.
import { api, type BlockChangeBody } from '../../lib/api.ts';
import { refusalOf } from './errors.ts';

export type KeptPreview = {
  service: string;
  environment: string;
  expires: string;
  changeSet: string;
  // the preview revisions an Extend, Discard or Publish names, pinned to their digests
  refs: string[];
  // the reviewed plans the preview ran: Publish writes exactly these
  changes: BlockChangeBody[];
  // the changes it runs, in words, as Your changes said them when it started (r4 M19)
  runs?: string[];
};

const KEY = 'pacto-previews';
const read = (): KeptPreview[] => { try { const v = JSON.parse(localStorage.getItem(KEY) || '{}'); return v && typeof v === 'object' && !Array.isArray(v) ? Object.values(v) : []; } catch { return []; } };
const write = (v: KeptPreview[]) => { try { if (v.length) localStorage.setItem(KEY, JSON.stringify(Object.fromEntries(v.map((p) => [p.service, p])))); else localStorage.removeItem(KEY); } catch { /* storage off: the preview lives for this page */ } };
const live = (p: KeptPreview, now: number) => !p.expires || +new Date(p.expires) > now;

// keepPreview files p as its service's running preview, in place of an older one of the same environment or service
export function keepPreview(p: KeptPreview): void {
  write([...read().filter((x) => x.environment !== p.environment && x.service !== p.service), p]);
}

// keptPreview is the running preview of service, or null; one past its end is dropped
export function keptPreview(service: string, now = Date.now()): KeptPreview | null {
  const all = read(), ok = all.filter((p) => live(p, now));
  if (ok.length !== all.length) write(ok);
  return ok.find((p) => p.service === service) ?? null;
}

// dropPreview forgets the preview of environment: discarded, published or ended
export function dropPreview(environment: string): void {
  write(read().filter((p) => p.environment !== environment));
}

// previewsOf is the running previews of service for its page's Where it runs, each read again from the fleet: one that
// ended or was discarded elsewhere is dropped. A read that fails keeps it (unknown, never gone).
export async function previewsOf(service: string, now = Date.now()): Promise<(KeptPreview & { ready: boolean | null })[]> {
  const p = keptPreview(service, now);
  if (!p) return [];
  try {
    const st = await api.blockPreviewState(p.environment);
    if (!st) { dropPreview(p.environment); return []; }
    return [{ ...p, expires: st.expires || p.expires, ready: !!st.ready }];
  } catch (e) {
    const code = refusalOf(e).code;
    if (code === 'NotFound' || code === 'NoRegistry' || code === '404') { dropPreview(p.environment); return []; }
    return [{ ...p, ready: null }];
  }
}

// discardPreview ends the preview of environment by its id alone (cold test 6, B4): the refs a page holds, else the ones
// kept when it started, else the ones the fleet reads now; never the draft that started it, which a publish empties.
// The one discard path the builder, the service page and Delivery > Temporary take.
export async function discardPreview(environment: string, refs: string[] = [], changeSet = ''): Promise<void> {
  const kept = read().find((p) => p.environment === environment);
  let rs = refs.length ? refs : kept?.refs ?? [];
  if (!rs.length) rs = (await api.blockPreviewState(environment).catch(() => null))?.refs ?? [];
  if (!rs.length) throw Object.assign(new Error(`Pacto reads no revision that runs ${environment} now: it has ended or was discarded.`), { code: 'NotFound' });
  await api.blockPreviewDiscard(rs, changeSet || kept?.changeSet || undefined);
  dropPreview(environment);
}
