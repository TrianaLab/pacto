// The previews this browser started (cold test 1 B10, cold test 5 B3): each service's running preview, kept so the builder
// reopens it with its status and controls (Extend, Discard, Publish) after the person leaves, reloads or comes back, and so
// the service page can list it under Where it runs. Kept in this browser (localStorage) one per service, as the builder's
// drafts are (canvas.ts): its id, end and plans are written once when it starts and read back everywhere, never made
// again. A preview past its end is dropped when read; Discard and Publish drop it at once.
import { api, type BlockChangeBody } from '../../lib/api.ts';
import { refusalOf } from './errors.ts';
import { send } from './write.ts';
import { is, wordOf } from './states.ts';
import { windowed, actions, openAct } from '../kit/acting.ts';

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

// audit r3 W07 (RC17): a preview's prerelease (1.9.0-preview.afcfc110) is never a version a page names: the release it
// tries is (1.9.0), the one rule every label, plate and sentence reads
export const releaseOf = (v: string) => (v.includes('-preview.') ? v.slice(0, v.indexOf('-preview.')) : v);

const KEY = 'pacto-previews';
const read = (): KeptPreview[] => { try { const v = JSON.parse(localStorage.getItem(KEY) || '{}'); return v && typeof v === 'object' && !Array.isArray(v) ? Object.values(v) : []; } catch { return []; } };
const write = (v: KeptPreview[]) => { const was = JSON.stringify(read()); try { if (v.length) localStorage.setItem(KEY, JSON.stringify(Object.fromEntries(v.map((p) => [p.service, p])))); else localStorage.removeItem(KEY); } catch { /* storage off: the preview lives for this page */ } if (JSON.stringify(read()) !== was) dispatchEvent(new Event(CHANGED)); };
// onPreviews runs fn whenever the kept previews change, here or in another tab: a page that lists them (the service page's
// Try button, which a kept-alive view drew before the builder started one) reads them again, never a stale answer. It
// answers the unsubscribe.
const CHANGED = 'pacto-previews';
export function onPreviews(fn: () => void): () => void {
  const st = (e: StorageEvent) => { if (e.key === KEY || e.key === null) fn(); };
  addEventListener(CHANGED, fn); addEventListener('storage', st);
  return () => { removeEventListener(CHANGED, fn); removeEventListener('storage', st); };
}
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

// startedHere is each preview this browser started that listed (a fleet answer's temporary environments) does not hold
// yet: the fleet lists one once a target runs it, a promoter step after Try answered, so Delivery lists it at once from
// here instead. Each is read back first, so one ended or discarded elsewhere is never listed (a failed read keeps it out).
export async function startedHere(listed: readonly string[], now = Date.now()): Promise<{ name: string; service: string; expires?: string }[]> {
  const all = read().filter((p) => live(p, now) && !listed.includes(p.environment));
  const back = await Promise.all(all.map((p) => api.blockPreviewState(p.environment).then((st) => (st ? { name: p.environment, service: p.service, expires: st.expires || p.expires } : null), () => null)));
  return back.filter((x) => !!x);
}

// previewsOf is the running previews of service for its page's Where it runs, each read again from the fleet: one that
// ended or was discarded elsewhere is dropped. A read that fails keeps it (unknown, never gone).
// cold test 13 C19: phase is the one preview phase (previewPhase) every surface says, read with the service's newest
// published version, so the service page never says ready for a temporary environment whose changes are published
export async function previewsOf(service: string, now = Date.now(), newest?: string): Promise<(KeptPreview & { ready: boolean | null; phase?: PreviewPhase })[]> {
  const p = keptPreview(service, now);
  if (!p) return [];
  try {
    const st = await api.blockPreviewState(p.environment);
    if (!st) { dropPreview(p.environment); return []; }
    const status = previewStatus(st);
    return [{ ...p, expires: st.expires || p.expires, ready: st.ready, phase: previewPhase(p.environment, status, previewPublished(st, service, newest)) }];
  } catch (e) {
    const code = refusalOf(e).code;
    if (code === 'NotFound' || code === 'NoRegistry' || code === '404') { dropPreview(p.environment); return []; }
    return [{ ...p, ready: null }];
  }
}

