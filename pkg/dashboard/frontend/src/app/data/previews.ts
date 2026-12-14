// The previews this tab started (cold test 1 B10): each service's running preview, kept so the builder reopens it with its
// status and controls (Extend, Discard, Publish) after the person leaves and comes back, and so the service page can list
// it under Where it runs. A preview past its end is dropped when read; Discard and Publish drop it at once.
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
};

const KEY = 'pacto-previews';
const read = (): KeptPreview[] => { try { const v = JSON.parse(sessionStorage.getItem(KEY) || '[]'); return Array.isArray(v) ? v : []; } catch { return []; } };
const write = (v: KeptPreview[]) => { try { if (v.length) sessionStorage.setItem(KEY, JSON.stringify(v)); else sessionStorage.removeItem(KEY); } catch { /* storage off: the preview lives for this page */ } };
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