// discardPreview ends the preview of environment by its id alone (cold test 6, B4): the refs a page holds, else the ones
// kept when it started, else the ones the server reads running it now; never the draft that started it, which a publish empties.
// The one discard path the builder, the service page and Delivery > Temporary take.
export async function discardPreview(environment: string, refs: string[] = [], changeSet = ''): Promise<void> {
  const kept = read().find((p) => p.environment === environment);
  // with no refs here, the server ends the revisions that run environment now, or answers NotFound (R15-fields)
  await send('blockPreviewDiscard', refs.length ? refs : kept?.refs ?? [], changeSet || kept?.changeSet || undefined, environment);
  dropPreview(environment);
}

// cold test 11 m9: a person's Discard reuses the one 10 s Undo window (kit/acting.ts windowed): the toast says it with
// Undo, nothing ends until the window closes, and Undo keeps the temporary environment running. The builder and Delivery
// take this path; done and fail run once the discard is written or refused.
// R8-08 (RC50): it opens the one confirm (kit/ActionConfirm, the data-act dialog every action passes through) first, so a
// Discard never acts on one click; Confirm starts the shared Undo window
const asked = new Map<string, { refs: string[]; changeSet: string; owner?: string; o: { confirmed?: () => void; done?: () => void; fail?: (e: Error) => void; undone?: () => void } }>();
let installed = false;
const DISCARD = 'discard:';
// owner: the team whose service the temporary environment runs, the one person.may asks (kit/acting.ts wantOf)
export function discardPlan(environment: string, owner = '') {
  return { owner, title: `Discard the temporary environment ${environment}`, go: 'Discard', plan: [`Pacto stops what runs in ${environment} and removes it`, 'Every service keeps the version it has published; nothing else changes'], impact: `Nothing runs in ${environment} once it is discarded; making it again starts it from the change.`, why: '', signed: true, done: `Temporary environment ${environment} discarded` };
}
function installDiscard() {
  if (installed) return;
  installed = true;
  const plan = actions.plan, confirm = actions.confirm;
  actions.plan = async (id) => (id.startsWith(DISCARD) ? discardPlan(id.slice(DISCARD.length), asked.get(id.slice(DISCARD.length))?.owner) : plan(id));
  actions.confirm = async (id) => {
    if (!id.startsWith(DISCARD)) return confirm(id);
    const env = id.slice(DISCARD.length), x = asked.get(env) ?? { refs: [], changeSet: '', o: {} };
    asked.delete(env);
    // R17-31 (RC102): the discard is under way from the confirm, never from the click that opened it
    x.o.confirmed?.();
    return windowed(() => discardPreview(env, x.refs, x.changeSet), { done: () => x.o.done?.(), fail: (e) => x.o.fail?.(e), undoHeld: () => x.o.undone?.() });
  };
}
export function discardHeld(environment: string, refs: string[], changeSet: string, o: { confirmed?: () => void; done?: () => void; fail?: (e: Error) => void; undone?: () => void } = {}, owner = '') {
  installDiscard();
  asked.set(environment, { refs, changeSet, owner, o });
  return openAct(DISCARD + environment);
}

// ── the one preview status (cold test 9 B2): what the builder, the service page and Delivery say about a temporary
// environment is read from the readiness of its resources as the fleet observes them (each box of the preview state),
// never from the moment it was asked. While it starts, each resource says where it is; there is always an open action:
// the route's address when the change has one, else the preview's status and logs.
type PState = Awaited<ReturnType<typeof api.blockPreviewState>>;
export type PreviewResource = { name: string; kind: 'service' | 'offering'; state: 'ready' | 'provisioning' | 'failed' | 'unknown'; why: string; namespace?: string };
export type PreviewStatus = {
  state: 'ready' | 'starting' | 'failed';
  // the status line, in words: 'ready', 'starting: waiting for cache' or which one failed
  line: string;
  resources: PreviewResource[];
  open: { kind: 'route'; href: string; label: string } | { kind: 'status'; label: string };
  // the log command of each service the preview runs, in the namespace its target reports
  logs: string[];
};
// a temporary environment's box in the server's words (pkg/facts States previewBox.state, RC06)
export const resourceWord = (s: PreviewResource['state']) => wordOf('previewBox.state', s);
export function previewStatus(st: PState | null): PreviewStatus {
  const resources: PreviewResource[] = (st?.boxes ?? []).map((b) => ({ name: b.kind === 'offering' ? `${b.configuration ?? ''}` : b.service, kind: b.kind as PreviewResource['kind'], state: (b.state ?? 'unknown') as PreviewResource['state'], why: b.why ?? '', ...(b.namespace ? { namespace: b.namespace } : {}) }));
  // what is still starting is named, never counted (convergence round 2, item 17)
  const waiting = resources.filter((r) => !is('previewBox.state', r.state, 'ready')), failed = resources.filter((r) => is('previewBox.state', r.state, 'failed'));
  // the preview's state is the server's (fleet.PreviewState.state): failed when a box failed, ready when every box is
  const state: PreviewStatus['state'] = st?.state ?? 'starting';
  const line = state === 'failed' ? `${failed.map((r) => r.name).join(', ')} failed${failed[0].why ? `: ${failed[0].why}` : ''}`
    : state === 'ready' ? 'ready' : resources.length ? `starting: waiting for ${waiting.map((r) => r.name).join(', ')}` : 'starting: no resource reported yet';
  const url = st?.boxes?.find((b) => b.url)?.url ?? '';
  const logs = resources.filter((r) => r.kind === 'service' && r.namespace).map((r) => `kubectl -n ${r.namespace} logs -l app.kubernetes.io/name=${r.name} --tail=100`);
  return { state, line, resources, open: url ? { kind: 'route', href: url, label: 'Open app' } : { kind: 'status', label: 'Open status and logs' }, logs };
}

// The version a preview's changes were published as (cold test 10 C8): the release its service box runs a prerelease of
// (<version>-preview.<id>) once that release is the service's newest published version, '' before. Read from the fleet, so
// a reload, the builder and the service page say the same.
export function previewPublished(st: PState | null, service: string, newest: string | undefined): string {
  const v = st?.boxes?.find((b) => b.kind === 'service' && b.service === service)?.version ?? '';
  const base = v.includes('-preview.') ? releaseOf(v) : '';
  return base && base === newest ? base : '';
}

// The one preview phase (cold test 11 C19): what the drawing, the footer and the header say about a temporary
// environment, read from its status (previewStatus) and the version its changes were published as (previewPublished),
// so after a publish and a reload no surface says "try it, then publish" beside "Published as". requested: asked for,
// no state read yet.
export type PreviewPhase = { state: 'requested' | 'starting' | 'ready' | 'failed' | 'published'; word: string; hint: string };
export function previewPhase(environment: string, status: PreviewStatus | null, published: string): PreviewPhase {
  if (published) return { state: 'published', word: `published as ${published}`, hint: `Published as ${published}. The temporary environment ${environment} is no longer needed: discard it when you are done.` };
  if (!status) return { state: 'requested', word: 'requested', hint: `The temporary environment ${environment} is requested.` };
  // RC06: the phase's word is the server's (pkg/facts States previewPhase.state); the hint names the environment
  const f = 'previewPhase.state', word = wordOf(f, status.state);
  const hint = is(f, status.state, 'ready') ? `The temporary environment ${environment} is ready: try it, then publish or discard it.`
    : is(f, status.state, 'failed') ? `The temporary environment ${environment} did not start: ${status.line}.` : `The temporary environment ${environment} is ${status.line}.`;
  return { state: status.state, word, hint };
}
